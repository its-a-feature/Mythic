// Package provider defines Mythic's transport-independent custom crypto contract.
// Provider-owned cryptographic formats are opaque to this package.
package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// APIVersion is matched exactly. There is no version negotiation: a provider
// built for another version is rejected at registration.
const (
	APIVersion        = 1
	MaxMessageBytes   = 64 << 20
	PrepareProfile    = "prepare_profile"
	BeginSession      = "begin_session"
	Open              = "open"
	Seal              = "seal"
	OutcomeRejected   = "rejected"
	OutcomeUnresolved = "unresolved"
)

// MaxEncodedRequestBytes bounds one serialized provider request. Requests cross
// RabbitMQ, whose default max_message_size is 128 MiB; an oversized publish
// closes the channel that every in-flight provider RPC shares. The headroom
// covers AMQP properties and headers. Providers enforce their own message
// limits and reject oversized input themselves.
const MaxEncodedRequestBytes = 96 << 20

// MinResultRetentionSeconds is the shortest retention a provider may
// advertise. It equals the lease of a callback exchange: while an exchange is
// live Mythic may repeat its provider requests, so their saved results must
// not be removed earlier.
const MinResultRetentionSeconds = 300

// MaxResultRetentionSeconds is the longest retention a provider may advertise.
// Mythic's retention job reads the value as a 32-bit integer; a larger one
// would make every pruning pass fail, for every provider.
const MaxResultRetentionSeconds = math.MaxInt32

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

// Capabilities are generic promises, not a description of native key formats.
type Capabilities struct {
	APIVersion             int      `json:"api_version"`
	Schemes                []string `json:"schemes"`
	Establishment          string   `json:"establishment"`
	SessionPersistence     string   `json:"session_persistence"`
	MaxMessageBytes        int      `json:"max_message_bytes"`
	ResultRetentionSeconds int      `json:"result_retention_seconds"`
}

func (c Capabilities) Validate() error {
	if c.APIVersion != APIVersion || c.Establishment != "single_round" {
		return errors.New("unsupported crypto provider API or establishment mode")
	}
	if c.SessionPersistence != "durable" && c.SessionPersistence != "volatile" {
		return errors.New("invalid crypto provider persistence mode")
	}
	if len(c.Schemes) == 0 || len(c.Schemes) > 128 || c.MaxMessageBytes < 1 || c.MaxMessageBytes > MaxMessageBytes || c.ResultRetentionSeconds < MinResultRetentionSeconds || c.ResultRetentionSeconds > MaxResultRetentionSeconds {
		return errors.New("invalid crypto provider capabilities")
	}
	seen := map[string]bool{}
	for _, scheme := range c.Schemes {
		if !identifier.MatchString(scheme) || seen[scheme] {
			return errors.New("invalid or duplicate crypto scheme")
		}
		seen[scheme] = true
	}
	return nil
}

func (c Capabilities) Supports(scheme string) bool {
	for _, s := range c.Schemes {
		if s == scheme {
			return true
		}
	}
	return false
}

// Selection qualifies an external scheme so installing a worker cannot override
// built-in AES, none, or translation-container crypto implicitly.
func ParseSelection(value string) (name, scheme string, external bool, err error) {
	if !strings.HasPrefix(value, "provider:") {
		return "", "", false, nil
	}
	parts := strings.Split(value, ":")
	if len(parts) != 3 || !identifier.MatchString(parts[1]) || !identifier.MatchString(parts[2]) {
		return "", "", true, errors.New("expected provider:<registered-name>:<scheme>")
	}
	return parts[1], parts[2], true, nil
}

type Binding struct {
	ID               string          `json:"binding_id" db:"id"`
	ProviderID       int             `json:"provider_id" db:"provider_id"`
	ProviderName     string          `json:"provider_name" db:"provider_name"`
	OperationScopeID int             `json:"operation_scope_id" db:"operation_id"`
	Scheme           string          `json:"scheme" db:"scheme"`
	ProfileRef       string          `json:"profile_ref" db:"profile_ref"`
	SessionRef       string          `json:"session_ref,omitempty" db:"session_ref"`
	Namespace        string          `json:"namespace,omitempty" db:"namespace"`
	StateID          string          `json:"state_id,omitempty" db:"state_id"`
	ProviderJSON     json.RawMessage `json:"provider_json,omitempty" db:"provider_json"`
	AgentConfig      []byte          `json:"agent_config,omitempty" db:"agent_config"`
}

