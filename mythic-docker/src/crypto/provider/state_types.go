package provider

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidInput       = errors.New("invalid crypto provider state request")
	ErrNotFound           = errors.New("crypto provider state or result not found")
	ErrPreconditionFailed = errors.New("crypto provider state does not match the commit's expectation")
	ErrRequestConflict    = errors.New("crypto provider request ID has a different input digest")
)

// PreconditionError names the row whose expectation failed. errors.Is matches
// it to ErrPreconditionFailed.
type PreconditionError struct {
	StateID string
}

func (e *PreconditionError) Error() string {
	return fmt.Sprintf("crypto provider state %q does not match the commit's expectation", e.StateID)
}

func (e *PreconditionError) Is(target error) bool { return target == ErrPreconditionFailed }

const (
	MaxNamespaceBytes    = 128
	MaxStateIDBytes      = 256
	MaxRequestIDBytes    = 128
	MaxStateBlobBytes    = 16 << 20
	MaxProviderJSONBytes = 1 << 20
	// Results include base64-encoded message bytes and the provider reply JSON.
	MaxResultBytes = 64 << 20
	// MaxCommitRows bounds the distinct state IDs one commit names across its
	// expectations, writes and result.
	MaxCommitRows = 64
	// MaxCommitWriteBytes bounds the decoded state_blob and provider_json bytes
	// of all writes in one commit. The result has its own MaxResultBytes limit.
	MaxCommitWriteBytes = 32 << 20
)

// StateKey identifies one provider-owned state object. The authenticated provider
// ID is always a separate method argument, never supplied by this object.
type StateKey struct {
	Namespace string `json:"namespace" db:"namespace"`
	StateID   string `json:"state_id" db:"state_id"`
}

// StoredState is one row as load returns it. Revision is 1 after the row's
// first write and increases by one with each later write.
type StoredState struct {
	StateKey
	StateBlob    []byte          `json:"state_blob" db:"state_blob"`
	ProviderJSON json.RawMessage `json:"provider_json" db:"provider_json"`
	Revision     int64           `json:"revision" db:"revision"`
	UpdatedAt    time.Time       `json:"updated_at" db:"updated_at"`
}

// Expectation is a condition on one row that must hold when a commit applies:
// either the row is at Revision, or it is Absent. Exactly one is set.
type Expectation struct {
	StateID  string `json:"state_id"`
	Revision int64  `json:"revision,omitempty"`
	Absent   bool   `json:"absent,omitempty"`
}

// StateWrite replaces a row's contents, creating the row if it is absent. An
// omitted ProviderJSON stores {}.
type StateWrite struct {
	StateID      string          `json:"state_id"`
	StateBlob    []byte          `json:"state_blob"`
	ProviderJSON json.RawMessage `json:"provider_json,omitempty"`
}

// ResultRecord is an immutable operation result saved against one row. The row
// must exist once the commit's writes are applied.
type ResultRecord struct {
	StateID     string          `json:"state_id"`
	RequestID   string          `json:"request_id"`
	InputDigest string          `json:"input_digest"`
	Result      json.RawMessage `json:"result"`
}

// CommitRequest applies its writes and records its result in one transaction,
// only if every expectation holds. All rows are in Namespace.
type CommitRequest struct {
	Namespace string        `json:"namespace"`
	Expect    []Expectation `json:"expect"`
	Writes    []StateWrite  `json:"writes"`
	Result    *ResultRecord `json:"result,omitempty"`
}

type RowRevision struct {
	StateID  string `json:"state_id"`
	Revision int64  `json:"revision"`
}

// CommitResult lists the new revision of each written row in request order.
// When Cached is true the commit changed nothing: Result is the result saved
// earlier for the same request ID and digest, and Revisions is empty.
type CommitResult struct {
	Revisions []RowRevision   `json:"revisions"`
	Result    json.RawMessage `json:"result,omitempty"`
	Cached    bool            `json:"cached"`
}

type LookupResultRequest struct {
	StateKey
	RequestID   string `json:"request_id"`
	InputDigest string `json:"input_digest"`
}

type OperationResult struct {
	StateKey
	RequestID   string          `json:"request_id" db:"request_id"`
	InputDigest string          `json:"input_digest" db:"input_digest"`
	Result      json.RawMessage `json:"result" db:"result"`
	Revision    int64           `json:"revision" db:"revision"`
	CreatedAt   time.Time       `json:"created_at" db:"created_at"`
}

// StorageFailure is the error object of a failed storage response. StateID is
// set for precondition_failed.
type StorageFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	StateID string `json:"state_id,omitempty"`
}

