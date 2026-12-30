package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-viper/mapstructure/v2"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/utils"
)

const (
	globalSettingServerConfigKey                         = "server_config"
	globalSettingUserPreferencesKey                      = "preferences"
	GlobalSettingNotificationsKey                        = "notifications"
	GlobalSettingNotificationsCallbackTemplateFieldsKey  = "new_callback_template_fields"
	globalSettingServerConfigCallbackSpamSecondsKey      = "callback_spam_protection_seconds"
	globalSettingServerConfigCallbackSpamLimitKey        = "callback_spam_protection_limit"
	globalSettingServerConfigAllowInviteLinks            = "allow_invite_links"
	globalSettingServerConfigAllowWebhooksOnNewCallbacks = "allow_webhooks_on_new_callbacks"
	globalSettingServerConfigDebugAgentMessage           = "debug_agent_message"
)

const defaultNewCallbackMessage = "New Callback ({{display_id}}) {{user}}@{{host}} with pid {{pid}}"

// Keep transaction commit and publication of the in-memory settings in the same order.
var globalSettingsUpdateMutex sync.Mutex

type CallbackSpamProtectionSettings struct {
	Seconds uint32 `json:"callback_spam_protection_seconds"`
	Limit   uint32 `json:"callback_spam_protection_limit"`
}

var activeCallbackSpamProtectionSettings atomic.Pointer[CallbackSpamProtectionSettings]

func GetCallbackSpamProtectionSettings() CallbackSpamProtectionSettings {
	settings := activeCallbackSpamProtectionSettings.Load()
	if settings != nil {
		return *settings
	}
	return CallbackSpamProtectionSettings{}
}

type notificationSettings struct {
	NewCallbackMessageTemplate string   `json:"new_callback_message_template"`
	AlertOnContainerDown       bool     `json:"alert_on_container_down"`
	AlertOnAgentMessageError   bool     `json:"alert_on_agent_message_error"`
	MutedWarningSources        []string `json:"muted_warning_sources"`

	callbackTemplate []callbackTemplatePart
	mutedSources     []*regexp.Regexp
}

var defaultNotificationSettings = notificationSettings{
	NewCallbackMessageTemplate: defaultNewCallbackMessage,
	AlertOnContainerDown:       true,
	AlertOnAgentMessageError:   true,
	MutedWarningSources:        []string{},
}

var activeNotificationSettings atomic.Pointer[notificationSettings]

func initializeGlobalSettings() {
	// start with the defaults from the .env file
	serverConfig := databaseStructs.GlobalSettingServerConfig{
		DebugAgentMessage:           utils.MythicConfig.DebugAgentMessage,
		AllowInviteLinks:            utils.MythicConfig.MythicServerAllowInviteLinks,
		AllowWebhooksOnNewCallbacks: utils.MythicConfig.MythicServerAllowWebhooksOnNewCallbacks,
	}
	defaultServerConfig := serverConfig
	defaultServerConfig.Name = utils.MythicConfig.GlobalServerName
	defaultServerConfig.Version = utils.MythicConfig.ServerVersion

	// if these defaults don't exist as settings, set them. These are the three top level config entries
	for _, setting := range []struct {
		name  string
		value any
	}{
		{globalSettingUserPreferencesKey, map[string]any{}},
		{globalSettingServerConfigKey, defaultServerConfig},
		{GlobalSettingNotificationsKey, defaultNotificationSettings},
	} {
		encoded, err := json.Marshal(setting.value)
		if err != nil {
			logging.LogError(err, "Failed to encode global setting defaults", "name", setting.name)
			continue
		}
		_, err = DB.Exec(`INSERT INTO global_setting (name, setting) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING`,
			setting.name, string(encoded))
		if err != nil {
			logging.LogError(err, "Failed to seed global setting", "name", setting.name)
		}
	}
	// now load existing settings for further updates/loads
	var savedSettings []databaseStructs.GlobalSetting
	err := DB.Select(&savedSettings, `SELECT name, setting FROM global_setting WHERE name IN ($1, $2)`,
		globalSettingServerConfigKey, GlobalSettingNotificationsKey)
	if err != nil {
		logging.LogError(err, "Failed to load global settings")
		return
	}
	// load settings into memory that have a broader impact, like warning notifications and spam limits
	for _, saved := range savedSettings {
		switch saved.Name {
		case globalSettingServerConfigKey:
			values := saved.Setting.StructValue() //the keys under the serverConfig key
			// decode the values into the serverConfig struct
			err = mapstructure.Decode(values, &serverConfig)
			if err != nil {
				logging.LogError(err, "Failed to decode server settings")
				continue
			}
			// coalesce the callback spam config values from what's saved or defaults if this is an upgraded server
			spamSettings, err := parseCallbackSpamProtectionSettings(values, CallbackSpamProtectionSettings{})
			if err != nil {
				logging.LogError(err, "Invalid saved callback spam protection settings, setting to defaults")
			}
			// update the values based on what's saved or defaults
			values[globalSettingServerConfigCallbackSpamSecondsKey] = spamSettings.Seconds
			values[globalSettingServerConfigCallbackSpamLimitKey] = spamSettings.Limit
			serverConfig.Version = utils.MythicConfig.ServerVersion
			// marshal it to write it back out
			encoded, err := json.Marshal(serverConfig)
			if err != nil {
				logging.LogError(err, "Failed to encode server settings")
				continue
			}
			// update the server config
			if _, err := DB.Exec(`UPDATE global_setting SET setting=$2 WHERE name=$1 AND setting IS DISTINCT FROM $2::jsonb`,
				globalSettingServerConfigKey, string(encoded)); err != nil {
				logging.LogError(err, "Failed to save server settings")
				continue
			}
			// save the final callback spam settings for use by callback creation
			activeCallbackSpamProtectionSettings.Store(&spamSettings)
		case GlobalSettingNotificationsKey:
			var values map[string]any
			if err := saved.Setting.Unmarshal(&values); err != nil {
				logging.LogError(err, "Failed to decode notification settings")
				continue
			}
			settings, err := compileNotificationSettings(values)
			if err != nil {
				logging.LogError(err, "Invalid notification settings")
				continue
			}
			activeNotificationSettings.Store(settings)
		}
	}
}

