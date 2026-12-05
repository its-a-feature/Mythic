package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var testDigest = strings.Repeat("a", 64)

func TestStoreRejectsInvalidRequestsBeforeDatabaseAccess(t *testing.T) {
	s := NewStore(nil)
	ctx := context.Background()
	key := StateKey{Namespace: "identity", StateID: "server-1"}
	if _, err := s.Load(ctx, 0, key); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("untrusted provider ID: %v", err)
	}
	for _, value := range []string{"", "space key", "new\nline", "null\x00byte", strings.Repeat("a", MaxStateIDBytes+1)} {
		if _, err := s.Load(ctx, 1, StateKey{Namespace: key.Namespace, StateID: value}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid state ID %q: %v", value, err)
		}
	}
	if _, err := s.LookupResult(ctx, 1, LookupResultRequest{StateKey: key, RequestID: "request", InputDigest: strings.Repeat("A", 64)}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("noncanonical digest: %v", err)
	}
	valid := func() CommitRequest {
		return CommitRequest{Namespace: "ns", Expect: []Expectation{{StateID: "a", Absent: true}}, Writes: []StateWrite{{StateID: "a", StateBlob: []byte("x")}},
			Result: &ResultRecord{StateID: "a", RequestID: "r", InputDigest: testDigest, Result: json.RawMessage(`{}`)}}
	}
	if err := valid().Validate(); err != nil {
		t.Fatalf("valid commit rejected: %v", err)
	}
	many := make([]StateWrite, MaxCommitRows+1)
	for i := range many {
		many[i] = StateWrite{StateID: fmt.Sprintf("row-%d", i)}
	}
	oversizedResult := bytes.Repeat([]byte{'a'}, MaxResultBytes+1)
	oversizedResult[0], oversizedResult[len(oversizedResult)-1] = '"', '"'
	for name, mutate := range map[string]func(*CommitRequest){
		"nothing to do":         func(r *CommitRequest) { r.Writes, r.Result = nil, nil },
		"invalid namespace":     func(r *CommitRequest) { r.Namespace = "bad namespace" },
		"both conditions":       func(r *CommitRequest) { r.Expect[0].Revision = 1 },
		"no condition":          func(r *CommitRequest) { r.Expect[0].Absent = false },
		"negative revision":     func(r *CommitRequest) { r.Expect[0] = Expectation{StateID: "a", Revision: -1} },
		"duplicate expectation": func(r *CommitRequest) { r.Expect = append(r.Expect, r.Expect[0]) },
		"duplicate write":       func(r *CommitRequest) { r.Writes = append(r.Writes, r.Writes[0]) },
		"invalid state ID":      func(r *CommitRequest) { r.Writes[0].StateID = "bad id" },
		"array provider JSON":   func(r *CommitRequest) { r.Writes[0].ProviderJSON = json.RawMessage(`[]`) },
		"invalid provider JSON": func(r *CommitRequest) { r.Writes[0].ProviderJSON = json.RawMessage(`{`) },
		"oversize blob":         func(r *CommitRequest) { r.Writes[0].StateBlob = make([]byte, MaxStateBlobBytes+1) },
		"too many rows":         func(r *CommitRequest) { r.Writes = many },
		"oversize writes": func(r *CommitRequest) {
			r.Writes = []StateWrite{{StateID: "a", StateBlob: make([]byte, MaxStateBlobBytes)}, {StateID: "b", StateBlob: make([]byte, MaxStateBlobBytes)}, {StateID: "c", StateBlob: []byte{1}}}
		},
		"invalid digest":   func(r *CommitRequest) { r.Result.InputDigest = strings.Repeat("A", 64) },
		"missing result":   func(r *CommitRequest) { r.Result.Result = nil },
		"invalid result":   func(r *CommitRequest) { r.Result.Result = json.RawMessage(`{`) },
		"oversize result":  func(r *CommitRequest) { r.Result.Result = oversizedResult },
		"bad request ID":   func(r *CommitRequest) { r.Result.RequestID = "bad id" },
		"bad result state": func(r *CommitRequest) { r.Result.StateID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			req := valid()
			mutate(&req)
			if _, err := s.Commit(ctx, 1, req); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid commit reached the database: %v", err)
			}
		})
	}
	if _, err := s.Handle(ctx, 1, StorageCommit, json.RawMessage(`{"namespace":"ns","writes":[],"expected_revision":0}`)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown input field accepted: %v", err)
	}
	for _, method := range []string{"create", "acquire", "unknown"} {
		if _, err := s.Handle(ctx, 1, method, json.RawMessage(`{}`)); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unsupported storage method %q accepted: %v", method, err)
		}
	}
	failure := NewStorageFailure(&PreconditionError{StateID: "marker"})
	if failure.Code != "precondition_failed" || failure.StateID != "marker" || !strings.Contains(failure.Message, "marker") {
		t.Fatalf("precondition failure does not name its row: %+v", failure)
	}
}

