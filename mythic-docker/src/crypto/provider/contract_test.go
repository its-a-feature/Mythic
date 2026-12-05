package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func TestCapabilitiesAndExplicitSelection(t *testing.T) {
	valid := Capabilities{APIVersion: 1, Schemes: []string{"fixture"}, Establishment: "single_round", SessionPersistence: "durable", MaxMessageBytes: 4096, ResultRetentionSeconds: 3600}
	if err := valid.Validate(); err != nil || !valid.Supports("fixture") || valid.Supports("unlisted") {
		t.Fatalf("valid capabilities: %v", err)
	}
	for name, mutate := range map[string]func(*Capabilities){
		"version":       func(c *Capabilities) { c.APIVersion++ },
		"establishment": func(c *Capabilities) { c.Establishment = "unknown" },
		"persistence":   func(c *Capabilities) { c.SessionPersistence = "unknown" },
		"duplicate":     func(c *Capabilities) { c.Schemes = []string{"fixture", "fixture"} },
		"invalid name":  func(c *Capabilities) { c.Schemes = []string{"bad:name"} },
		"empty schemes": func(c *Capabilities) { c.Schemes = nil },
		"message size":  func(c *Capabilities) { c.MaxMessageBytes = 0 },
		"retention":     func(c *Capabilities) { c.ResultRetentionSeconds = MinResultRetentionSeconds - 1 },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := valid
			mutate(&candidate)
			if candidate.Validate() == nil {
				t.Fatal("invalid capabilities accepted")
			}
		})
	}
	name, scheme, external, err := ParseSelection("provider:fake:fixture")
	if err != nil || !external || name != "fake" || scheme != "fixture" {
		t.Fatalf("qualified selection: %q %q %t %v", name, scheme, external, err)
	}
	for _, value := range []string{"none", "aes256_hmac", "fixture", "custom", "provider"} {
		if _, _, external, err := ParseSelection(value); err != nil || external {
			t.Fatalf("existing selection %q changed: external=%t err=%v", value, external, err)
		}
	}
	for _, value := range []string{"provider:", "provider:fake", "provider::fixture", "provider:fake:", "provider:fake:fixture:extra", "provider:bad name:fixture"} {
		if _, _, external, err := ParseSelection(value); err == nil || !external {
			t.Fatalf("invalid qualified selection %q fell through: external=%t err=%v", value, external, err)
		}
	}
	if route, err := RoutingKey("fake"); err != nil || route != "fake_crypto_provider_rpc" {
		t.Fatalf("RPC routing key: %q %v", route, err)
	}
}

func TestRequestAndResponseValidation(t *testing.T) {
	request := fixtureRequest(Seal)
	request.SessionRef, request.Namespace, request.StateID = "session", "fixture", "state"
	request.Message = []byte{0, 255, 128}
	if err := request.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Request){
		"wrong version":              func(r *Request) { r.APIVersion++ },
		"invalid request":            func(r *Request) { r.RequestID = "bad" },
		"missing scope":              func(r *Request) { r.OperationScopeID = 0 },
		"missing session":            func(r *Request) { r.SessionRef = "" },
		"missing namespace":          func(r *Request) { r.Namespace = "" },
		"unknown method":             func(r *Request) { r.Method = "unknown" },
		"unsupported describe":       func(r *Request) { r.Method = "describe" },
		"unsupported get_operation":  func(r *Request) { r.Method = "get_operation" },
		"unsupported revoke_session": func(r *Request) { r.Method = "revoke_session" },
		"invalid JSON":               func(r *Request) { r.ProviderJSON = json.RawMessage(`{`) },
		"message size":               func(r *Request) { r.Message = make([]byte, MaxMessageBytes+1) },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := request
			mutate(&candidate)
			if candidate.Validate() == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
	reply := Response{APIVersion: 1, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, Success: true, AuthContext: request.AuthContext, Message: request.Message}
	if err := reply.Validate(request); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Response){
		"response version": func(r *Response) { r.APIVersion++ },
		"response request": func(r *Response) { r.RequestID = uuid.NewString() },
		"response scope":   func(r *Response) { r.OperationScopeID++ },
		"response auth":    func(r *Response) { r.AuthContext = "different" },
		"contradiction":    func(r *Response) { r.Error = &Failure{Code: "failure"} },
		"failure shape":    func(r *Response) { r.Success = false },
		"unknown outcome":  func(r *Response) { r.Success = false; r.Error = &Failure{Code: "failed", Outcome: "unknown-value"} },
		"response JSON":    func(r *Response) { r.ProviderJSON = json.RawMessage(`{`) },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := reply
			mutate(&candidate)
			if candidate.Validate(request) == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
	failed := reply
	failed.Success = false
	failed.Error = &Failure{Code: "session_unavailable", Message: "fixture"}
	var remote *Failure
	if err := failed.Validate(request); !errors.As(err, &remote) || remote.Code != "session_unavailable" {
		t.Fatalf("typed provider failure lost: %v", err)
	}
	for _, outcome := range []string{"", OutcomeRejected, OutcomeUnresolved} {
		failed.Error = &Failure{Code: "session_unavailable", Outcome: outcome}
		if err := failed.Validate(request); !errors.As(err, &remote) || remote.Outcome != outcome {
			t.Fatalf("failure outcome %q was lost: %v", outcome, err)
		}
	}
	for _, method := range []string{PrepareProfile, BeginSession} {
		candidateRequest := fixtureRequest(method)
		candidateReply := Response{APIVersion: 1, RequestID: candidateRequest.RequestID, OperationScopeID: candidateRequest.OperationScopeID, AuthContext: candidateRequest.AuthContext, Success: true}
		if candidateReply.Validate(candidateRequest) == nil {
			t.Fatalf("missing %s result accepted", method)
		}
	}
	for _, method := range []string{Open, Seal} {
		request.Method = method
		request.ProfileRef = "profile"
		for _, mutate := range []func(*Response){
			func(r *Response) { r.ProfileRef = "wrong-profile" },
			func(r *Response) { r.SessionRef = "wrong-session" },
			func(r *Response) { r.Namespace = "wrong-namespace" },
			func(r *Response) { r.StateID = "wrong-state" },
		} {
			candidate := reply
			mutate(&candidate)
			if candidate.Validate(request) == nil {
				t.Fatalf("%s accepted a different session identity", method)
			}
		}
	}
}

