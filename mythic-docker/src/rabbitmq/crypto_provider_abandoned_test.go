package rabbitmq

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/jmoiron/sqlx"
)

type recordedCryptoProviderWarning struct {
	message, source string
	operationID     int
}

func recordCryptoProviderWarnings(t *testing.T) func() []recordedCryptoProviderWarning {
	t.Helper()
	var mu sync.Mutex
	var warnings []recordedCryptoProviderWarning
	previous := sendCryptoProviderWarning
	sendCryptoProviderWarning = func(message string, operationID int, source string) {
		mu.Lock()
		defer mu.Unlock()
		warnings = append(warnings, recordedCryptoProviderWarning{message, source, operationID})
	}
	t.Cleanup(func() { sendCryptoProviderWarning = previous })
	return func() []recordedCryptoProviderWarning {
		mu.Lock()
		defer mu.Unlock()
		return append([]recordedCryptoProviderWarning(nil), warnings...)
	}
}

func callbackProviderRoute(t *testing.T) (*sqlx.DB, *cachedUUIDInfo) {
	t.Helper()
	db, info := establishmentProviderTestDB(t, 36)
	info.UUID, info.UUIDType = uuid.NewString(), UUIDTYPECALLBACK
	info.CallbackID, info.CallbackDisplayID = 42, 7
	info.CryptoProvider.SessionRef, info.CryptoProvider.Namespace = "native-session", "test-namespace"
	return db, info
}

