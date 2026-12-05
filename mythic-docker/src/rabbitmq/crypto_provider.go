package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	amqp "github.com/rabbitmq/amqp091-go"
)

// callCryptoProvider is replaceable in package tests; production always uses
// the same serialized request body across AMQP publish/timeout retries.
var callCryptoProvider = sendCryptoProviderRequest

// errCryptoProviderRequestTooLarge reports a request Mythic did not publish
// because it would exceed the broker bound. Retrying the same input cannot help.
var errCryptoProviderRequestTooLarge = errors.New("crypto provider request exceeds Mythic's broker message limit")

// errCryptoProviderUnavailable reports a request that got no provider reply:
// the provider is down or unreachable, or every attempt timed out.
var errCryptoProviderUnavailable = errors.New("crypto provider unavailable or request outcome unresolved")

// Replaceable in package tests so the bound can be exercised without large buffers.
var cryptoProviderMaxEncodedRequest = provider.MaxEncodedRequestBytes

func sendCryptoProviderRequest(name string, request provider.Request) (*provider.Response, error) {
	route, err := provider.RoutingKey(name)
	if err != nil {
		return nil, cryptoProviderNotSentError{err}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, cryptoProviderNotSentError{err}
	}
	if len(body) > cryptoProviderMaxEncodedRequest {
		return nil, cryptoProviderNotSentError{errCryptoProviderRequestTooLarge}
	}
	headers := amqp.Table{MYTHIC_RABBITMQ_AUTH_CONTEXT_HEADER: request.AuthContext}
	responseBytes, err := RabbitMQConnection.SendRPCMessage(MYTHIC_EXCHANGE, route, body, false, RPC_RETRY_POLICY_RETRY_ON_TIMEOUT, headers)
	if err != nil {
		return nil, errCryptoProviderUnavailable
	}
	if len(responseBytes) > provider.MaxMessageBytes*2 {
		return nil, cryptoProviderInvalidReplyError{errors.New("crypto provider response exceeds limit")}
	}
	var response provider.Response
	if err = json.Unmarshal(responseBytes, &response); err != nil {
		return nil, cryptoProviderInvalidReplyError{errors.New("crypto provider response is not a valid message")}
	}
	return &response, nil
}

// Authorization context exists only while the synchronous request is in flight.
// Durable outcomes must never retain a process-local authorization handle.
func invokeCryptoProvider(name string, request provider.Request) (*provider.Response, error) {
	defer InvalidateRabbitMQAuthContextToken(request.AuthContext)
	if err := request.Validate(); err != nil {
		return nil, cryptoProviderNotSentError{err}
	}
	authContext, err := ValidateRabbitMQAuthContextToken(request.AuthContext)
	if err != nil || authContext.ContainerName != name || authContext.OperationID != request.OperationScopeID {
		return nil, cryptoProviderNotSentError{errors.New("crypto provider authorization context mismatch")}
	}
	response, err := callCryptoProvider(name, request)
	if err != nil {
		return nil, err
	}
	if response == nil {
		return nil, cryptoProviderInvalidReplyError{errors.New("empty crypto provider response")}
	}
	if err = ValidateRabbitMQAuthContextResponseToken(request.AuthContext, response.AuthContext); err != nil {
		return nil, cryptoProviderInvalidReplyError{err}
	}
	if err = response.Validate(request); err != nil {
		var failure *provider.Failure
		if errors.As(err, &failure) {
			return nil, err
		}
		return nil, cryptoProviderInvalidReplyError{err}
	}
	return response, nil
}

func loadCryptoProviderBinding(id string, operationID int) (*provider.Binding, error) {
	var binding provider.Binding
	err := database.DB.Get(&binding, `SELECT b.id,b.provider_id,c.name provider_name,b.operation_id,b.scheme,b.profile_ref,b.session_ref,b.namespace,b.state_id,b.provider_json,b.agent_config
		FROM crypto_provider_binding b JOIN consuming_container c ON c.id=b.provider_id
		WHERE b.id=$1 AND b.operation_id=$2 AND c.type='crypto' AND NOT c.deleted`, id, operationID)
	if err != nil {
		return nil, errors.New("crypto provider binding unavailable")
	}
	return &binding, nil
}

