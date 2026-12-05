package rabbitmq

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

func TestCryptoProviderSelectionPrecedesDispatch(t *testing.T) {
	for _, test := range []struct {
		name       string
		candidates []cryptoProviderCandidate
		want       string
		wantError  bool
	}{
		{"built-in fallback", []cryptoProviderCandidate{{Value: "aes256_hmac"}, {Value: "none"}}, "", false},
		{"external", []cryptoProviderCandidate{{BindingID: "profile-one", Value: "provider:worker:example"}}, "profile-one", false},
		{"no crypto option", []cryptoProviderCandidate{{Value: "none"}, {BindingID: "profile-one"}}, "profile-one", false},
		{"same binding", []cryptoProviderCandidate{{BindingID: "profile-one"}, {BindingID: "profile-one"}}, "profile-one", false},
		{"two profiles", []cryptoProviderCandidate{{BindingID: "profile-one"}, {BindingID: "profile-two"}}, "", true},
		{"built-in and external", []cryptoProviderCandidate{{Value: "aes256_hmac"}, {BindingID: "profile-one"}}, "", true},
		{"missing binding", []cryptoProviderCandidate{{Value: "provider:worker:example"}}, "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := selectCryptoProviderBinding(test.candidates)
			if (err != nil) != test.wantError || got != test.want {
				t.Fatalf("selected=%q error=%v; want=%q error=%v", got, err, test.want, test.wantError)
			}
		})
	}
}

func TestCryptoProviderCallbackCreationChecksSelectedRoute(t *testing.T) {
	db := callbackProviderTestDB(t)
	previous := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = previous })
	if _, err := db.Exec(`CREATE TABLE buildparameterinstance(payload_id integer,crypto_provider_binding_id uuid);
		INSERT INTO crypto_provider_binding(id,operation_id,scheme,session_ref) VALUES ('ce42249c-2f93-4fad-b7c6-a3d688d2ba79',17,'example','');
		INSERT INTO c2profile VALUES (1,'custom',false),(2,'builtin',false),(3,'unconfigured',false);
		INSERT INTO payloadc2profiles VALUES (23,1),(23,2);
		INSERT INTO c2profileparametersinstance(payload_id,c2_profile_id,crypto_provider_binding_id)
		VALUES (23,1,'ce42249c-2f93-4fad-b7c6-a3d688d2ba79'),(23,2,NULL);`); err != nil {
		t.Fatal(err)
	}
	for route, want := range map[string]bool{"custom": true, "builtin": false, "": true} {
		managed, err := payloadRouteUsesCryptoProvider(23, route)
		if err != nil || managed != want {
			t.Fatalf("route=%q managed=%v err=%v; want=%v", route, managed, err, want)
		}
	}
	if _, err := payloadRouteUsesCryptoProvider(23, "unconfigured"); err == nil {
		t.Fatal("unconfigured route bypassed the provider callback guard")
	}
	if managed, err := payloadRouteUsesCryptoProvider(24, "unconfigured"); err != nil || managed {
		t.Fatalf("built-in payload route handling changed: managed=%v err=%v", managed, err)
	}
}

func TestCryptoProviderBuildRejectsAmbiguousRoute(t *testing.T) {
	db := callbackProviderTestDB(t)
	previous := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = previous })
	_, err := db.Exec(`CREATE TABLE buildparameterinstance(id serial PRIMARY KEY,payload_id integer,build_parameter_id integer,value text,dec_key bytea,crypto_provider_binding_id uuid);
		CREATE TABLE buildparameter(id integer PRIMARY KEY,crypto_type boolean);
		INSERT INTO buildparameter VALUES (1,true);
		CREATE TABLE c2profileparameters(id integer PRIMARY KEY,crypto_type boolean);
		INSERT INTO c2profileparameters VALUES (1,true);
		INSERT INTO crypto_provider_binding(id,operation_id,scheme,session_ref) VALUES ('ce42249c-2f93-4fad-b7c6-a3d688d2ba79',17,'example','');
		INSERT INTO payloadc2profiles VALUES (23,1);
		INSERT INTO buildparameterinstance(payload_id,build_parameter_id,value,dec_key) VALUES (23,1,'aes256_hmac','key');
		INSERT INTO c2profileparametersinstance(payload_id,c2_profile_id,c2_profile_parameters_id,value,crypto_provider_binding_id)
		VALUES (23,1,1,'provider:worker:example','ce42249c-2f93-4fad-b7c6-a3d688d2ba79');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePayloadCryptoProviderSelections(23); err == nil {
		t.Fatal("build accepted mixed built-in and external crypto for one route")
	}
	if _, err := db.Exec(`DELETE FROM buildparameterinstance`); err != nil {
		t.Fatal(err)
	}
	if err := validatePayloadCryptoProviderSelections(23); err != nil {
		t.Fatalf("unambiguous external build rejected: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO payloadc2profiles VALUES (23,2);
		INSERT INTO c2profileparametersinstance(payload_id,c2_profile_id,c2_profile_parameters_id,value)
		VALUES (23,2,1,'aes256_hmac')`); err != nil {
		t.Fatal(err)
	}
	if err := validatePayloadCryptoProviderSelections(23); err != nil {
		t.Fatalf("independent built-in transport rejected: %v", err)
	}
}