// These tests exercise PostgreSQL transactions, JSONB behavior, and rollback of
// the real migration. Set CRYPTO_PROVIDER_TEST_DSN to an isolated test database.
func TestStorePostgres(t *testing.T) {
	db := newStoreTestDB(t)
	s := NewStore(db)
	ctx := context.Background()

	t.Run("revisions start at one and provider scopes are isolated", func(t *testing.T) {
		blob := []byte{0, 255, 128, '\n', '{', '}', 0}
		first := mustCommit(t, s, 1, CommitRequest{Namespace: "opaque", Expect: []Expectation{{StateID: "server", Absent: true}},
			Writes: []StateWrite{{StateID: "server", StateBlob: blob, ProviderJSON: json.RawMessage(`{"future":{"flag":true},"unknown":[1,2]}`)}}})
		if len(first.Revisions) != 1 || first.Revisions[0] != (RowRevision{StateID: "server", Revision: 1}) || first.Cached || first.Result != nil {
			t.Fatalf("first write: %+v", first)
		}
		loaded, err := s.Load(ctx, 1, StateKey{Namespace: "opaque", StateID: "server"})
		if err != nil || !bytes.Equal(loaded.StateBlob, blob) || loaded.Revision != 1 || !bytes.Contains(loaded.ProviderJSON, []byte(`"future"`)) {
			t.Fatalf("load exact state: state=%+v err=%v", loaded, err)
		}
		if _, err := s.Load(ctx, 2, loaded.StateKey); !errors.Is(err, ErrNotFound) {
			t.Fatalf("provider isolation: %v", err)
		}
		// The same names in another provider's scope are a separate row.
		mustCommit(t, s, 2, CommitRequest{Namespace: "opaque", Expect: []Expectation{{StateID: "server", Absent: true}}, Writes: []StateWrite{{StateID: "server"}}})
		second := mustCommit(t, s, 1, CommitRequest{Namespace: "opaque", Expect: []Expectation{{StateID: "server", Revision: 1}}, Writes: []StateWrite{{StateID: "server", StateBlob: []byte("next")}}})
		if second.Revisions[0].Revision != 2 {
			t.Fatalf("second write revision: %+v", second)
		}
		loaded, err = s.Load(ctx, 1, loaded.StateKey)
		if err != nil || string(loaded.StateBlob) != "next" || string(loaded.ProviderJSON) != "{}" {
			t.Fatalf("write without provider JSON: state=%+v err=%v", loaded, err)
		}
	})

	t.Run("failed expectation applies nothing", func(t *testing.T) {
		ns := "failed-expectation"
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "a", StateBlob: []byte("a1")}, {StateID: "b", StateBlob: []byte("b1")}}})
		for name, expect := range map[string]Expectation{
			"stale revision":     {StateID: "b", Revision: 2},
			"present not absent": {StateID: "b", Absent: true},
			"absent row":         {StateID: "missing", Revision: 1},
		} {
			t.Run(name, func(t *testing.T) {
				_, err := s.Commit(ctx, 1, CommitRequest{Namespace: ns,
					Expect: []Expectation{{StateID: "a", Revision: 1}, expect},
					Writes: []StateWrite{{StateID: "a", StateBlob: []byte("a2")}, {StateID: "c", StateBlob: []byte("c1")}},
					Result: &ResultRecord{StateID: "a", RequestID: "failed-" + strings.ReplaceAll(name, " ", "-"), InputDigest: testDigest, Result: json.RawMessage(`{}`)}})
				var precondition *PreconditionError
				if !errors.As(err, &precondition) || precondition.StateID != expect.StateID || !errors.Is(err, ErrPreconditionFailed) {
					t.Fatalf("failed expectation: %v", err)
				}
				requireState(t, s, ns, "a", "a1", 1)
				if _, err := s.Load(ctx, 1, StateKey{Namespace: ns, StateID: "c"}); !errors.Is(err, ErrNotFound) {
					t.Fatalf("failed commit created a row: %v", err)
				}
				if _, err := s.LookupResult(ctx, 1, LookupResultRequest{StateKey: StateKey{Namespace: ns, StateID: "a"}, RequestID: "failed-" + strings.ReplaceAll(name, " ", "-"), InputDigest: testDigest}); !errors.Is(err, ErrNotFound) {
					t.Fatalf("failed commit saved its result: %v", err)
				}
			})
		}
	})

	t.Run("concurrent creators of one row give exactly one winner", func(t *testing.T) {
		for round := range 20 {
			ns := fmt.Sprintf("create-race-%d", round)
			const writers = 4
			errorsCh := make(chan error, writers)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i := range writers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					_, err := s.Commit(ctx, 1, CommitRequest{Namespace: ns,
						Expect: []Expectation{{StateID: "row", Absent: true}},
						Writes: []StateWrite{{StateID: "row", StateBlob: []byte(fmt.Sprintf("writer-%d", i))}},
						Result: &ResultRecord{StateID: "row", RequestID: fmt.Sprintf("create-%d", i), InputDigest: testDigest, Result: json.RawMessage(`{}`)}})
					errorsCh <- err
				}()
			}
			close(start)
			wg.Wait()
			close(errorsCh)
			winners := 0
			for err := range errorsCh {
				switch {
				case err == nil:
					winners++
				case errors.Is(err, ErrPreconditionFailed):
				default:
					t.Fatalf("concurrent creator: %v", err)
				}
			}
			state, err := s.Load(ctx, 1, StateKey{Namespace: ns, StateID: "row"})
			if winners != 1 || err != nil || state.Revision != 1 {
				t.Fatalf("round %d: winners=%d state=%+v err=%v", round, winners, state, err)
			}
		}
	})

	t.Run("expectation on an unwritten row is enforced", func(t *testing.T) {
		// A provider-defined "one live owner" rule: each commit expects the
		// owner marker at the revision this worker wrote, without writing it.
		ns := "owner-marker"
		owner := mustCommit(t, s, 1, CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "owner", Absent: true}}, Writes: []StateWrite{{StateID: "owner", StateBlob: []byte("worker-a")}}})
		markerA := owner.Revisions[0].Revision
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "owner", Revision: markerA}, {StateID: "data", Absent: true}},
			Writes: []StateWrite{{StateID: "data", StateBlob: []byte("from-a")}}})
		replaced := mustCommit(t, s, 1, CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "owner", Revision: markerA}}, Writes: []StateWrite{{StateID: "owner", StateBlob: []byte("worker-b")}}})
		_, err := s.Commit(ctx, 1, CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "owner", Revision: markerA}, {StateID: "data", Revision: 1}},
			Writes: []StateWrite{{StateID: "data", StateBlob: []byte("stale-a")}}})
		var precondition *PreconditionError
		if !errors.As(err, &precondition) || precondition.StateID != "owner" {
			t.Fatalf("fenced worker committed: %v", err)
		}
		requireState(t, s, ns, "data", "from-a", 1)
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "owner", Revision: replaced.Revisions[0].Revision}, {StateID: "data", Revision: 1}},
			Writes: []StateWrite{{StateID: "data", StateBlob: []byte("from-b")}}})
		requireState(t, s, ns, "owner", "worker-b", 2)
		requireState(t, s, ns, "data", "from-b", 2)
	})

	t.Run("saved result is replayed and a digest mismatch conflicts", func(t *testing.T) {
		ns := "replay"
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "anchor", StateBlob: []byte("anchor")}}})
		req := CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "session", Absent: true}},
			Writes: []StateWrite{{StateID: "session", StateBlob: []byte("s1")}},
			Result: &ResultRecord{StateID: "anchor", RequestID: "request-1", InputDigest: testDigest, Result: json.RawMessage(`{ "data": "AP+A", "receipt": "stable" }`)}}
		first := mustCommit(t, s, 1, req)
		if first.Cached || len(first.Revisions) != 1 || first.Revisions[0].Revision != 1 || !json.Valid(first.Result) {
			t.Fatalf("first commit: %+v", first)
		}
		// The retry's expectation no longer holds; the saved result wins.
		replay := mustCommit(t, s, 1, req)
		if !replay.Cached || len(replay.Revisions) != 0 || !bytes.Equal(replay.Result, first.Result) {
			t.Fatalf("replay: %+v", replay)
		}
		requireState(t, s, ns, "session", "s1", 1)
		lookup, err := s.LookupResult(ctx, 1, LookupResultRequest{StateKey: StateKey{Namespace: ns, StateID: "anchor"}, RequestID: "request-1", InputDigest: testDigest})
		if err != nil || !bytes.Equal(lookup.Result, first.Result) || lookup.Revision != 1 {
			t.Fatalf("get_result: %+v %v", lookup, err)
		}
		conflict := req
		conflict.Result = &ResultRecord{StateID: "anchor", RequestID: "request-1", InputDigest: strings.Repeat("b", 64), Result: req.Result.Result}
		if _, err := s.Commit(ctx, 1, conflict); !errors.Is(err, ErrRequestConflict) {
			t.Fatalf("commit digest mismatch: %v", err)
		}
		if _, err := s.LookupResult(ctx, 1, LookupResultRequest{StateKey: StateKey{Namespace: ns, StateID: "anchor"}, RequestID: "request-1", InputDigest: strings.Repeat("b", 64)}); !errors.Is(err, ErrRequestConflict) {
			t.Fatalf("get_result digest mismatch: %v", err)
		}
		if _, err := s.LookupResult(ctx, 2, LookupResultRequest{StateKey: StateKey{Namespace: ns, StateID: "anchor"}, RequestID: "request-1", InputDigest: testDigest}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("result provider isolation: %v", err)
		}
	})

	t.Run("result row must exist after the writes", func(t *testing.T) {
		ns := "result-row"
		_, err := s.Commit(ctx, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "written", StateBlob: []byte("x")}},
			Result: &ResultRecord{StateID: "missing", RequestID: "orphan", InputDigest: testDigest, Result: json.RawMessage(`{}`)}})
		var precondition *PreconditionError
		if !errors.As(err, &precondition) || precondition.StateID != "missing" {
			t.Fatalf("result on a missing row: %v", err)
		}
		if _, err := s.Load(ctx, 1, StateKey{Namespace: ns, StateID: "written"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("rejected commit kept its write: %v", err)
		}
		created := mustCommit(t, s, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "written", StateBlob: []byte("x")}},
			Result: &ResultRecord{StateID: "written", RequestID: "created", InputDigest: testDigest, Result: json.RawMessage(`"ok"`)}})
		if string(created.Result) != `"ok"` {
			t.Fatalf("result on a row created by the same commit: %+v", created)
		}
		// A result alone, with no writes, attaches to an existing row.
		only := mustCommit(t, s, 1, CommitRequest{Namespace: ns, Result: &ResultRecord{StateID: "written", RequestID: "result-only", InputDigest: testDigest, Result: json.RawMessage(`"rejected"`)}})
		if len(only.Revisions) != 0 || string(only.Result) != `"rejected"` {
			t.Fatalf("result-only commit: %+v", only)
		}
		requireState(t, s, ns, "written", "x", 1)
	})

	t.Run("large binary result survives commit and replay", func(t *testing.T) {
		message := bytes.Repeat([]byte{0, 255, 128, '\n'}, (32<<20)/4)
		encoded, err := json.Marshal(struct {
			Message []byte `json:"message"`
		}{Message: message})
		if err != nil {
			t.Fatal(err)
		}
		req := CommitRequest{Namespace: "large-result", Writes: []StateWrite{{StateID: "server", StateBlob: []byte("checkpoint")}},
			Result: &ResultRecord{StateID: "server", RequestID: "large-message", InputDigest: testDigest, Result: encoded}}
		first := mustCommit(t, s, 1, req)
		lookup, err := s.LookupResult(ctx, 1, LookupResultRequest{StateKey: StateKey{Namespace: "large-result", StateID: "server"}, RequestID: "large-message", InputDigest: testDigest})
		if err != nil {
			t.Fatalf("lookup large result: %v", err)
		}
		replay := mustCommit(t, s, 1, req)
		if !replay.Cached || !bytes.Equal(first.Result, lookup.Result) || !bytes.Equal(first.Result, replay.Result) {
			t.Fatal("replay large result changed")
		}
		var decoded struct {
			Message []byte `json:"message"`
		}
		if err := json.Unmarshal(replay.Result, &decoded); err != nil || !bytes.Equal(decoded.Message, message) {
			t.Fatalf("large binary result changed: %v", err)
		}
	})

	t.Run("failed result insert rolls back the writes", func(t *testing.T) {
		ns := "rollback"
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "server", StateBlob: []byte("initial")}}})
		// Valid JSON that PostgreSQL JSONB cannot represent. This fails the
		// result insertion after the state write has already executed.
		_, err := s.Commit(ctx, 1, CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "server", Revision: 1}},
			Writes: []StateWrite{{StateID: "server", StateBlob: []byte("must-rollback")}},
			Result: &ResultRecord{StateID: "server", RequestID: "failed-result", InputDigest: testDigest, Result: json.RawMessage(`{"unsupported":"\u0000"}`)}})
		if err == nil {
			t.Fatal("expected JSONB insertion failure")
		}
		requireState(t, s, ns, "server", "initial", 1)
	})

	t.Run("concurrent retries commit once", func(t *testing.T) {
		ns := "concurrent-retry"
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "server", StateBlob: []byte("initial")}}})
		req := CommitRequest{Namespace: ns, Expect: []Expectation{{StateID: "server", Revision: 1}}, Writes: []StateWrite{{StateID: "server", StateBlob: []byte("once")}},
			Result: &ResultRecord{StateID: "server", RequestID: "same-request", InputDigest: testDigest, Result: json.RawMessage(`{}`)}}
		results := make(chan *CommitResult, 2)
		errorsCh := make(chan error, 2)
		start := make(chan struct{})
		for range 2 {
			go func() {
				<-start
				result, err := s.Commit(ctx, 1, req)
				results <- result
				errorsCh <- err
			}()
		}
		close(start)
		cached := 0
		for range 2 {
			if err := <-errorsCh; err != nil {
				t.Fatalf("concurrent retry: %v", err)
			}
			if (<-results).Cached {
				cached++
			}
		}
		if cached != 1 {
			t.Fatalf("cached replies = %d, want 1", cached)
		}
		requireState(t, s, ns, "server", "once", 2)
	})

	t.Run("cancelled commit leaves state unchanged", func(t *testing.T) {
		ns := "cancel"
		mustCommit(t, s, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "server", StateBlob: []byte("initial")}}})
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := s.Commit(cancelled, 1, CommitRequest{Namespace: ns, Writes: []StateWrite{{StateID: "server", StateBlob: []byte("never")}}}); !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled commit: %v", err)
		}
		requireState(t, s, ns, "server", "initial", 1)
	})
}