// cryptoProviderNotSentError marks a failure that happened before a request
// reached the provider, so the request had no provider effect.
type cryptoProviderNotSentError struct{ error }

func (e cryptoProviderNotSentError) Unwrap() error { return e.error }

// cryptoProviderInvalidReplyError marks a reply that Mythic received but cannot
// accept: malformed, over its limits, or not matching its request. The
// provider answered, but the request's effect there is unknown. The wrapped
// error is Mythic's own description and never contains reply contents.
type cryptoProviderInvalidReplyError struct{ error }

func (e cryptoProviderInvalidReplyError) Unwrap() error { return e.error }

// cryptoProviderOutcomeIsDefinite reports whether a failed provider call is
// known to have had no effect: it was never sent, or the provider explicitly
// rejected it. Every other failure is ambiguous (see README "outcome").
func cryptoProviderOutcomeIsDefinite(err error) bool {
	var notSent cryptoProviderNotSentError
	if errors.As(err, &notSent) {
		return true
	}
	var failure *provider.Failure
	return errors.As(err, &failure) && failure.Outcome == provider.OutcomeRejected
}

// cryptoProviderSealIsFinal reports a seal that cannot succeed for the same
// input: the provider rejected it, or Mythic could not publish it at all
// because of its size. Other definite failures, such as an unavailable
// translator, may succeed on retry and keep the recorded reply.
func cryptoProviderSealIsFinal(err error) bool {
	var failure *provider.Failure
	return errors.Is(err, errCryptoProviderRequestTooLarge) || (errors.As(err, &failure) && failure.Outcome == provider.OutcomeRejected)
}

func requestForBinding(binding *provider.Binding, method string, message []byte, requestID string, authContext RabbitMQAuthContext) (provider.Request, error) {
	if binding == nil || binding.OperationScopeID <= 0 || authContext.OperationID != binding.OperationScopeID {
		return provider.Request{}, errors.New("crypto provider operation mismatch")
	}
	// The provider receives a transient context limited to the operation and its
	// own container name: no operator identity or scopes. Scoped Mythic RPCs
	// reject it; the storage route authorizes it by container name.
	token, err := GenerateRabbitMQAuthContextToken(RabbitMQAuthContext{OperationID: binding.OperationScopeID, ContainerName: binding.ProviderName})
	if err != nil {
		return provider.Request{}, err
	}
	if requestID == "" {
		requestID = uuid.NewString()
	}
	return provider.Request{APIVersion: provider.APIVersion, RequestID: requestID, OperationScopeID: binding.OperationScopeID, Method: method, Scheme: binding.Scheme, ProfileRef: binding.ProfileRef, SessionRef: binding.SessionRef, Namespace: binding.Namespace, StateID: binding.StateID, ProviderJSON: binding.ProviderJSON, Message: message, AuthContext: token}, nil
}

func cryptoProviderAct(binding *provider.Binding, action string, message []byte, requestID string, authContext RabbitMQAuthContext) ([]byte, error) {
	method := provider.Open
	if action == "encrypt" {
		method = provider.Seal
	} else if action != "decrypt" {
		return nil, errors.New("unknown crypto action")
	}
	if binding == nil || binding.SessionRef == "" || binding.ID == "" {
		return nil, cryptoProviderNotSentError{errors.New("crypto provider session has not been established")}
	}
	request, err := requestForBinding(binding, method, message, requestID, authContext)
	if err != nil {
		return nil, cryptoProviderNotSentError{err}
	}
	// The provider owns native state serialization and recovery. Mythic only
	// correlates the opaque request and propagates the provider's outcome.
	response, err := invokeCryptoProvider(binding.ProviderName, request)
	if err != nil {
		return nil, err
	}
	return response.Message, nil
}

