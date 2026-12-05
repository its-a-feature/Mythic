// This executable is an interoperability fixture, not a cryptographic provider.
// It uses only the standard library and a reversible byte prefix to exercise
// lifecycle, opaque byte round trips, JSON encoding, result replay, and the
// storage RPC. Its single argument selects one of three storage layouts:
//
//	stateless  no cryptographic state; results are saved against one anchor row
//	snapshot   one row per operation holding every profile and session
//	rows       one row per profile and one row per session
//
// Lines on stdin are {"request": ...} or {"storage": <storage response>}; lines
// on stdout are {"response": ...} or {"storage": <storage request>}. After
// writing a storage request the fixture reads exactly one storage response.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type request struct {
	APIVersion       int             `json:"api_version"`
	RequestID        string          `json:"request_id"`
	OperationScopeID int             `json:"operation_scope_id"`
	Method           string          `json:"method"`
	Scheme           string          `json:"scheme,omitempty"`
	ProfileRef       string          `json:"profile_ref,omitempty"`
	SessionRef       string          `json:"session_ref,omitempty"`
	Namespace        string          `json:"namespace,omitempty"`
	StateID          string          `json:"state_id,omitempty"`
	PayloadUUID      string          `json:"payload_uuid,omitempty"`
	NextUUID         string          `json:"next_uuid,omitempty"`
	Message          []byte          `json:"message,omitempty"`
	ProviderJSON     json.RawMessage `json:"provider_json,omitempty"`
	AuthContext      string          `json:"auth_context,omitempty"`
}

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Outcome string `json:"outcome,omitempty"`
}

type response struct {
	APIVersion       int             `json:"api_version"`
	RequestID        string          `json:"request_id"`
	OperationScopeID int             `json:"operation_scope_id"`
	Success          bool            `json:"success"`
	Error            *failure        `json:"error,omitempty"`
	ProfileRef       string          `json:"profile_ref,omitempty"`
	SessionRef       string          `json:"session_ref,omitempty"`
	Namespace        string          `json:"namespace,omitempty"`
	StateID          string          `json:"state_id,omitempty"`
	Message          []byte          `json:"message,omitempty"`
	AgentConfig      []byte          `json:"agent_config,omitempty"`
	ProviderJSON     json.RawMessage `json:"provider_json,omitempty"`
	AuthContext      string          `json:"auth_context,omitempty"`
}

// Storage wire types, as described by schema.json.
type storageRequest struct {
	APIVersion   int             `json:"api_version"`
	RequestID    string          `json:"request_id"`
	ProviderName string          `json:"provider_name"`
	Method       string          `json:"method"`
	Input        json.RawMessage `json:"input"`
}

type storageFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	StateID string `json:"state_id,omitempty"`
}

func (f *storageFailure) Error() string { return f.Code + ": " + f.Message }

type storageResponse struct {
	APIVersion   int             `json:"api_version"`
	RequestID    string          `json:"request_id"`
	ProviderName string          `json:"provider_name"`
	Success      bool            `json:"success"`
	Result       json.RawMessage `json:"result,omitempty"`
	Error        *storageFailure `json:"error,omitempty"`
}

type stateKey struct {
	Namespace string `json:"namespace"`
	StateID   string `json:"state_id"`
}

type storedState struct {
	StateBlob []byte `json:"state_blob"`
	Revision  int64  `json:"revision"`
}

type expectation struct {
	StateID  string `json:"state_id"`
	Revision int64  `json:"revision,omitempty"`
	Absent   bool   `json:"absent,omitempty"`
}

type stateWrite struct {
	StateID   string `json:"state_id"`
	StateBlob []byte `json:"state_blob"`
}

type resultRecord struct {
	StateID     string          `json:"state_id"`
	RequestID   string          `json:"request_id"`
	InputDigest string          `json:"input_digest"`
	Result      json.RawMessage `json:"result"`
}

type commitRequest struct {
	Namespace string        `json:"namespace"`
	Expect    []expectation `json:"expect"`
	Writes    []stateWrite  `json:"writes"`
	Result    *resultRecord `json:"result,omitempty"`
}

type envelope struct {
	Request  *request         `json:"request,omitempty"`
	Response *response        `json:"response,omitempty"`
	Storage  *json.RawMessage `json:"storage,omitempty"`
}

const (
	providerName = "fixture"
	namespace    = "fixture"
)

