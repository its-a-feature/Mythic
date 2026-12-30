package rabbitmq

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/jmoiron/sqlx"
)

func TestWarmCallbackEnrollmentHistory(t *testing.T) {
	now := time.Now()
	settings := database.CallbackSpamProtectionSettings{Seconds: 10, Limit: 2}
	enrollment := callbackEnrollment{
		settings: settings,
		created:  []time.Time{now.Add(-10 * time.Second), now.Add(-time.Second)},
	}
	// A warm lookup needs no transaction. The timestamp at the window boundary expires.
	count, err := enrollment.recentCallbacks(nil, 1, now, settings)
	if count != 1 || err != nil {
		t.Fatalf("warm callback history count = %d, error = %v", count, err)
	}
}

func TestCallbackEnrollmentResetKeepsPayloadEntry(t *testing.T) {
	payloadUUID := uuid.NewString()
	enrollment := callbackEnrollmentFor(payloadUUID)
	reset := time.Now()
	enrollment.created = []time.Time{reset.Add(-time.Second)}
	if err := UpdatePayloadCallbackEnrollment(payloadUUID, func() (time.Time, error) { return reset, nil }); err != nil {
		t.Fatal(err)
	}
	if callbackEnrollmentFor(payloadUUID) != enrollment || !enrollment.resetAt.Equal(reset) || len(enrollment.created) != 0 {
		t.Fatal("expected re-enable to clear the history and save the cutoff in the same entry")
	}
}