func GetGlobalSettings(ctx context.Context) (map[string]any, error) {
	var rows []databaseStructs.GlobalSetting
	if err := DB.SelectContext(ctx, &rows, `SELECT name, setting FROM global_setting`); err != nil {
		return nil, err
	}
	settings := make(map[string]any, len(rows)+1)
	for _, row := range rows {
		settings[row.Name] = row.Setting
	}
	settings[GlobalSettingNotificationsCallbackTemplateFieldsKey] = CallbackTemplateFields()
	return settings, nil
}

func UpdateGlobalSettings(ctx context.Context, updates map[string]any, operatorID int) error {
	globalSettingsUpdateMutex.Lock()
	defer globalSettingsUpdateMutex.Unlock()

	var serverConfig map[string]any
	var callbackSpamSettings CallbackSpamProtectionSettings
	update, ok := updates[globalSettingServerConfigKey]
	if ok {
		serverConfig, ok = update.(map[string]any)
		if !ok || serverConfig == nil {
			return fmt.Errorf("server_config must be an object")
		}
		for _, field := range []string{
			globalSettingServerConfigAllowInviteLinks,
			globalSettingServerConfigAllowWebhooksOnNewCallbacks,
			globalSettingServerConfigDebugAgentMessage} {
			if value, present := serverConfig[field]; present {
				_, ok = value.(bool)
				if !ok {
					return fmt.Errorf("server_config.%s must be a boolean", field)
				}
			}
		}
		var err error
		callbackSpamSettings, err = parseCallbackSpamProtectionSettings(serverConfig, GetCallbackSpamProtectionSettings())
		if err != nil {
			logging.LogError(err, "Invalid callback spam protection settings")
		}
		serverConfig = maps.Clone(serverConfig)
		serverConfig["version"] = utils.MythicConfig.ServerVersion
		serverConfig[globalSettingServerConfigCallbackSpamSecondsKey] = callbackSpamSettings.Seconds
		serverConfig[globalSettingServerConfigCallbackSpamLimitKey] = callbackSpamSettings.Limit
		updates[globalSettingServerConfigKey] = serverConfig
	}

	tx, err := DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var notifications *notificationSettings
	update, ok = updates[GlobalSettingNotificationsKey]
	if ok {
		patch, ok := update.(map[string]any)
		if !ok {
			return fmt.Errorf("notifications must be an object")
		}
		var saved []byte
		err = tx.GetContext(ctx, &saved, `SELECT setting FROM global_setting WHERE name=$1 FOR UPDATE`, GlobalSettingNotificationsKey)
		values := make(map[string]any)
		switch {
		case err == nil:
			if err := json.Unmarshal(saved, &values); err != nil {
				return fmt.Errorf("invalid stored notification settings: %w", err)
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		if values == nil {
			values = make(map[string]any)
		}
		maps.Copy(values, patch)
		notifications, err = compileNotificationSettings(values)
		if err != nil {
			return err
		}
		updates[GlobalSettingNotificationsKey] = notifications
	}

	operator := sql.NullInt64{Int64: int64(operatorID), Valid: operatorID > 0}
	for _, field := range []string{
		globalSettingServerConfigKey,
		globalSettingUserPreferencesKey,
		GlobalSettingNotificationsKey} {
		if value, present := updates[field]; present {
			encoded, err := json.Marshal(value)
			if err != nil {
				return fmt.Errorf("failed to encode %s: %w", field, err)
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO global_setting (name, setting, operator_id) VALUES ($1, $2, $3)
			ON CONFLICT (name) DO UPDATE SET setting=EXCLUDED.setting, operator_id=EXCLUDED.operator_id`, field, string(encoded), operator)
			if err != nil {
				return fmt.Errorf("failed to save %s: %w", field, err)
			}
		}
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	if notifications != nil {
		activeNotificationSettings.Store(notifications)
	}
	if serverConfig != nil {
		activeCallbackSpamProtectionSettings.Store(&callbackSpamSettings)
	}
	if enabled, ok := serverConfig[globalSettingServerConfigAllowInviteLinks].(bool); ok {
		utils.MythicConfig.MythicServerAllowInviteLinks = enabled
	}
	if enabled, ok := serverConfig[globalSettingServerConfigAllowWebhooksOnNewCallbacks].(bool); ok {
		utils.MythicConfig.MythicServerAllowWebhooksOnNewCallbacks = enabled
	}
	if enabled, ok := serverConfig[globalSettingServerConfigDebugAgentMessage].(bool); ok {
		utils.MythicConfig.DebugAgentMessage = enabled
	}
	return nil
}

func parseCallbackSpamProtectionSettings(serverConfigValues map[string]any, defaults CallbackSpamProtectionSettings) (CallbackSpamProtectionSettings, error) {
	settings := defaults
	for key, target := range map[string]*uint32{
		globalSettingServerConfigCallbackSpamSecondsKey: &settings.Seconds,
		globalSettingServerConfigCallbackSpamLimitKey:   &settings.Limit,
	} {
		value, present := serverConfigValues[key]
		if !present {
			continue
		}
		if floatValue, ok := value.(float64); ok {
			*target = uint32(floatValue)
		}
	}
	return settings, nil
}

func splitCallbackTemplateIntoPieces(template string) ([]callbackTemplatePart, error) {
	var parts []callbackTemplatePart
	for template != "" {
		text, remainder, hasPlaceholder := strings.Cut(template, "{{")
		if strings.Contains(text, "}}") {
			return nil, fmt.Errorf("unexpected }} in callback message template")
		}
		if text != "" {
			parts = append(parts, callbackTemplatePart{text: text})
		}
		if !hasPlaceholder {
			break
		}
		name, rest, closed := strings.Cut(remainder, "}}")
		if !closed || name == "" || strings.ContainsAny(name, "{}") {
			return nil, fmt.Errorf("malformed placeholder in callback message template")
		}
		field, ok := callbackTemplateFields[name]
		if !ok {
			return nil, fmt.Errorf("unknown callback message placeholder %q", "{{"+name+"}}")
		}
		parts = append(parts, callbackTemplatePart{field: field})
		template = rest
	}
	return parts, nil
}

func compileNotificationSettings(input map[string]any) (*notificationSettings, error) {
	settings := defaultNotificationSettings
	for key, value := range input {
		switch key {
		case "new_callback_message_template":
			template, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("new_callback_message_template must be a string")
			}
			if strings.TrimSpace(template) != "" {
				settings.NewCallbackMessageTemplate = template
			}
		case "alert_on_container_down", "alert_on_agent_message_error":
			enabled, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s must be a boolean", key)
			}
			if key == "alert_on_container_down" {
				settings.AlertOnContainerDown = enabled
			} else {
				settings.AlertOnAgentMessageError = enabled
			}
		case "muted_warning_sources":
			patterns, ok := value.([]any)
			if !ok {
				return nil, fmt.Errorf("muted_warning_sources must be an array of regex strings")
			}
			for i, patternInterface := range patterns {
				pattern, ok := patternInterface.(string)
				if !ok || strings.ContainsAny(pattern, "\r\n") {
					return nil, fmt.Errorf("muted warning sources line %d must be one regex string", i+1)
				}
				if strings.TrimSpace(pattern) == "" {
					continue
				}
				compiled, err := regexp.Compile("(?i)" + pattern)
				if err != nil {
					return nil, fmt.Errorf("invalid regex on muted warning sources line %d: %w", i+1, err)
				}
				settings.MutedWarningSources = append(settings.MutedWarningSources, pattern)
				settings.mutedSources = append(settings.mutedSources, compiled)
			}
		default:
			return nil, fmt.Errorf("unknown notification setting %q", key)
		}
	}
	var err error
	settings.callbackTemplate, err = splitCallbackTemplateIntoPieces(settings.NewCallbackMessageTemplate)
	if err != nil {
		return nil, err
	}
	return &settings, nil
}
