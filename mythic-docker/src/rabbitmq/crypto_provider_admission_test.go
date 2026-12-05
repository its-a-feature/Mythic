package rabbitmq

import (
	"bytes"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
)

// admissionTestProvider answers Open with a get_tasking message and lets each
// test decide how a Seal attempt fails.
func admissionTestProvider(t *testing.T, sealFailure func(attempt int32) (*provider.Failure, error)) (opens, seals *atomic.Int32) {
	t.Helper()
	opens, seals = new(atomic.Int32), new(atomic.Int32)
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID,
			OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
		switch request.Method {
		case provider.Open:
			opens.Add(1)
			reply.Message = []byte(`{"action":"get_tasking"}`)
		case provider.Seal:
			if failure, err := sealFailure(seals.Add(1)); err != nil {
				return nil, err
			} else if failure != nil {
				reply.Success, reply.Error = false, failure
				return reply, nil
			}
			reply.Message = append([]byte("sealed:"), request.Message...)
		default:
			t.Errorf("unexpected crypto operation %s", request.Method)
		}
		return reply, nil
	}
	return opens, seals
}

func admissionTestCallback(t *testing.T) (*cachedUUIDInfo, RabbitMQAuthContext) {
	t.Helper()
	_, info := establishmentProviderTestDB(t, 36)
	info.UUID, info.UUIDType = uuid.NewString(), UUIDTYPECALLBACK
	info.CryptoProvider.SessionRef = "native-session"
	info.CryptoProvider.Namespace = "test-namespace"
	return info, RabbitMQAuthContext{OperationID: info.OperationID}
}

func countingDispatch(count *atomic.Int32) func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
	return func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		count.Add(1)
		return map[string]interface{}{"action": "get_tasking", "tasks": []string{}}
	}
}

// A rejected seal can never succeed for that reply, so the exchange answers with
// a replacement at once; the route is free and the packet's retry reuses it.
func TestCryptoProviderRejectedSealAnswersWithReplacement(t *testing.T) {
	info, auth := admissionTestCallback(t)
	_, seals := admissionTestProvider(t, func(attempt int32) (*provider.Failure, error) {
		if attempt == 1 {
			return &provider.Failure{Code: "seal_rejected", Outcome: provider.OutcomeRejected}, nil
		}
		return nil, nil
	})
	var dispatches atomic.Int32
	dispatch := countingDispatch(&dispatches)
	first := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("first packet"), 36, auth, dispatch)
	if first.Err != nil || len(first.Message) == 0 {
		t.Fatalf("rejected seal did not produce a replacement reply: %+v", first)
	}
	start := time.Now()
	second := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("next packet"), 36, auth, dispatch)
	if second.Err != nil || len(second.Message) == 0 || time.Since(start) >= cryptoExchangeAdmissionWait {
		t.Fatalf("route stayed blocked after a rejected seal: %+v", second)
	}
	retry := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("first packet"), 36, auth, dispatch)
	if retry.Err != nil || !bytes.Equal(retry.Message, first.Message) || dispatches.Load() != 2 || seals.Load() != 3 {
		t.Fatalf("retry did not reuse the replacement: %+v dispatches=%d seals=%d", retry, dispatches.Load(), seals.Load())
	}
}

// A definite failure that a retry may fix (here, a seal never sent) releases
// the route and keeps the reply, so the packet's own retry resumes it.
func TestCryptoProviderUnsentSealReleasesRoute(t *testing.T) {
	info, auth := admissionTestCallback(t)
	_, seals := admissionTestProvider(t, func(attempt int32) (*provider.Failure, error) {
		if attempt == 1 {
			return nil, cryptoProviderNotSentError{errors.New("simulated unavailable translator")}
		}
		return nil, nil
	})
	var dispatches atomic.Int32
	dispatch := countingDispatch(&dispatches)
	first := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("first packet"), 36, auth, dispatch)
	if first.Err == nil {
		t.Fatal("unsent seal produced a reply")
	}
	start := time.Now()
	second := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("next packet"), 36, auth, dispatch)
	if second.Err != nil || len(second.Message) == 0 || time.Since(start) >= cryptoExchangeAdmissionWait {
		t.Fatalf("route stayed blocked after an unsent seal: %+v", second)
	}
	retry := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("first packet"), 36, auth, dispatch)
	if retry.Err != nil || len(retry.Message) == 0 || dispatches.Load() != 2 || seals.Load() != 3 {
		t.Fatalf("released exchange did not resume: %+v dispatches=%d seals=%d", retry, dispatches.Load(), seals.Load())
	}
}