func mustCommit(t *testing.T, s *Store, providerID int, req CommitRequest) *CommitResult {
	t.Helper()
	result, err := s.Commit(context.Background(), providerID, req)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	return result
}

func requireState(t *testing.T, s *Store, namespace, stateID, blob string, revision int64) {
	t.Helper()
	state, err := s.Load(context.Background(), 1, StateKey{Namespace: namespace, StateID: stateID})
	if err != nil || string(state.StateBlob) != blob || state.Revision != revision {
		t.Fatalf("state %s/%s: %+v %v; want %q at revision %d", namespace, stateID, state, err, blob, revision)
	}
}

func newStoreTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("CRYPTO_PROVIDER_TEST_DSN")
	if dsn == "" {
		t.Skip("set CRYPTO_PROVIDER_TEST_DSN to run PostgreSQL transaction tests")
	}
	admin, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	schema := "crypto_store_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(`CREATE SCHEMA ` + pq.QuoteIdentifier(schema)); err != nil {
		admin.Close()
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(`DROP SCHEMA ` + pq.QuoteIdentifier(schema) + ` CASCADE`); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
		admin.Close()
	})
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Scheme == "" {
		dsn += " search_path=" + schema
	} else {
		query := parsed.Query()
		query.Set("search_path", schema)
		parsed.RawQuery = query.Encode()
		dsn = parsed.String()
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect to isolated schema: %v", err)
	}
	db.SetMaxOpenConns(8)
	db.SetConnMaxLifetime(time.Minute)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE consuming_container(id integer PRIMARY KEY);
		CREATE TABLE payloadtype(id integer PRIMARY KEY);
		CREATE TABLE operation(id integer PRIMARY KEY);
		CREATE TABLE buildparameterinstance(id integer PRIMARY KEY);
		CREATE TABLE c2profileparametersinstance(id integer PRIMARY KEY);
		CREATE TABLE staginginfo(id integer PRIMARY KEY);
		CREATE TABLE callback(id integer PRIMARY KEY);
		INSERT INTO consuming_container(id) VALUES (1),(2);`)
	if err != nil {
		t.Fatalf("create migration prerequisites: %v", err)
	}
	migration, err := os.ReadFile("../../database/migrations/003003029_3.3.29.sql")
	if err != nil {
		t.Fatalf("read crypto provider migration: %v", err)
	}
	up := strings.SplitN(string(migration), "-- +migrate Down", 2)[0]
	up = strings.ReplaceAll(up, "public.", pq.QuoteIdentifier(schema)+".")
	if _, err := db.Exec(up); err != nil {
		t.Fatalf("apply crypto provider migration: %v", err)
	}
	return db
}
