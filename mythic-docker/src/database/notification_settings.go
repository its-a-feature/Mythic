package database

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/utils/structs"
	"github.com/lib/pq"
)

const (
	NotificationSettingsKey   = "notifications"
	CallbackTemplateFieldsKey = "new_callback_template_fields"
	defaultNewCallbackMessage = "New Callback ({{display_id}}) {{user}}@{{host}} with pid {{pid}}"
)

type OperationWarningCategory int

const (
	UncategorizedWarning OperationWarningCategory = iota
	ContainerDownWarning
	AgentMessageErrorWarning
)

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

type callbackTemplatePart struct {
	text  string
	field func(*databaseStructs.Callback) any
}

// Use an explicit catalog so only reviewed callback columns are available to templates.
var callbackTemplateFields = map[string]func(*databaseStructs.Callback) any{
	"agent_callback_id":     func(c *databaseStructs.Callback) any { return c.AgentCallbackID },
	"architecture":          func(c *databaseStructs.Callback) any { return c.Architecture },
	"cwd":                   func(c *databaseStructs.Callback) any { return c.Cwd },
	"description":           func(c *databaseStructs.Callback) any { return c.Description },
	"display_id":            func(c *databaseStructs.Callback) any { return c.DisplayID },
	"domain":                func(c *databaseStructs.Callback) any { return c.Domain },
	"external_ip":           func(c *databaseStructs.Callback) any { return c.ExternalIp },
	"extra_info":            func(c *databaseStructs.Callback) any { return c.ExtraInfo },
	"host":                  func(c *databaseStructs.Callback) any { return c.Host },
	"id":                    func(c *databaseStructs.Callback) any { return c.ID },
	"impersonation_context": func(c *databaseStructs.Callback) any { return c.ImpersonationContext },
	"init_callback":         func(c *databaseStructs.Callback) any { return c.InitCallback },
	"integrity_level":       func(c *databaseStructs.Callback) any { return c.IntegrityLevel },
	"ip":                    func(c *databaseStructs.Callback) any { return c.IP },
	"mythictree_groups":     func(c *databaseStructs.Callback) any { return c.MythicTreeGroups },
	"operation_id":          func(c *databaseStructs.Callback) any { return c.OperationID },
	"os":                    func(c *databaseStructs.Callback) any { return c.Os },
	"pid":                   func(c *databaseStructs.Callback) any { return c.PID },
	"process_name":          func(c *databaseStructs.Callback) any { return c.ProcessName },
	"process_short_name":    func(c *databaseStructs.Callback) any { return c.ProcessShortName },
	"registered_payload_id": func(c *databaseStructs.Callback) any { return c.RegisteredPayloadID },
	"sleep_info":            func(c *databaseStructs.Callback) any { return c.SleepInfo },
	"user":                  func(c *databaseStructs.Callback) any { return c.User },
}

func CallbackTemplateFields() []string {
	return slices.Sorted(maps.Keys(callbackTemplateFields))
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

func FormatNewCallbackMessage(callback *databaseStructs.Callback) string {
	settings := activeNotificationSettings.Load()
	if settings == nil {
		return fmt.Sprintf("New Callback (%d) %s@%s with pid %d", callback.DisplayID, callback.User, callback.Host, callback.PID)
	}
	return settings.formatNewCallbackMessage(callback)
}

func (settings *notificationSettings) formatNewCallbackMessage(callback *databaseStructs.Callback) string {
	var message strings.Builder
	for _, part := range settings.callbackTemplate {
		if part.field == nil {
			message.WriteString(part.text)
			continue
		}
		switch value := part.field(callback).(type) {
		case time.Time:
			message.WriteString(value.UTC().Format(time.RFC3339Nano))
		case structs.NullInt64:
			if value.Valid {
				fmt.Fprint(&message, value.Int64)
			}
		case pq.StringArray:
			if value != nil {
				encoded, _ := json.Marshal(value)
				message.Write(encoded)
			}
		default:
			fmt.Fprint(&message, value)
		}
	}
	return message.String()
}

func ShouldSuppressWarning(category OperationWarningCategory, source string) bool {
	settings := activeNotificationSettings.Load()
	return settings != nil && settings.suppressesWarning(category, source)
}

func (settings *notificationSettings) suppressesWarning(category OperationWarningCategory, source string) bool {
	if category == ContainerDownWarning && !settings.AlertOnContainerDown {
		return true
	}
	if category == AgentMessageErrorWarning && !settings.AlertOnAgentMessageError {
		return true
	}
	if source != "" {
		for _, pattern := range settings.mutedSources {
			if pattern.MatchString(source) {
				return true
			}
		}
	}
	return false
}