func TestCryptoProviderWaitingPacketResumesAmbiguousSeal(t *testing.T) {
	info, auth := admissionTestCallback(t)
	_, seals := admissionTestProvider(t, func(attempt int32) (*provider.Failure, error) {
		if attempt == 1 {
			return nil, errors.New("simulated lost seal acknowledgement")
		}
		return nil, nil
	})
	var dispatches atomic.Int32
	dispatch := countingDispatch(&dispatches)
	first := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("first packet"), 36, auth, dispatch)
	if first.Err == nil {
		t.Fatal("ambiguous seal produced a reply")
	}
	var released bool
	if err := database.DB.Get(&released, `SELECT released_at IS NOT NULL FROM crypto_provider_exchange WHERE route_uuid=$1`, info.UUID); err != nil || released {
		t.Fatalf("ambiguous seal released its exchange: released=%t err=%v", released, err)
	}
	second := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("next packet"), 36, auth, dispatch)
	if second.Err != nil || len(second.Message) == 0 {
		t.Fatalf("waiting packet did not resume the ambiguous seal: %+v", second)
	}
	var unanswered int
	if err := database.DB.Get(&unanswered, `SELECT count(*) FROM crypto_provider_exchange WHERE route_uuid=$1 AND response IS NULL`, info.UUID); err != nil || unanswered != 0 {
		t.Fatalf("resumed exchange was not recorded: unanswered=%d err=%v", unanswered, err)
	}
	if dispatches.Load() != 2 || seals.Load() != 3 {
		t.Fatalf("unexpected work: dispatches=%d seals=%d", dispatches.Load(), seals.Load())
	}
}

func TestCryptoProviderExpiredClaimStopsBlocking(t *testing.T) {
	info, auth := admissionTestCallback(t)
	admissionTestProvider(t, func(int32) (*provider.Failure, error) { return nil, nil })
	stale, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, []byte("claimed before a crash"))
	if err != nil {
		t.Fatal(err)
	}
	// A claim whose owner crashed mid-dispatch: no saved response, past its lease.
	if _, err := database.DB.Exec(`INSERT INTO crypto_provider_exchange(binding_id,route_uuid,input_digest,request_id,next_uuid,created_at)
		VALUES($1,$2,$3,$4,$5,now() - make_interval(secs => $6))`, stale.BindingID, stale.RouteUUID, stale.InputDigest,
		stale.RequestID, stale.NextUUID, cryptoExchangeLease.Seconds()+60); err != nil {
		t.Fatal(err)
	}
	var dispatches atomic.Int32
	result := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("next packet"), 36, auth, countingDispatch(&dispatches))
	if result.Err != nil || len(result.Message) == 0 || dispatches.Load() != 1 {
		t.Fatalf("expired claim kept blocking the callback: %+v", result)
	}
}

func TestCryptoProviderConcurrentPacketsAreBothDispatched(t *testing.T) {
	info, auth := admissionTestCallback(t)
	opens, _ := admissionTestProvider(t, func(int32) (*provider.Failure, error) { return nil, nil })
	var dispatches atomic.Int32
	dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		dispatches.Add(1)
		time.Sleep(50 * time.Millisecond)
		return map[string]interface{}{"action": "get_tasking", "tasks": []string{}}
	}
	var wait sync.WaitGroup
	results := make([]recursiveProcessAgentMessageResponse, 2)
	for i, packet := range []string{"tasking packet", "proxy packet"} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[i] = processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte(packet), 36, auth, dispatch)
		}()
	}
	wait.Wait()
	for i, result := range results {
		if result.Err != nil || len(result.Message) == 0 {
			t.Fatalf("concurrent packet %d was discarded: %+v", i, result)
		}
	}
	if dispatches.Load() != 2 || opens.Load() != 2 {
		t.Fatalf("unexpected work: dispatches=%d opens=%d", dispatches.Load(), opens.Load())
	}
}
