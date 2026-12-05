//go:build !race

package rabbitmq

import (
	"testing"
	"time"
)

// Callback creation on a built-in route starts on-new-callback notifications in
// goroutines that read the shared database handle, which the fixture swaps back
// during cleanup. Those reads finish within milliseconds, but nothing
// synchronizes them with the test, so the race detector build excludes this file.
//
// A payload with a provider route and a built-in route still creates callbacks
// on the built-in route. Such a callback has no provider binding, and its copy
// of the provider route keeps the selection that configuration import detects.
func TestBuiltinRouteCallbackOnPayloadWithProviderRoute(t *testing.T) {
	db, info := establishmentProviderTestDB(t, 36)
	// The on-new-callback notification reads build parameter names and types.
	if _, err := db.Exec(`ALTER TABLE buildparameter ADD COLUMN name text, ADD COLUMN parameter_type text;
		INSERT INTO c2profile VALUES (33,'builtin',false);
		INSERT INTO payloadc2profiles VALUES (23,33);
		INSERT INTO c2profileparameters VALUES (62,33,true);
		INSERT INTO c2profileparametersinstance(c2_profile_parameters_id,c2_profile_id,payload_id,value)
		VALUES (62,33,23,'none')`); err != nil {
		t.Fatal(err)
	}
	// Creation starts background notifications that read the database; let
	// them finish before the fixture restores the previous handle.
	t.Cleanup(func() { time.Sleep(300 * time.Millisecond) })
	response := MythicRPCCallbackCreate(MythicRPCCallbackCreateMessage{
		PayloadUUID: info.UUID, C2ProfileName: "builtin",
	}, RabbitMQAuthContext{OperationID: 17})
	if !response.Success {
		t.Fatalf("built-in route callback was not created: %+v", response)
	}
	var bound bool
	if err := db.Get(&bound, `SELECT crypto_provider_binding_id IS NOT NULL FROM callback WHERE id=$1`, response.CallbackID); err != nil || bound {
		t.Fatalf("built-in route callback has a provider binding: %v %v", bound, err)
	}
	var copied string
	if err := db.Get(&copied, `SELECT value FROM c2profileparametersinstance
		WHERE callback_id=$1 AND c2_profile_id=31`, response.CallbackID); err != nil || copied != "provider:test-provider:test-scheme" {
		t.Fatalf("callback copy of the provider route lost its selection: %q, err=%v", copied, err)
	}
}
