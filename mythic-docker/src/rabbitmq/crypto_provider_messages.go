package rabbitmq

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var errCryptoCallbackExchangePending = errors.New("another callback exchange is being dispatched; retry after its response is saved")

// errCryptoCallbackDispatchUnresolved: an identical retry met a claimed exchange
// with no saved response whose owner may still be dispatching it.
var errCryptoCallbackDispatchUnresolved = errors.New("crypto callback dispatch outcome is unresolved; this packet cannot be replayed")

// errCryptoCallbackDispatchAbandoned: as above, but the exchange is released or
// past its lease, so no owner will save a response. The retry gets a
// replacement reply instead (see replaceAbandonedCryptoProviderDispatch).
var errCryptoCallbackDispatchAbandoned = errors.New("crypto callback dispatch was abandoned before its response was saved")

// cryptoExchangeAbandonedSQL selects exchanges no owner is still working on.
// leaseParam is the placeholder that carries the lease in seconds.
func cryptoExchangeAbandonedSQL(leaseParam string) string {
	return `(released_at IS NOT NULL OR created_at <= now() - make_interval(secs => ` + leaseParam + `))`
}

var (
	// An exchange admits one application dispatch per route. A claim stops
	// blocking the route once its owner releases it after a failure, or once this
	// lease expires if the owner crashed. The lease exceeds one exchange's worst
	// case: Open, translation and Seal RPCs, each with three timed-out attempts.
	// Providers must retain results at least this long, so a request repeated
	// for a live exchange always finds its saved result.
	cryptoExchangeLease = provider.MinResultRetentionSeconds * time.Second
	// A packet that meets another packet's live exchange waits this long for it
	// before returning a retryable conflict.
	cryptoExchangeAdmissionWait = RPC_TIMEOUT
	cryptoExchangeAdmissionPoll = 50 * time.Millisecond
)

type blockingCryptoProviderExchange struct {
	RequestID string `db:"request_id"`
	Resumable bool   `db:"resumable"`
}

// findBlockingCryptoProviderExchange returns another packet's live exchange on
// this route: unanswered, not released, and within its lease.
func findBlockingCryptoProviderExchange(q sqlx.Queryer, exchange cryptoProviderExchange) (*blockingCryptoProviderExchange, error) {
	var blocking blockingCryptoProviderExchange
	err := sqlx.Get(q, &blocking, `SELECT request_id,(dispatch_response IS NOT NULL OR seal_input IS NOT NULL) resumable
		FROM crypto_provider_exchange WHERE binding_id=$1 AND route_uuid=$2 AND request_id<>$3
		AND response IS NULL AND released_at IS NULL AND created_at > now() - make_interval(secs => $4)
		ORDER BY created_at LIMIT 1`,
		exchange.BindingID, exchange.RouteUUID, exchange.RequestID, cryptoExchangeLease.Seconds())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &blocking, nil
}

// awaitCryptoProviderAdmission waits while another packet's exchange on this
// route is live. If it is still live at the deadline and its application
// response is already saved, it is resumed here exactly as an identical agent
// retry would resume it; the provider returns the same result for the same seal
// request ID. An exchange that is still dispatching keeps blocking until its
// owner finishes or releases it, or its lease expires.
func awaitCryptoProviderAdmission(info *cachedUUIDInfo, exchange cryptoProviderExchange, auth RabbitMQAuthContext, deadline time.Time) error {
	resumed := false
	for {
		blocking, err := findBlockingCryptoProviderExchange(database.DB, exchange)
		if err != nil {
			return err
		}
		if blocking == nil {
			return nil
		}
		if time.Now().Before(deadline) {
			time.Sleep(cryptoExchangeAdmissionPoll)
			continue
		}
		if !blocking.Resumable || resumed {
			return errCryptoCallbackExchangePending
		}
		resumed = true
		if _, err := completeCryptoProviderExchange(providerRequestCache(info, blocking.RequestID), blocking.RequestID, auth); err != nil {
			return errCryptoCallbackExchangePending
		}
	}
}

// claimCryptoProviderCallbackExchangeWhenAdmitted retries a claim that lost to
// another packet's exchange until that exchange stops blocking or the
// admission deadline passes.
func claimCryptoProviderCallbackExchangeWhenAdmitted(info *cachedUUIDInfo, exchange cryptoProviderExchange, auth RabbitMQAuthContext, deadline time.Time) (bool, error) {
	for {
		claimed, err := claimCryptoProviderCallbackExchange(exchange, info.OperationID)
		if !errors.Is(err, errCryptoCallbackExchangePending) {
			return claimed, err
		}
		if err := awaitCryptoProviderAdmission(info, exchange, auth, deadline); err != nil {
			return false, err
		}
	}
}

