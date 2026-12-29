package rabbitmq

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/its-a-feature/Mythic/authorization"
	"github.com/its-a-feature/Mythic/database"
	"github.com/jmoiron/sqlx"
)

func TestTaskReferenceLinkPostgres(t *testing.T) {
	dsn := os.Getenv("MYTHIC_TASK_REFERENCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MYTHIC_TASK_REFERENCE_TEST_DATABASE_URL to run the PostgreSQL reference checks")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	previousDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = previousDB
		db.Close()
	})
	_, err = db.Exec(`
		CREATE TEMP TABLE commandparameters (id integer, command_id integer, parameter_group_name text,
			name text, display_name text, cli_name text, type text);
		CREATE TEMP TABLE filemeta (id integer, filename bytea);
		CREATE TEMP TABLE payload (id integer, uuid text, file_id integer, operation_id integer, deleted boolean, build_phase text);
		CREATE TEMP TABLE callback (id integer, display_id integer, operation_id integer, registered_payload_id integer,
			active boolean, host text, agent_callback_id text);
		CREATE TEMP TABLE c2profile (id integer, name text, deleted boolean, is_p2p boolean);
		CREATE TEMP TABLE payloadc2profiles (payload_id integer, c2_profile_id integer);
		CREATE TEMP TABLE callbackc2profiles (callback_id integer, c2_profile_id integer);
		CREATE TEMP TABLE callbackgraphedge (operation_id integer, c2_profile_id integer, source_id integer,
			destination_id integer, end_timestamp timestamp);
		CREATE TEMP TABLE c2profileparameters (id integer, name text, crypto_type boolean);
		CREATE TEMP TABLE c2profileparametersinstance (payload_id integer, callback_id integer, c2_profile_id integer,
			c2_profile_parameters_id integer, value text, enc_key bytea, dec_key bytea);

		INSERT INTO commandparameters VALUES
			(1, 1, 'Default', 'conn', 'Connection', 'conn', 'AgentConnect'),
			(2, 2, 'Default', 'conn', 'Connection', 'conn', 'LinkInfo');
		INSERT INTO filemeta VALUES
			(1, convert_to('Agent , café.exe', 'UTF8')), (2, convert_to('shared.exe', 'UTF8')),
			(3, convert_to('multi.exe', 'UTF8')), (4, convert_to('no-profile.exe', 'UTF8')),
			(5, convert_to('other-operation.exe', 'UTF8'));
		INSERT INTO payload VALUES
			(101, 'unique', 1, 1, false, 'success'), (102, 'shared-mesh-a', 2, 1, false, 'success'),
			(103, 'shared-other', 2, 1, false, 'success'), (104, 'shared-mesh-b', 2, 1, false, 'success'),
			(105, 'multi', 3, 1, false, 'success'), (106, 'no-p2p', 4, 1, false, 'success'),
			(107, 'other-op', 5, 2, false, 'success'), (108, 'outside-op', 1, 2, false, 'success'),
			(109, 'deleted', 1, 1, true, 'success'), (110, 'incomplete', 1, 1, false, 'building');
		INSERT INTO c2profile VALUES (1, 'mesh', false, true), (2, 'other', false, true),
			(3, 'direct', false, false), (4, 'retired', true, true);
		INSERT INTO payloadc2profiles VALUES
			(101, 1), (101, 3), (101, 4), (102, 1), (103, 2), (104, 1), (105, 1), (105, 2),
			(106, 3), (107, 1), (108, 1), (109, 1), (110, 1);
		INSERT INTO callback VALUES
			(50, 5, 1, 101, true, 'SOURCE', 'source'),
			(60, 12, 1, 101, false, 'PEER', 'peer'),
			(70, 13, 1, 105, true, 'MULTI', 'multi'),
			(71, 14, 1, 101, true, 'OTHER', 'unconnected'),
			(72, 15, 1, 106, true, 'NONE', 'no-profile'),
			(80, 18, 2, 107, true, 'OUTSIDE', 'outside');
		INSERT INTO callbackc2profiles VALUES
			(50, 1), (60, 1), (70, 1), (70, 2), (71, 1), (72, 3), (80, 1);
		INSERT INTO callbackgraphedge VALUES
			(1, 1, 60, 50, '2025-01-01'), (1, 1, 50, 60, '2025-01-02'), (1, 1, 60, 50, NULL),
			(1, 1, 50, 70, '2025-01-03'), (2, 1, 50, 71, NULL);
	`)
	if err != nil {
		t.Fatal(err)
	}
	authContext := RabbitMQAuthContext{
		OperationID:         1,
		EventStepInstanceID: 1,
		APITokensID:         1,
		SourceScopes:        []string{authorization.SCOPE_TASK_WRITE, authorization.SCOPE_CALLBACK_READ, authorization.SCOPE_PAYLOAD_READ, authorization.SCOPE_PAYLOAD_WRITE},
	}
	for _, tc := range []struct {
		name, raw                    string
		commandID                    int
		payload, host, peer, profile string
		wantError                    string
		postCreateActions            int
	}{
		{name: "quoted filename and implicit profile", raw: `@link:host=target,filename="Agent , café.exe"`, commandID: 1, payload: "unique", host: "TARGET", profile: "mesh", postCreateActions: 1},
		{name: "percent escapes are literal", raw: "@link:host=target,filename=Agent%20%2C%20caf%C3%A9.exe", commandID: 1, wantError: "no successful payload"},
		{name: "explicit profile narrows filename", raw: "@link:filename=shared.exe,host=target,c2=OTHER", commandID: 1, payload: "shared-other", host: "TARGET", profile: "other", postCreateActions: 1},
		{name: "filename is case sensitive", raw: `@link:filename="agent , café.exe",host=target`, commandID: 1, wantError: "no successful payload"},
		{name: "filename cannot cross operations", raw: "@link:filename=other-operation.exe,host=target", commandID: 1, wantError: "in this operation"},
		{name: "payload needs explicit profile", raw: "@link:filename=multi.exe,host=target", commandID: 1, wantError: "specify c2"},
		{name: "payload needs an eligible profile", raw: "@link:filename=no-profile.exe,host=target", commandID: 1, wantError: "no eligible"},
		{name: "callback implicit profile", raw: "@link:callback=14", commandID: 1, payload: "unique", host: "OTHER", peer: "unconnected", profile: "mesh"},
		{name: "callback explicit profile", raw: "@link:callback=13,c2=OTHER", commandID: 1, payload: "multi", host: "MULTI", peer: "multi", profile: "other"},
		{name: "callback needs explicit profile", raw: "@link:callback=13", commandID: 1, wantError: "specify c2"},
		{name: "callback rejects non-P2P profile", raw: "@link:callback=15,c2=direct", commandID: 1, wantError: "does not use eligible"},
		{name: "callback cannot cross operations", raw: "@link:callback=18", commandID: 1, wantError: "in this operation"},
		{name: "repeated link records share one value", raw: "@link:callback=12", commandID: 2, payload: "unique", host: "PEER", peer: "peer", profile: "mesh"},
		{name: "historical link", raw: "@link:callback=13,c2=mesh", commandID: 2, payload: "multi", host: "MULTI", peer: "multi", profile: "mesh"},
		{name: "link accepts a matching callback profile", raw: "@link:callback=13,c2=other", commandID: 2, payload: "multi", host: "MULTI", peer: "multi", profile: "other"},
		{name: "link cannot cross operations", raw: "@link:callback=18", commandID: 2, wantError: "in this operation"},
		{name: "legacy edge", raw: "@link:edge=55", commandID: 2, wantError: "unexpected argument"},
		{name: "legacy payload", raw: "@link:payload=uuid,host=target,c2=mesh", commandID: 1, wantError: "unexpected argument"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params, _ := json.Marshal(map[string]string{"conn": tc.raw})
			expanded, changed, _, actions, err := expandTaskReferenceParameters(tc.commandID, 1, 50, "Default", string(params), authContext)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || changed || len(actions) != 0 {
					t.Fatalf("expected %q without changes, got %v, changed=%v, actions=%d", tc.wantError, err, changed, len(actions))
				}
				return
			}
			if err != nil || !changed || len(actions) != tc.postCreateActions {
				t.Fatalf("unexpected expansion result: %v, changed=%v, actions=%d", err, changed, len(actions))
			}
			var decoded struct {
				Connection struct {
					Payload string `json:"agent_uuid"`
					Host    string `json:"host"`
					Peer    string `json:"callback_uuid"`
					Profile struct {
						Name string `json:"name"`
					} `json:"c2_profile"`
				} `json:"conn"`
			}
			if err := json.Unmarshal([]byte(expanded), &decoded); err != nil {
				t.Fatal(err)
			}
			value := decoded.Connection
			if value.Payload != tc.payload || value.Host != tc.host || value.Peer != tc.peer || value.Profile.Name != tc.profile {
				t.Fatalf("unexpected expanded connection: %s", expanded)
			}
		})
	}
}
