package webcontroller

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/authentication"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/rabbitmq"
	"github.com/jmoiron/sqlx"
)

func TestCallbackExportOmitsProviderBinding(t *testing.T) {
	config := ExportCallbackConfiguration{}
	config.Callback.CryptoProviderBindingID = sql.NullString{String: "private-session-binding", Valid: true}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-session-binding") {
		t.Fatalf("export carried the provider session binding: %s", encoded)
	}
}

func TestProviderCallbackConfigRejectedBeforeDatabaseAccess(t *testing.T) {
	previousDB := database.DB
	database.DB = nil
	t.Cleanup(func() { database.DB = previousDB })

	for _, section := range []string{"callback_c2", "payload_c2", "payload_build"} {
		for _, keysPresent := range []bool{false, true} {
			keyKind := "null_keys"
			if keysPresent {
				keyKind = "keys_present"
			}
			t.Run(section+"/"+keyKind, func(t *testing.T) {
				var encKey, decKey *[]byte
				if keysPresent {
					enc, dec := []byte("unexpected encryption key"), []byte("unexpected decryption key")
					encKey, decKey = &enc, &dec
				}
				provider, err := rabbitmq.GetInterfaceValueForContainer(
					rabbitmq.BUILD_PARAMETER_TYPE_CHOOSE_ONE, "provider:worker:example", encKey, decKey, true)
				if err != nil {
					t.Fatal(err)
				}
				builtinKey := []byte("built-in callback key")
				builtin, err := rabbitmq.GetInterfaceValueForContainer(
					rabbitmq.C2_PARAMETER_TYPE_CHOOSE_ONE, "aes256_hmac", &builtinKey, &builtinKey, true)
				if err != nil {
					t.Fatal(err)
				}
				// A callback that uses built-in crypto may come from a payload
				// that also contains a provider route.
				config := ExportCallbackConfiguration{
					CallbackC2: []rabbitmq.PayloadConfigurationC2Profile{{
						Name: "builtin_http", Parameters: map[string]interface{}{"AESPSK": builtin},
					}},
				}
				providerProfile := rabbitmq.PayloadConfigurationC2Profile{
					Name: "provider_http", Parameters: map[string]interface{}{"AESPSK": provider},
				}
				switch section {
				case "callback_c2":
					config.CallbackC2 = append(config.CallbackC2, providerProfile)
				case "payload_c2":
					config.PayloadC2 = []rabbitmq.PayloadConfigurationC2Profile{providerProfile}
				case "payload_build":
					config.PayloadBuild = []rabbitmq.PayloadConfigurationBuildParameter{{Name: "crypto", Value: provider}}
				}
				// Use the production export projection and JSON roundtrip, so key
				// pointers become the same null/base64 values seen by the importer.
				body, err := json.Marshal(ImportCallbackConfigInput{Input: ImportCallbackConfig{Config: config}})
				if err != nil {
					t.Fatal(err)
				}
				response := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(response)
				context.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
				context.Request.Header.Set("Content-Type", "application/json")
				context.Set(authentication.ContextKeyOperatorOperationStruct, &databaseStructs.Operatoroperation{})
				// A query or mutation would panic against the deliberately nil DB.
				ImportCallbackConfigWebhook(context)
				var result ImportCallbackConfigResponse
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Status != "error" || !strings.Contains(result.Error, "new authenticated session") {
					t.Fatalf("provider configuration was not rejected before database access: %+v", result)
				}
			})
		}
	}
}

func TestCallbackConfigUsesCryptoProviderFindsEditedSelections(t *testing.T) {
	// The importer stores each of these as a provider selection, or as a
	// disguised one, so a hand-edited export must not pass as built-in crypto.
	for _, test := range []struct {
		name  string
		value interface{}
	}{
		{"keys_removed", map[string]interface{}{"value": "provider:worker:example"}},
		{"plain_string", "provider:worker:example"},
		{"upper_case", map[string]interface{}{"value": "PROVIDER:worker:example", "enc_key": nil, "dec_key": nil}},
		{"zero_width_prefix", map[string]interface{}{"value": "\u200bprovider:worker:example", "enc_key": nil, "dec_key": nil}},
		{"byte_order_mark", "\ufeffprovider:worker:example"},
		{"surrounding_whitespace", "\n provider:worker:example\t"},
	} {
		for _, section := range []string{"callback_c2", "payload_c2", "payload_build"} {
			t.Run(test.name+"/"+section, func(t *testing.T) {
				config := ExportCallbackConfiguration{}
				profile := []rabbitmq.PayloadConfigurationC2Profile{{Parameters: map[string]interface{}{"AESPSK": test.value}}}
				switch section {
				case "callback_c2":
					config.CallbackC2 = profile
				case "payload_c2":
					config.PayloadC2 = profile
				case "payload_build":
					config.PayloadBuild = []rabbitmq.PayloadConfigurationBuildParameter{{Name: "crypto", Value: test.value}}
				}
				if !callbackConfigUsesCryptoProvider(config) {
					t.Fatalf("edited provider selection was accepted: %#v", test.value)
				}
			})
		}
	}
}

