package rabbitmq

import (
	"context"
	"os"
	"testing"

	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/jmoiron/sqlx"
)

func TestMutedOperationWarningsPostgres(t *testing.T) {
	dsn := os.Getenv("MYTHIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set MYTHIC_TEST_POSTGRES_DSN to run the warning pipeline checks")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	_, err = db.Exec(`CREATE TEMP TABLE global_setting (
		name text PRIMARY KEY,
		setting jsonb NOT NULL,
		operator_id integer
	);
	CREATE TEMP TABLE operationeventlog (
		id serial PRIMARY KEY,
		source text NOT NULL,
		level text NOT NULL,
		message text NOT NULL,
		operation_id integer NOT NULL,
		count integer NOT NULL DEFAULT 1,
		warning boolean NOT NULL DEFAULT false,
		resolved boolean NOT NULL DEFAULT false,
		deleted boolean NOT NULL DEFAULT false,
		apitokens_id integer
	);
	INSERT INTO operationeventlog (source, level, message, operation_id, warning)
	VALUES ('http_container_down', 'info', 'Existing warning', 1, true)`)
	if err != nil {
		t.Fatal(err)
	}
	previousDB, previousOperations := database.DB, operationsMap
	previousErrors, previousEventing := unresolvedErrors, EventingChannel
	database.DB = db
	operationsMap = map[int]databaseStructs.Operation{1: {ID: 1}}
	unresolvedErrors = make(map[int]map[string]map[string]int)
	EventingChannel = make(chan EventNotification, 10)
	t.Cleanup(func() {
		if err := database.UpdateGlobalSettings(context.Background(), map[string]any{
			database.GlobalSettingNotificationsKey: map[string]any{
				"alert_on_container_down": true, "alert_on_agent_message_error": true, "muted_warning_sources": []any{},
			},
		}, 0); err != nil {
			t.Error(err)
		}
		database.DB, operationsMap = previousDB, previousOperations
		unresolvedErrors, EventingChannel = previousErrors, previousEventing
	})
	if err := database.UpdateGlobalSettings(t.Context(), map[string]any{
		database.GlobalSettingNotificationsKey: map[string]any{
			"alert_on_container_down": false, "alert_on_agent_message_error": false, "muted_warning_sources": []any{"^muted_source$"},
		},
	}, 0); err != nil {
		t.Fatal(err)
	}

	messages := make(chan operationMessage, 5)
	messages <- operationMessage{action: "send", source: "http_container_down", messageLevel: "info", warning: true, warningCategory: database.ContainerDownWarning}
	messages <- operationMessage{action: "send", messageLevel: "agent", warning: true, warningCategory: database.AgentMessageErrorWarning}
	messages <- operationMessage{action: "send", source: "Muted_Source", messageLevel: "warning"}
	messages <- operationMessage{action: "send", source: "Muted_Source", messageLevel: "info", message: "Informational message"}
	messages <- operationMessage{action: "remove_source", source: "http_container_down"}
	close(messages)
	listenForOperationsEventLogMessages(messages)

	var saved []databaseStructs.Operationeventlog
	if err := db.Select(&saved, "SELECT message, count, warning, resolved FROM operationeventlog ORDER BY id"); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || len(EventingChannel) != 0 {
		t.Fatalf("muted warning was delivered: stored rows=%d, workflow events=%d", len(saved), len(EventingChannel))
	}
	if saved[0].Count != 1 || !saved[0].Resolved {
		t.Fatal("muting should skip deduplication and allow outage recovery")
	}
	if saved[1].Warning || saved[1].Message != "Informational message" {
		t.Fatal("muting should preserve non-warning messages from the same source")
	}
}
