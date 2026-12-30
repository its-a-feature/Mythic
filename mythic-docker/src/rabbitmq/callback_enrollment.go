package rabbitmq

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/jmoiron/sqlx"
)

type callbackEnrollment struct {
	mu       sync.Mutex
	resetAt  time.Time
	settings database.CallbackSpamProtectionSettings
	created  []time.Time
}

var (
	callbackEnrollmentsMutex sync.Mutex
	callbackEnrollments      = make(map[string]*callbackEnrollment)
)

// Keep a stable lock and reset cutoff for each payload for the life of the process.
func callbackEnrollmentFor(payloadUUID string) *callbackEnrollment {
	callbackEnrollmentsMutex.Lock()
	defer callbackEnrollmentsMutex.Unlock()
	enrollment := callbackEnrollments[payloadUUID]
	if enrollment == nil {
		enrollment = &callbackEnrollment{}
		callbackEnrollments[payloadUUID] = enrollment
	}
	return enrollment
}

// UpdatePayloadCallbackEnrollment serializes a payload update with enrollment.
// The update returns the database time of a committed re-enable, or the zero time.
func UpdatePayloadCallbackEnrollment(payloadUUID string, update func() (time.Time, error)) error {
	enrollment := callbackEnrollmentFor(payloadUUID)
	enrollment.mu.Lock()
	defer enrollment.mu.Unlock()
	reset, err := update()
	if err == nil && !reset.IsZero() {
		enrollment.resetAt = reset
		enrollment.created = nil
	}
	return err
}

func (enrollment *callbackEnrollment) recentCallbacks(tx *sqlx.Tx, payloadID int, now time.Time, settings database.CallbackSpamProtectionSettings) (uint32, error) {
	cutoff := now.Add(-time.Duration(settings.Seconds) * time.Second)
	if enrollment.resetAt.After(cutoff) {
		cutoff = enrollment.resetAt
	}
	if enrollment.settings != settings {
		var created []time.Time
		if err := tx.Select(&created, `SELECT init_callback FROM callback
			WHERE registered_payload_id=$1 AND init_callback>$2
			ORDER BY init_callback DESC LIMIT $3`, payloadID, cutoff, settings.Limit); err != nil {
			return 0, err
		}
		slices.Reverse(created)
		enrollment.settings = settings
		enrollment.created = created
	} else {
		expired := 0
		for expired < len(enrollment.created) && !enrollment.created[expired].After(cutoff) {
			expired++
		}
		enrollment.created = enrollment.created[expired:]
	}
	return uint32(len(enrollment.created)), nil
}

func enrollCallback(callback *databaseStructs.Callback, payloadUUID string) error {
	enrollment := callbackEnrollmentFor(payloadUUID)
	enrollment.mu.Lock()
	defer enrollment.mu.Unlock()

	settings := database.GetCallbackSpamProtectionSettings()
	protectionEnabled := settings.Seconds > 0 && settings.Limit > 0
	transaction, err := database.DB.Beginx()
	if err != nil {
		logging.LogError(err, "Failed to begin callback creation transaction")
		return err
	}
	defer transaction.Rollback()

	// Keep payload and operation eligibility locked through the insert or block.
	var now time.Time
	err = transaction.Get(&now, `SELECT statement_timestamp()::timestamp
		FROM payload p JOIN operation o ON o.id=p.operation_id
		WHERE p.id=$1 AND p.operation_id=$2 AND NOT p.deleted
		AND p.callback_allowed AND NOT o.complete FOR NO KEY UPDATE OF p FOR SHARE OF o`,
		callback.RegisteredPayloadID, callback.OperationID)
	if err != nil {
		return errors.New("callback creation is not allowed")
	}
	if protectionEnabled {
		count, err := enrollment.recentCallbacks(transaction, callback.RegisteredPayloadID, now, settings)
		if err != nil {
			logging.LogError(err, "Failed to load callback creation history", "payload_uuid", payloadUUID)
			return err
		}
		if count >= settings.Limit {
			if _, err := transaction.Exec(`UPDATE payload SET callback_allowed=false WHERE id=$1`, callback.RegisteredPayloadID); err != nil {
				logging.LogError(err, "Failed to block callback creation", "payload_uuid", payloadUUID)
				return err
			}
			if err := transaction.Commit(); err != nil {
				logging.LogError(err, "Failed to commit callback creation block", "payload_uuid", payloadUUID)
				return err
			}
			message := fmt.Sprintf("Payload %s was blocked from creating new callbacks after reaching %d callbacks in %d seconds.", payloadUUID, settings.Limit, settings.Seconds)
			//source := fmt.Sprintf("callback_spam_protection_%s", payloadUUID)
			//go SendAllOperationsMessageWithAuth(message, callback.OperationID, source, database.MESSAGE_LEVEL_INFO, true, authContext)
			return errors.New(message)
		}
	}

	statement, err := transaction.PrepareNamed(`
		INSERT INTO callback
		(host, pid, ip, extra_info, sleep_info, external_ip, integrity_level, os, domain, architecture, process_name, registered_payload_id,
		 operation_id, enc_key, dec_key, operator_id, active, crypto_type, description, agent_callback_id, "user", eventstepinstance_id,
		 process_short_name, cwd, impersonation_context)
		VALUES (:host, :pid, :ip, :extra_info, :sleep_info, :external_ip, :integrity_level, :os, :domain, :architecture, :process_name, :registered_payload_id,
		        :operation_id, :enc_key, :dec_key, :operator_id, :active, :crypto_type, :description, :agent_callback_id, :user, :eventstepinstance_id,
		        :process_short_name, :cwd, :impersonation_context)
		RETURNING *`)
	if err != nil {
		logging.LogError(err, "Failed to prepare callback insert")
		return err
	}
	if err := statement.Get(callback, callback); err != nil {
		logging.LogError(err, "Failed to insert callback")
		return err
	}
	if err := transaction.Commit(); err != nil {
		// A connection error can leave the outcome unknown. Reload on the next attempt.
		enrollment.settings = database.CallbackSpamProtectionSettings{}
		enrollment.created = nil
		logging.LogError(err, "Failed to commit callback enrollment")
		return err
	}
	if protectionEnabled {
		enrollment.created = append(enrollment.created, callback.InitCallback)
	}
	return nil
}