// releaseCryptoProviderExchange is called only by the request that claimed the
// exchange, after a failure it observed. The exchange stops blocking the route;
// an identical retry of its packet can still resume a saved response.
func releaseCryptoProviderExchange(requestID string) {
	if _, err := database.DB.Exec(`UPDATE crypto_provider_exchange SET released_at=now()
		WHERE request_id=$1 AND response IS NULL AND released_at IS NULL`, requestID); err != nil {
		logging.LogError(err, "Failed to release crypto provider exchange", "request_id", requestID)
	}
}

// releaseOrphanedCryptoProviderExchanges releases every claimed, unanswered
// exchange. The ledger assumes a single Mythic backend, so at startup no
// process is still dispatching any of them. Left alone, each would block its
// route until its lease expires. Deployments without provider bindings do
// nothing.
func releaseOrphanedCryptoProviderExchanges() {
	if database.DB == nil || !cryptoProviderBindingsMayExist() {
		return
	}
	released, err := database.DB.Exec(`UPDATE crypto_provider_exchange SET released_at=now()
		WHERE response IS NULL AND released_at IS NULL`)
	if err != nil {
		logging.LogError(err, "Failed to release crypto provider exchanges left by a previous process")
		return
	}
	if count, err := released.RowsAffected(); err == nil && count > 0 {
		logging.LogInfo("Released crypto provider exchanges left by a previous process", "count", count)
	}
}

// completeCryptoProviderExchange seals an exchange's saved response and records
// the protected reply. local is the request-local view for requestID: the
// owner's own view (dispatch may have updated it, e.g. with a new callback) or
// a fresh view when resuming another packet's exchange. If another request
// recorded the reply first, that reply is returned; the provider produced it
// for the same seal request ID.
func completeCryptoProviderExchange(local *cachedUUIDInfo, requestID string, auth RabbitMQAuthContext) ([]byte, error) {
	sealed, replaced, err := sealCryptoProviderExchange(local, requestID, auth)
	if err != nil {
		warnCryptoProviderCallbackFailure(local, "seal", err)
	}
	if errors.Is(err, errCryptoCallbackDispatchAbandoned) {
		sealed, err = replaceAbandonedCryptoProviderDispatch(local, requestID, auth)
	} else if err != nil && !replaced && cryptoProviderSealIsFinal(err) {
		sealed, err = replaceRejectedCryptoProviderReply(local, requestID, auth, err)
	}
	if err != nil {
		return nil, err
	}
	updated, err := database.DB.Exec(`UPDATE crypto_provider_exchange SET response=$2,session_binding_id=$3,seal_input=NULL,dispatch_response=NULL,carried_task_ids=NULL
		WHERE request_id=$1 AND response IS NULL`, requestID, sealed, local.CryptoProviderBindingID)
	if err != nil {
		return nil, err
	}
	if count, err := updated.RowsAffected(); err != nil || count == 1 {
		return sealed, err
	}
	var recorded []byte
	if err := database.DB.Get(&recorded, `SELECT response FROM crypto_provider_exchange WHERE request_id=$1`, requestID); err != nil {
		return nil, err
	}
	if len(recorded) == 0 {
		return nil, errors.New("crypto callback response is unavailable")
	}
	return recorded, nil
}