var prefix = []byte{0xf0, 0, 0x80, ':'}

type worker struct {
	mode   string
	input  *json.Decoder
	output *json.Encoder
}

func main() {
	if len(os.Args) != 2 || !strings.Contains(" stateless snapshot rows ", " "+os.Args[1]+" ") {
		fmt.Fprintln(os.Stderr, "usage: fake_provider stateless|snapshot|rows")
		os.Exit(2)
	}
	w := worker{mode: os.Args[1], input: json.NewDecoder(os.Stdin), output: json.NewEncoder(os.Stdout)}
	if err := w.run(); err != nil {
		fmt.Fprintln(os.Stderr, "fake provider rejected input:", err)
		os.Exit(1)
	}
}

func (w *worker) run() error {
	for {
		var in envelope
		if err := w.input.Decode(&in); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if in.Request == nil {
			return errors.New("expected a provider request")
		}
		reply, err := w.call(*in.Request)
		if err != nil {
			return err
		}
		reply.AuthContext = in.Request.AuthContext
		if err := w.output.Encode(envelope{Response: &reply}); err != nil {
			return err
		}
	}
}

// storage sends one storage request and decodes its result. A failed storage
// response is returned as *storageFailure; transport problems end the process.
func (w *worker) storage(method string, input, output any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	id[6], id[8] = id[6]&0x0f|0x40, id[8]&0x3f|0x80
	h := hex.EncodeToString(id)
	req := storageRequest{APIVersion: 1, RequestID: h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], ProviderName: providerName, Method: method, Input: raw}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	message := json.RawMessage(body)
	if err := w.output.Encode(envelope{Storage: &message}); err != nil {
		return err
	}
	var in envelope
	if err := w.input.Decode(&in); err != nil || in.Storage == nil {
		return fmt.Errorf("expected a storage response: %v", err)
	}
	var reply storageResponse
	if err := json.Unmarshal(*in.Storage, &reply); err != nil {
		return err
	}
	if reply.APIVersion != 1 || reply.RequestID != req.RequestID || reply.ProviderName != providerName {
		return errors.New("mismatched storage response")
	}
	if !reply.Success {
		if reply.Error == nil {
			return errors.New("storage failure without error")
		}
		return reply.Error
	}
	if output == nil {
		return nil
	}
	return json.Unmarshal(reply.Result, output)
}