// Request contains only application routing claims and opaque provider input.
// AuthContext is transient; it is excluded from the durable request digest.
type Request struct {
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

func (r Request) Validate() error {
	if r.APIVersion != APIVersion {
		return errors.New("unsupported crypto provider API version")
	}
	if id, err := uuid.Parse(r.RequestID); err != nil || id.String() != r.RequestID {
		return errors.New("invalid crypto request ID")
	}
	if r.OperationScopeID <= 0 {
		return errors.New("crypto operation scope is required")
	}
	if len(r.Message) > MaxMessageBytes || len(r.ProviderJSON) > MaxMessageBytes {
		return errors.New("crypto provider request exceeds limit")
	}
	if len(r.ProviderJSON) > 0 && !json.Valid(r.ProviderJSON) {
		return errors.New("invalid provider JSON")
	}
	if r.Scheme != "" && !identifier.MatchString(r.Scheme) {
		return errors.New("invalid crypto scheme")
	}
	for _, value := range []string{r.PayloadUUID, r.NextUUID} {
		if value != "" {
			if id, err := uuid.Parse(value); err != nil || id.String() != value {
				return errors.New("invalid crypto request UUID")
			}
		}
	}
	switch r.Method {
	case PrepareProfile:
		if !identifier.MatchString(r.Scheme) {
			return errors.New("crypto scheme is required")
		}
	case BeginSession:
		if r.ProfileRef == "" || len(r.Message) == 0 {
			return errors.New("profile and initial message are required")
		}
		if r.PayloadUUID == "" || r.NextUUID == "" {
			return errors.New("crypto routing claims are required")
		}
	case Open, Seal:
		if r.SessionRef == "" || r.Namespace == "" {
			return errors.New("crypto session and namespace are required")
		}
	default:
		return errors.New("unknown crypto provider method")
	}
	for _, value := range []string{r.ProfileRef, r.SessionRef, r.Namespace, r.StateID} {
		if len(value) > 1024 {
			return errors.New("crypto reference exceeds limit")
		}
	}
	return nil
}

type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Rejected explicitly promises that this failure leaves no unresolved
	// cryptographic effect. Empty means unresolved for stateful operations.
	Outcome string `json:"outcome,omitempty"`
}

func (e *Failure) Error() string { return fmt.Sprintf("crypto provider: %s: %s", e.Code, e.Message) }

type Response struct {
	APIVersion       int             `json:"api_version"`
	RequestID        string          `json:"request_id"`
	OperationScopeID int             `json:"operation_scope_id"`
	Success          bool            `json:"success"`
	Error            *Failure        `json:"error,omitempty"`
	ProfileRef       string          `json:"profile_ref,omitempty"`
	SessionRef       string          `json:"session_ref,omitempty"`
	Namespace        string          `json:"namespace,omitempty"`
	StateID          string          `json:"state_id,omitempty"`
	Message          []byte          `json:"message,omitempty"`
	AgentConfig      []byte          `json:"agent_config,omitempty"`
	ProviderJSON     json.RawMessage `json:"provider_json,omitempty"`
	AuthContext      string          `json:"auth_context,omitempty"`
}

func (r Response) Validate(request Request) error {
	if r.APIVersion != APIVersion || r.RequestID != request.RequestID || r.OperationScopeID != request.OperationScopeID || r.AuthContext != request.AuthContext {
		return errors.New("mismatched crypto provider response")
	}
	if !r.Success {
		if r.Error == nil || r.Error.Code == "" {
			return errors.New("invalid crypto provider failure")
		}
		if r.Error.Outcome != "" && r.Error.Outcome != OutcomeRejected && r.Error.Outcome != OutcomeUnresolved {
			return errors.New("invalid crypto provider failure outcome")
		}
		return r.Error
	}
	if r.Error != nil {
		return errors.New("contradictory crypto provider response")
	}
	if len(r.Message) > MaxMessageBytes || len(r.AgentConfig) > MaxMessageBytes || len(r.ProviderJSON) > MaxMessageBytes {
		return errors.New("crypto provider response exceeds limit")
	}
	if len(r.ProviderJSON) > 0 && !json.Valid(r.ProviderJSON) {
		return errors.New("invalid provider response JSON")
	}
	for _, value := range []string{r.ProfileRef, r.SessionRef, r.Namespace, r.StateID} {
		if len(value) > 1024 {
			return errors.New("crypto response reference exceeds limit")
		}
	}
	if request.Method == PrepareProfile && r.ProfileRef == "" {
		return errors.New("provider omitted profile reference")
	}
	if request.Method == BeginSession && (r.SessionRef == "" || r.Namespace == "" || len(r.Message) == 0) {
		return errors.New("provider omitted established session or reply")
	}
	if request.Method == Open || request.Method == Seal {
		for _, identity := range [][2]string{
			{r.ProfileRef, request.ProfileRef},
			{r.SessionRef, request.SessionRef},
			{r.Namespace, request.Namespace},
			{r.StateID, request.StateID},
		} {
			if identity[0] != "" && identity[0] != identity[1] {
				return errors.New("mismatched crypto provider session")
			}
		}
	}
	return nil
}

func RoutingKey(name string) (string, error) {
	if !identifier.MatchString(name) {
		return "", errors.New("invalid crypto provider name")
	}
	return name + "_crypto_provider_rpc", nil
}
