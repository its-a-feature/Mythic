package rabbitmq

import (
	"testing"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/database"
)

func TestCryptoProviderPresenceGate(t *testing.T) {
	previous := database.DB
	t.Cleanup(func() { database.DB = previous })

	database.DB = nil
	if !cryptoProviderBindingsMayExist() {
		t.Fatal("missing database must keep provider checks enabled")
	}

	empty := callbackProviderTestDB(t)
	database.DB = empty
	if cryptoProviderBindingsMayExist() {
		t.Fatal("empty binding table should disable provider checks")
	}
	if err := validatePayloadCryptoProviderRoute(23, "unconfigured"); err != nil {
		t.Fatalf("database without providers ran provider route checks: %v", err)
	}
	if managed, err := payloadRouteUsesCryptoProvider(23, "test-c2"); err != nil || managed {
		t.Fatalf("database without providers reported a provider route: %t %v", managed, err)
	}
	if _, found, err := cachedCryptoProviderExchange(uuid.NewString(), []byte("body"), "test-c2", RabbitMQAuthContext{}, 36, ""); found || err != nil {
		t.Fatalf("database without providers consulted the exchange ledger: %t %v", found, err)
	}

	noteCryptoProviderBinding()
	if !cryptoProviderBindingsMayExist() {
		t.Fatal("a persisted binding must re-enable provider checks")
	}

	populated := callbackProviderTestDB(t)
	if _, err := populated.Exec(`INSERT INTO crypto_provider_binding(id,operation_id,scheme,session_ref) VALUES ($1,17,'example','')`, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	database.DB = populated
	if !cryptoProviderBindingsMayExist() {
		t.Fatal("a replaced database handle with bindings must be checked again")
	}

	broken := callbackProviderTestDB(t)
	if _, err := broken.Exec(`DROP TABLE crypto_provider_binding CASCADE`); err != nil {
		t.Fatal(err)
	}
	database.DB = broken
	if !cryptoProviderBindingsMayExist() {
		t.Fatal("a failed presence check must keep provider checks enabled")
	}
}
