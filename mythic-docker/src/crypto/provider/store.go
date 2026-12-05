package provider

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// Store persists opaque state and immutable operation results. Its callers must
// resolve providerID from authenticated container identity before calling it.
// It never interprets native checkpoints or writes their contents to logs.
type Store struct {
	db *sqlx.DB
}

func NewStore(db *sqlx.DB) *Store { return &Store{db: db} }

const (
	StorageLoad      = "load"
	StorageCommit    = "commit"
	StorageGetResult = "get_result"
)

// Handle decodes one storage method's input and runs it. Unknown input fields
// are rejected, so a misspelled expectation cannot turn into a blind write.
func (s *Store) Handle(ctx context.Context, providerID int, method string, input json.RawMessage) (interface{}, error) {
	decode := func(target interface{}) error {
		decoder := json.NewDecoder(bytes.NewReader(input))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(target); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
		if decoder.More() {
			return ErrInvalidInput
		}
		return nil
	}
	switch method {
	case StorageLoad:
		var req StateKey
		if err := decode(&req); err != nil {
			return nil, err
		}
		state, err := s.Load(ctx, providerID, req)
		if err != nil {
			return nil, err
		}
		return state, nil
	case StorageCommit:
		var req CommitRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		result, err := s.Commit(ctx, providerID, req)
		if err != nil {
			return nil, err
		}
		return result, nil
	case StorageGetResult:
		var req LookupResultRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		result, err := s.LookupResult(ctx, providerID, req)
		if err != nil {
			return nil, err
		}
		return result, nil
	}
	return nil, ErrInvalidInput
}

const stateColumns = `namespace, state_id, state_blob, provider_json, revision, updated_at`

func (s *Store) Load(ctx context.Context, providerID int, key StateKey) (*StoredState, error) {
	if providerID <= 0 || key.Validate() != nil {
		return nil, ErrInvalidInput
	}
	var state StoredState
	err := s.db.GetContext(ctx, &state, `SELECT `+stateColumns+` FROM crypto_provider_state
		WHERE provider_id=$1 AND namespace=$2 AND state_id=$3`, providerID, key.Namespace, key.StateID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load crypto provider state: %w", err)
	}
	return &state, nil
}