// cryptoProviderIterateAndAct opens or seals through the route's provider
// session. A cache made for a ledger exchange derives each request ID from it.
func cryptoProviderIterateAndAct(cache *cachedUUIDInfo, agentMessage *[]byte, action string) (*[]byte, error) {
	requestID := ""
	if cache.CryptoProviderRequestID != "" {
		requestID = uuid.NewSHA1(uuid.MustParse(cache.CryptoProviderRequestID), []byte(action)).String()
	}
	result, err := cryptoProviderAct(cache.CryptoProvider, action, *agentMessage, requestID, RabbitMQAuthContext{OperationID: cache.OperationID})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// PrepareCryptoProviderProfile asks the selected provider for a profile, saves
// it as a new binding and returns that binding with the builder material.
func PrepareCryptoProviderProfile(value string, operationID int, authContext RabbitMQAuthContext) (string, []byte, error) {
	name, scheme, external, err := provider.ParseSelection(value)
	if err != nil {
		return "", nil, err
	}
	if !external {
		return "", nil, errors.New("not a crypto provider selection")
	}
	if authContext.OperationID != operationID || operationID <= 0 {
		return "", nil, errors.New("crypto provider operation mismatch")
	}
	var registration struct {
		ID           int    `db:"id"`
		Capabilities []byte `db:"crypto_capabilities"`
	}
	if err = database.DB.Get(&registration, `SELECT id,crypto_capabilities FROM consuming_container WHERE name=$1 AND type='crypto' AND NOT deleted AND container_running`, name); err != nil {
		return "", nil, errors.New("crypto provider unavailable")
	}
	var capabilities provider.Capabilities
	if err = json.Unmarshal(registration.Capabilities, &capabilities); err != nil {
		return "", nil, errors.New("invalid crypto provider capabilities")
	}
	if err = capabilities.Validate(); err != nil {
		return "", nil, err
	}
	if !capabilities.Supports(scheme) {
		return "", nil, errors.New("crypto scheme not supported by selected provider")
	}
	binding := &provider.Binding{ProviderID: registration.ID, ProviderName: name, OperationScopeID: operationID, Scheme: scheme, ProviderJSON: json.RawMessage(`{}`)}
	request, err := requestForBinding(binding, provider.PrepareProfile, nil, "", authContext)
	if err != nil {
		return "", nil, err
	}
	response, err := invokeCryptoProvider(name, request)
	if err != nil {
		return "", nil, err
	}
	providerJSON := response.ProviderJSON
	if len(providerJSON) == 0 {
		providerJSON = json.RawMessage(`{}`)
	}
	bindingID := uuid.NewString()
	noteCryptoProviderBinding()
	_, err = database.DB.Exec(`INSERT INTO crypto_provider_binding(id,provider_id,operation_id,scheme,profile_ref,namespace,state_id,provider_json,agent_config) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, bindingID, registration.ID, operationID, scheme, response.ProfileRef, response.Namespace, response.StateID, string(providerJSON), response.AgentConfig)
	if err != nil {
		return "", nil, fmt.Errorf("save crypto provider profile: %w", err)
	}
	return bindingID, response.AgentConfig, nil
}

// Storage uses the incoming request's transient Mythic RPC authorization context.
// Provider identity is resolved from that context, never from a body claim alone.
const cryptoProviderStorageRoute = "mythic_rpc_crypto_provider_storage"

type cryptoProviderStorageRequest struct {
	APIVersion   int             `json:"api_version"`
	RequestID    string          `json:"request_id"`
	ProviderName string          `json:"provider_name"`
	Method       string          `json:"method"`
	Input        json.RawMessage `json:"input"`
}

type cryptoProviderStorageResponse struct {
	APIVersion   int                      `json:"api_version"`
	RequestID    string                   `json:"request_id"`
	ProviderName string                   `json:"provider_name"`
	Success      bool                     `json:"success"`
	Result       interface{}              `json:"result,omitempty"`
	Error        *provider.StorageFailure `json:"error,omitempty"`
}

func init() {
	RabbitMQConnection.AddRPCQueue(RPCQueueStruct{Exchange: MYTHIC_EXCHANGE, Queue: cryptoProviderStorageRoute, RoutingKey: cryptoProviderStorageRoute, Handler: processCryptoProviderStorage, Scopes: []string{}})
}

func processCryptoProviderStorage(msg amqp.Delivery) interface{} {
	// A rejected caller gets no correlation fields: Mythic has not established
	// that the request is the provider's own.
	unauthorized := func() interface{} {
		return map[string]interface{}{"success": false, "error": provider.StorageFailure{Code: "unauthorized", Message: "invalid crypto storage request or authorization context"}}
	}
	authContext, err := GetRabbitMQAuthContextFromHeaders(msg.Headers)
	if err != nil || authContext.ContainerName == "" || authContext.OperationID <= 0 {
		return unauthorized()
	}
	var input cryptoProviderStorageRequest
	if len(msg.Body) > provider.MaxMessageBytes*2 || json.Unmarshal(msg.Body, &input) != nil || input.APIVersion != provider.APIVersion || input.ProviderName != authContext.ContainerName {
		return unauthorized()
	}
	id, err := uuid.Parse(input.RequestID)
	if err != nil || id.String() != input.RequestID {
		return unauthorized()
	}
	response := cryptoProviderStorageResponse{APIVersion: provider.APIVersion, RequestID: input.RequestID, ProviderName: input.ProviderName}
	var providerID int
	err = database.DB.Get(&providerID, `SELECT id FROM consuming_container WHERE name=$1 AND type='crypto' AND NOT deleted`, authContext.ContainerName)
	if err != nil {
		response.Error = &provider.StorageFailure{Code: "unauthorized", Message: "crypto provider is not registered"}
		return response
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response.Result, err = provider.NewStore(database.DB).Handle(ctx, providerID, input.Method, input.Input)
	if err != nil {
		response.Result = nil
		response.Error = provider.NewStorageFailure(err)
	} else {
		response.Success = true
	}
	return response
}

// Provider selection completes before any stateful request. Built-in crypto
// and a provider session cannot be tried against the same incoming ciphertext.
type cryptoProviderCandidate struct {
	BindingID string `db:"binding_id"`
	Value     string `db:"value"`
}

func selectCryptoProviderBinding(candidates []cryptoProviderCandidate) (string, error) {
	selected := ""
	builtin := false
	for _, candidate := range candidates {
		if candidate.BindingID == "" {
			if strings.HasPrefix(candidate.Value, "provider:") {
				return "", errors.New("crypto provider binding unavailable")
			}
			builtin = builtin || (candidate.Value != "" && candidate.Value != "none")
			continue
		}
		if selected != "" && selected != candidate.BindingID {
			return "", errors.New("ambiguous crypto provider selection")
		}
		selected = candidate.BindingID
	}
	if selected != "" && builtin {
		return "", errors.New("ambiguous built-in and provider crypto selection")
	}
	return selected, nil
}

// selectPayloadCryptoProviderBinding selects a payload route's provider
// binding from its C2 crypto parameters and its build parameters. A provider
// build parameter becomes the route's crypto type, so built-in crypto refuses
// the route if it is ever reached without the binding. The presence cache
// cannot skip this query: a selection whose profile was never prepared has no
// binding, and must still not fall back to "none".
func selectPayloadCryptoProviderBinding(cache *cachedUUIDInfo, c2Parameters []databaseStructs.C2profileparametersinstance) error {
	candidates := []cryptoProviderCandidate{}
	if err := database.DB.Select(&candidates, `SELECT COALESCE(i.crypto_provider_binding_id::text,'') binding_id,i.value
		FROM buildparameterinstance i LEFT JOIN buildparameter p ON p.id=i.build_parameter_id
		WHERE i.payload_id=$1 AND (i.dec_key IS NOT NULL OR i.crypto_provider_binding_id IS NOT NULL OR
		      (p.crypto_type AND i.value LIKE 'provider:%'))`, cache.PayloadID); err != nil {
		return err
	}
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate.Value, "provider:") {
			cache.CryptoType = candidate.Value
		}
	}
	for _, parameter := range c2Parameters {
		candidates = append(candidates, cryptoProviderCandidate{BindingID: parameter.CryptoProviderBindingID.String, Value: parameter.Value})
	}
	bindingID, err := selectCryptoProviderBinding(candidates)
	cache.CryptoProviderBindingID = bindingID
	return err
}

// A public callback-create RPC cannot manufacture an authenticated provider
// session through built-in key inference. The selected transport is considered
// independently so payloads can also have C2 routes that use built-in crypto.
func payloadRouteUsesCryptoProvider(payloadID int, c2 string) (bool, error) {
	if !cryptoProviderBindingsMayExist() {
		return false, nil
	}
	if err := validatePayloadCryptoProviderRoute(payloadID, c2); err != nil {
		return false, err
	}
	var managed bool
	err := database.DB.Get(&managed, `SELECT EXISTS (
		SELECT 1 FROM buildparameterinstance WHERE payload_id=$1 AND crypto_provider_binding_id IS NOT NULL
		UNION ALL
		SELECT 1 FROM c2profileparametersinstance i JOIN c2profile c ON c.id=i.c2_profile_id
		WHERE i.payload_id=$1 AND i.crypto_provider_binding_id IS NOT NULL AND ($2='' OR c.name=$2))`, payloadID, c2)
	return managed, err
}

// validatePayloadCryptoProviderSelections rejects an ambiguous selection before
// any provider profile is prepared. A provider-selected parameter without a
// binding counts as its own pending binding, matching what preparation creates.
func validatePayloadCryptoProviderSelections(payloadID int) error {
	build := []cryptoProviderCandidate{}
	err := database.DB.Select(&build, `SELECT i.value,COALESCE(i.crypto_provider_binding_id::text,
			CASE WHEN p.crypto_type AND i.value LIKE 'provider:%' THEN 'pending:build:'||i.id END,'') binding_id
		FROM buildparameterinstance i JOIN buildparameter p ON p.id=i.build_parameter_id
		WHERE i.payload_id=$1 AND (i.dec_key IS NOT NULL OR i.crypto_provider_binding_id IS NOT NULL
			OR (p.crypto_type AND i.value LIKE 'provider:%'))`, payloadID)
	if err != nil {
		return err
	}
	if _, err = selectCryptoProviderBinding(build); err != nil {
		return err
	}
	var profiles []int
	if err = database.DB.Select(&profiles, `SELECT c2_profile_id FROM payloadc2profiles WHERE payload_id=$1`, payloadID); err != nil {
		return err
	}
	for _, profileID := range profiles {
		candidates := append([]cryptoProviderCandidate{}, build...)
		var c2 []cryptoProviderCandidate
		err = database.DB.Select(&c2, `SELECT i.value,COALESCE(i.crypto_provider_binding_id::text,
				CASE WHEN i.value LIKE 'provider:%' THEN 'pending:c2:'||i.id END,'') binding_id
			FROM c2profileparametersinstance i JOIN c2profileparameters p ON p.id=i.c2_profile_parameters_id
			WHERE i.payload_id=$1 AND i.c2_profile_id=$2 AND p.crypto_type`, payloadID, profileID)
		if err != nil {
			return err
		}
		if _, err = selectCryptoProviderBinding(append(candidates, c2...)); err != nil {
			return err
		}
	}
	return nil
}
