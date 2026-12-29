package database

import (
	"strings"
	"testing"
	"time"

	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

func TestNewCallbackMessageTemplate(t *testing.T) {
	callback := &databaseStructs.Callback{
		DisplayID:        42,
		User:             "alex",
		Host:             "WORKSTATION-07",
		PID:              812,
		Os:               "Windows",
		InitCallback:     time.Date(2026, 12, 28, 10, 30, 0, 0, time.FixedZone("PST", -8*3600)),
		MythicTreeGroups: []string{"Default", "second"},
		Description:      "{{user}}",
	}
	tests := []struct {
		name     string
		template string
		want     string
	}{
		{"blank restores default", "   ", "New Callback (42) alex@WORKSTATION-07 with pid 812"},
		{"worked example", "Callback #{{display_id}} — {{user}}@{{host}} ({{os}}, PID {{pid}})", "Callback #42 — alex@WORKSTATION-07 (Windows, PID 812)"},
		{"values are substituted once", "{{description}}/{{pid}}", "{{user}}/812"},
		{"timestamps and arrays", "{{init_callback}} {{mythictree_groups}}", `2026-12-28T18:30:00Z ["Default","second"]`},
		{"literal text", "<callback>", "<callback>"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings, err := compileNotificationSettings(map[string]any{"new_callback_message_template": test.template})
			if err != nil {
				t.Fatal(err)
			}
			if got := settings.formatNewCallbackMessage(callback); got != test.want {
				t.Fatalf("message = %q, want %q", got, test.want)
			}
		})
	}
	for _, template := range []string{"{{unknown}}", "{{enc_key}}", "{{dec_key}}", "{{crypto_type}}", "{{user", "}}", "{{}}", "{{{{user}}"} {
		if _, err := splitCallbackTemplateIntoPieces(template); err == nil {
			t.Errorf("expected %q to be rejected", template)
		}
	}
}

func TestWarningSuppression(t *testing.T) {
	settings, err := compileNotificationSettings(map[string]any{
		"alert_on_container_down":      false,
		"alert_on_agent_message_error": true,
		"muted_warning_sources":        []any{"^named_agent_alert$", "", "post_response"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		category OperationWarningCategory
		source   string
		want     bool
	}{
		{ContainerDownWarning, "http_container_down", true},
		{AgentMessageErrorWarning, "", false},
		{AgentMessageErrorWarning, "Agent_Message_Bad_POST_RESPONSE", true},
		{UncategorizedWarning, "Named_Agent_Alert", true},
		{UncategorizedWarning, "prefix_named_agent_alert", false},
		{UncategorizedWarning, "", false},
	}
	for _, test := range tests {
		if got := settings.suppressesWarning(test.category, test.source); got != test.want {
			t.Errorf("category %v, source %q: suppressed = %v, want %v", test.category, test.source, got, test.want)
		}
	}
	settings, err = compileNotificationSettings(map[string]any{"alert_on_agent_message_error": false})
	if err != nil {
		t.Fatal(err)
	}
	if !settings.suppressesWarning(AgentMessageErrorWarning, "") || settings.suppressesWarning(UncategorizedWarning, "deliberate_agent_alert") {
		t.Fatal("agent message error switch must affect processing warnings only")
	}
	_, err = compileNotificationSettings(map[string]any{"muted_warning_sources": []any{"valid", "", "("}})
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("expected regex error on line 3, got %v", err)
	}
}