func TestCallbackEnrollmentPostgres(t *testing.T) {
	dsn := os.Getenv("MYTHIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set MYTHIC_TEST_POSTGRES_DSN to run PostgreSQL callback enrollment checks")
	}
	admin, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("callback_enrollment_test_%d", time.Now().UnixNano())
	admin.MustExec(`CREATE SCHEMA ` + schema)
	defer admin.MustExec(`DROP SCHEMA ` + schema + ` CASCADE`)
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	query.Set("binary_parameters", "yes")
	parsed.RawQuery = query.Encode()
	db, err := sqlx.Connect("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.MustExec(`CREATE TABLE global_setting (name text PRIMARY KEY, setting jsonb NOT NULL, operator_id integer);
		INSERT INTO global_setting VALUES ('server_config', '{}', NULL);
		CREATE TABLE operation (id integer PRIMARY KEY, complete boolean NOT NULL DEFAULT false);
		INSERT INTO operation VALUES (7, false);
		CREATE TABLE payload (id integer PRIMARY KEY, operation_id integer NOT NULL DEFAULT 7,
			deleted boolean NOT NULL DEFAULT false, callback_allowed boolean NOT NULL DEFAULT true,
			CHECK (id <> 3 OR callback_allowed));
		INSERT INTO payload (id) VALUES (1), (2), (3);
		CREATE TABLE callback (id serial PRIMARY KEY, init_callback timestamp NOT NULL DEFAULT now(),
			registered_payload_id integer, operation_id integer, operator_id integer, agent_callback_id text,
			UNIQUE (agent_callback_id) DEFERRABLE INITIALLY DEFERRED,
			host text, pid integer, ip text, extra_info text, sleep_info text, external_ip text, integrity_level integer,
			os text, domain text, architecture text, process_name text, enc_key bytea, dec_key bytea, active boolean,
			crypto_type text, description text, "user" text, eventstepinstance_id integer, process_short_name text,
			cwd text, impersonation_context text);`)
	previousDB := database.DB
	previousSettings := database.GetCallbackSpamProtectionSettings()
	database.DB = db
	setSettings := func(seconds, limit uint32) error {
		return database.UpdateGlobalSettings(t.Context(), map[string]any{"server_config": map[string]any{
			"callback_spam_protection_seconds": seconds, "callback_spam_protection_limit": limit,
		}}, 0)
	}
	defer func() {
		if err := setSettings(previousSettings.Seconds, previousSettings.Limit); err != nil {
			t.Error(err)
		}
		database.DB = previousDB
	}()

	payloadUUID := uuid.NewString()
	assertBlockAlert := func(limit int) {
		t.Helper()
		select {
		case alert := <-operationMessageChannel:
			threshold := fmt.Sprintf("%d callbacks in 60 seconds", limit)
			if alert.operationID != 7 || !alert.warning || !strings.Contains(alert.message, payloadUUID) || !strings.Contains(alert.message, threshold) {
				t.Fatalf("unexpected block alert: %+v", alert)
			}
		case <-time.After(time.Second):
			t.Fatal("expected a block alert")
		}
	}
	enroll := func(payloadID int, payloadUUID, callbackUUID string) error {
		return enrollCallback(&databaseStructs.Callback{
			RegisteredPayloadID: payloadID, OperationID: 7, AgentCallbackID: callbackUUID,
		}, payloadUUID)
	}
	if err := setSettings(60, 2); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- enroll(1, payloadUUID, uuid.NewString()) }()
	}
	succeeded, blocked := 0, 0
	for range cap(results) {
		switch err := <-results; {
		case err == nil:
			succeeded++
		case err.Error() == "callback creation blocked by callback spam protection":
			blocked++
		case err.Error() != "callback creation is not allowed":
			t.Error(err)
		}
	}
	var count int
	if err := db.Get(&count, `SELECT count(*) FROM callback WHERE registered_payload_id=1`); err != nil {
		t.Fatal(err)
	}
	if succeeded != 2 || blocked != 1 || count != 2 {
		t.Fatalf("concurrent enrollment succeeded=%d, blocked=%d, rows=%d", succeeded, blocked, count)
	}
	assertBlockAlert(2)
	if err := validatePayloadAndStagingCanCreateCallbacks(&cachedUUIDInfo{UUIDType: UUIDTYPEPAYLOAD, PayloadID: 1}); err == nil {
		t.Fatal("blocked payload is still eligible for enrollment")
	}
	if err := validatePayloadAndStagingCanCreateCallbacks(&cachedUUIDInfo{UUIDType: UUIDTYPECALLBACK, PayloadID: 1}); err != nil {
		t.Fatalf("block affected an existing callback: %v", err)
	}
	if err := UpdatePayloadCallbackEnrollment(payloadUUID, func() (time.Time, error) {
		var reset time.Time
		err := db.Get(&reset, `UPDATE payload SET callback_allowed=true WHERE id=1 RETURNING clock_timestamp()::timestamp`)
		return reset, err
	}); err != nil {
		t.Fatal(err)
	}
	// A settings change reloads history and must still honor the re-enable cutoff.
	if err := setSettings(120, 2); err != nil {
		t.Fatal(err)
	}
	if err := enroll(1, payloadUUID, uuid.NewString()); err != nil {
		t.Fatalf("fresh window following re-enable: %v", err)
	}
	// A restart loses the reset and rebuilds history from the existing callback rows.
	if err := setSettings(60, 2); err != nil {
		t.Fatal(err)
	}
	callbackEnrollmentsMutex.Lock()
	delete(callbackEnrollments, payloadUUID)
	callbackEnrollmentsMutex.Unlock()
	if err := enroll(1, payloadUUID, uuid.NewString()); err == nil || err.Error() != "callback creation blocked by callback spam protection" {
		t.Fatalf("expected recent callback rows to be counted after restart: %v", err)
	}
	assertBlockAlert(2)
	otherPayload, duplicateCallback := uuid.NewString(), uuid.NewString()
	if err := enroll(2, otherPayload, duplicateCallback); err != nil {
		t.Fatal(err)
	}
	if err := enroll(2, otherPayload, duplicateCallback); err == nil {
		t.Fatal("expected the duplicate callback insert to fail at commit")
	}
	if err := enroll(2, otherPayload, uuid.NewString()); err != nil {
		t.Fatalf("failed commit counted against a different payload: %v", err)
	}
	if err := setSettings(60, 1); err != nil {
		t.Fatal(err)
	}
	thirdPayload := uuid.NewString()
	if err := enroll(3, thirdPayload, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if err := enroll(3, thirdPayload, uuid.NewString()); err == nil || !strings.Contains(err.Error(), "check constraint") {
		t.Fatalf("expected the block update to fail: %v", err)
	}
	select {
	case alert := <-operationMessageChannel:
		t.Fatalf("unexpected duplicate or uncommitted block alert: %+v", alert)
	default:
	}
	if err := setSettings(0, 1); err != nil {
		t.Fatal(err)
	}
	if err := enroll(3, thirdPayload, uuid.NewString()); err != nil {
		t.Fatalf("zero seconds should disable protection: %v", err)
	}
}
