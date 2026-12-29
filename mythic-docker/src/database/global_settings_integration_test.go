package database

import (
	"os"
	"strings"
	"testing"

	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/jmoiron/sqlx"
)

func TestGlobalNotificationSettingsPostgres(t *testing.T) {
	dsn := os.Getenv("MYTHIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set MYTHIC_TEST_POSTGRES_DSN to run the global settings transaction checks")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// Keep the fixture scoped to a temporary table on this connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	_, err = db.Exec(`CREATE TEMP TABLE global_setting (
		name text PRIMARY KEY,
		setting jsonb NOT NULL,
		operator_id integer,
		CHECK (name <> 'preferences' OR jsonb_typeof(setting) = 'object')
	);
	INSERT INTO global_setting VALUES ('preferences', '{}', NULL), ('server_config', '{"name":"original"}', NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	previousDB, previousSettings := DB, activeNotificationSettings.Load()
	DB = db
	t.Cleanup(func() {
		DB = previousDB
		activeNotificationSettings.Store(previousSettings)
	})

	callback := &databaseStructs.Callback{DisplayID: 42, User: "alex", Host: "workstation", PID: 812}
	readSetting := func(key string) string {
		t.Helper()
		var value string
		if err := DB.Get(&value, `SELECT setting::text FROM global_setting WHERE name=$1`, key); err != nil {
			t.Fatal(err)
		}
		return value
	}
	initializeNotificationSettings()
	if got := FormatNewCallbackMessage(callback); got != "New Callback (42) alex@workstation with pid 812" {
		t.Fatalf("default callback message = %q", got)
	}
	defaults := readSetting(NotificationSettingsKey)

	for _, invalid := range []map[string]any{
		{"muted_warning_sources": []any{"("}},
		{"new_callback_message_template": "{{enc_key}}"},
	} {
		if err := UpdateGlobalSettings(t.Context(), map[string]any{
			NotificationSettingsKey: invalid,
			"server_config":         map[string]any{"name": "invalid"},
		}, 7); err == nil {
			t.Fatal("invalid notification settings were accepted")
		}
		if readSetting(NotificationSettingsKey) != defaults || !strings.Contains(readSetting("server_config"), "original") {
			t.Fatal("invalid notification settings changed stored settings")
		}
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		NotificationSettingsKey: map[string]any{"new_callback_message_template": "Failed save"},
		"preferences":           "violates database constraint",
	}, 7); err == nil {
		t.Fatal("expected database constraint error")
	}
	if readSetting(NotificationSettingsKey) != defaults || FormatNewCallbackMessage(callback) == "Failed save" {
		t.Fatal("failed transaction changed saved or live notification settings")
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		NotificationSettingsKey: map[string]any{
			"new_callback_message_template": "Callback {{display_id}} for {{user}}",
			"muted_warning_sources":         []any{"^agent_message_"},
		},
		"server_config": map[string]any{"name": "saved"},
		"preferences":   map[string]any{"enabled": true},
	}, 7); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readSetting("server_config"), "saved") || readSetting("preferences") != `{"enabled": true}` {
		t.Fatal("shared settings save failed")
	}
	if got := FormatNewCallbackMessage(callback); got != "Callback 42 for alex" {
		t.Fatalf("updated callback message = %q", got)
	}

	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		NotificationSettingsKey: map[string]any{"alert_on_container_down": false},
	}, 7); err != nil {
		t.Fatal(err)
	}
	activeNotificationSettings.Store(nil)
	initializeNotificationSettings()
	if !ShouldSuppressWarning(ContainerDownWarning, "http_container_down") ||
		!ShouldSuppressWarning(UncategorizedWarning, "Agent_Message_Custom") ||
		FormatNewCallbackMessage(callback) != "Callback 42 for alex" {
		t.Fatal("partial update or restart lost notification settings")
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		NotificationSettingsKey: map[string]any{"muted_warning_sources": []any{}},
	}, 7); err != nil {
		t.Fatal(err)
	}
	if ShouldSuppressWarning(UncategorizedWarning, "Agent_Message_Custom") {
		t.Fatal("clearing the regex list left a source muted")
	}
}
