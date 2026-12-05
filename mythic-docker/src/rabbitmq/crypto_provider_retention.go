package rabbitmq

import (
	"time"

	"github.com/its-a-feature/Mythic/database"
	"github.com/its-a-feature/Mythic/logging"
)

const (
	cryptoProviderRetentionInterval = time.Minute
	cryptoProviderRetentionBatch    = 1000
	// Bounds one pass so a large backlog is removed over several intervals.
	cryptoProviderRetentionMaxBatches = 50
)

// startCryptoProviderLedgerMaintenance runs during startup, before Mythic
// accepts agent messages. It releases the claims no process owns any more and
// starts retention pruning.
func startCryptoProviderLedgerMaintenance() {
	releaseOrphanedCryptoProviderExchanges()
	go startCryptoProviderRetention()
}

// startCryptoProviderRetention removes retained exchange replies and provider
// operation results once they are older than the owning provider's advertised
// result_retention_seconds. Deployments without provider bindings do nothing.
func startCryptoProviderRetention() {
	ticker := time.NewTicker(cryptoProviderRetentionInterval)
	defer ticker.Stop()
	for range ticker.C {
		if database.DB == nil || !cryptoProviderBindingsMayExist() {
			continue
		}
		if err := pruneCryptoProviderRetainedResults(); err != nil {
			logging.LogError(err, "Failed to prune retained crypto provider results")
		}
	}
}

// Within the retention window an identical retry is answered from the ledger.
// After it Mythic treats a replayed packet as new, and the provider decides
// whether it can be opened again. Only callback-session exchanges are removed.
// Three kinds of row are kept whatever their age:
//   - payload-route establishment rows, one small record per session;
//   - exchanges that may still be in flight (unanswered, unreleased, within
//     their lease);
//   - the newest exchange of each route. An agent that never received its last
//     reply resends that packet when it next reaches Mythic, however much later
//     that is, and a provider with replay protection refuses to open it again.
//     Only the ledger can still answer it.
const pruneCryptoProviderExchangesSQL = `DELETE FROM crypto_provider_exchange WHERE ctid IN (
	SELECT e.ctid FROM crypto_provider_exchange e
	JOIN crypto_provider_binding b ON b.id=e.binding_id
	JOIN consuming_container c ON c.id=b.provider_id
	WHERE b.profile_id IS NOT NULL
	AND (e.response IS NOT NULL OR e.released_at IS NOT NULL OR e.created_at < now() - make_interval(secs => $1))
	AND e.created_at < now() - make_interval(secs => (c.crypto_capabilities->>'result_retention_seconds')::int)
	AND EXISTS (SELECT 1 FROM crypto_provider_exchange newer
		WHERE newer.binding_id=e.binding_id AND newer.route_uuid=e.route_uuid AND newer.created_at > e.created_at)
	LIMIT $2)`

const pruneCryptoProviderResultsSQL = `DELETE FROM crypto_provider_result WHERE ctid IN (
	SELECT r.ctid FROM crypto_provider_result r
	JOIN consuming_container c ON c.id=r.provider_id
	WHERE r.created_at < now() - make_interval(secs => (c.crypto_capabilities->>'result_retention_seconds')::int)
	LIMIT $1)`

func pruneCryptoProviderRetainedResults() error {
	for _, prune := range []struct {
		query string
		args  []interface{}
	}{
		{pruneCryptoProviderExchangesSQL, []interface{}{cryptoExchangeLease.Seconds(), cryptoProviderRetentionBatch}},
		{pruneCryptoProviderResultsSQL, []interface{}{cryptoProviderRetentionBatch}},
	} {
		for range cryptoProviderRetentionMaxBatches {
			result, err := database.DB.Exec(prune.query, prune.args...)
			if err != nil {
				return err
			}
			deleted, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if deleted < cryptoProviderRetentionBatch {
				break
			}
		}
	}
	return nil
}
