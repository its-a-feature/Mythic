package rabbitmq

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/its-a-feature/Mythic/crypto/provider"
)

// statefulOpenProvider models a ratchet: each ciphertext opens once, and an
// identical request ID returns its saved result instead of opening again.
func statefulOpenProvider(t *testing.T, plaintext []byte) *int {
	t.Helper()
	opens := new(int)
	saved := map[string]provider.Response{}
	consumed := map[string]bool{}
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		reply := provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, Success: true}
		switch request.Method {
		case provider.Open:
			if previous, ok := saved[request.RequestID]; ok {
				reply = previous
			} else if consumed[string(request.Message)] {
				reply.Success, reply.Error = false, &provider.Failure{Code: "replayed", Outcome: provider.OutcomeRejected}
			} else {
				*opens++
				consumed[string(request.Message)] = true
				reply.Message = plaintext
				saved[request.RequestID] = reply
			}
		case provider.Seal:
			reply.Message = append([]byte("sealed:"), request.Message...)
		default:
			t.Fatalf("unexpected provider method %s", request.Method)
		}
		reply.AuthContext = request.AuthContext
		return &reply, nil
	}
	return opens
}

func TestCryptoProviderDecryptBytesIsAnIdempotentPeek(t *testing.T) {
	plaintext := []byte(`{"action":"get_tasking"}`)
	for _, peekFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "peek before processing", false: "peek after processing"}[peekFirst], func(t *testing.T) {
			_, info := callbackProviderRoute(t)
			recordCryptoProviderWarnings(t)
			cachedUUIDInfoMapMutex.Lock()
			cachedUUIDInfoMap[info.UUID+info.C2ProfileName] = info
			cachedUUIDInfoMapMutex.Unlock()
			opens := statefulOpenProvider(t, plaintext)
			body := []byte("one ratchet record")
			// The RPC receives the agent's frame: UUID prefix and body, base64.
			frame := []byte(base64.StdEncoding.EncodeToString(append([]byte(info.UUID), body...)))
			auth := RabbitMQAuthContext{OperationID: info.OperationID}
			peek := func() {
				t.Helper()
				result := MythicRPCCallbackDecryptBytes(MythicRPCCallbackDecryptBytesMessage{
					AgentCallbackUUID: info.UUID, Message: &frame, IncludesUUID: true, IsBase64Encoded: true, C2Profile: info.C2ProfileName,
				}, auth)
				if !result.Success || !bytes.Equal(result.Message, plaintext) {
					t.Fatalf("DecryptBytes failed: %s", result.Error)
				}
			}
			dispatches := 0
			process := func() {
				t.Helper()
				result := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, body, 36, auth,
					func(_ *AgentMessageRawInput, _ *cachedUUIDInfo, message map[string]interface{}, _ *recursiveProcessAgentMessageResponse) map[string]interface{} {
						dispatches++
						if message["action"] != "get_tasking" {
							t.Fatalf("processing opened a different message: %v", message)
						}
						return map[string]interface{}{"action": "get_tasking", "tasks": []string{}}
					})
				if result.Err != nil || len(result.Message) == 0 {
					t.Fatalf("normal processing failed after DecryptBytes: %v", result.Err)
				}
			}
			if peekFirst {
				peek()
				peek()
				process()
			} else {
				process()
				peek()
			}
			if *opens != 1 || dispatches != 1 {
				t.Fatalf("the RPC and processing did not share one open: opens=%d dispatches=%d", *opens, dispatches)
			}
		})
	}
}