func TestCallbackConfigUsesCryptoProviderIgnoresOrdinaryParameters(t *testing.T) {
	providerText := "provider:worker:example"
	providerDescriptor := map[string]interface{}{"value": providerText, "enc_key": nil, "dec_key": nil}
	for _, test := range []struct {
		name  string
		value interface{}
	}{
		{"builtin_crypto", map[string]interface{}{"value": "aes256_hmac", "enc_key": "a2V5", "dec_key": "a2V5"}},
		{"mention_inside_string", "https://provider:443/" + providerText},
		{"nested_dictionary", map[string]interface{}{"setting": providerDescriptor}},
		{"array", []interface{}{providerText}},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := ExportCallbackConfiguration{
				CallbackC2: []rabbitmq.PayloadConfigurationC2Profile{{Parameters: map[string]interface{}{"parameter": test.value}}},
				PayloadC2:  []rabbitmq.PayloadConfigurationC2Profile{{Parameters: map[string]interface{}{"parameter": test.value}}},
				PayloadBuild: []rabbitmq.PayloadConfigurationBuildParameter{{
					Name: "parameter", Value: test.value,
				}},
			}
			before, err := json.Marshal(config)
			if err != nil {
				t.Fatal(err)
			}
			if callbackConfigUsesCryptoProvider(config) {
				t.Fatalf("ordinary parameters were classified as provider-managed: %s", before)
			}
			after, err := json.Marshal(config)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatalf("provider detection changed the configuration: before=%s after=%s", before, after)
			}
		})
	}
}

// importGuardTestDB creates the tables the payload check reads in a schema of
// its own, on the PostgreSQL server named by CRYPTO_PROVIDER_TEST_DSN.
func importGuardTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("CRYPTO_PROVIDER_TEST_DSN")
	if dsn == "" {
		t.Skip("set CRYPTO_PROVIDER_TEST_DSN to run PostgreSQL provider import tests")
	}
	admin, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "provider_import_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sqlx.Connect("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		admin.Close()
	})
	if _, err = db.Exec(`
	CREATE TABLE payload (id integer PRIMARY KEY, uuid text NOT NULL);
	CREATE TABLE c2profileparameters (id integer PRIMARY KEY, crypto_type boolean NOT NULL);
	CREATE TABLE c2profileparametersinstance (c2_profile_parameters_id integer, payload_id integer, value text, crypto_provider_binding_id uuid);
	CREATE TABLE buildparameter (id integer PRIMARY KEY, crypto_type boolean NOT NULL);
	CREATE TABLE buildparameterinstance (build_parameter_id integer, payload_id integer, value text, crypto_provider_binding_id uuid);`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPayloadUsesCryptoProviderReadsTheExistingPayload(t *testing.T) {
	db := importGuardTestDB(t)
	if _, err := db.Exec(`
	INSERT INTO c2profileparameters VALUES (1,true),(2,false);
	INSERT INTO buildparameter VALUES (1,true),(2,false);
	INSERT INTO payload VALUES (1,'c2-binding'),(2,'unprepared-c2-selection'),(3,'build-binding'),
		(4,'unprepared-build-selection'),(5,'builtin'),(6,'provider-text-in-ordinary-parameters');
	INSERT INTO c2profileparametersinstance VALUES (1,1,'provider:worker:example',gen_random_uuid()),(1,2,'provider:worker:example',NULL),
		(1,3,'aes256_hmac',NULL),(1,4,'aes256_hmac',NULL),(1,5,'aes256_hmac',NULL),(2,6,'provider:worker:example',NULL);
	INSERT INTO buildparameterinstance VALUES (1,3,'provider:worker:example',gen_random_uuid()),(1,4,'provider:worker:example',NULL),
		(2,5,'debug',NULL),(2,6,'provider:worker:example',NULL);`); err != nil {
		t.Fatal(err)
	}
	for payloadUUID, want := range map[string]bool{
		"c2-binding": true, "unprepared-c2-selection": true, "build-binding": true, "unprepared-build-selection": true,
		"builtin": false, "provider-text-in-ordinary-parameters": false, "not-in-this-database": false,
	} {
		got, err := payloadUsesCryptoProvider(db, payloadUUID)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("payload %q: provider use %v, want %v", payloadUUID, got, want)
		}
	}
}
