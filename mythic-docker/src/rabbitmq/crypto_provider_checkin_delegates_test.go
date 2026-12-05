package rabbitmq

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/its-a-feature/Mythic/crypto/provider"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

// An initial check-in arrives on a staging route, which carries only enrollment
// authority, so Mythic refuses delegates in it whatever the crypto. A provider
// check-in that piggybacks a child's check-in is answered with an error, creates
// no callback, and never opens the child's frame. Exercise this through Mythic's
// real recursive message dispatcher; only the provider's native boundary is
// replaced.
func TestCryptoProviderInitialCheckinRefusesPiggybackedDelegates(t *testing.T) {
	db, info := establishmentProviderTestDB(t, 36)
	if _, err := db.Exec(`
		ALTER TABLE callbackgraphedge ADD COLUMN id serial PRIMARY KEY, ADD COLUMN end_timestamp timestamptz;
		ALTER TABLE c2profile ADD COLUMN deleted boolean NOT NULL DEFAULT false;
		UPDATE c2profile SET is_p2p=false WHERE id=31;
		INSERT INTO c2profile(id,name,is_p2p) VALUES(32,'test-p2p',true);
		INSERT INTO payloadc2profiles VALUES(23,32);
		INSERT INTO c2profileparameters VALUES(62,32,true);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO c2profileparametersinstance
		(c2_profile_parameters_id,c2_profile_id,value,payload_id,crypto_provider_binding_id)
		VALUES(62,32,'provider:test-provider:test-scheme',23,$1)`, info.CryptoProviderBindingID); err != nil {
		t.Fatal(err)
	}

	// Isolate graph caches as well as the database fixture, so a wrongly accepted
	// delegate cannot leave an edge behind for other tests.
	callbackGraph.lock.Lock()
	previousAdj, previousVersion := callbackGraph.adjMatrix, callbackGraph.version
	callbackGraph.adjMatrix = make(map[int][]cbGraphAdjMatrixEntry)
	callbackGraph.version = 0
	callbackGraph.lock.Unlock()
	c2profileNameToIdMapLock.Lock()
	previousC2Profiles := c2profileNameToIdMap
	c2profileNameToIdMap = map[string]databaseStructs.C2profile{
		"test-c2":  {ID: 31, Name: "test-c2", IsP2p: false},
		"test-p2p": {ID: 32, Name: "test-p2p", IsP2p: true},
	}
	c2profileNameToIdMapLock.Unlock()
	t.Cleanup(func() {
		callbackGraph.lock.Lock()
		callbackGraph.adjMatrix, callbackGraph.version = previousAdj, previousVersion
		callbackGraph.lock.Unlock()
		c2profileNameToIdMapLock.Lock()
		c2profileNameToIdMap = previousC2Profiles
		c2profileNameToIdMapLock.Unlock()
		BFSCache.Reset()
		callbackCheckinTargets.Reset()
	})

	notifications := 0
	notifyCryptoProviderCallbackCreated = func(databaseStructs.Callback, databaseStructs.Payload, RabbitMQAuthContext) {
		notifications++
	}
	calls := map[string]int{}
	var childCheckinFrame []byte
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		calls[request.Method]++
		response := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID,
			OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true}
		switch request.Method {
		case provider.BeginSession:
			response.SessionRef = string(request.Message) + "-session"
			response.Namespace, response.StateID = "test-campaign", "campaign-state"
			response.Message = []byte("authenticated handshake")
		case provider.Open:
			message := map[string]interface{}{"action": "checkin", "uuid": info.PayloadUUID, "host": "CHILD"}
			if request.SessionRef == "parent-session" {
				message["host"] = "PARENT"
				message["delegates"] = []delegateMessage{{Message: string(childCheckinFrame), SuppliedUuid: "child-local-route", C2ProfileName: "test-p2p"}}
			}
			var err error
			response.Message, err = json.Marshal(message)
			if err != nil {
				return nil, err
			}
		case provider.Seal:
			response.Message = append([]byte("sealed:"+request.SessionRef+":"), request.Message...)
		default:
			return nil, fmt.Errorf("unexpected provider operation %s", request.Method)
		}
		return response, nil
	}
	stageSession := func(name, c2 string) string {
		t.Helper()
		frame, err := providerFrame(info.PayloadUUID, []byte(name), 36)
		if err != nil {
			t.Fatal(err)
		}
		response := recursiveProcessAgentMessage(&AgentMessageRawInput{Base64Message: &frame, C2Profile: c2})
		if response.Err != nil {
			t.Fatalf("%s registration: %v", name, response.Err)
		}
		var staging string
		if err := db.Get(&staging, `SELECT s.staging_uuid FROM staginginfo s
			JOIN crypto_provider_binding b ON b.id=s.crypto_provider_binding_id WHERE b.session_ref=$1`, name+"-session"); err != nil {
			t.Fatal(err)
		}
		return staging
	}
	parentStage := stageSession("parent", "test-c2")
	childStage := stageSession("child", "test-p2p")
	childCheckinFrame, _ = providerFrame(childStage, []byte("protected child checkin"), 36)
	parentCheckinFrame, _ := providerFrame(parentStage, []byte("protected parent checkin"), 36)

	first := recursiveProcessAgentMessage(&AgentMessageRawInput{Base64Message: &parentCheckinFrame, C2Profile: "test-c2"})
	if first.Err != nil || first.NewCallbackUUID != "" {
		t.Fatalf("parent checkin: callback=%q err=%v", first.NewCallbackUUID, first.Err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(first.Message))
	prefix := []byte(parentStage + "sealed:parent-session:")
	if err != nil || !bytes.HasPrefix(raw, prefix) {
		t.Fatalf("refusal did not keep the parent's staging envelope: %q err=%v", raw, err)
	}
	var reply map[string]interface{}
	if err := json.Unmarshal(raw[len(prefix):], &reply); err != nil {
		t.Fatal(err)
	}
	if reply["action"] != "checkin" || reply["status"] != "error" || reply["error"] != "delegates require a callback uuid" {
		t.Fatalf("piggybacked delegate was not refused: %+v", reply)
	}
	if notifications != 0 || calls[provider.BeginSession] != 2 || calls[provider.Open] != 1 {
		t.Fatalf("refused checkin had lifecycle effects: notifications=%d provider calls=%v", notifications, calls)
	}
	for table, want := range map[string]int{"callback": 0, "staginginfo": 2, "callbackgraphedge": 0} {
		var count int
		if err := db.Get(&count, `SELECT count(*) FROM `+table); err != nil || count != want {
			t.Fatalf("%s count=%d want=%d err=%v", table, count, want, err)
		}
	}
}