// Admission runs after authenticated Open, without retaining a database
// connection during native RPC or application dispatch. The binding row lock
// serializes the pending-check and insertion between concurrent requests.
func claimCryptoProviderCallbackExchange(exchange cryptoProviderExchange, operationID int) (bool, error) {
	// Each query after the row lock must see the previous owner's committed
	// ledger insertion, even if the deployment uses a different DB default.
	tx, err := database.DB.BeginTxx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var bindingID string
	if err := tx.Get(&bindingID, `SELECT id FROM crypto_provider_binding
		WHERE id=$1 AND operation_id=$2 FOR UPDATE`, exchange.BindingID, operationID); err != nil {
		return false, err
	}
	var duplicate bool
	if err := tx.Get(&duplicate, `SELECT EXISTS(SELECT 1 FROM crypto_provider_exchange WHERE request_id=$1)`, exchange.RequestID); err != nil {
		return false, err
	}
	if duplicate {
		// An identical Open is idempotent; its losing duplicate never fences
		// the request that already owns application dispatch.
		return false, nil
	}
	blocking, err := findBlockingCryptoProviderExchange(tx, exchange)
	if err != nil {
		return false, err
	}
	if blocking != nil {
		// This protects application dispatch, not cryptographic state. The
		// provider retains Open's result under the same request ID for retry.
		return false, errCryptoCallbackExchangePending
	}
	claim, err := tx.Exec(`INSERT INTO crypto_provider_exchange(binding_id,route_uuid,input_digest,request_id,next_uuid)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(binding_id,route_uuid,input_digest) DO NOTHING`,
		exchange.BindingID, exchange.RouteUUID, exchange.InputDigest, exchange.RequestID, exchange.NextUUID)
	if err != nil {
		return false, err
	}
	claimed, err := claim.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return claimed == 1, nil
}

// reclaimAbandonedCryptoProviderCheckin takes over a staging-route exchange
// whose owner stopped before it saved a response: the claim was released or
// its lease expired, and nothing was saved. A check-in can be dispatched
// again, unlike other messages: the provider answers the same open request
// from its saved result, and creating the callback finds the one the session
// already has. Like a claim, it waits for no other packet's live exchange on
// the route. It reports whether the caller now owns the exchange.
func reclaimAbandonedCryptoProviderCheckin(exchange cryptoProviderExchange, operationID int) (bool, error) {
	tx, err := database.DB.BeginTxx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var bindingID string
	if err := tx.Get(&bindingID, `SELECT id FROM crypto_provider_binding
		WHERE id=$1 AND operation_id=$2 FOR UPDATE`, exchange.BindingID, operationID); err != nil {
		return false, err
	}
	blocking, err := findBlockingCryptoProviderExchange(tx, exchange)
	if err != nil {
		return false, err
	}
	if blocking != nil {
		return false, errCryptoCallbackExchangePending
	}
	reclaim, err := tx.Exec(`UPDATE crypto_provider_exchange SET released_at=NULL,created_at=now()
		WHERE request_id=$1 AND dispatch_response IS NULL AND seal_input IS NULL AND response IS NULL
		AND `+cryptoExchangeAbandonedSQL("$2"), exchange.RequestID, cryptoExchangeLease.Seconds())
	if err != nil {
		return false, err
	}
	reclaimed, err := reclaim.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return reclaimed == 1, nil
}

// Retain a complete callback exchange before releasing its ciphertext. A client
// can then retry identical transport bytes without opening the same native
// record or dispatching its application message a second time.
func processCryptoProviderCallback(input *AgentMessageRawInput, info *cachedUUIDInfo, body []byte, width int, auth RabbitMQAuthContext) recursiveProcessAgentMessageResponse {
	return processCryptoProviderCallbackWithHandler(input, info, body, width, auth, processAgentMessageContent)
}

