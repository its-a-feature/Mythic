package rabbitmq

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/its-a-feature/Mythic/authorization"
	"github.com/its-a-feature/Mythic/database"
	"github.com/jmoiron/sqlx"
)

func TestCredentialTaskReferencesRequireReadScope(t *testing.T) {
	// A closed database distinguishes a lookup from a scope rejection without a live server.
	db, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	previousDB := database.DB
	database.DB = sqlx.NewDb(db, "postgres")
	t.Cleanup(func() { database.DB = previousDB })

	const missingScope = "missing required scope: credential.read"
	const lookupError = "failed to resolve credential references: sql: database is closed"
	for _, test := range []struct {
		name, field, wantError string
		scopes                 []string
	}{
		{name: "metadata without scopes", field: "account", wantError: missingScope},
		{name: "raw value without scopes", field: "credential", wantError: missingScope},
		{name: "structured value without scopes", wantError: missingScope},
		{name: "raw value with read scope", field: "credential", scopes: []string{authorization.SCOPE_CREDENTIAL_READ}, wantError: lookupError},
		{name: "structured value with read scope", scopes: []string{authorization.SCOPE_CREDENTIAL_READ}, wantError: lookupError},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := (credentialTaskReferenceProvider{}).BatchResolveTaskReferences(
				taskReferenceResolveContext{OperationID: 7, AuthContext: RabbitMQAuthContext{OperationID: 7, SourceScopes: test.scopes}},
				[]taskReference{{Keyword: "cred", Selector: "1", Field: test.field}},
			)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("expected %q, got %v", test.wantError, err)
			}
		})
	}
}
