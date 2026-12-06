package rabbitmq

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"

	"github.com/its-a-feature/Mythic/logging"
	amqp "github.com/rabbitmq/amqp091-go"
)

// TR_SYNC STRUCTS

type TrSyncMessageResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

type TrSyncMessage struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	Author           string `json:"author"`
	ContainerVersion string `json:"container_version"`
	SemVer           string `json:"semver"`
}

func init() {
	RabbitMQConnection.AddRPCQueue(RPCQueueStruct{
		Exchange:   MYTHIC_EXCHANGE,
		Queue:      "mythic_consume_tr_sync",
		RoutingKey: TR_SYNC_ROUTING_KEY,
		Handler:    processTrSyncMessages,
		Scopes:     []string{},
	})
}

func processTrSyncMessages(msg amqp.Delivery) interface{} {
	//logging.LogInfo("got message", "routingKey", msg.RoutingKey, "data", msg)
	trSyncMsg := TrSyncMessage{}
	response := TrSyncMessageResponse{Success: false}
	err := json.Unmarshal(msg.Body, &trSyncMsg)
	if err != nil {
		logging.LogError(err, "Failed to process tr sync message")
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync translation container - %s", err.Error()), 0, trSyncMsg.Name, database.MESSAGE_LEVEL_INFO, true)
		return response
	}
	err = trSync(trSyncMsg)
	if err != nil {
		// failed to sync message
		response.Success = false
		response.Error = fmt.Sprintf("Error: %v", err)
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync %s - %s", trSyncMsg.Name, err.Error()), 0, trSyncMsg.Name, database.MESSAGE_LEVEL_INFO, true)
	} else {
		// successfully synced
		response.Success = true
		go SendAllOperationsMessage(fmt.Sprintf("Successfully synced %s with container version %s", trSyncMsg.Name, trSyncMsg.ContainerVersion), 0, "debug", database.MESSAGE_LEVEL_DEBUG, false)
		go ResolveAllOperationsMessageBySource(getDownContainerSource(trSyncMsg.Name), 0)
		logging.LogDebug("Successfully synced", "service", trSyncMsg.Name)
	}
	return response
}

func trSync(in TrSyncMessage) error {
	//logging.LogDebug("Received connection to c2Sync", "syncMessage", in)
	translationDatabase := databaseStructs.Translationcontainer{
		Name:             in.Name,
		Deleted:          false,
		ContainerRunning: true,
		Description:      in.Description,
		Author:           in.Author,
		SemVer:           in.SemVer,
	}
	if in.Name == "" {
		logging.LogError(nil, "Can't have translation container with empty name - bad sync")
		return errors.New("Can't have translation container with empty name - bad sync")
	}
	if !isValidContainerVersion(in.ContainerVersion) {
		logging.LogError(nil, "attempting to sync bad payload container version", "translation container", in.Name)
		return errors.New(fmt.Sprintf("%s's version, %s, isn't supported. Only versions >= %s and < %s are supported. \nThis likely means your PyPi or Golang library is out of date compared to the Mythic server.",
			in.Name, in.ContainerVersion, validContainerVersionMin, validContainerVersionMax))
	}
	err := database.DB.Get(&translationDatabase.ID, `INSERT INTO translationcontainer AS current
		(name, deleted, container_running, description, author, semver) VALUES ($1, false, true, $2, $3, $4)
		ON CONFLICT (name) DO UPDATE SET
			deleted = false, container_running = true,
			description = EXCLUDED.description, author = EXCLUDED.author, semver = EXCLUDED.semver
		WHERE current.deleted OR NOT current.container_running
			OR (current.description, current.author, current.semver) IS DISTINCT FROM
				(EXCLUDED.description, EXCLUDED.author, EXCLUDED.semver)
		RETURNING id`, in.Name, in.Description, in.Author, in.SemVer)
	if errors.Is(err, sql.ErrNoRows) {
		// The conflict handler skipped the update because the row already matches.
		err = database.DB.Get(&translationDatabase.ID, `SELECT id FROM translationcontainer WHERE name = $1`, in.Name)
	}
	if err != nil {
		logging.LogError(err, "Failed to sync translation container")
		return err
	}
	checkContainerStatusAddTrChannel <- translationDatabase
	go CreateAPITokenAndSendOnStartMessage(translationDatabase.Name)
	go func() {
		if _, err := database.DB.Exec(`UPDATE payloadtype SET translation_container_id = $1
			WHERE supported_translation_container = $2 AND translation_container_id IS DISTINCT FROM $1`,
			translationDatabase.ID, translationDatabase.Name); err != nil {
			logging.LogError(err, "Failed to update payload type translation mapping")
			return
		}
		InvalidateAllCachedUUIDInfo()
	}()
	return nil
}
