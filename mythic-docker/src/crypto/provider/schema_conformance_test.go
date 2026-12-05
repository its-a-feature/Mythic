package provider

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// schema.json is the language-neutral description of the wire contract. Full
// JSON Schema evaluation belongs with SDK/provider conformance suites; here the
// published definitions are kept in step with the Go wire types without adding
// a schema-engine dependency to the Mythic server module.
func TestSchemaDefinitionsMatchWireTypes(t *testing.T) {
	data, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Defs map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]interface{}{
		"Capabilities":        Capabilities{},
		"Failure":             Failure{},
		"Request":             Request{},
		"Response":            Response{},
		"StateKey":            StateKey{},
		"StoredState":         StoredState{},
		"Expectation":         Expectation{},
		"StateWrite":          StateWrite{},
		"ResultRecord":        ResultRecord{},
		"CommitRequest":       CommitRequest{},
		"LookupResultRequest": LookupResultRequest{},
		"OperationResult":     OperationResult{},
		"RowRevision":         RowRevision{},
		"CommitResult":        CommitResult{},
		"StorageFailure":      StorageFailure{},
	} {
		t.Run(name, func(t *testing.T) {
			definition, ok := document.Defs[name]
			if !ok {
				t.Fatalf("schema.json has no $defs/%s", name)
			}
			schemaFields := make([]string, 0, len(definition.Properties))
			for field := range definition.Properties {
				schemaFields = append(schemaFields, field)
			}
			sort.Strings(schemaFields)
			goFields := jsonFieldNames(reflect.TypeOf(value))
			if !reflect.DeepEqual(schemaFields, goFields) {
				t.Fatalf("schema properties %v do not match Go JSON fields %v", schemaFields, goFields)
			}
		})
	}
}

