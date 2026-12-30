package database

import (
	"os"
	"strings"
	"testing"

	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/utils"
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
	previousCallbackSpamSettings := activeCallbackSpamProtectionSettings.Load()
	DB = db
	t.Cleanup(func() {
		DB = previousDB
		activeNotificationSettings.Store(previousSettings)
		activeCallbackSpamProtectionSettings.Store(previousCallbackSpamSettings)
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
	initializeGlobalSettings()
	if got := FormatNewCallbackMessage(callback); got != "New Callback (42) alex@workstation with pid 812" {
		t.Fatalf("default callback message = %q", got)
	}
	defaults := readSetting(GlobalSettingNotificationsKey)

	for _, invalid := range []map[string]any{
		{"muted_warning_sources": []any{"("}},
		{"new_callback_message_template": "{{enc_key}}"},
	} {
		if err := UpdateGlobalSettings(t.Context(), map[string]any{
			GlobalSettingNotificationsKey: invalid,
			"server_config":               map[string]any{"name": "invalid"},
		}, 7); err == nil {
			t.Fatal("invalid notification settings were accepted")
		}
		if readSetting(GlobalSettingNotificationsKey) != defaults || !strings.Contains(readSetting("server_config"), "original") {
			t.Fatal("invalid notification settings changed stored settings")
		}
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		GlobalSettingNotificationsKey: map[string]any{"new_callback_message_template": "Failed save"},
		"preferences":                 "violates database constraint",
	}, 7); err == nil {
		t.Fatal("expected database constraint error")
	}
	if readSetting(GlobalSettingNotificationsKey) != defaults || FormatNewCallbackMessage(callback) == "Failed save" {
		t.Fatal("failed transaction changed saved or live notification settings")
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		GlobalSettingNotificationsKey: map[string]any{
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
		GlobalSettingNotificationsKey: map[string]any{"alert_on_container_down": false},
	}, 7); err != nil {
		t.Fatal(err)
	}
	activeNotificationSettings.Store(nil)
	initializeGlobalSettings()
	if !ShouldSuppressWarning(ContainerDownWarning, "http_container_down") ||
		!ShouldSuppressWarning(UncategorizedWarning, "Agent_Message_Custom") ||
		FormatNewCallbackMessage(callback) != "Callback 42 for alex" {
		t.Fatal("partial update or restart lost notification settings")
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		GlobalSettingNotificationsKey: map[string]any{"muted_warning_sources": []any{}},
	}, 7); err != nil {
		t.Fatal(err)
	}
	if ShouldSuppressWarning(UncategorizedWarning, "Agent_Message_Custom") {
		t.Fatal("clearing the regex list left a source muted")
	}
}

func TestCallbackSpamGlobalSettingsPostgres(t *testing.T) {
	dsn := os.Getenv("MYTHIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set MYTHIC_TEST_POSTGRES_DSN to run callback spam settings checks")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.MustExec(`CREATE TEMP TABLE global_setting (name text PRIMARY KEY, setting jsonb NOT NULL,
		operator_id integer, CHECK (jsonb_typeof(setting) = 'object'))`)
	previousDB, previousSettings := DB, activeCallbackSpamProtectionSettings.Load()
	previousNotifications, previousConfig := activeNotificationSettings.Load(), utils.MythicConfig
	DB = db
	defer func() {
		DB = previousDB
		activeCallbackSpamProtectionSettings.Store(previousSettings)
		activeNotificationSettings.Store(previousNotifications)
		utils.MythicConfig = previousConfig
	}()
	utils.MythicConfig.GlobalServerName = "test-server"
	utils.MythicConfig.ServerVersion = "test-version"
	utils.MythicConfig.DebugAgentMessage = false
	utils.MythicConfig.MythicServerAllowInviteLinks = true
	utils.MythicConfig.MythicServerAllowWebhooksOnNewCallbacks = true
	initializeGlobalSettings()
	allSettings, err := GetGlobalSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	config := allSettings[globalSettingServerConfigKey].(databaseStructs.MythicJSONText).StructValue()
	if config["name"] != "test-server" || config["version"] != "test-version" || allSettings[globalSettingUserPreferencesKey] == nil ||
		allSettings[GlobalSettingNotificationsKey] == nil || allSettings[GlobalSettingNotificationsCallbackTemplateFieldsKey] == nil {
		t.Fatalf("global defaults were not seeded and returned: %v", allSettings)
	}
	if settings := GetCallbackSpamProtectionSettings(); settings.Seconds != 0 || settings.Limit != 0 {
		t.Fatal("callback spam protection should default to disabled")
	}
	db.MustExec(`UPDATE global_setting SET setting='{"name":"legacy","allow_invite_links":false}' WHERE name=$1`, globalSettingServerConfigKey)
	initializeGlobalSettings()
	allSettings, err = GetGlobalSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	config = allSettings[globalSettingServerConfigKey].(databaseStructs.MythicJSONText).StructValue()
	if config["name"] != "legacy" || config["allow_invite_links"] != false ||
		config["allow_webhooks_on_new_callbacks"] != true || config["debug_agent_message"] != false {
		t.Fatalf("saved config or missing-field defaults were applied incorrectly: %v", config)
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{"server_config": map[string]any{
		globalSettingServerConfigCallbackSpamSecondsKey: 60.0, globalSettingServerConfigCallbackSpamLimitKey: 10.0,
	}}, 7); err != nil {
		t.Fatal(err)
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{"server_config": map[string]any{
		globalSettingServerConfigCallbackSpamLimitKey: 5,
	}}, 7); err != nil {
		t.Fatal(err)
	}
	activeCallbackSpamProtectionSettings.Store(nil)
	initializeGlobalSettings()
	saved := GetCallbackSpamProtectionSettings()
	if saved.Seconds != 60 || saved.Limit != 5 {
		t.Fatalf("partial update or restart lost callback spam settings: %+v", saved)
	}
	for _, invalid := range []any{-1, 1.5, "5", nil, 2147483648.0} {
		if err := UpdateGlobalSettings(t.Context(), map[string]any{"server_config": map[string]any{
			globalSettingServerConfigCallbackSpamLimitKey: invalid,
		}}, 7); err == nil {
			t.Errorf("invalid callback limit %#v was accepted", invalid)
		}
	}
	if err := UpdateGlobalSettings(t.Context(), map[string]any{
		"server_config": map[string]any{globalSettingServerConfigCallbackSpamLimitKey: 25},
		"preferences":   "violates database constraint",
	}, 7); err == nil {
		t.Fatal("expected database constraint error")
	}
	var storedLimit int
	if err := db.Get(&storedLimit, `SELECT (setting->>'callback_spam_protection_limit')::integer FROM global_setting WHERE name='server_config'`); err != nil {
		t.Fatal(err)
	}
	if GetCallbackSpamProtectionSettings() != saved || storedLimit != saved.Limit {
		t.Fatal("failed settings updates changed stored or active callback spam protection")
	}
	db.MustExec(`UPDATE global_setting SET setting='{"muted_warning_sources":["("]}' WHERE name=$1`, GlobalSettingNotificationsKey)
	activeNotificationSettings.Store(nil)
	activeCallbackSpamProtectionSettings.Store(nil)
	initializeGlobalSettings()
	if GetCallbackSpamProtectionSettings() != saved || activeNotificationSettings.Load() != nil {
		t.Fatal("invalid saved notifications should leave the server settings usable")
	}
}
