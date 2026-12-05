package rabbitmq

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
)

func TestCryptoProviderCallbackRetainsReplyAndResumesSeal(t *testing.T) {
	for _, lostSeal := range []bool{false, true} {
		t.Run(map[bool]string{false: "lost HTTP reply", true: "lost provider seal reply"}[lostSeal], func(t *testing.T) {
			db, info := establishmentProviderTestDB(t, 36)
			info.UUID, info.UUIDType = uuid.NewString(), UUIDTYPECALLBACK
			info.CallbackID, info.CallbackDisplayID = 42, 7
			info.CryptoProvider.SessionRef = "native-session"
			info.CryptoProvider.Namespace = "test-namespace"
			var opens, seals, dispatches int
			var sealID string
			var sealPlaintext []byte
			callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
				reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID,
					OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
				switch request.Method {
				case provider.Open:
					opens++
					reply.Message = []byte(`{"action":"get_tasking"}`)
				case provider.Seal:
					seals++
					if sealID == "" {
						sealID, sealPlaintext = request.RequestID, append([]byte(nil), request.Message...)
					} else if request.RequestID != sealID || !bytes.Equal(sealPlaintext, request.Message) {
						t.Fatal("retry changed committed seal ID or exact plaintext")
					}
					if lostSeal && seals == 1 {
						return nil, errors.New("simulated lost RPC acknowledgement")
					}
					reply.Message = []byte{0, 255, 128, 42}
				default:
					t.Fatalf("unexpected crypto operation %s", request.Method)
				}
				return reply, nil
			}
			dispatch := func(_ *AgentMessageRawInput, local *cachedUUIDInfo, message map[string]interface{}, _ *recursiveProcessAgentMessageResponse) map[string]interface{} {
				dispatches++
				if local.CallbackID != 42 || local.CallbackDisplayID != 7 || message["action"] != "get_tasking" {
					t.Fatal("request-local callback metadata was lost")
				}
				return map[string]interface{}{"action": "get_tasking", "tasks": []string{"one task"}}
			}
			input := &AgentMessageRawInput{TrackingID: "first HTTP attempt"}
			body := []byte("one authenticated native record")
			auth := RabbitMQAuthContext{OperationID: info.OperationID}
			first := processCryptoProviderCallbackWithHandler(input, info, body, 36, auth, dispatch)
			if lostSeal {
				if first.Err == nil {
					t.Fatal("lost RPC acknowledgement did not remain unresolved")
				}
			} else if first.Err != nil {
				t.Fatal(first.Err)
			}
			InvalidateAllCachedUUIDInfo()
			input.TrackingID = "retry after connection loss"
			second := processCryptoProviderCallbackWithHandler(input, info, body, 36, auth, dispatch)
			if second.Err != nil || len(second.Message) == 0 || !second.OuterUuidIsCallback || second.TrackingID != input.TrackingID {
				t.Fatalf("exact callback exchange did not recover: %+v", second)
			}
			if !lostSeal && !bytes.Equal(first.Message, second.Message) {
				t.Fatal("retry did not return identical sealed response")
			}
			third := processCryptoProviderCallbackWithHandler(input, info, body, 36, auth, dispatch)
			if third.Err != nil || !bytes.Equal(second.Message, third.Message) || opens != 1 || dispatches != 1 {
				t.Fatalf("retry repeated open/application work: opens=%d dispatches=%d err=%v", opens, dispatches, third.Err)
			}
			wantSeals := 1
			if lostSeal {
				wantSeals = 2
			}
			if seals != wantSeals {
				t.Fatalf("unexpected seal calls: %d", seals)
			}
			var exchanges int
			if err := db.Get(&exchanges, `SELECT count(*) FROM crypto_provider_exchange WHERE route_uuid=$1 AND response IS NOT NULL`, info.UUID); err != nil || exchanges != 1 {
				t.Fatalf("callback reply was not retained exactly once: count=%d err=%v", exchanges, err)
			}
		})
	}
}