// claimWithoutResponse records the state a dispatch leaves when it never saves
// its response: Mythic restarted mid-dispatch, or the save failed.
func claimWithoutResponse(t *testing.T, db *sqlx.DB, info *cachedUUIDInfo, body []byte, age string, released bool) cryptoProviderExchange {
	t.Helper()
	exchange, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO crypto_provider_exchange(binding_id,route_uuid,input_digest,request_id,next_uuid,created_at,released_at)
		VALUES($1,$2,$3,$4,$5,now()-$6::interval,CASE WHEN $7 THEN now() END)`,
		exchange.BindingID, exchange.RouteUUID, exchange.InputDigest, exchange.RequestID, exchange.NextUUID, age, released); err != nil {
		t.Fatal(err)
	}
	return exchange
}

// replacementSealProvider seals only the replacement reply and records what it
// was asked to seal.
func replacementSealProvider(t *testing.T, exchange cryptoProviderExchange, seals *int, sealed *[]byte) {
	t.Helper()
	wantID := uuid.NewSHA1(uuid.MustParse(cryptoProviderReplacementRequestID(exchange.RequestID)), []byte("encrypt")).String()
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		if request.Method != provider.Seal {
			t.Fatalf("retry of a claimed exchange called %s", request.Method)
		}
		if request.RequestID != wantID {
			t.Fatalf("replacement sealed under %s, want its own derived request ID %s", request.RequestID, wantID)
		}
		*seals++
		*sealed = append([]byte(nil), request.Message...)
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID,
			AuthContext: request.AuthContext, Success: true, Message: append([]byte("sealed:"), request.Message...)}, nil
	}
}

func requireAbandonedReplacement(t *testing.T, db *sqlx.DB, info *cachedUUIDInfo, exchange cryptoProviderExchange, body []byte, warnings func() []recordedCryptoProviderWarning) {
	t.Helper()
	var seals int
	var plaintext []byte
	replacementSealProvider(t, exchange, &seals, &plaintext)
	auth := RabbitMQAuthContext{OperationID: info.OperationID}
	first := processCryptoProviderCallback(&AgentMessageRawInput{}, info, body, 36, auth)
	if first.Err != nil || len(first.Message) == 0 {
		t.Fatalf("identical retry of an abandoned exchange got no reply: %v", first.Err)
	}
	var reply map[string]interface{}
	if err := json.Unmarshal(plaintext, &reply); err != nil || reply["status"] != "error" || reply["error"] == "" {
		t.Fatalf("replacement is not an error reply: %s %v", plaintext, err)
	}
	if _, ok := reply["action"]; ok {
		t.Fatalf("replacement for a dispatch that never saved a response invented an action: %s", plaintext)
	}
	again := processCryptoProviderCallback(&AgentMessageRawInput{}, info, body, 36, auth)
	if again.Err != nil || !bytes.Equal(first.Message, again.Message) || seals != 1 {
		t.Fatalf("replacement is not the exchange's stable answer: err=%v seals=%d", again.Err, seals)
	}
	var row struct {
		Replaced bool `db:"replaced"`
		Answered bool `db:"answered"`
	}
	if err := db.Get(&row, `SELECT reply_replaced_at IS NOT NULL replaced,response IS NOT NULL answered FROM crypto_provider_exchange WHERE request_id=$1`, exchange.RequestID); err != nil || !row.Replaced || !row.Answered {
		t.Fatalf("replacement was not recorded: %+v %v", row, err)
	}
	found := false
	for _, warning := range warnings() {
		if warning.source == "crypto_provider_replaced_reply:"+info.UUID && warning.operationID == info.OperationID && strings.Contains(warning.message, "callback 7") {
			found = true
		}
	}
	if !found {
		t.Fatalf("replaced reply was not reported to the operation event log: %+v", warnings())
	}
}

func TestCryptoProviderExpiredClaimWithoutResponseGetsReplacement(t *testing.T) {
	db, info := callbackProviderRoute(t)
	warnings := recordCryptoProviderWarnings(t)
	body := []byte("packet whose dispatch was interrupted by a restart")
	exchange := claimWithoutResponse(t, db, info, body, "6 minutes", false)
	requireAbandonedReplacement(t, db, info, exchange, body, warnings)
}

func TestCryptoProviderReleasedClaimWithoutResponseGetsReplacementImmediately(t *testing.T) {
	db, info := callbackProviderRoute(t)
	warnings := recordCryptoProviderWarnings(t)
	body := []byte("packet whose response could not be saved")
	exchange := claimWithoutResponse(t, db, info, body, "0 seconds", true)
	requireAbandonedReplacement(t, db, info, exchange, body, warnings)
}

func TestCryptoProviderLiveClaimWithoutResponseStaysPending(t *testing.T) {
	db, info := callbackProviderRoute(t)
	recordCryptoProviderWarnings(t)
	body := []byte("packet whose owner may still be dispatching")
	exchange := claimWithoutResponse(t, db, info, body, "1 minute", false)
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		t.Fatalf("live claim reached the provider with %s", request.Method)
		return nil, nil
	}
	result := processCryptoProviderCallback(&AgentMessageRawInput{}, info, body, 36, RabbitMQAuthContext{OperationID: info.OperationID})
	if !errors.Is(result.Err, errCryptoCallbackDispatchUnresolved) || len(result.Message) != 0 {
		t.Fatalf("retry inside the lease did not return the pending error: %v", result.Err)
	}
	var replaced bool
	if err := db.Get(&replaced, `SELECT reply_replaced_at IS NOT NULL FROM crypto_provider_exchange WHERE request_id=$1`, exchange.RequestID); err != nil || replaced {
		t.Fatalf("live claim was replaced: %v %v", replaced, err)
	}
}

// A restart leaves no process dispatching the claims it interrupted, so they
// stop blocking their routes at startup instead of when their lease expires.
func TestCryptoProviderClaimLeftByPreviousProcessIsReleasedAtStartup(t *testing.T) {
	db, info := callbackProviderRoute(t)
	warnings := recordCryptoProviderWarnings(t)
	body := []byte("packet whose dispatch a restart interrupted")
	exchange := claimWithoutResponse(t, db, info, body, "1 minute", false)
	answered := claimWithoutResponse(t, db, info, []byte("packet answered before the restart"), "2 minutes", false)
	if _, err := db.Exec(`UPDATE crypto_provider_exchange SET response='sealed reply' WHERE request_id=$1`, answered.RequestID); err != nil {
		t.Fatal(err)
	}
	releaseOrphanedCryptoProviderExchanges()
	var released []string
	if err := db.Select(&released, `SELECT request_id::text FROM crypto_provider_exchange WHERE released_at IS NOT NULL`); err != nil || len(released) != 1 || released[0] != exchange.RequestID {
		t.Fatalf("startup released %v, want only the unanswered claim %s: %v", released, exchange.RequestID, err)
	}
	requireAbandonedReplacement(t, db, info, exchange, body, warnings)
}

// A check-in whose dispatch never saved a response is dispatched again on an
// identical retry, under the same open and seal request IDs, instead of being
// replaced: the callback it may have created is found again, and the agent
// gets its callback UUID.
func TestCryptoProviderAbandonedCheckinIsDispatchedAgain(t *testing.T) {
	for _, test := range []struct {
		name     string
		age      string
		released bool
	}{
		{"lease expired", "6 minutes", false},
		{"claim released", "0 seconds", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, info := callbackProviderRoute(t)
			info.UUIDType = UUIDTYPESTAGING
			body := []byte("staged check-in whose dispatch was interrupted")
			exchange := claimWithoutResponse(t, db, info, body, test.age, test.released)
			openID := uuid.NewSHA1(uuid.MustParse(exchange.RequestID), []byte("decrypt")).String()
			sealID := uuid.NewSHA1(uuid.MustParse(exchange.RequestID), []byte("encrypt")).String()
			calls := map[string]int{}
			callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
				calls[request.Method]++
				reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
				switch request.Method {
				case provider.Open:
					if request.RequestID != openID {
						t.Fatalf("check-in opened under %s, want the original open request %s", request.RequestID, openID)
					}
					reply.Message = []byte(`{"action":"checkin"}`)
				case provider.Seal:
					if request.RequestID != sealID {
						t.Fatalf("check-in reply sealed under %s, want the original seal request %s", request.RequestID, sealID)
					}
					reply.Message = append([]byte("sealed:"), request.Message...)
				default:
					t.Fatalf("check-in retry called %s", request.Method)
				}
				return reply, nil
			}
			dispatches := 0
			dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
				dispatches++
				return map[string]interface{}{"action": "checkin", "status": "success", "id": "callback-uuid"}
			}
			auth := RabbitMQAuthContext{OperationID: info.OperationID}
			first := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, auth, dispatch)
			framed, err := base64.StdEncoding.DecodeString(string(first.Message))
			if first.Err != nil || err != nil || !bytes.Equal(framed[:36], []byte(info.UUID)) || !bytes.Contains(framed[36:], []byte(`sealed:{"action":"checkin","id":"callback-uuid"`)) {
				t.Fatalf("abandoned check-in was not dispatched again: %v %q", first.Err, framed)
			}
			again := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, auth, dispatch)
			if again.Err != nil || !bytes.Equal(again.Message, first.Message) || dispatches != 1 || calls[provider.Open] != 1 || calls[provider.Seal] != 1 {
				t.Fatalf("check-in reply is not the exchange's stable answer: err=%v dispatches=%d calls=%v", again.Err, dispatches, calls)
			}
			var replaced bool
			if err := db.Get(&replaced, `SELECT reply_replaced_at IS NOT NULL FROM crypto_provider_exchange WHERE request_id=$1`, exchange.RequestID); err != nil || replaced {
				t.Fatalf("check-in reply was replaced: %v %v", replaced, err)
			}
		})
	}
}

func TestCryptoProviderLiveCheckinClaimStaysPending(t *testing.T) {
	db, info := callbackProviderRoute(t)
	info.UUIDType = UUIDTYPESTAGING
	body := []byte("staged check-in whose owner may still be dispatching")
	claimWithoutResponse(t, db, info, body, "1 minute", false)
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		t.Fatalf("live check-in claim reached the provider with %s", request.Method)
		return nil, nil
	}
	dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		t.Fatal("live check-in claim was dispatched again")
		return nil
	}
	result := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, RabbitMQAuthContext{OperationID: info.OperationID}, dispatch)
	if !errors.Is(result.Err, errCryptoCallbackDispatchUnresolved) || len(result.Message) != 0 {
		t.Fatalf("retry inside the lease did not return the pending error: %v", result.Err)
	}
}

// A reclaimed check-in whose open fails is released again, so the next
// identical retry can reclaim it at once.
func TestCryptoProviderReclaimedCheckinIsReleasedWhenOpenFails(t *testing.T) {
	db, info := callbackProviderRoute(t)
	info.UUIDType = UUIDTYPESTAGING
	body := []byte("staged check-in whose provider is unavailable")
	exchange := claimWithoutResponse(t, db, info, body, "6 minutes", false)
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext,
			Error: &provider.Failure{Code: "busy", Outcome: provider.OutcomeUnresolved}}, nil
	}
	dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		t.Fatal("check-in that could not be opened was dispatched")
		return nil
	}
	result := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, RabbitMQAuthContext{OperationID: info.OperationID}, dispatch)
	if result.Err == nil {
		t.Fatal("failed open returned no error")
	}
	var released bool
	if err := db.Get(&released, `SELECT released_at IS NOT NULL FROM crypto_provider_exchange WHERE request_id=$1`, exchange.RequestID); err != nil || !released {
		t.Fatalf("reclaimed check-in still blocks its route: %v %v", released, err)
	}
}

// A dispatch that outlives its lease must not overwrite the replacement that
// an identical retry recorded meanwhile. The window that matters: the retry
// has recorded the replacement but not yet sealed it. If the owner's reply
// replaced it there, it would be sealed under the replacement's request ID
// with different input than the retry's seal.
func TestCryptoProviderSlowOwnerKeepsReplacement(t *testing.T) {
	db, info := callbackProviderRoute(t)
	recordCryptoProviderWarnings(t)
	body := []byte("packet whose dispatch outlives its lease")
	exchange, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, body)
	if err != nil {
		t.Fatal(err)
	}
	replacementSeal := uuid.NewSHA1(uuid.MustParse(cryptoProviderReplacementRequestID(exchange.RequestID)), []byte("encrypt")).String()
	replacement := []byte(`{"error":"recorded by the retry","status":"error"}`)
	var sealedPlaintexts [][]byte
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
		switch request.Method {
		case provider.Open:
			reply.Message = []byte(`{"action":"get_tasking"}`)
		case provider.Seal:
			if request.RequestID != replacementSeal {
				t.Fatalf("slow owner sealed its own reply under %s after it was replaced", request.RequestID)
			}
			sealedPlaintexts = append(sealedPlaintexts, append([]byte(nil), request.Message...))
			reply.Message = append([]byte("sealed:"), request.Message...)
		}
		return reply, nil
	}
	auth := RabbitMQAuthContext{OperationID: info.OperationID}
	dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		// The lease expires while this owner is still dispatching, and the
		// agent's retry records a replacement.
		if _, err := db.Exec(`UPDATE crypto_provider_exchange SET created_at=now()-interval '6 minutes',dispatch_response=$2,reply_replaced_at=now()
			WHERE request_id=$1`, exchange.RequestID, replacement); err != nil {
			t.Fatal(err)
		}
		return map[string]interface{}{"action": "get_tasking", "tasks": []string{"late task"}}
	}
	owner := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, auth, dispatch)
	if owner.Err != nil || len(owner.Message) == 0 {
		t.Fatalf("slow owner did not return the exchange's answer: %v", owner.Err)
	}
	if len(sealedPlaintexts) != 1 || !bytes.Equal(sealedPlaintexts[0], replacement) {
		t.Fatalf("slow owner's reply overwrote the replacement: %q", sealedPlaintexts)
	}
	retry := processCryptoProviderCallback(&AgentMessageRawInput{}, info, body, 36, auth)
	if retry.Err != nil || !bytes.Equal(retry.Message, owner.Message) || len(sealedPlaintexts) != 1 {
		t.Fatalf("replacement is not the exchange's stable answer: %v", retry.Err)
	}
}

func TestCryptoProviderFailuresAreReportedWithoutContents(t *testing.T) {
	const secret = "plaintext-or-provider-detail-that-must-not-be-logged"
	for _, test := range []struct {
		name       string
		err        error
		wantSource string
		want       []string
	}{
		{"open rejected", &provider.Failure{Code: "route_mismatch", Message: secret, Outcome: provider.OutcomeRejected}, "crypto_provider_failure:", []string{`code "route_mismatch"`, "outcome rejected", "failed to open", "callback 7"}},
		{"open unresolved", &provider.Failure{Code: "native_failure", Message: secret}, "crypto_provider_failure:", []string{`code "native_failure"`, "outcome unresolved"}},
		{"provider unavailable", errCryptoProviderUnavailable, "crypto_provider_unavailable:", []string{"did not answer", "open a message", "callback 7"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, info := callbackProviderRoute(t)
			warnings := recordCryptoProviderWarnings(t)
			callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
				var failure *provider.Failure
				if errors.As(test.err, &failure) {
					return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID,
						AuthContext: request.AuthContext, Error: failure}, nil
				}
				return nil, test.err
			}
			result := processCryptoProviderCallback(&AgentMessageRawInput{}, info, []byte(secret), 36, RabbitMQAuthContext{OperationID: info.OperationID})
			if result.Err == nil {
				t.Fatal("failed open was accepted")
			}
			recorded := warnings()
			if len(recorded) != 1 || recorded[0].source != test.wantSource+info.UUID || recorded[0].operationID != info.OperationID {
				t.Fatalf("unexpected warnings: %+v", recorded)
			}
			for _, want := range test.want {
				if !strings.Contains(recorded[0].message, want) {
					t.Fatalf("warning %q lacks %q", recorded[0].message, want)
				}
			}
			if strings.Contains(recorded[0].message, secret) {
				t.Fatalf("warning disclosed message contents: %q", recorded[0].message)
			}
		})
	}
}

// A reply that does not match its request leaves the request's outcome unknown
// and points at a provider built for another API. Operators must see it.
func TestCryptoProviderInvalidReplyIsReported(t *testing.T) {
	const secret = "reply-contents-that-must-not-be-logged"
	for name, mutate := range map[string]func(*provider.Response){
		"another request's reply": func(r *provider.Response) { r.RequestID = uuid.NewString() },
		"another API version":     func(r *provider.Response) { r.APIVersion++ },
		"success with an error":   func(r *provider.Response) { r.Error = &provider.Failure{Code: secret} },
		"failure without a code":  func(r *provider.Response) { r.Success, r.Error = false, &provider.Failure{Message: secret} },
	} {
		t.Run(name, func(t *testing.T) {
			_, info := callbackProviderRoute(t)
			warnings := recordCryptoProviderWarnings(t)
			callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
				reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID,
					AuthContext: request.AuthContext, Success: true, Message: []byte(secret)}
				mutate(reply)
				return reply, nil
			}
			result := processCryptoProviderCallback(&AgentMessageRawInput{}, info, []byte("one packet"), 36, RabbitMQAuthContext{OperationID: info.OperationID})
			var invalid cryptoProviderInvalidReplyError
			if !errors.As(result.Err, &invalid) || cryptoProviderOutcomeIsDefinite(result.Err) {
				t.Fatalf("invalid reply was not kept as an unresolved outcome: %v", result.Err)
			}
			recorded := warnings()
			if len(recorded) != 1 || recorded[0].source != "crypto_provider_invalid_reply:"+info.UUID || recorded[0].operationID != info.OperationID {
				t.Fatalf("unexpected warnings: %+v", recorded)
			}
			for _, want := range []string{"test-provider", "open a message", "callback 7", "cannot accept"} {
				if !strings.Contains(recorded[0].message, want) {
					t.Fatalf("warning %q lacks %q", recorded[0].message, want)
				}
			}
			if strings.Contains(recorded[0].message, secret) {
				t.Fatalf("warning disclosed reply contents: %q", recorded[0].message)
			}
		})
	}
}

type resolvedCryptoProviderWarning struct {
	source      string
	operationID int
}

func recordCryptoProviderResolutions(t *testing.T) func() []resolvedCryptoProviderWarning {
	t.Helper()
	var mu sync.Mutex
	var resolved []resolvedCryptoProviderWarning
	previous := resolveCryptoProviderWarning
	resolveCryptoProviderWarning = func(source string, operationID int) bool {
		mu.Lock()
		defer mu.Unlock()
		resolved = append(resolved, resolvedCryptoProviderWarning{source, operationID})
		return true
	}
	t.Cleanup(func() { resolveCryptoProviderWarning = previous })
	return func() []resolvedCryptoProviderWarning {
		mu.Lock()
		defer mu.Unlock()
		return append([]resolvedCryptoProviderWarning(nil), resolved...)
	}
}

// An "unavailable" warning is resolved when the provider next answers for the
// route, so a later outage opens a new event-log entry instead of adding to
// the count of a stale one. A provider failure is an answer; a route with no
// outstanding warning sends no update.
func TestCryptoProviderUnavailableWarningResolvesWhenProviderAnswers(t *testing.T) {
	_, info := callbackProviderRoute(t)
	warnings := recordCryptoProviderWarnings(t)
	resolutions := recordCryptoProviderResolutions(t)
	auth := RabbitMQAuthContext{OperationID: info.OperationID}
	source := "crypto_provider_unavailable:" + info.UUID
	answer := func(request provider.Request) *provider.Response {
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext}
	}
	unavailable := func(string, provider.Request) (*provider.Response, error) { return nil, errCryptoProviderUnavailable }
	rejects := func(_ string, request provider.Request) (*provider.Response, error) {
		reply := answer(request)
		reply.Error = &provider.Failure{Code: "route_mismatch", Outcome: provider.OutcomeRejected}
		return reply, nil
	}
	succeeds := func(_ string, request provider.Request) (*provider.Response, error) {
		reply := answer(request)
		reply.Success = true
		if request.Method == provider.Open {
			reply.Message = []byte(`{"action":"get_tasking"}`)
		} else {
			reply.Message = append([]byte("sealed:"), request.Message...)
		}
		return reply, nil
	}
	dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		return map[string]interface{}{"action": "get_tasking", "tasks": []string{}}
	}
	send := func(body string, call func(string, provider.Request) (*provider.Response, error)) error {
		callCryptoProvider = call
		return processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte(body), 36, auth, dispatch).Err
	}
	requireResolutions := func(step string, want int) {
		t.Helper()
		got := resolutions()
		if len(got) != want {
			t.Fatalf("%s: %d resolutions, want %d: %+v", step, len(got), want, got)
		}
		for _, resolution := range got {
			if resolution.source != source || resolution.operationID != info.OperationID {
				t.Fatalf("%s: resolved %+v, want source %s in operation %d", step, resolution, source, info.OperationID)
			}
		}
	}

	if send("first", succeeds) != nil {
		t.Fatal("exchange failed with a working provider")
	}
	requireResolutions("no warning outstanding", 0)

	if send("second", unavailable) == nil || send("second", unavailable) == nil {
		t.Fatal("exchange succeeded without a provider")
	}
	requireResolutions("provider still down", 0)

	if send("second", rejects) == nil {
		t.Fatal("rejected open was accepted")
	}
	requireResolutions("provider answered with a failure", 1)

	if send("third", unavailable) == nil {
		t.Fatal("exchange succeeded without a provider")
	}
	if send("third", succeeds) != nil {
		t.Fatal("exchange failed after the provider returned")
	}
	requireResolutions("provider answered with a result", 2)

	if send("fourth", succeeds) != nil {
		t.Fatal("exchange failed with a working provider")
	}
	requireResolutions("nothing left to resolve", 2)

	raised := 0
	for _, warning := range warnings() {
		if warning.source == source {
			raised++
		}
	}
	if raised != 3 {
		t.Fatalf("%d unavailable warnings, want one per unanswered call (3)", raised)
	}
}

// When the event queue is full the resolving update is dropped; the next
// answer must send it again.
func TestCryptoProviderDroppedResolutionIsRetried(t *testing.T) {
	_, info := callbackProviderRoute(t)
	recordCryptoProviderWarnings(t)
	attempts, accept := 0, false
	previous := resolveCryptoProviderWarning
	resolveCryptoProviderWarning = func(string, int) bool { attempts++; return accept }
	t.Cleanup(func() { resolveCryptoProviderWarning = previous })
	warnCryptoProviderUnavailable(info, "open a message")
	noteCryptoProviderAnswer(info, nil)
	accept = true
	noteCryptoProviderAnswer(info, nil)
	noteCryptoProviderAnswer(info, nil)
	if attempts != 2 {
		t.Fatalf("%d resolution attempts, want a retry after the dropped one and none after it was queued (2)", attempts)
	}
	noteCryptoProviderAnswer(info, errCryptoProviderUnavailable)
	warnCryptoProviderUnavailable(info, "open a message")
	noteCryptoProviderAnswer(info, errors.New("mythic-side error"))
	if attempts != 2 {
		t.Fatalf("an error raised by Mythic was treated as a provider answer (%d attempts)", attempts)
	}
}
