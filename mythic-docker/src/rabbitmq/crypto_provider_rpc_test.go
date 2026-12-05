package rabbitmq

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
)

func TestCryptoProviderRPCFailureLeavesSessionPolicyToProvider(t *testing.T) {
	previousDB, previousCall := database.DB, callCryptoProvider
	database.DB = nil
	t.Cleanup(func() { database.DB, callCryptoProvider = previousDB, previousCall })
	binding := &provider.Binding{ID: uuid.NewString(), ProviderName: "worker", OperationScopeID: 17, Scheme: "example", SessionRef: "opaque-session", Namespace: "sessions"}
	var originalRequest provider.Request
	calls := 0
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		calls++
		originalRequest = request
		return nil, errors.New("reply lost after worker committed")
	}
	if _, err := cryptoProviderAct(binding, "encrypt", []byte("plaintext"), "", RabbitMQAuthContext{OperationID: 17}); err == nil {
		t.Fatal("ambiguous reply accepted")
	}
	if _, err := ValidateRabbitMQAuthContextToken(originalRequest.AuthContext); err == nil {
		t.Fatal("completed RPC retained its transient authorization token")
	}
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		calls++
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, Success: true, Message: []byte{0, 255, 128}, AuthContext: request.AuthContext}, nil
	}
	// The provider owns recovery and whether this session can accept fresh work.
	// These calls deliberately have no Mythic database available.
	for _, requestID := range []string{originalRequest.RequestID, ""} {
		got, err := cryptoProviderAct(binding, "encrypt", []byte("plaintext"), requestID, RabbitMQAuthContext{OperationID: 17})
		if err != nil || string(got) != string([]byte{0, 255, 128}) {
			t.Fatalf("provider outcome was overridden by server policy: result=%x err=%v", got, err)
		}
	}
	if calls != 3 {
		t.Fatalf("provider did not receive recovery and fresh calls: %d", calls)
	}
}

func TestCryptoProviderRejectedInputKeepsSessionUsable(t *testing.T) {
	db := callbackProviderTestDB(t)
	previousDB, previousCall := database.DB, callCryptoProvider
	database.DB = db
	t.Cleanup(func() { database.DB, callCryptoProvider = previousDB, previousCall })
	binding := &provider.Binding{ID: uuid.NewString(), ProviderName: "worker", OperationScopeID: 17, Scheme: "example", SessionRef: "session", Namespace: "sessions"}
	if _, err := db.Exec(`INSERT INTO crypto_provider_binding(id,operation_id,scheme,session_ref) VALUES ($1,17,'example','session')`, binding.ID); err != nil {
		t.Fatal(err)
	}
	calls := 0
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		calls++
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: 17, AuthContext: request.AuthContext, Error: &provider.Failure{Code: "authentication_failed", Message: "rejected", Outcome: "rejected"}}, nil
	}
	for i := 0; i < 2; i++ {
		_, err := cryptoProviderAct(binding, "decrypt", []byte("invalid packet"), "", RabbitMQAuthContext{OperationID: 17})
		var failure *provider.Failure
		if !errors.As(err, &failure) {
			t.Fatalf("definitive rejection changed into unresolved state: %v", err)
		}
	}
	if calls != 2 {
		t.Fatalf("rejected input disabled session: calls=%d", calls)
	}
}

func TestCryptoProviderRequestBindsTransientContextToContainer(t *testing.T) {
	binding := &provider.Binding{ProviderName: "worker", OperationScopeID: 17, Scheme: "example"}
	original := RabbitMQAuthContext{OperationID: 17, OperatorID: 23, APITokensID: 5, ContainerName: "other-container", SourceScopes: []string{"*"}}
	request, err := requestForBinding(binding, provider.PrepareProfile, nil, "", original)
	if err != nil {
		t.Fatal(err)
	}
	defer InvalidateRabbitMQAuthContextToken(request.AuthContext)
	auth, err := ValidateRabbitMQAuthContextToken(request.AuthContext)
	if err != nil || auth.ContainerName != "worker" || auth.OperationID != 17 {
		t.Fatalf("request context does not identify selected provider and campaign: %+v %v", auth, err)
	}
	// The provider acts only as itself within the operation, never as the caller.
	if auth.OperatorID != 0 || auth.APITokensID != 0 || len(auth.SourceScopes) != 0 {
		t.Fatalf("provider received the caller's identity or scopes: %+v", auth)
	}
	if original.ContainerName != "other-container" {
		t.Fatal("request mutated caller's authorization context")
	}
	if _, err := requestForBinding(binding, provider.PrepareProfile, nil, "", RabbitMQAuthContext{OperationID: 18}); err == nil {
		t.Fatal("cross-campaign provider request accepted")
	}
}

func TestCryptoProviderRejectsReplyAfterContextInvalidation(t *testing.T) {
	previous := callCryptoProvider
	t.Cleanup(func() { callCryptoProvider = previous })
	binding := &provider.Binding{ProviderName: "worker", OperationScopeID: 17, Scheme: "example"}
	request, err := requestForBinding(binding, provider.PrepareProfile, nil, "", RabbitMQAuthContext{OperationID: 17})
	if err != nil {
		t.Fatal(err)
	}
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		InvalidateRabbitMQAuthContextToken(request.AuthContext)
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true, ProfileRef: "profile"}, nil
	}
	if _, err := invokeCryptoProvider("worker", request); err == nil {
		t.Fatal("accepted a response after its authorization context was revoked")
	}
}