func processCryptoProviderCallbackWithHandler(input *AgentMessageRawInput, info *cachedUUIDInfo, body []byte, width int, auth RabbitMQAuthContext, dispatch func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{}) recursiveProcessAgentMessageResponse {
	result := recursiveProcessAgentMessageResponse{
		OuterUuid: info.UUID, OuterUuidIsCallback: info.UUIDType == UUIDTYPECALLBACK,
		TrackingID: input.TrackingID, AgentUUIDSize: width,
	}
	if width != info.PayloadTypeMessageUUIDLength || auth.OperationID != info.OperationID {
		result.Err = errors.New("crypto callback routing metadata mismatch")
		return result
	}
	// Admission below serializes dispatch for the route. Do not hold a local
	// striped mutex across dispatch: recursive P2P packets can use the same
	// stripe, and independent outer paths can traverse sessions in reverse order.
	exchange, err := cryptoProviderExchangeForRequest(info.CryptoProviderBindingID, info.UUID, body)
	if err != nil {
		result.Err = err
		return result
	}
	if len(exchange.Response) > 0 {
		result.Message = exchange.Response
		return result
	}
	local := providerRequestCache(info, exchange.RequestID)
	deadline := time.Now().Add(cryptoExchangeAdmissionWait)
	if err = awaitCryptoProviderAdmission(info, exchange, auth, deadline); err != nil {
		result.Err = err
		return result
	}
	var exists bool
	if err = database.DB.Get(&exists, `SELECT EXISTS(SELECT 1 FROM crypto_provider_exchange WHERE request_id=$1)`, exchange.RequestID); err != nil {
		result.Err = err
		return result
	}
	owner := false
	var response map[string]interface{}
	reclaimed := false
	if exists && info.UUIDType == UUIDTYPESTAGING {
		if reclaimed, err = reclaimAbandonedCryptoProviderCheckin(exchange, info.OperationID); err != nil {
			result.Err = err
			return result
		}
	}
	if !exists || reclaimed {
		// A reclaimed exchange stops blocking its route again if this attempt
		// fails before dispatch.
		fail := func(err error) recursiveProcessAgentMessageResponse {
			if reclaimed {
				releaseCryptoProviderExchange(exchange.RequestID)
			}
			result.Err = err
			return result
		}
		decrypted, openErr := DecryptMessageWithAuthContext(local, &body, auth)
		noteCryptoProviderAnswer(info, openErr)
		if openErr != nil {
			warnCryptoProviderCallbackFailure(info, "open", openErr)
			return fail(openErr)
		}
		if info.UUIDType == UUIDTYPESTAGING && decrypted["action"] != "checkin" {
			return fail(errors.New("staged crypto session requires checkin"))
		}
		if !reclaimed {
			// Only authenticated packets allocate a ledger row. Winning this
			// claim grants one dispatch; a losing packet waits for the route
			// instead of discarding its already-opened message.
			claimed, claimErr := claimCryptoProviderCallbackExchangeWhenAdmitted(info, exchange, auth, deadline)
			if claimErr != nil {
				result.Err = claimErr
				return result
			}
			if !claimed {
				result.Err = errors.New("crypto callback exchange is already being processed; retry the original packet")
				return result
			}
		}
		owner = true
		if input.UpdateCheckinTime {
			UpdateCallbackEdgesAndCheckinTime(info)
		}
		response = dispatch(input, local, decrypted, &result)
		if result.Err != nil {
			// A returned application error is a known dispatch outcome. Preserve
			// it just like success instead of leaving an unresolvable claim.
			if response == nil {
				response = make(map[string]interface{})
			}
			response["status"], response["error"] = "error", result.Err.Error()
			response["action"] = decrypted["action"]
			result.Err = nil
		}
		if response == nil {
			response = map[string]interface{}{"status": "error", "error": "empty application response", "action": decrypted["action"]}
		}
		encoded, encodeErr := json.Marshal(response)
		if encodeErr != nil {
			// Dispatch ran but its response cannot be kept, so no retry can
			// resume it. Stop blocking the route; this message's reply is lost,
			// as a lost reply is under built-in crypto.
			releaseCryptoProviderExchange(exchange.RequestID)
			result.Err = encodeErr
			return result
		}
		// Translation can time out after dispatch has consumed tasks or proxy
		// queues. Save the logical response before any fallible translation.
		// A retry may already have replaced this reply if dispatch outlived
		// the lease; that replacement is the exchange's answer and stays.
		// The carried task IDs let a reply the provider refuses fail the tasks
		// it would have delivered, even after a restart or a translation.
		saved, saveErr := database.DB.Exec(`UPDATE crypto_provider_exchange SET dispatch_response=$2,carried_task_ids=$3
			WHERE request_id=$1 AND response IS NULL AND reply_replaced_at IS NULL`, exchange.RequestID, encoded, pq.Array(carriedTaskIDsInResponse(response)))
		if saveErr != nil {
			releaseCryptoProviderExchange(exchange.RequestID)
			result.Err = saveErr
			return result
		}
		if count, countErr := saved.RowsAffected(); countErr == nil && count == 0 {
			logging.LogWarning("Crypto provider callback dispatch finished after its reply was replaced", "request_id", exchange.RequestID, "callback_id", info.CallbackID)
		}
	}
	result.Message, result.Err = completeCryptoProviderExchange(local, exchange.RequestID, auth)
	if result.Err != nil {
		result.Message = nil
		// A seal that definitely had no effect releases the route; an ambiguous
		// one keeps blocking it until a retry or a waiting packet resumes the
		// same seal request, or the lease expires.
		if owner && cryptoProviderOutcomeIsDefinite(result.Err) {
			releaseCryptoProviderExchange(exchange.RequestID)
		}
	}
	return result
}