func (f *StorageFailure) Error() string { return f.Code + ": " + f.Message }

// NewStorageFailure maps a storage error to its wire code.
func NewStorageFailure(err error) *StorageFailure {
	failure := &StorageFailure{Code: "internal_error", Message: "crypto provider storage unavailable"}
	for _, entry := range []struct {
		cause error
		code  string
	}{
		{ErrInvalidInput, "invalid_input"}, {ErrNotFound, "not_found"},
		{ErrPreconditionFailed, "precondition_failed"}, {ErrRequestConflict, "request_conflict"},
	} {
		if errors.Is(err, entry.cause) {
			failure.Code, failure.Message = entry.code, entry.cause.Error()
			break
		}
	}
	var precondition *PreconditionError
	if errors.As(err, &precondition) {
		failure.Message, failure.StateID = precondition.Error(), precondition.StateID
	}
	var syntax *json.SyntaxError
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typeError) {
		failure.Code, failure.Message = "invalid_input", "invalid crypto provider storage input"
	}
	return failure
}

func (k StateKey) Validate() error {
	if !validIdentifier(k.Namespace, MaxNamespaceBytes) || !validIdentifier(k.StateID, MaxStateIDBytes) {
		return ErrInvalidInput
	}
	return nil
}

func (r LookupResultRequest) Validate() error {
	if err := r.StateKey.Validate(); err != nil {
		return err
	}
	if !validIdentifier(r.RequestID, MaxRequestIDBytes) || !validDigest(r.InputDigest) {
		return ErrInvalidInput
	}
	return nil
}

// Validate checks every rule and limit that does not need the database.
func (r CommitRequest) Validate() error {
	if !validIdentifier(r.Namespace, MaxNamespaceBytes) || len(r.Writes) == 0 && r.Result == nil {
		return ErrInvalidInput
	}
	rows := make(map[string]struct{})
	name := func(stateID string) error {
		if !validIdentifier(stateID, MaxStateIDBytes) {
			return ErrInvalidInput
		}
		rows[stateID] = struct{}{}
		if len(rows) > MaxCommitRows {
			return ErrInvalidInput
		}
		return nil
	}
	expected := make(map[string]struct{}, len(r.Expect))
	for _, e := range r.Expect {
		if err := name(e.StateID); err != nil {
			return err
		}
		if _, duplicate := expected[e.StateID]; duplicate || e.Absent == (e.Revision != 0) || e.Revision < 0 {
			return ErrInvalidInput
		}
		expected[e.StateID] = struct{}{}
	}
	written := make(map[string]struct{}, len(r.Writes))
	total := 0
	for _, w := range r.Writes {
		if err := name(w.StateID); err != nil {
			return err
		}
		if _, duplicate := written[w.StateID]; duplicate {
			return ErrInvalidInput
		}
		written[w.StateID] = struct{}{}
		if _, err := NormalizeProviderJSON(w.StateBlob, w.ProviderJSON); err != nil {
			return err
		}
		total += len(w.StateBlob) + len(w.ProviderJSON)
		if total > MaxCommitWriteBytes {
			return ErrInvalidInput
		}
	}
	if r.Result != nil {
		if err := name(r.Result.StateID); err != nil {
			return err
		}
		lookup := LookupResultRequest{StateKey: StateKey{Namespace: r.Namespace, StateID: r.Result.StateID}, RequestID: r.Result.RequestID, InputDigest: r.Result.InputDigest}
		if err := lookup.Validate(); err != nil {
			return err
		}
		if len(r.Result.Result) == 0 || len(r.Result.Result) > MaxResultBytes || !json.Valid(r.Result.Result) {
			return ErrInvalidInput
		}
	}
	return nil
}

// NormalizeProviderJSON checks one row's limits and returns its provider JSON,
// with {} for an omitted value.
func NormalizeProviderJSON(blob []byte, providerJSON json.RawMessage) (json.RawMessage, error) {
	if len(blob) > MaxStateBlobBytes || len(providerJSON) > MaxProviderJSONBytes {
		return nil, ErrInvalidInput
	}
	if len(providerJSON) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(providerJSON) || strings.TrimSpace(string(providerJSON))[0] != '{' {
		return nil, ErrInvalidInput
	}
	return providerJSON, nil
}

func validIdentifier(value string, limit int) bool {
	if value == "" || len(value) > limit {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._:/-", c)) {
			return false
		}
	}
	return true
}

func validDigest(digest string) bool {
	if len(digest) != 64 || digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}