func TestCryptoProviderInvocationValidatesBeforeTransport(t *testing.T) {
	previous := callCryptoProvider
	t.Cleanup(func() { callCryptoProvider = previous })
	callCryptoProvider = func(string, provider.Request) (*provider.Response, error) {
		t.Fatal("invalid request reached provider transport")
		return nil, nil
	}
	for _, test := range []struct {
		name   string
		mutate func(*provider.Request)
	}{
		{"invalid request", func(r *provider.Request) { r.RequestID = "invalid" }},
		{"wrong operation", func(r *provider.Request) { r.OperationScopeID++ }},
		{"wrong container", func(r *provider.Request) {
			InvalidateRabbitMQAuthContextToken(r.AuthContext)
			token, err := GenerateRabbitMQAuthContextToken(RabbitMQAuthContext{OperationID: 17, ContainerName: "another-worker"})
			if err != nil {
				t.Fatal(err)
			}
			r.AuthContext = token
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := requestForBinding(&provider.Binding{ProviderName: "worker", OperationScopeID: 17, Scheme: "example"}, provider.PrepareProfile, nil, "", RabbitMQAuthContext{OperationID: 17})
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(&request)
			if _, err := invokeCryptoProvider("worker", request); err == nil {
				t.Fatal("invalid provider invocation accepted")
			}
			if _, err := ValidateRabbitMQAuthContextToken(request.AuthContext); err == nil {
				t.Fatal("failed invocation retained its transient authorization token")
			}
		})
	}
}

func TestCryptoProviderInvocationValidatesCorrelatedResponse(t *testing.T) {
	previous := callCryptoProvider
	t.Cleanup(func() { callCryptoProvider = previous })
	for _, test := range []struct {
		name   string
		mutate func(*provider.Response)
	}{
		{"wrong request", func(r *provider.Response) { r.RequestID = uuid.NewString() }},
		{"wrong operation", func(r *provider.Response) { r.OperationScopeID++ }},
		{"wrong authorization", func(r *provider.Response) { r.AuthContext = "another-token" }},
		{"missing profile", func(r *provider.Response) { r.ProfileRef = "" }},
		{"contradictory failure", func(r *provider.Response) { r.Error = &provider.Failure{Code: "failed"} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
				response := &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true, ProfileRef: "profile"}
				test.mutate(response)
				return response, nil
			}
			request, err := requestForBinding(&provider.Binding{ProviderName: "worker", OperationScopeID: 17, Scheme: "example"}, provider.PrepareProfile, nil, "", RabbitMQAuthContext{OperationID: 17})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := invokeCryptoProvider("worker", request); err == nil {
				t.Fatal("invalid provider response accepted")
			}
		})
	}
}

// Mythic bounds only what its broker can carry; providers enforce their own
// message limits. An oversized request is never published and is definite.
func TestCryptoProviderRequestBoundPrecedesPublish(t *testing.T) {
	previous := cryptoProviderMaxEncodedRequest
	t.Cleanup(func() { cryptoProviderMaxEncodedRequest = previous })
	cryptoProviderMaxEncodedRequest = 512
	request := provider.Request{APIVersion: provider.APIVersion, RequestID: uuid.NewString(), OperationScopeID: 17, Method: provider.Seal, Message: make([]byte, 512)}
	// Returning before SendRPCMessage is what keeps this test off a broker.
	_, err := sendCryptoProviderRequest("worker", request)
	if !errors.Is(err, errCryptoProviderRequestTooLarge) || !cryptoProviderOutcomeIsDefinite(err) || !cryptoProviderSealIsFinal(err) {
		t.Fatalf("oversized request was not rejected as unsent and final: %v", err)
	}
}

func TestCryptoProviderActLeavesMessageLimitsToProvider(t *testing.T) {
	previous := callCryptoProvider
	t.Cleanup(func() { callCryptoProvider = previous })
	binding := &provider.Binding{ID: uuid.NewString(), ProviderName: "worker", OperationScopeID: 17, Scheme: "example", SessionRef: "session", Namespace: "campaign"}
	calls := 0
	callCryptoProvider = func(_ string, request provider.Request) (*provider.Response, error) {
		calls++
		return &provider.Response{APIVersion: provider.APIVersion, RequestID: request.RequestID, OperationScopeID: request.OperationScopeID, AuthContext: request.AuthContext, Success: true, Message: request.Message}, nil
	}
	// Mythic does not compare this with the provider's advertised max_message_bytes.
	message := make([]byte, 2<<20)
	for _, action := range []string{"encrypt", "decrypt"} {
		if _, err := cryptoProviderAct(binding, action, message, "", RabbitMQAuthContext{OperationID: 17}); err != nil {
			t.Fatalf("%s was refused before reaching the provider: %v", action, err)
		}
	}
	if calls != 2 {
		t.Fatalf("provider saw %d calls, want 2", calls)
	}
}
