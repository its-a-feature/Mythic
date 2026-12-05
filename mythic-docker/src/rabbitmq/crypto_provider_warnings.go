package rabbitmq

import (
	"errors"
	"fmt"
	"sync"

	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
)

// cryptoProviderEvents delivers event-log updates in the order they were
// raised, without blocking message processing. A warning and the update that
// later resolves it must reach the event log in that order.
var cryptoProviderEvents = make(chan func(), 256)

func init() {
	go func() {
		for deliver := range cryptoProviderEvents {
			deliver()
		}
	}()
}

// queueCryptoProviderEvent reports false when the queue is full and the update
// was dropped.
func queueCryptoProviderEvent(deliver func()) bool {
	select {
	case cryptoProviderEvents <- deliver:
		return true
	default:
		return false
	}
}

// sendCryptoProviderWarning writes one warning to the operation event log.
// Package tests replace it to observe warnings.
var sendCryptoProviderWarning = func(message string, operationID int, source string) {
	queueCryptoProviderEvent(func() {
		SendAllOperationsMessage(message, operationID, source, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
	})
}

// resolveCryptoProviderWarning marks a source's unresolved warning as resolved
// and reports whether the update was queued. Package tests replace it.
var resolveCryptoProviderWarning = func(source string, operationID int) bool {
	return queueCryptoProviderEvent(func() { ResolveAllOperationsMessageBySource(source, operationID) })
}

// cryptoProviderUnanswered holds the sources of "unavailable" warnings this
// process raised and has not yet resolved, with their operation IDs. It is
// not persisted: a warning raised before a Mythic restart stays unresolved
// until an operator resolves it.
var cryptoProviderUnanswered = struct {
	sync.Mutex
	sources map[string]int
}{sources: map[string]int{}}

func cryptoProviderWarningSource(info *cachedUUIDInfo, kind string) string {
	return "crypto_provider_" + kind + ":" + info.UUID
}

// warnCryptoProviderCallback warns operators about a provider-managed route.
// The source names the route and the kind of problem, so repeats collapse into
// one unresolved event-log entry whose count grows.
func warnCryptoProviderCallback(info *cachedUUIDInfo, kind, message string) {
	sendCryptoProviderWarning(message, info.OperationID, cryptoProviderWarningSource(info, kind))
}

func cryptoProviderRouteName(info *cachedUUIDInfo) string {
	if info.UUIDType == UUIDTYPECALLBACK {
		return fmt.Sprintf("callback %d", info.CallbackDisplayID)
	}
	return "route " + info.UUID
}

func cryptoProviderName(info *cachedUUIDInfo) string {
	if info.CryptoProvider == nil {
		return ""
	}
	return info.CryptoProvider.ProviderName
}

// cryptoProviderFailureSummary describes a failed provider call by its code
// and outcome only. It never includes message contents or the provider's
// free-text description.
func cryptoProviderFailureSummary(err error) string {
	var failure *provider.Failure
	switch {
	case errors.As(err, &failure):
		outcome := failure.Outcome
		if outcome == "" {
			outcome = provider.OutcomeUnresolved
		}
		code := failure.Code
		if len(code) > 128 {
			code = code[:128]
		}
		return fmt.Sprintf("code %q, outcome %s", code, outcome)
	case errors.Is(err, errCryptoProviderRequestTooLarge):
		return "the request is too large to send"
	case errors.Is(err, errCryptoProviderUnavailable):
		return "no reply from the provider"
	default:
		return "invalid provider reply"
	}
}

// warnCryptoProviderCallbackFailure reports a failed open or seal on a route
// that has a provider session: a provider failure with its code and outcome,
// an unavailable provider, or a reply Mythic could not accept. Failures Mythic
// raised before sending anything are not provider problems and are not
// reported here.
func warnCryptoProviderCallbackFailure(info *cachedUUIDInfo, method string, err error) {
	var failure *provider.Failure
	switch {
	case errors.As(err, &failure):
		warnCryptoProviderCallback(info, "failure", fmt.Sprintf("Crypto provider %s failed to %s a message for %s: %s.",
			cryptoProviderName(info), method, cryptoProviderRouteName(info), cryptoProviderFailureSummary(err)))
	case errors.Is(err, errCryptoProviderUnavailable):
		warnCryptoProviderUnavailable(info, method+" a message")
	default:
		warnCryptoProviderInvalidReply(info, method+" a message", err)
	}
}

// warnCryptoProviderInvalidReply reports a reply Mythic received but could not
// accept, and does nothing for any other error. The reason is Mythic's own
// description of what was wrong, never the reply's contents. action completes
// "a request to ...".
func warnCryptoProviderInvalidReply(info *cachedUUIDInfo, action string, err error) {
	var invalid cryptoProviderInvalidReplyError
	if !errors.As(err, &invalid) {
		return
	}
	warnCryptoProviderCallback(info, "invalid_reply", fmt.Sprintf(
		"Crypto provider %s answered a request to %s for %s with a reply Mythic cannot accept (%s). The outcome of that request is unknown. Check that the provider implements this Mythic's crypto provider API.",
		cryptoProviderName(info), action, cryptoProviderRouteName(info), invalid.error))
}

// action completes "a request to ...", for example "open a message". The
// warning stays unresolved until the provider answers for this route again
// (see noteCryptoProviderAnswer).
func warnCryptoProviderUnavailable(info *cachedUUIDInfo, action string) {
	source := cryptoProviderWarningSource(info, "unavailable")
	cryptoProviderUnanswered.Lock()
	defer cryptoProviderUnanswered.Unlock()
	cryptoProviderUnanswered.sources[source] = info.OperationID
	sendCryptoProviderWarning(fmt.Sprintf("Crypto provider %s did not answer a request to %s for %s. Check that its container is running.",
		cryptoProviderName(info), action, cryptoProviderRouteName(info)), info.OperationID, source)
}

// noteCryptoProviderAnswer takes the outcome of one provider call for a route.
// If the provider answered, with a result, with a failure of its own, or with
// a reply Mythic could not accept, the route's "unavailable" warning is
// resolved, so a later outage starts a new event-log entry instead of adding
// to a stale one. Other errors raised by Mythic, including a call that got no
// reply, are not answers.
func noteCryptoProviderAnswer(info *cachedUUIDInfo, err error) {
	var failure *provider.Failure
	var invalid cryptoProviderInvalidReplyError
	if err != nil && !errors.As(err, &failure) && !errors.As(err, &invalid) {
		return
	}
	source := cryptoProviderWarningSource(info, "unavailable")
	cryptoProviderUnanswered.Lock()
	defer cryptoProviderUnanswered.Unlock()
	operationID, waiting := cryptoProviderUnanswered.sources[source]
	if !waiting {
		return
	}
	// A dropped update leaves the source recorded, so the next answer retries.
	if resolveCryptoProviderWarning(source, operationID) {
		delete(cryptoProviderUnanswered.sources, source)
	}
}