func jsonFieldNames(typ reflect.Type) []string {
	var names []string
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		tag := field.Tag.Get("json")
		if field.Anonymous && tag == "" {
			names = append(names, jsonFieldNames(field.Type)...)
			continue
		}
		name := strings.Split(tag, ",")[0]
		if !field.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// The constraint tables below mirror the rules stated in schema.json and check
// that the runtime validators enforce them.
func TestWireValidatorsEnforceSchemaConstraints(t *testing.T) {
	t.Run("capabilities", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			mutate func(*Capabilities)
			valid  bool
		}{
			{"valid", func(*Capabilities) {}, true},
			{"version", func(c *Capabilities) { c.APIVersion++ }, false},
			{"establishment", func(c *Capabilities) { c.Establishment = "multiple_rounds" }, false},
			{"persistence", func(c *Capabilities) { c.SessionPersistence = "unknown" }, false},
			{"volatile", func(c *Capabilities) { c.SessionPersistence = "volatile" }, true},
			{"no schemes", func(c *Capabilities) { c.Schemes = []string{} }, false},
			{"duplicate schemes", func(c *Capabilities) { c.Schemes = []string{"fixture", "fixture"} }, false},
			{"invalid scheme", func(c *Capabilities) { c.Schemes = []string{"bad:name"} }, false},
			{"long scheme", func(c *Capabilities) { c.Schemes = []string{strings.Repeat("a", 129)} }, false},
			{"zero maximum", func(c *Capabilities) { c.MaxMessageBytes = 0 }, false},
			{"maximum bound", func(c *Capabilities) { c.MaxMessageBytes = MaxMessageBytes }, true},
			{"oversized maximum", func(c *Capabilities) { c.MaxMessageBytes = MaxMessageBytes + 1 }, false},
			{"zero retention", func(c *Capabilities) { c.ResultRetentionSeconds = 0 }, false},
			{"retention bound", func(c *Capabilities) { c.ResultRetentionSeconds = MinResultRetentionSeconds }, true},
			{"retention under the exchange lease", func(c *Capabilities) { c.ResultRetentionSeconds = MinResultRetentionSeconds - 1 }, false},
			{"longest retention", func(c *Capabilities) { c.ResultRetentionSeconds = MaxResultRetentionSeconds }, true},
			{"retention beyond 32 bits", func(c *Capabilities) { c.ResultRetentionSeconds = MaxResultRetentionSeconds + 1 }, false},
		} {
			t.Run(test.name, func(t *testing.T) {
				value := Capabilities{APIVersion: APIVersion, Schemes: []string{"fixture"}, Establishment: "single_round", SessionPersistence: "durable", MaxMessageBytes: 1024, ResultRetentionSeconds: 3600}
				test.mutate(&value)
				assertValidity(t, value, value.Validate(), test.valid)
			})
		}
	})

	t.Run("request", func(t *testing.T) {
		for _, method := range []string{PrepareProfile, BeginSession, Open, Seal} {
			t.Run(method, func(t *testing.T) {
				value := schemaFixtureRequest(method)
				assertValidity(t, value, value.Validate(), true)
			})
		}
		for _, test := range []struct {
			name, method string
			mutate       func(*Request)
		}{
			{"version", Open, func(r *Request) { r.APIVersion++ }},
			{"scope", Open, func(r *Request) { r.OperationScopeID = 0 }},
			{"unknown method", Open, func(r *Request) { r.Method = "unknown" }},
			{"uppercase request UUID", Open, func(r *Request) { r.RequestID = strings.ToUpper(r.RequestID) }},
			{"unsupported describe", Open, func(r *Request) { r.Method = "describe" }},
			{"unsupported get_operation", Open, func(r *Request) { r.Method = "get_operation" }},
			{"unsupported revoke_session", Open, func(r *Request) { r.Method = "revoke_session" }},
			{"invalid optional scheme", Open, func(r *Request) { r.Scheme = "bad:name" }},
			{"invalid optional UUID", Open, func(r *Request) { r.PayloadUUID = "invalid" }},
			{"missing scheme", PrepareProfile, func(r *Request) { r.Scheme = "" }},
			{"missing profile", BeginSession, func(r *Request) { r.ProfileRef = "" }},
			{"missing initial message", BeginSession, func(r *Request) { r.Message = nil }},
			{"missing routing claim", BeginSession, func(r *Request) { r.NextUUID = "" }},
			{"missing session", Open, func(r *Request) { r.SessionRef = "" }},
			{"missing namespace", Seal, func(r *Request) { r.Namespace = "" }},
			{"oversized reference", Open, func(r *Request) { r.ProfileRef = strings.Repeat("a", 1025) }},
		} {
			t.Run(test.name, func(t *testing.T) {
				value := schemaFixtureRequest(test.method)
				test.mutate(&value)
				assertValidity(t, value, value.Validate(), false)
			})
		}
	})

	t.Run("response", func(t *testing.T) {
		request := schemaFixtureRequest(Open)
		for _, test := range []struct {
			name   string
			mutate func(*Response)
			valid  bool
		}{
			{"success", func(*Response) {}, true},
			{"version", func(r *Response) { r.APIVersion++ }, false},
			{"contradictory error", func(r *Response) { r.Error = &Failure{Code: "failed"} }, false},
			{"missing failure", func(r *Response) { r.Success = false }, false},
			{"failure", func(r *Response) { r.Success = false; r.Error = &Failure{Code: "failed"} }, true},
			{"rejected", func(r *Response) { r.Success = false; r.Error = &Failure{Code: "failed", Outcome: OutcomeRejected} }, true},
			{"unresolved", func(r *Response) { r.Success = false; r.Error = &Failure{Code: "failed", Outcome: OutcomeUnresolved} }, true},
			{"missing code", func(r *Response) { r.Success = false; r.Error = &Failure{} }, false},
			{"invalid outcome", func(r *Response) { r.Success = false; r.Error = &Failure{Code: "failed", Outcome: "unknown"} }, false},
			{"oversized reference", func(r *Response) { r.SessionRef = strings.Repeat("a", 1025) }, false},
		} {
			t.Run(test.name, func(t *testing.T) {
				value := Response{APIVersion: APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true, Message: []byte{0, 128, 255}}
				test.mutate(&value)
				// A well-formed provider failure is returned as *Failure; any
				// other error means the response itself violates the contract.
				err := value.Validate(request)
				var failure *Failure
				if errors.As(err, &failure) {
					err = nil
				}
				assertValidity(t, value, err, test.valid)
			})
		}
	})

	t.Run("failure without human description", func(t *testing.T) {
		request := schemaFixtureRequest(Open)
		wire := map[string]interface{}{
			"api_version": APIVersion, "request_id": request.RequestID,
			"operation_scope_id": request.OperationScopeID, "auth_context": request.AuthContext,
			"success": false, "error": map[string]interface{}{"code": "failed"},
		}
		data, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		var response Response
		if err := json.Unmarshal(data, &response); err != nil {
			t.Fatal(err)
		}
		var failure *Failure
		if !errors.As(response.Validate(request), &failure) {
			t.Fatalf("failure without message was not accepted as a provider failure: %+v", response)
		}
	})

	t.Run("storage key", func(t *testing.T) {
		for _, test := range []struct {
			name, namespace, stateID string
			valid                    bool
		}{
			{"valid", "campaign/1", "server", true},
			{"missing namespace", "", "server", false},
			{"invalid namespace", "campaign 1", "server", false},
			{"oversized namespace", strings.Repeat("a", 129), "server", false},
			{"missing state", "campaign/1", "", false},
			{"oversized state", "campaign/1", strings.Repeat("a", 257), false},
		} {
			t.Run(test.name, func(t *testing.T) {
				value := StateKey{Namespace: test.namespace, StateID: test.stateID}
				assertValidity(t, value, value.Validate(), test.valid)
			})
		}
	})

	t.Run("storage lookup", func(t *testing.T) {
		for _, test := range []struct {
			name, requestID, digest string
			valid                   bool
		}{
			{"valid", "request-1", strings.Repeat("a", 64), true},
			{"missing request", "", strings.Repeat("a", 64), false},
			{"invalid request", "request 1", strings.Repeat("a", 64), false},
			{"short digest", "request-1", "abcd", false},
			{"uppercase digest", "request-1", strings.Repeat("A", 64), false},
		} {
			t.Run(test.name, func(t *testing.T) {
				value := LookupResultRequest{StateKey: StateKey{Namespace: "campaign/1", StateID: "server"}, RequestID: test.requestID, InputDigest: test.digest}
				assertValidity(t, value, value.Validate(), test.valid)
			})
		}
	})

	t.Run("storage commit", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			mutate func(*CommitRequest)
			valid  bool
		}{
			{"valid", func(*CommitRequest) {}, true},
			{"result only", func(r *CommitRequest) { r.Expect, r.Writes = nil, nil }, true},
			{"writes only", func(r *CommitRequest) { r.Result = nil }, true},
			{"expectation on unwritten row", func(r *CommitRequest) { r.Expect = append(r.Expect, Expectation{StateID: "marker", Revision: 3}) }, true},
			{"empty", func(r *CommitRequest) { r.Writes, r.Result = nil, nil }, false},
			{"zero revision", func(r *CommitRequest) { r.Expect[0] = Expectation{StateID: "session"} }, false},
			{"revision and absent", func(r *CommitRequest) { r.Expect[0].Revision = 1 }, false},
			{"invalid write state", func(r *CommitRequest) { r.Writes[0].StateID = strings.Repeat("a", 257) }, false},
			{"uppercase digest", func(r *CommitRequest) { r.Result.InputDigest = strings.Repeat("A", 64) }, false},
		} {
			t.Run(test.name, func(t *testing.T) {
				value := CommitRequest{Namespace: "campaign/1", Expect: []Expectation{{StateID: "session", Absent: true}},
					Writes: []StateWrite{{StateID: "session", StateBlob: []byte{0, 1}}},
					Result: &ResultRecord{StateID: "anchor", RequestID: "request-1", InputDigest: strings.Repeat("a", 64), Result: json.RawMessage(`{}`)}}
				test.mutate(&value)
				assertValidity(t, value, value.Validate(), test.valid)
			})
		}
	})

	// Constraints a standalone JSON Schema cannot express are enforced only at
	// runtime: method-dependent fields and request/response correlation.
	t.Run("request-dependent response checks", func(t *testing.T) {
		request := schemaFixtureRequest(PrepareProfile)
		response := Response{APIVersion: APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
		if err := response.Validate(request); err == nil {
			t.Fatal("accepted missing method-dependent profile")
		}
		response.ProfileRef, response.RequestID = "profile", uuid.NewString()
		if err := response.Validate(request); err == nil {
			t.Fatal("accepted response to a different request")
		}
	})

	// The schema limits references by character count; the runtime additionally
	// limits their decoded UTF-8 size.
	t.Run("reference byte limit", func(t *testing.T) {
		request := schemaFixtureRequest(Open)
		request.ProfileRef = strings.Repeat("é", 513)
		if err := request.Validate(); err == nil {
			t.Fatal("runtime accepted reference exceeding decoded UTF-8 byte limit")
		}
	})
}

func schemaFixtureRequest(method string) Request {
	return Request{
		APIVersion: APIVersion, RequestID: "0cd266dc-b8e2-453d-b8f8-bcde96d2a3df", OperationScopeID: 7,
		Method: method, Scheme: "fixture", ProfileRef: "profile", SessionRef: "session", Namespace: "campaign/7",
		PayloadUUID: "0cd266dc-b8e2-453d-b8f8-bcde96d2a3df", NextUUID: "1018e570-5d35-493e-8425-724d07e7885a",
		Message: []byte{0, 128, 255}, AuthContext: "transient-context",
	}
}

func assertValidity(t *testing.T, value interface{}, err error, want bool) {
	t.Helper()
	if (err == nil) != want {
		t.Fatalf("validation error=%v; want valid=%t; message=%+v", err, want, value)
	}
}
