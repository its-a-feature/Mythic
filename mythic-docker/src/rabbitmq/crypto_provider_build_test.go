package rabbitmq

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

func TestCryptoProviderBuildProjection(t *testing.T) {
	key := []byte("existing-key")
	builtin, err := GetInterfaceValueForContainer(BUILD_PARAMETER_TYPE_CHOOSE_ONE, "aes256_hmac", &key, &key, true)
	if err != nil {
		t.Fatal(err)
	}
	builtinJSON, err := json.Marshal(builtin)
	if err != nil {
		t.Fatal(err)
	}
	if string(builtinJSON) != `{"dec_key":"ZXhpc3Rpbmcta2V5","enc_key":"ZXhpc3Rpbmcta2V5","value":"aes256_hmac"}` {
		t.Fatalf("built-in crypto projection changed: %s", builtinJSON)
	}
	for _, parameterType := range []string{BUILD_PARAMETER_TYPE_CHOOSE_ONE, BUILD_PARAMETER_TYPE_STRING, BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM} {
		projected, err := GetInterfaceValueForContainer(parameterType, "provider:sample:test", nil, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(projected)
		if err != nil || string(encoded) != `{"dec_key":null,"enc_key":null,"value":"provider:sample:test"}` {
			t.Fatalf("%s crypto provider selection lost the crypto parameter shape: %s %v", parameterType, encoded, err)
		}
	}
	opaque := []byte{0, 255, 1, 128}
	var recovered []byte
	if err := json.Unmarshal(encodeCryptoProviderAgentConfig(opaque), &recovered); err != nil || string(recovered) != string(opaque) {
		t.Fatalf("opaque provider configuration did not round trip: %x, %v", recovered, err)
	}
	if encodeCryptoProviderAgentConfig(nil) != nil {
		t.Fatal("absent configuration must remain absent")
	}
}

func TestCryptoCapabilitiesSyncValidation(t *testing.T) {
	valid := provider.Capabilities{APIVersion: provider.APIVersion, Schemes: []string{"example"}, Establishment: "single_round", SessionPersistence: "durable", MaxMessageBytes: 1024, ResultRetentionSeconds: 3600}
	for _, test := range []struct {
		name       string
		definition ConsumingContainerDefinition
		wantError  bool
	}{
		{"other service", ConsumingContainerDefinition{Type: "webhook"}, false},
		{"crypto", ConsumingContainerDefinition{Type: "crypto", CryptoCapabilities: &valid}, false},
		{"missing", ConsumingContainerDefinition{Type: "crypto"}, true},
		{"wrong type", ConsumingContainerDefinition{Type: "webhook", CryptoCapabilities: &valid}, true},
		{"invalid", ConsumingContainerDefinition{Type: "crypto", CryptoCapabilities: &provider.Capabilities{}}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := cryptoCapabilitiesForSync(test.definition)
			if (err != nil) != test.wantError {
				t.Fatalf("error=%v, wantError=%v", err, test.wantError)
			}
			if err == nil && !json.Valid(encoded) {
				t.Fatalf("invalid stored capabilities: %s", encoded)
			}
		})
	}
}

// Builder material reaches only the build message. Configuration views,
// payload search and task messages keep the crypto parameter shape without it.
func TestCryptoProviderConfigurationStaysInBuilds(t *testing.T) {
	db := callbackProviderTestDB(t)
	previousDB := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = previousDB })
	_, err := db.Exec(`
		ALTER TABLE crypto_provider_binding ADD COLUMN agent_config bytea;
		CREATE TABLE buildparameter (id integer PRIMARY KEY, name text, parameter_type text, crypto_type boolean);
		CREATE TABLE buildparameterinstance (id serial PRIMARY KEY, payload_id integer, build_parameter_id integer,
			value text, enc_key bytea, dec_key bytea, crypto_provider_binding_id uuid);
		CREATE TABLE c2profileparameters (id integer PRIMARY KEY, name text, parameter_type text, crypto_type boolean);
		INSERT INTO buildparameter VALUES (1,'encryption','ChooseOne',true);
		INSERT INTO c2profileparameters VALUES (1,'encryption','ChooseOne',true);
		INSERT INTO c2profile VALUES (1,'test-transport',false);`)
	if err != nil {
		t.Fatal(err)
	}
	bindingID := uuid.NewString()
	opaque := []byte{0, 255, 1, 128}
	if _, err := db.Exec(`INSERT INTO crypto_provider_binding(id,operation_id,scheme,session_ref,agent_config) VALUES ($1,17,'example','',$2)`, bindingID, opaque); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO buildparameterinstance(payload_id,build_parameter_id,value,crypto_provider_binding_id)
		VALUES (23,1,'provider:worker:example',$1)`, bindingID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO c2profileparametersinstance(payload_id,callback_id,c2_profile_id,c2_profile_parameters_id,value,crypto_provider_binding_id)
		VALUES (23,42,1,1,'provider:worker:example',$1)`, bindingID); err != nil {
		t.Fatal(err)
	}
	assertProjection := func(name string, value interface{}) {
		t.Helper()
		encoded, err := json.Marshal(value)
		if err != nil || string(encoded) != `{"dec_key":null,"enc_key":null,"value":"provider:worker:example"}` {
			t.Fatalf("%s projected provider builder material: %s, %v", name, encoded, err)
		}
	}
	build := GetBuildParameterInformation(23)
	if build == nil || len(*build) != 1 {
		t.Fatal("missing build parameter information")
	}
	assertProjection("build", (*build)[0].Value)
	for name, profiles := range map[string]*[]PayloadConfigurationC2Profile{
		"payload":  GetPayloadC2ProfileInformation(databaseStructs.Payload{ID: 23}),
		"callback": GetCallbackC2ProfileInformation(databaseStructs.Callback{ID: 42}),
	} {
		if profiles == nil || len(*profiles) != 1 {
			t.Fatalf("missing %s C2 configuration", name)
		}
		assertProjection(name, (*profiles)[0].Parameters["encryption"])
	}
	tasking := GetTaskMessageCallbackC2ProfileInformation(42)
	if len(tasking) != 1 {
		t.Fatal("missing tasking C2 configuration")
	}
	assertProjection("tasking", tasking[0].Parameters["encryption"])
}