func TestCryptoProviderCallbackDoesNotRepeatUnresolvedDispatch(t *testing.T) {
	db, info := establishmentProviderTestDB(t, 36)
	info.UUID, info.UUIDType = uuid.NewString(), UUIDTYPECALLBACK
	info.CryptoProvider.SessionRef = "native-session"
	body := []byte("already dispatched native record")
	exchange, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO crypto_provider_exchange(binding_id,route_uuid,input_digest,request_id,next_uuid)
		VALUES($1,$2,$3,$4,$5)`, exchange.BindingID, exchange.RouteUUID, exchange.InputDigest, exchange.RequestID, exchange.NextUUID); err != nil {
		t.Fatal(err)
	}
	callCryptoProvider = func(string, provider.Request) (*provider.Response, error) {
		t.Fatal("unresolved application dispatch allowed fresh native work")
		return nil, nil
	}
	for _, packet := range [][]byte{body, []byte("new packet on unresolved callback")} {
		result := processCryptoProviderCallback(&AgentMessageRawInput{}, info, packet, 36, RabbitMQAuthContext{OperationID: info.OperationID})
		if result.Err == nil || len(result.Message) != 0 {
			t.Fatal("unsafe application-dispatch retry was accepted")
		}
	}
}

func TestCryptoProviderCallbackClaimsSerializeConcurrentRequests(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		t.Run(map[bool]string{false: "distinct packet retries after dispatch", true: "duplicate packet keeps the owner"}[duplicate], func(t *testing.T) {
			db, info := establishmentProviderTestDB(t, 36)
			db.SetMaxOpenConns(4)
			info.UUID, info.UUIDType = uuid.NewString(), UUIDTYPECALLBACK
			first, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, []byte("authenticated first packet"))
			if err != nil {
				t.Fatal(err)
			}
			second := first
			if !duplicate {
				second, err = cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, []byte("authenticated competing packet"))
				if err != nil {
					t.Fatal(err)
				}
			}
			type outcome struct {
				exchange cryptoProviderExchange
				claimed  bool
				err      error
			}
			start := make(chan struct{})
			outcomes := make(chan outcome, 2)
			for _, exchange := range []cryptoProviderExchange{first, second} {
				go func() {
					<-start
					claimed, err := claimCryptoProviderCallbackExchange(exchange, info.OperationID)
					outcomes <- outcome{exchange, claimed, err}
				}()
			}
			close(start)
			var winner, loser outcome
			for range 2 {
				result := <-outcomes
				if result.claimed {
					if winner.claimed || result.err != nil {
						t.Fatalf("more than one application dispatch admitted: %+v", result)
					}
					winner = result
				} else {
					loser = result
				}
			}
			if !winner.claimed || loser.exchange.RequestID == "" {
				t.Fatalf("missing winner or loser: winner=%+v loser=%+v", winner, loser)
			}
			var rows int
			if err := db.Get(&rows, `SELECT count(*) FROM crypto_provider_exchange WHERE binding_id=$1`, info.CryptoProviderBindingID); err != nil || rows != 1 {
				t.Fatalf("admitted more than one pending row: rows=%d error=%v", rows, err)
			}
			if duplicate {
				if loser.err != nil {
					t.Fatalf("duplicate failed admission: %v", loser.err)
				}
				return
			}
			if !errors.Is(loser.err, errCryptoCallbackExchangePending) {
				t.Fatalf("competing packet did not receive retryable dispatch conflict: %v", loser.err)
			}
			if _, err := db.Exec(`UPDATE crypto_provider_exchange SET response=$2 WHERE request_id=$1`, winner.exchange.RequestID, []byte("retained winning response")); err != nil {
				t.Fatal(err)
			}
			// A completed application exchange must not permanently fence the
			// provider's native session or discard its saved Open result.
			if claimed, err := claimCryptoProviderCallbackExchange(loser.exchange, info.OperationID); !claimed || err != nil {
				t.Fatalf("competing packet could not resume after saved reply: claimed=%v error=%v", claimed, err)
			}
			if err := db.Get(&rows, `SELECT count(*) FROM crypto_provider_exchange WHERE binding_id=$1`, info.CryptoProviderBindingID); err != nil || rows != 2 {
				t.Fatalf("resumed packet did not get its own dispatch: rows=%d error=%v", rows, err)
			}
		})
	}
}

// A reply that can never be sealed must not strand the callback: dispatch has
// already run, and the agent will resend the identical packet. Mythic replaces
// the reply with a short error, sealed under its own request ID, and keeps that
// as the answer for every retry. A seal that might succeed later keeps the
// original reply.
func TestCryptoProviderUnsealableReplyIsReplaced(t *testing.T) {
	rejected := &provider.Response{Success: false, Error: &provider.Failure{Code: "invalid_input", Message: "provider message exceeds configured limit", Outcome: provider.OutcomeRejected}}
	for _, test := range []struct {
		name     string
		fail     func(provider.Request) (*provider.Response, error)
		replaced bool
	}{
		{"provider rejected the seal", func(r provider.Request) (*provider.Response, error) {
			reply := *rejected
			reply.APIVersion, reply.RequestID, reply.OperationScopeID, reply.AuthContext = provider.APIVersion, r.RequestID, r.OperationScopeID, r.AuthContext
			return &reply, nil
		}, true},
		{"request too large to publish", func(provider.Request) (*provider.Response, error) {
			return nil, cryptoProviderNotSentError{errCryptoProviderRequestTooLarge}
		}, true},
		{"unresolved seal keeps the reply", func(r provider.Request) (*provider.Response, error) {
			return &provider.Response{APIVersion: provider.APIVersion, RequestID: r.RequestID, OperationScopeID: r.OperationScopeID, AuthContext: r.AuthContext,
				Error: &provider.Failure{Code: "internal_error", Outcome: provider.OutcomeUnresolved}}, nil
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, info := establishmentProviderTestDB(t, 36)
			info.UUID, info.UUIDType = uuid.NewString(), UUIDTYPECALLBACK
			info.CallbackID, info.CallbackDisplayID = 42, 7
			info.CryptoProvider.SessionRef = "native-session"
			info.CryptoProvider.Namespace = "test-namespace"
			body := []byte("authenticated record whose reply is too large")
			exchange, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, body)
			if err != nil {
				t.Fatal(err)
			}
			originalSeal := uuid.NewSHA1(uuid.MustParse(exchange.RequestID), []byte("encrypt")).String()
			replacementSeal := uuid.NewSHA1(uuid.MustParse(cryptoProviderReplacementRequestID(exchange.RequestID)), []byte("encrypt")).String()
			var opens, dispatches int
			seals := map[string][]byte{}
			callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
				reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID,
					OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
				switch request.Method {
				case provider.Open:
					opens++
					reply.Message = []byte(`{"action":"get_tasking"}`)
				case provider.Seal:
					if previous, ok := seals[request.RequestID]; ok && !bytes.Equal(previous, request.Message) {
						t.Fatal("a seal request ID was reused with different input")
					}
					seals[request.RequestID] = append([]byte(nil), request.Message...)
					if request.RequestID == originalSeal {
						return test.fail(request)
					}
					reply.Message = append([]byte("sealed:"), request.Message...)
				default:
					t.Fatalf("unexpected crypto operation %s", request.Method)
				}
				return reply, nil
			}
			dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
				dispatches++
				return map[string]interface{}{"action": "get_tasking", "tasks": []string{"a task too large for one frame"}}
			}
			auth := RabbitMQAuthContext{OperationID: info.OperationID}
			first := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, auth, dispatch)
			retry := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, auth, dispatch)
			if opens != 1 || dispatches != 1 {
				t.Fatalf("application work repeated: opens=%d dispatches=%d", opens, dispatches)
			}
			var row struct {
				Replaced  bool `db:"replaced"`
				Answered  bool `db:"answered"`
				SealInput bool `db:"seal_input"`
			}
			if err := db.Get(&row, `SELECT reply_replaced_at IS NOT NULL replaced, response IS NOT NULL answered, seal_input IS NOT NULL seal_input
				FROM crypto_provider_exchange WHERE request_id=$1`, exchange.RequestID); err != nil {
				t.Fatal(err)
			}
			if !test.replaced {
				if first.Err == nil || retry.Err == nil || row.Replaced || row.Answered || !row.SealInput || len(seals) != 1 {
					t.Fatalf("a seal that may still succeed lost its reply: first=%v retry=%v row=%+v seals=%d", first.Err, retry.Err, row, len(seals))
				}
				return
			}
			if first.Err != nil || retry.Err != nil || !bytes.Equal(first.Message, retry.Message) || !row.Replaced || !row.Answered {
				t.Fatalf("unsealable reply did not become a stable answer: first=%v retry=%v row=%+v", first.Err, retry.Err, row)
			}
			if len(seals) != 2 || seals[replacementSeal] == nil {
				t.Fatalf("replacement was not sealed once under its own request ID: %v", seals)
			}
			var replacement map[string]interface{}
			if err := json.Unmarshal(seals[replacementSeal], &replacement); err != nil || replacement["status"] != "error" ||
				replacement["action"] != "get_tasking" || replacement["tasks"] != nil {
				t.Fatalf("replacement reply is not a short error for the original action: %s", seals[replacementSeal])
			}
		})
	}
}