// Commit applies one atomic multi-row change. Within a single transaction it
// returns a saved result for a repeated request, otherwise checks every
// expectation, applies the writes and records the result. A failed expectation,
// conflict or error changes nothing. JSONB may normalize JSON formatting;
// opaque bytes inside state_blob and JSON string values are preserved. The
// first reply uses the stored result JSON, as later replays do.
func (s *Store) Commit(ctx context.Context, providerID int, req CommitRequest) (*CommitResult, error) {
	if providerID <= 0 {
		return nil, ErrInvalidInput
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	// Read committed is set explicitly, whatever the deployment's default: each
	// statement after the locks below must see rows committed by the previous
	// holder. Under a snapshot isolation level the transaction's view would be
	// fixed before it waited for a lock.
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("begin crypto provider commit: %w", err)
	}
	defer tx.Rollback()
	// Row locks cannot protect a row that does not exist yet, so every named
	// row takes a transaction-scoped advisory lock instead. Commits that share
	// any row run one after another, including two that both expect the same
	// row to be absent. Sorted order prevents deadlock; a hash collision only
	// serializes unrelated commits. Each later statement runs after the locks
	// are held and so reads the latest committed rows.
	for _, stateID := range commitRows(req) {
		key := "crypto_provider_state " + strconv.Itoa(providerID) + " " + req.Namespace + " " + stateID
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
			return nil, fmt.Errorf("lock crypto provider state: %w", err)
		}
	}
	if req.Result != nil {
		prior, err := lookupResult(ctx, tx, providerID, LookupResultRequest{
			StateKey:  StateKey{Namespace: req.Namespace, StateID: req.Result.StateID},
			RequestID: req.Result.RequestID, InputDigest: req.Result.InputDigest,
		})
		if err == nil {
			return &CommitResult{Revisions: []RowRevision{}, Result: prior.Result, Cached: true}, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	if len(req.Expect) > 0 {
		names := make([]string, len(req.Expect))
		for i, e := range req.Expect {
			names[i] = e.StateID
		}
		var rows []struct {
			StateID  string `db:"state_id"`
			Revision int64  `db:"revision"`
		}
		if err := tx.SelectContext(ctx, &rows, `SELECT state_id, revision FROM crypto_provider_state
			WHERE provider_id=$1 AND namespace=$2 AND state_id=ANY($3)`, providerID, req.Namespace, pq.Array(names)); err != nil {
			return nil, fmt.Errorf("check crypto provider expectations: %w", err)
		}
		current := make(map[string]int64, len(rows))
		for _, row := range rows {
			current[row.StateID] = row.Revision
		}
		for _, e := range req.Expect {
			revision, present := current[e.StateID]
			if e.Absent == present || present && revision != e.Revision {
				return nil, &PreconditionError{StateID: e.StateID}
			}
		}
	}
	committed := &CommitResult{Revisions: make([]RowRevision, 0, len(req.Writes))}
	for _, w := range req.Writes {
		providerJSON, err := NormalizeProviderJSON(w.StateBlob, w.ProviderJSON)
		if err != nil {
			return nil, err
		}
		var revision int64
		err = tx.GetContext(ctx, &revision, `INSERT INTO crypto_provider_state
			(provider_id, namespace, state_id, state_blob, provider_json, revision)
			VALUES ($1,$2,$3,$4,$5::jsonb,1)
			ON CONFLICT (provider_id, namespace, state_id) DO UPDATE SET
				state_blob=EXCLUDED.state_blob, provider_json=EXCLUDED.provider_json,
				revision=crypto_provider_state.revision+1, updated_at=clock_timestamp()
			RETURNING revision`,
			providerID, req.Namespace, w.StateID, nonNilBytes(w.StateBlob), string(providerJSON))
		if err != nil {
			return nil, fmt.Errorf("write crypto provider state: %w", err)
		}
		committed.Revisions = append(committed.Revisions, RowRevision{StateID: w.StateID, Revision: revision})
	}
	if req.Result != nil {
		err = tx.GetContext(ctx, &committed.Result, `INSERT INTO crypto_provider_result
			(provider_id, namespace, state_id, request_id, input_digest, result, revision)
			SELECT provider_id, namespace, state_id, $4, $5, $6::jsonb, revision FROM crypto_provider_state
			WHERE provider_id=$1 AND namespace=$2 AND state_id=$3 RETURNING result`,
			providerID, req.Namespace, req.Result.StateID, req.Result.RequestID, req.Result.InputDigest, string(req.Result.Result))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &PreconditionError{StateID: req.Result.StateID}
		}
		if err != nil {
			return nil, fmt.Errorf("record crypto provider result: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		// The caller must resolve an ambiguous acknowledgement by LookupResult,
		// never by publishing a locally retained result or blindly repeating work.
		return nil, fmt.Errorf("commit crypto provider state: %w", err)
	}
	return committed, nil
}

// commitRows returns the distinct state IDs a commit names, sorted.
func commitRows(req CommitRequest) []string {
	seen := make(map[string]struct{})
	for _, e := range req.Expect {
		seen[e.StateID] = struct{}{}
	}
	for _, w := range req.Writes {
		seen[w.StateID] = struct{}{}
	}
	if req.Result != nil {
		seen[req.Result.StateID] = struct{}{}
	}
	rows := make([]string, 0, len(seen))
	for stateID := range seen {
		rows = append(rows, stateID)
	}
	sort.Strings(rows)
	return rows
}

func (s *Store) LookupResult(ctx context.Context, providerID int, req LookupResultRequest) (*OperationResult, error) {
	if providerID <= 0 || req.Validate() != nil {
		return nil, ErrInvalidInput
	}
	return lookupResult(ctx, s.db, providerID, req)
}

func lookupResult(ctx context.Context, db sqlx.QueryerContext, providerID int, req LookupResultRequest) (*OperationResult, error) {
	var result OperationResult
	err := sqlx.GetContext(ctx, db, &result, `SELECT namespace, state_id, request_id, input_digest, result, revision, created_at
		FROM crypto_provider_result WHERE provider_id=$1 AND namespace=$2 AND state_id=$3 AND request_id=$4`,
		providerID, req.Namespace, req.StateID, req.RequestID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load crypto provider result: %w", err)
	}
	if result.InputDigest != req.InputDigest {
		return nil, ErrRequestConflict
	}
	return &result, nil
}

func nonNilBytes(value []byte) []byte {
	if value == nil {
		return []byte{}
	}
	return value
}
