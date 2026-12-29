package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sync"

	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/utils"
)

// Keep transaction commit and publication of the in-memory settings in the same order.
var globalSettingsUpdateMutex sync.Mutex

func initializeNotificationSettings() {
	defaults, err := json.Marshal(defaultNotificationSettings)
	if err != nil {
		logging.LogError(err, "Failed to encode default notification settings")
		return
	}
	_, err = DB.Exec(`INSERT INTO global_setting (name, setting) VALUES ($1, $2)
		ON CONFLICT (name) DO NOTHING`, NotificationSettingsKey, string(defaults))
	if err != nil {
		logging.LogError(err, "Failed to seed notification settings")
		return
	}
	var saved []byte
	err = DB.Get(&saved, `SELECT setting FROM global_setting WHERE name=$1`, NotificationSettingsKey)
	if err != nil {
		logging.LogError(err, "Failed to load notification settings")
		return
	}
	var values map[string]any
	err = json.Unmarshal(saved, &values)
	if err != nil {
		logging.LogError(err, "Failed to decode notification settings")
		return
	}
	settings, err := compileNotificationSettings(values)
	if err != nil {
		logging.LogError(err, "Invalid notification settings")
		return
	}
	activeNotificationSettings.Store(settings)
}

func UpdateGlobalSettings(ctx context.Context, updates map[string]any, operatorID int) error {
	globalSettingsUpdateMutex.Lock()
	defer globalSettingsUpdateMutex.Unlock()

	updates = maps.Clone(updates)
	var serverConfig map[string]any
	update, ok := updates["server_config"]
	if ok {
		serverConfig, ok = update.(map[string]any)
		if !ok {
			return fmt.Errorf("server_config must be an object")
		}
		for _, field := range []string{"allow_invite_links", "allow_webhooks_on_new_callbacks", "debug_agent_message"} {
			if value, present := serverConfig[field]; present {
				_, ok = value.(bool)
				if !ok {
					return fmt.Errorf("server_config.%s must be a boolean", field)
				}
			}
		}
		serverConfig = maps.Clone(serverConfig)
		serverConfig["version"] = utils.MythicConfig.ServerVersion
		updates["server_config"] = serverConfig
	}

	tx, err := DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var notifications *notificationSettings
	update, ok = updates[NotificationSettingsKey]
	if ok {
		patch, ok := update.(map[string]any)
		if !ok {
			return fmt.Errorf("notifications must be an object")
		}
		var saved []byte
		err = tx.GetContext(ctx, &saved, `SELECT setting FROM global_setting WHERE name=$1 FOR UPDATE`, NotificationSettingsKey)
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
		updates[NotificationSettingsKey] = notifications
	}

	operator := sql.NullInt64{Int64: int64(operatorID), Valid: operatorID > 0}
	for name, value := range updates {
		if name == CallbackTemplateFieldsKey {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("failed to encode %s: %w", name, err)
		}
		if name == NotificationSettingsKey {
			_, err = tx.ExecContext(ctx, `INSERT INTO global_setting (name, setting, operator_id) VALUES ($1, $2, $3)
				ON CONFLICT (name) DO UPDATE SET setting=EXCLUDED.setting, operator_id=EXCLUDED.operator_id`, name, string(encoded), operator)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE global_setting SET setting=$2, operator_id=$3 WHERE name=$1`, name, string(encoded), operator)
		}
		if err != nil {
			return fmt.Errorf("failed to save %s: %w", name, err)
		}
	}
	err = tx.Commit()
	if err != nil {
		return err
	}
	if notifications != nil {
		activeNotificationSettings.Store(notifications)
	}
	if enabled, ok := serverConfig["allow_invite_links"].(bool); ok {
		utils.MythicConfig.MythicServerAllowInviteLinks = enabled
	}
	if enabled, ok := serverConfig["allow_webhooks_on_new_callbacks"].(bool); ok {
		utils.MythicConfig.MythicServerAllowWebhooksOnNewCallbacks = enabled
	}
	if enabled, ok := serverConfig["debug_agent_message"].(bool); ok {
		utils.MythicConfig.DebugAgentMessage = enabled
	}
	return nil
}