// The fixture keeps its state in Mythic storage in three layouts. Each one runs
// the same lifecycle against the real store and PostgreSQL.
func TestExternalFixtureProviderLifecycle(t *testing.T) {
	binary := buildFixtureProvider(t)
	for _, mode := range []string{"stateless", "snapshot", "rows"} {
		t.Run(mode, func(t *testing.T) {
			db := newStoreTestDB(t)
			fixture := startFixtureProvider(t, binary, mode, NewStore(db))
			profileRequest := fixtureRequest(PrepareProfile)
			profileRequest.Scheme = "fixture"
			profile, err := fixture.call(profileRequest)
			if err != nil || profile.ProfileRef == "" || !bytes.Equal(profile.AgentConfig, []byte{0, 255, 128, '{'}) {
				t.Fatalf("prepare external profile: response=%+v err=%v", profile, err)
			}
			established := beginFixtureSession(t, fixture, profile)
			sealRequest := fixtureRequest(Seal)
			sealRequest.SessionRef, sealRequest.Namespace, sealRequest.StateID = established.SessionRef, established.Namespace, established.StateID
			sealRequest.Message = []byte{0, 1, 255, 128, '\n', '{', '}'}
			sealed, err := fixture.call(sealRequest)
			if err != nil {
				t.Fatal(err)
			}
			sealRequest.AuthContext = "renewed-context"
			replayed, err := fixture.call(sealRequest)
			if err != nil || !bytes.Equal(replayed.Message, sealed.Message) {
				t.Fatalf("stable retry with renewed auth: response=%+v err=%v", replayed, err)
			}
			conflict := sealRequest
			conflict.Message = []byte("changed input")
			_, err = fixture.call(conflict)
			assertFixtureFailure(t, err, "operation_conflict")
			var remote *Failure
			if !errors.As(err, &remote) || remote.Outcome != OutcomeRejected {
				t.Fatalf("fixture no-effect conflict outcome: %v", err)
			}
			openRequest := fixtureRequest(Open)
			openRequest.SessionRef, openRequest.Namespace, openRequest.StateID = established.SessionRef, established.Namespace, established.StateID
			openRequest.Message = sealed.Message
			opened, err := fixture.call(openRequest)
			if err != nil || !bytes.Equal(opened.Message, sealRequest.Message) {
				t.Fatalf("opaque binary roundtrip: response=%+v err=%v", opened, err)
			}
			wrongScope := openRequest
			wrongScope.RequestID, wrongScope.OperationScopeID = uuid.NewString(), openRequest.OperationScopeID+1
			_, err = fixture.call(wrongScope)
			assertFixtureFailure(t, err, "session_unavailable")

			// A replay under a new request ID reaches the provider's own state.
			replay := openRequest
			replay.RequestID = uuid.NewString()
			_, err = fixture.call(replay)
			if mode == "stateless" {
				if err != nil {
					t.Fatalf("stateless provider cannot recognize a replay: %v", err)
				}
			} else {
				assertFixtureFailure(t, err, "replayed_message")
			}

			// Traffic on a second session must not rewrite the first session's
			// row in the per-session layout; the snapshot layout rewrites its
			// single row every time.
			before := fixtureRows(t, db)
			second := beginFixtureSession(t, fixture, profile)
			secondSeal := fixtureRequest(Seal)
			secondSeal.SessionRef, secondSeal.Namespace, secondSeal.StateID = second.SessionRef, second.Namespace, second.StateID
			secondSeal.Message = []byte("second")
			if _, err := fixture.call(secondSeal); err != nil {
				t.Fatal(err)
			}
			after := fixtureRows(t, db)
			switch mode {
			case "stateless":
				if len(after) != 1 || after[established.StateID] != before[established.StateID] {
					t.Fatalf("stateless rows changed: %v -> %v", before, after)
				}
			case "snapshot":
				if len(after) != 1 || after[established.StateID] != before[established.StateID]+2 {
					t.Fatalf("snapshot rows: %v -> %v", before, after)
				}
			case "rows":
				if len(after) != 3 || after[established.StateID] != before[established.StateID] || after[second.StateID] != 2 {
					t.Fatalf("per-session rows: %v -> %v", before, after)
				}
			}
			if fixture.storageCalls["commit"] == 0 || fixture.storageCalls["get_result"] == 0 {
				t.Fatalf("fixture did not use storage: %v", fixture.storageCalls)
			}
		})
	}
}