func failureCode(err error) string {
	var f *storageFailure
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

// load returns a row's blob and revision, or revision 0 for an absent row.
func (w *worker) load(stateID string) ([]byte, int64, error) {
	var state storedState
	err := w.storage("load", stateKey{Namespace: namespace, StateID: stateID}, &state)
	if failureCode(err) == "not_found" {
		return nil, 0, nil
	}
	return state.StateBlob, state.Revision, err
}

func expect(stateID string, revision int64) expectation {
	if revision == 0 {
		return expectation{StateID: stateID, Absent: true}
	}
	return expectation{StateID: stateID, Revision: revision}
}

type session struct {
	Profile  string `json:"profile,omitempty"`
	Sent     uint64 `json:"sent"`
	Received uint64 `json:"received"`
}

type snapshot struct {
	Profiles map[string]bool     `json:"profiles"`
	Sessions map[string]*session `json:"sessions"`
}

func digest(req request) string {
	req.AuthContext = ""
	encoded, _ := json.Marshal(req)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func (w *worker) call(req request) (response, error) {
	reply := response{APIVersion: 1, RequestID: req.RequestID, OperationScopeID: req.OperationScopeID, Success: true}
	fail := func(code string) (response, error) {
		reply = response{APIVersion: 1, RequestID: req.RequestID, OperationScopeID: req.OperationScopeID}
		reply.Error = &failure{Code: code, Message: "fixture operation failed", Outcome: "rejected"}
		return reply, nil
	}
	op := fmt.Sprintf("op/%d", req.OperationScopeID)
	// Each layout saves results against a row that exists before the request:
	// the anchor, the operation snapshot, or the profile or session row.
	var resultRow string
	switch {
	case w.mode == "stateless":
		resultRow = op + "/anchor"
	case w.mode == "snapshot":
		resultRow = op + "/snapshot"
	case req.Method == "prepare_profile":
		resultRow = op + "/profile/profile-" + req.RequestID
	case req.Method == "begin_session":
		resultRow = op + "/profile/" + req.ProfileRef
	default:
		resultRow = op + "/session/" + req.SessionRef
		if req.StateID != resultRow {
			return fail("session_unavailable")
		}
	}
	key := digest(req)
	var saved struct {
		Result json.RawMessage `json:"result"`
	}
	err := w.storage("get_result", map[string]string{"namespace": namespace, "state_id": resultRow, "request_id": req.RequestID, "input_digest": key}, &saved)
	switch failureCode(err) {
	case "":
		if err != nil {
			return reply, err
		}
		var previous response
		if err := json.Unmarshal(saved.Result, &previous); err != nil {
			return reply, err
		}
		previous.RequestID = req.RequestID
		return previous, nil
	case "request_conflict":
		return fail("operation_conflict")
	case "not_found":
	default:
		return reply, err
	}
	// A failed expectation means another writer changed a row this request
	// read. The request has had no effect, so it starts again from a fresh load.
	for range 5 {
		commit, rejected, err := w.plan(req, op, &reply)
		if err != nil {
			return reply, err
		}
		if rejected != "" {
			return fail(rejected)
		}
		encoded, _ := json.Marshal(reply)
		commit.Namespace = namespace
		commit.Result = &resultRecord{StateID: resultRow, RequestID: req.RequestID, InputDigest: key, Result: encoded}
		var committed struct {
			Result json.RawMessage `json:"result"`
		}
		err = w.storage("commit", commit, &committed)
		if failureCode(err) == "precondition_failed" {
			reply = response{APIVersion: 1, RequestID: req.RequestID, OperationScopeID: req.OperationScopeID, Success: true}
			continue
		}
		if failureCode(err) == "request_conflict" {
			return fail("operation_conflict")
		}
		if err != nil {
			return reply, err
		}
		var stored response
		if err := json.Unmarshal(committed.Result, &stored); err != nil {
			return reply, err
		}
		stored.RequestID = req.RequestID
		return stored, nil
	}
	return reply, errors.New("storage expectations kept failing")
}

// plan performs the request against freshly loaded rows. It fills in the reply
// and returns the commit that makes the request durable, or a rejection code
// for a request that changes nothing.
func (w *worker) plan(req request, op string, reply *response) (commitRequest, string, error) {
	commit := commitRequest{Expect: []expectation{}, Writes: []stateWrite{}}
	switch w.mode {
	case "stateless":
		anchor := op + "/anchor"
		_, revision, err := w.load(anchor)
		if err != nil {
			return commit, "", err
		}
		if revision == 0 {
			if req.Method != "prepare_profile" {
				return commit, "session_unavailable", nil
			}
			commit.Expect = append(commit.Expect, expect(anchor, 0))
			commit.Writes = append(commit.Writes, stateWrite{StateID: anchor, StateBlob: []byte{}})
		}
		rejected := statelessStep(req, anchor, reply)
		return commit, rejected, nil
	case "snapshot":
		row := op + "/snapshot"
		blob, revision, err := w.load(row)
		if err != nil {
			return commit, "", err
		}
		state := snapshot{Profiles: map[string]bool{}, Sessions: map[string]*session{}}
		if revision != 0 {
			if err := json.Unmarshal(blob, &state); err != nil {
				return commit, "", err
			}
		}
		var s *session
		switch req.Method {
		case "begin_session":
			if !state.Profiles[req.ProfileRef] {
				return commit, "profile_unavailable", nil
			}
		case "open", "seal":
			if s = state.Sessions[req.SessionRef]; s == nil || req.StateID != row {
				return commit, "session_unavailable", nil
			}
		}
		rejected := statefulStep(req, s, reply)
		if rejected != "" {
			return commit, rejected, nil
		}
		switch req.Method {
		case "prepare_profile":
			state.Profiles[reply.ProfileRef] = true
		case "begin_session":
			state.Sessions[reply.SessionRef] = &session{Profile: req.ProfileRef}
			reply.StateID = row
		}
		blob, _ = json.Marshal(state)
		commit.Expect = append(commit.Expect, expect(row, revision))
		commit.Writes = append(commit.Writes, stateWrite{StateID: row, StateBlob: blob})
		return commit, "", nil
	default: // rows
		switch req.Method {
		case "prepare_profile":
			statefulStep(req, nil, reply)
			row := op + "/profile/" + reply.ProfileRef
			commit.Expect = append(commit.Expect, expect(row, 0))
			commit.Writes = append(commit.Writes, stateWrite{StateID: row, StateBlob: []byte("{}")})
		case "begin_session":
			profileRow := op + "/profile/" + req.ProfileRef
			_, revision, err := w.load(profileRow)
			if err != nil {
				return commit, "", err
			}
			if revision == 0 {
				return commit, "profile_unavailable", nil
			}
			if rejected := statefulStep(req, nil, reply); rejected != "" {
				return commit, rejected, nil
			}
			row := op + "/session/" + reply.SessionRef
			reply.StateID = row
			blob, _ := json.Marshal(session{Profile: req.ProfileRef})
			// The profile row is only read: the expectation keeps a session from
			// being created against a profile that changed in the meantime.
			commit.Expect = append(commit.Expect, expect(profileRow, revision), expect(row, 0))
			commit.Writes = append(commit.Writes, stateWrite{StateID: row, StateBlob: blob})
		default:
			blob, revision, err := w.load(req.StateID)
			if err != nil {
				return commit, "", err
			}
			if revision == 0 {
				return commit, "session_unavailable", nil
			}
			var s session
			if err := json.Unmarshal(blob, &s); err != nil {
				return commit, "", err
			}
			if rejected := statefulStep(req, &s, reply); rejected != "" {
				return commit, rejected, nil
			}
			blob, _ = json.Marshal(s)
			commit.Expect = append(commit.Expect, expect(req.StateID, revision))
			commit.Writes = append(commit.Writes, stateWrite{StateID: req.StateID, StateBlob: blob})
		}
		return commit, "", nil
	}
}

func newProfile(req request, reply *response) string {
	if req.Scheme != "fixture" {
		return "unsupported_scheme"
	}
	reply.ProfileRef = "profile-" + req.RequestID
	reply.AgentConfig = []byte{0, 255, 128, '{'}
	reply.ProviderJSON = json.RawMessage(`{"extension":{"fixture":true}}`)
	return ""
}

func newSession(req request, reply *response) string {
	if len(req.Message) == 0 {
		return "profile_unavailable"
	}
	reply.ProfileRef = req.ProfileRef
	reply.SessionRef = "session-" + req.RequestID
	reply.Namespace = namespace
	reply.Message = append([]byte("established:"), req.Message...)
	return ""
}

// statelessStep seals by adding a prefix. It keeps no counters, so it cannot
// recognize a replayed message.
func statelessStep(req request, anchor string, reply *response) string {
	switch req.Method {
	case "prepare_profile":
		return newProfile(req, reply)
	case "begin_session":
		if !strings.HasPrefix(req.ProfileRef, "profile-") {
			return "profile_unavailable"
		}
		if rejected := newSession(req, reply); rejected != "" {
			return rejected
		}
		reply.StateID = anchor
		return ""
	}
	if req.StateID != anchor || !strings.HasPrefix(req.SessionRef, "session-") {
		return "session_unavailable"
	}
	reply.SessionRef, reply.Namespace, reply.StateID = req.SessionRef, req.Namespace, req.StateID
	if req.Method == "seal" {
		reply.Message = append(append([]byte(nil), prefix...), req.Message...)
	} else if bytes.HasPrefix(req.Message, prefix) {
		reply.Message = append([]byte(nil), req.Message[len(prefix):]...)
	} else {
		return "authentication_failed"
	}
	return ""
}

// statefulStep numbers each sealed message and refuses to open a number that
// is not newer than the last one opened, so a replay is rejected.
func statefulStep(req request, s *session, reply *response) string {
	switch req.Method {
	case "prepare_profile":
		return newProfile(req, reply)
	case "begin_session":
		return newSession(req, reply)
	}
	reply.SessionRef, reply.Namespace, reply.StateID = req.SessionRef, req.Namespace, req.StateID
	if req.Method == "seal" {
		s.Sent++
		reply.Message = binary.BigEndian.AppendUint64(append([]byte(nil), prefix...), s.Sent)
		reply.Message = append(reply.Message, req.Message...)
		return ""
	}
	if len(req.Message) < len(prefix)+8 || !bytes.HasPrefix(req.Message, prefix) {
		return "authentication_failed"
	}
	number := binary.BigEndian.Uint64(req.Message[len(prefix):])
	if number <= s.Received {
		return "replayed_message"
	}
	s.Received = number
	reply.Message = append([]byte(nil), req.Message[len(prefix)+8:]...)
	return ""
}
