package rabbitmq

import (
	"sync"

	"github.com/its-a-feature/Mythic/database"
	"github.com/jmoiron/sqlx"
)

// cryptoProviderPresence lets deployments without providers skip the provider route
// checks entirely. It tracks whether any provider binding may be stored in the
// database. The answer becomes true when a binding is persisted and never goes
// back to false while the same database handle is in use. Every provider route,
// staging row, and exchange row references a binding, so "no bindings" means
// none of the checks can apply.
//
// The state is keyed to the current database handle so a replaced handle
// (tests or a reconnect) is checked again. A failed check counts as "bindings
// may exist", which keeps the checks enabled.
var cryptoProviderPresence struct {
	sync.Mutex
	db     *sqlx.DB
	exists bool
}

func cryptoProviderBindingsMayExist() bool {
	db := database.DB
	if db == nil {
		return true
	}
	cryptoProviderPresence.Lock()
	defer cryptoProviderPresence.Unlock()
	if cryptoProviderPresence.db != db {
		var exists bool
		if err := db.Get(&exists, `SELECT EXISTS (SELECT 1 FROM crypto_provider_binding)`); err != nil {
			exists = true
		}
		cryptoProviderPresence.db, cryptoProviderPresence.exists = db, exists
	}
	return cryptoProviderPresence.exists
}

// noteCryptoProviderBinding must run before a binding is inserted, so no reader
// can observe a committed binding while the cached answer is still false.
func noteCryptoProviderBinding() {
	db := database.DB
	cryptoProviderPresence.Lock()
	defer cryptoProviderPresence.Unlock()
	cryptoProviderPresence.db, cryptoProviderPresence.exists = db, true
}