// finalizeTestPayload prepares payload 24 with one provider-selected C2
// parameter and a build crypto parameter set to buildValue.
func finalizeTestPayload(t *testing.T, buildValue string, buildKey []byte) (*int, []PayloadBuildC2Profile) {
	t.Helper()
	db, _ := establishmentProviderTestDB(t, 36)
	if _, err := db.Exec(`ALTER TABLE consuming_container ADD COLUMN container_running boolean NOT NULL DEFAULT true;
		UPDATE consuming_container SET crypto_capabilities='{"api_version":1,"schemes":["test-scheme"],"establishment":"single_round",
			"session_persistence":"durable","max_message_bytes":1048576,"result_retention_seconds":3600}';
		ALTER TABLE buildparameter ADD COLUMN name text, ADD COLUMN parameter_type text;
		ALTER TABLE c2profileparameters ADD COLUMN name text, ADD COLUMN parameter_type text;
		ALTER TABLE c2profileparametersinstance ADD COLUMN count integer NOT NULL DEFAULT 0;
		ALTER TABLE crypto_provider_binding ALTER COLUMN session_ref SET DEFAULT '';
		INSERT INTO buildparameter VALUES (81,true,'crypto','ChooseOne');
		UPDATE c2profileparameters SET name='AESPSK',parameter_type='ChooseOne' WHERE id=61;
		INSERT INTO payloadc2profiles VALUES (24,31);
		INSERT INTO c2profileparametersinstance(c2_profile_parameters_id,c2_profile_id,payload_id,value,count)
		VALUES (61,31,24,'provider:test-provider:test-scheme',0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO buildparameterinstance(payload_id,build_parameter_id,value,dec_key) VALUES (24,81,$1,$2)`, buildValue, buildKey); err != nil {
		t.Fatal(err)
	}
	calls := new(int)
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		*calls++
		if request.Method != provider.PrepareProfile {
			t.Fatalf("unexpected crypto operation %s", request.Method)
		}
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID,
			AuthContext: request.AuthContext, Success: true, ProfileRef: "prepared-profile", AgentConfig: []byte{1, 2, 3}}, nil
	}
	c2Profiles := []PayloadBuildC2Profile{{Name: "test-c2", Parameters: map[string]interface{}{"AESPSK": "unprepared"}}}
	return calls, c2Profiles
}

func TestCryptoProviderAmbiguousBuildPreparesNothing(t *testing.T) {
	calls, c2Profiles := finalizeTestPayload(t, "aes256_hmac", []byte("built-in key"))
	payload := databaseStructs.Payload{ID: 24, OperationID: 17}
	err := finalizeCryptoProviderSelections(payload, map[string]interface{}{}, c2Profiles, RabbitMQAuthContext{OperationID: 17})
	if err == nil {
		t.Fatal("mixed built-in and provider crypto on one route was accepted")
	}
	var bindings int
	if err := database.DB.Get(&bindings, `SELECT count(*) FROM c2profileparametersinstance WHERE payload_id=24 AND crypto_provider_binding_id IS NOT NULL`); err != nil || bindings != 0 || *calls != 0 {
		t.Fatalf("rejected build created provider state: calls=%d bindings=%d err=%v", *calls, bindings, err)
	}
}

func TestCryptoProviderFinalizePreparesValidSelection(t *testing.T) {
	calls, c2Profiles := finalizeTestPayload(t, "none", nil)
	payload := databaseStructs.Payload{ID: 24, OperationID: 17}
	if err := finalizeCryptoProviderSelections(payload, map[string]interface{}{}, c2Profiles, RabbitMQAuthContext{OperationID: 17}); err != nil {
		t.Fatal(err)
	}
	var binding string
	if err := database.DB.Get(&binding, `SELECT COALESCE(crypto_provider_binding_id::text,'') FROM c2profileparametersinstance WHERE payload_id=24`); err != nil || binding == "" || *calls != 1 {
		t.Fatalf("valid selection was not prepared once: calls=%d binding=%q err=%v", *calls, binding, err)
	}
	value, ok := c2Profiles[0].Parameters["AESPSK"].(map[string]interface{})
	config, _ := value["provider_config"].(json.RawMessage)
	var recovered []byte
	if !ok || value["value"] != "provider:test-provider:test-scheme" || json.Unmarshal(config, &recovered) != nil || !bytes.Equal(recovered, []byte{1, 2, 3}) {
		t.Fatalf("builder did not receive the prepared provider configuration: %#v", c2Profiles[0].Parameters["AESPSK"])
	}
	// Builders see upstream's parameter shape: enc_key and dec_key are present
	// and null, and the instance key columns stay empty.
	projected, err := json.Marshal(value)
	if err != nil || !strings.Contains(string(projected), `"enc_key":null`) || !strings.Contains(string(projected), `"dec_key":null`) {
		t.Fatalf("builder parameter lost its null enc_key/dec_key: %s %v", projected, err)
	}
	var keysStored bool
	if err := database.DB.Get(&keysStored, `SELECT enc_key IS NOT NULL OR dec_key IS NOT NULL FROM c2profileparametersinstance WHERE payload_id=24`); err != nil || keysStored {
		t.Fatalf("provider selection stored instance keys: %v %v", keysStored, err)
	}
}
