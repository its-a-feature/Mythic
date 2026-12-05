package rabbitmq

import (
	"bytes"
	"errors"
	"slices"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
)

func TestCryptoProviderRetentionKeepsLiveRecentAndNewestRows(t *testing.T) {
	db, info := establishmentProviderTestDB(t, 36)
	if _, err := db.Exec(`UPDATE consuming_container SET crypto_capabilities='{"result_retention_seconds":300}';
		CREATE TABLE crypto_provider_result (provider_id integer, request_id text, created_at timestamptz NOT NULL DEFAULT now());
		INSERT INTO crypto_provider_result VALUES (1,'old',now() - interval '2 hours'),(1,'recent',now())`); err != nil {
		t.Fatal(err)
	}
	session := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO crypto_provider_binding(id,profile_id,operation_id,scheme,session_ref) VALUES ($1,$2,17,'test-scheme','session')`,
		session, info.CryptoProviderBindingID); err != nil {
		t.Fatal(err)
	}
	insert := func(name, binding, route, age string, answered, released bool) {
		t.Helper()
		var response []byte
		if answered {
			response = []byte("sealed reply")
		}
		if _, err := db.Exec(`INSERT INTO crypto_provider_exchange(binding_id,route_uuid,input_digest,request_id,next_uuid,response,created_at,released_at)
			VALUES ($1,$2,$3,$4,$2,$5,now() - $6::interval,CASE WHEN $7 THEN now() END)`,
			binding, route, name, uuid.NewString(), response, age, released); err != nil {
			t.Fatal(err)
		}
	}
	active, idle, crashed := uuid.NewString(), uuid.NewString(), uuid.NewString()
	insert("old answered", session, active, "2 hours", true, false)
	insert("old released", session, active, "2 hours", false, true)
	insert("crashed claim", session, active, "10 minutes", false, false)
	insert("in flight", session, active, "2 minutes", false, false)
	insert("recent answered", session, active, "0 seconds", true, false)
	// An agent that went quiet may still resend its last packet, whatever its age.
	insert("idle route, earlier", session, idle, "3 hours", true, false)
	insert("idle route, newest", session, idle, "2 hours", true, false)
	insert("crashed route, newest", session, crashed, "2 hours", false, false)
	insert("establishment", info.CryptoProviderBindingID, uuid.NewString(), "2 hours", true, false)

	if err := pruneCryptoProviderRetainedResults(); err != nil {
		t.Fatal(err)
	}
	var kept []string
	if err := db.Select(&kept, `SELECT input_digest FROM crypto_provider_exchange`); err != nil {
		t.Fatal(err)
	}
	sort.Strings(kept)
	if want := []string{"crashed route, newest", "establishment", "idle route, newest", "in flight", "recent answered"}; !slices.Equal(kept, want) {
		t.Fatalf("retention kept %v, want %v", kept, want)
	}
	var results []string
	if err := db.Select(&results, `SELECT request_id FROM crypto_provider_result`); err != nil || len(results) != 1 || results[0] != "recent" {
		t.Fatalf("retention kept results %v, want [recent]: %v", results, err)
	}
}

// An agent whose last reply was lost resends that packet when it next reaches
// Mythic. A provider with replay protection will not open it a second time, so
// the ledger must still hold the answer, however old it is. An earlier packet
// of the same route is a replay once retention has passed.
func TestCryptoProviderLastPacketIsAnsweredAfterRetention(t *testing.T) {
	db, info := callbackProviderRoute(t)
	session := uuid.NewString()
	if _, err := db.Exec(`UPDATE consuming_container SET crypto_capabilities='{"result_retention_seconds":300}';
		CREATE TABLE crypto_provider_result (provider_id integer, request_id text, created_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO crypto_provider_binding(id,profile_id,operation_id,scheme,session_ref) VALUES ($1,$2,17,'test-scheme','native-session')`,
		session, info.CryptoProviderBindingID); err != nil {
		t.Fatal(err)
	}
	info.CryptoProviderBindingID = session
	opened := map[string]bool{}
	var opens int
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		reply := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID,
			OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
		switch request.Method {
		case provider.Open:
			opens++
			if opened[string(request.Message)] {
				reply.Success, reply.Error = false, &provider.Failure{Code: "replayed", Outcome: provider.OutcomeRejected}
				return reply, nil
			}
			opened[string(request.Message)] = true
			reply.Message = []byte(`{"action":"get_tasking"}`)
		case provider.Seal:
			reply.Message = append([]byte("sealed:"), request.Message...)
		}
		return reply, nil
	}
	var dispatches int
	dispatch := func(_ *AgentMessageRawInput, _ *cachedUUIDInfo, _ map[string]interface{}, _ *recursiveProcessAgentMessageResponse) map[string]interface{} {
		dispatches++
		return map[string]interface{}{"action": "get_tasking", "tasks": []int{dispatches}}
	}
	auth := RabbitMQAuthContext{OperationID: info.OperationID}
	send := func(body string) recursiveProcessAgentMessageResponse {
		return processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte(body), 36, auth, dispatch)
	}
	expire := func() {
		t.Helper()
		if _, err := db.Exec(`UPDATE crypto_provider_exchange SET created_at=created_at - interval '2 hours' WHERE route_uuid=$1`, info.UUID); err != nil {
			t.Fatal(err)
		}
		if err := pruneCryptoProviderRetainedResults(); err != nil {
			t.Fatal(err)
		}
	}

	first := send("first packet")
	if first.Err != nil {
		t.Fatal(first.Err)
	}
	expire()
	retry := send("first packet")
	if retry.Err != nil || !bytes.Equal(retry.Message, first.Message) || opens != 1 || dispatches != 1 {
		t.Fatalf("late retry of the last packet was not answered from the ledger: opens=%d dispatches=%d err=%v", opens, dispatches, retry.Err)
	}

	if second := send("second packet"); second.Err != nil {
		t.Fatal(second.Err)
	}
	expire()
	replay := send("first packet")
	var failure *provider.Failure
	if !errors.As(replay.Err, &failure) || failure.Code != "replayed" || dispatches != 2 {
		t.Fatalf("replay of an earlier packet after retention: dispatches=%d err=%v", dispatches, replay.Err)
	}
	if late := send("second packet"); late.Err != nil || dispatches != 2 {
		t.Fatalf("the route's last packet stopped being answered: dispatches=%d err=%v", dispatches, late.Err)
	}
}
