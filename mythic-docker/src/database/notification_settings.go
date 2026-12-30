package database

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/utils/structs"
	"github.com/lib/pq"
)

type OperationWarningCategory int

const (
	UncategorizedWarning OperationWarningCategory = iota
	ContainerDownWarning
	AgentMessageErrorWarning
)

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