func beginFixtureSession(t *testing.T, fixture *fixtureProvider, profile Response) Response {
	t.Helper()
	beginRequest := fixtureRequest(BeginSession)
	beginRequest.ProfileRef, beginRequest.PayloadUUID, beginRequest.NextUUID = profile.ProfileRef, uuid.NewString(), uuid.NewString()
	beginRequest.Message = []byte{0, 255, 128}
	established, err := fixture.call(beginRequest)
	if err != nil || established.SessionRef == "" || established.StateID == "" || !bytes.HasSuffix(established.Message, beginRequest.Message) {
		t.Fatalf("begin external session: response=%+v err=%v", established, err)
	}
	return established
}

// fixtureRows maps each stored row to its revision.
func fixtureRows(t *testing.T, db *sqlx.DB) map[string]int64 {
	t.Helper()
	var rows []struct {
		StateID  string `db:"state_id"`
		Revision int64  `db:"revision"`
	}
	if err := db.Select(&rows, `SELECT state_id, revision FROM crypto_provider_state WHERE provider_id=1 AND namespace='fixture'`); err != nil {
		t.Fatal(err)
	}
	revisions := make(map[string]int64, len(rows))
	for _, row := range rows {
		revisions[row.StateID] = row.Revision
	}
	return revisions
}

func fixtureRequest(method string) Request {
	return Request{APIVersion: APIVersion, RequestID: uuid.NewString(), OperationScopeID: 7, Method: method, AuthContext: "transient-context"}
}

func assertFixtureFailure(t *testing.T, err error, code string) {
	t.Helper()
	var remote *Failure
	if !errors.As(err, &remote) || remote.Code != code {
		t.Fatalf("failure=%v, want code %s", err, code)
	}
}

type fixtureProvider struct {
	input        *json.Encoder
	output       *json.Decoder
	store        *Store
	storageCalls map[string]int
}

func buildFixtureProvider(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "fake-provider")
	build := exec.Command("go", "build", "-o", binary, "./testdata/fake_provider.go")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build stdlib-only provider fixture: %v\n%s", err, output)
	}
	return binary
}

func startFixtureProvider(t *testing.T, binary, mode string, store *Store) *fixtureProvider {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	cmd := exec.CommandContext(ctx, binary, mode)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("fixture process: %v (%s)", err, strings.TrimSpace(stderr.String()))
		}
		cancel()
	})
	return &fixtureProvider{input: json.NewEncoder(stdin), output: json.NewDecoder(stdout), store: store, storageCalls: map[string]int{}}
}

// call sends one provider request and answers the fixture's storage requests
// with the real store, scoped to provider ID 1, until the response arrives.
func (f *fixtureProvider) call(request Request) (Response, error) {
	if err := request.Validate(); err != nil {
		return Response{}, err
	}
	if err := f.input.Encode(map[string]Request{"request": request}); err != nil {
		return Response{}, err
	}
	for {
		var line struct {
			Response *Response       `json:"response"`
			Storage  json.RawMessage `json:"storage"`
		}
		if err := f.output.Decode(&line); err != nil {
			return Response{}, errors.Join(io.ErrUnexpectedEOF, err)
		}
		if line.Response != nil {
			return *line.Response, line.Response.Validate(request)
		}
		if err := f.serveStorage(line.Storage); err != nil {
			return Response{}, err
		}
	}
}

func (f *fixtureProvider) serveStorage(raw json.RawMessage) error {
	var request struct {
		APIVersion   int             `json:"api_version"`
		RequestID    string          `json:"request_id"`
		ProviderName string          `json:"provider_name"`
		Method       string          `json:"method"`
		Input        json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		return err
	}
	if id, err := uuid.Parse(request.RequestID); err != nil || id.String() != request.RequestID || request.APIVersion != APIVersion || request.ProviderName != "fixture" {
		return errors.New("malformed fixture storage request")
	}
	f.storageCalls[request.Method]++
	reply := struct {
		APIVersion   int             `json:"api_version"`
		RequestID    string          `json:"request_id"`
		ProviderName string          `json:"provider_name"`
		Success      bool            `json:"success"`
		Result       interface{}     `json:"result,omitempty"`
		Error        *StorageFailure `json:"error,omitempty"`
	}{APIVersion: APIVersion, RequestID: request.RequestID, ProviderName: request.ProviderName}
	result, err := f.store.Handle(context.Background(), 1, request.Method, request.Input)
	if err != nil {
		reply.Error = NewStorageFailure(err)
	} else {
		reply.Success, reply.Result = true, result
	}
	return f.input.Encode(map[string]interface{}{"storage": reply})
}
