package rabbitmq

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/eventing"
	"github.com/its-a-feature/Mythic/logging"
	amqp "github.com/rabbitmq/amqp091-go"
)

// CONSUMING_CONTAINER_SYNC STRUCTS
type ConsumingServicesType string

type ConsumingContainerSyncMessageResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

type ConsumingContainerSyncMessage struct {
	ConsumingContainer ConsumingContainerDefinition `json:"consuming_container"`
	ContainerVersion   string                       `json:"container_version"`
}

type ConsumingContainerDefinition struct {
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Type              string   `json:"type"`
	Subscriptions     []string `json:"subscriptions"`
	SemVer            string   `json:"semver"`
	AgentIcon         *[]byte  `json:"agent_icon,omitempty"`
	DarkModeAgentIcon *[]byte  `json:"dark_mode_agent_icon,omitempty"`

	CryptoCapabilities *provider.Capabilities `json:"crypto_capabilities,omitempty"`
}

const (
	CONSUMING_SERVICES_TYPE_LOGGING   ConsumingServicesType = "logging"
	CONSUMING_SERVICES_TYPE_WEBHOOK                         = "webhook"
	CONSUMING_SERVICES_TYPE_EVENTING                        = "eventing"
	CONSUMING_SERVICES_TYPE_SCRIPTING                       = "scripting"
	CONSUMING_SERVICES_TYPE_CHAT                            = "chat"
	CONSUMING_SERVICES_TYPE_CRYPTO                          = "crypto"
)

func init() {
	RabbitMQConnection.AddRPCQueue(RPCQueueStruct{
		Exchange:   MYTHIC_EXCHANGE,
		Queue:      "mythic_consume_consuming_container_sync",
		RoutingKey: CONSUMING_CONTAINER_SYNC_ROUTING_KEY,
		Handler:    processConsumingContainerSyncMessages,
		Scopes:     []string{},
	})
}

func processConsumingContainerSyncMessages(msg amqp.Delivery) interface{} {
	//logging.LogInfo("got message", "routingKey", msg.RoutingKey, "data", msg)
	c2SyncMsg := ConsumingContainerSyncMessage{}

	err := json.Unmarshal(msg.Body, &c2SyncMsg)
	if err != nil {
		logging.LogError(err, "Failed to process consuming container sync message")
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync consuming container profile %s", err.Error()),
			0, "", database.MESSAGE_LEVEL_INFO, true)
		return ConsumingContainerSyncMessageResponse{Success: false, Error: err.Error()}
	}
	response := ConsumingContainerSyncMessageResponse{}
	if err := consumingServicesSync(c2SyncMsg); err != nil {
		// failed to sync message
		response.Success = false
		response.Error = fmt.Sprintf("Error: %v", err)
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync %s - %s",
			c2SyncMsg.ConsumingContainer.Name, err.Error()), 0, c2SyncMsg.ConsumingContainer.Name,
			database.MESSAGE_LEVEL_INFO, true)
	} else {
		// successfully synced
		response.Success = true
		go CreateAPITokenAndSendOnStartMessage(c2SyncMsg.ConsumingContainer.Name)
	}
	logging.LogDebug("Finished processing consuming container sync message")
	return response

}

func consumingServicesSync(in ConsumingContainerSyncMessage) error {
	//logging.LogDebug("Received connection to c2Sync", "syncMessage", in)
	consumingContainer := databaseStructs.ConsumingContainer{}
	cryptoCapabilities, err := cryptoCapabilitiesForSync(in.ConsumingContainer)
	if err != nil {
		return err
	}
	if in.ConsumingContainer.Name == "" {
		logging.LogError(nil, "Can't have consuming container with empty name - bad sync")
		return errors.New("can't have consuming container with empty name - bad sync")
	}
	if !isValidContainerVersion(in.ContainerVersion) {
		logging.LogError(nil, "attempting to sync bad payload container version", "consuming container", in.ConsumingContainer.Name)
		return errors.New(fmt.Sprintf("%s's version, %s, isn't supported. Only versions >= %s and < %s are supported. \nThis likely means your PyPi or Golang library is out of date compared to the Mythic server.",
			in.ConsumingContainer.Name, in.ContainerVersion, validContainerVersionMin, validContainerVersionMax))
	}
	if err := database.DB.Get(&consumingContainer, `SELECT * FROM consuming_container WHERE "name"=$1`, in.ConsumingContainer.Name); err != nil {
		// this means we don't have the c2 profile, so we need to create it and all the associated components
		logging.LogDebug("Failed to find consuming container, syncing new data")
		consumingContainer.Name = in.ConsumingContainer.Name
		consumingContainer.ContainerRunning = true
		consumingContainer.Description = in.ConsumingContainer.Description
		consumingContainer.Deleted = false
		consumingContainer.Type = in.ConsumingContainer.Type
		consumingContainer.SemVer = in.ConsumingContainer.SemVer
		consumingContainer.Subscriptions = GetMythicJSONArrayFromStruct(in.ConsumingContainer.Subscriptions)
		consumingContainer.CryptoCapabilities = cryptoCapabilities
		if statement, err := database.DB.PrepareNamed(`INSERT INTO consuming_container 
			("name",container_running,description,deleted,type,subscriptions, semver, crypto_capabilities)
			VALUES (:name, :container_running, :description, :deleted, :type, :subscriptions, :semver, :crypto_capabilities)
			RETURNING id`,
		); err != nil {
			logging.LogError(err, "Failed to create new consuming_container statement")
			return err
		} else {
			if err = statement.Get(&consumingContainer.ID, consumingContainer); err != nil {
				logging.LogError(err, "Failed to create new consuming_container")
				return err
			} else {
				logging.LogDebug("New container", "consuming_container", consumingContainer)
			}
		}
	} else {
		// the payload exists in the database, so we need to go down the track of updating/adding/removing information
		logging.LogDebug("Found consuming_container", "consuming_container", consumingContainer)
		consumingContainer.ContainerRunning = true
		consumingContainer.Description = in.ConsumingContainer.Description
		consumingContainer.Deleted = false
		consumingContainer.Type = in.ConsumingContainer.Type
		consumingContainer.SemVer = in.ConsumingContainer.SemVer
		consumingContainer.Subscriptions = GetMythicJSONArrayFromStruct(in.ConsumingContainer.Subscriptions)
		consumingContainer.CryptoCapabilities = cryptoCapabilities
		_, err = database.DB.NamedExec(`UPDATE consuming_container SET 
			container_running=:container_running, description=:description, deleted=:deleted,
			type=:type, subscriptions=:subscriptions, semver=:semver, crypto_capabilities=:crypto_capabilities
			WHERE id=:id`, consumingContainer,
		)
		if err != nil {
			logging.LogError(err, "Failed to update consuming container in database")
			return err
		}
	}
	if consumingContainer.Type == CONSUMING_SERVICES_TYPE_CRYPTO {
		InvalidateAllCachedUUIDInfo()
	}
	go SendAllOperationsMessage(fmt.Sprintf("Successfully synced %s with container version %s",
		consumingContainer.Name, in.ContainerVersion), 0, "debug", database.MESSAGE_LEVEL_DEBUG, false)
	go ResolveAllOperationsMessageBySource(getDownContainerSource(consumingContainer.Name), 0)
	checkContainerStatusAddConsumingContainerChannel <- consumingContainer
	if consumingContainer.Type == CONSUMING_SERVICES_TYPE_CHAT {
		if err := saveContainerIcons(consumingContainer.Name, in.ConsumingContainer.AgentIcon, in.ConsumingContainer.DarkModeAgentIcon); err != nil {
			logging.LogError(err, "Failed to save chat container icons")
		}
	}
	go CreateAPITokenAndSendOnStartMessage(consumingContainer.Name)
	if consumingContainer.Type == CONSUMING_SERVICES_TYPE_CHAT {
		invalidateChatContainerCache(consumingContainer.ID)
	} else if consumingContainer.Type == CONSUMING_SERVICES_TYPE_EVENTING {
		// update eventgroup consumingcontainer mappings
		eventing.UpdateEventGroupConsumingContainersMappingByConsumingContainer(consumingContainer)
	}
	return nil
}

func saveContainerIcons(name string, agentIcon *[]byte, darkModeAgentIcon *[]byte) error {
	if name == "" {
		return errors.New("name is empty")
	}
	fileName := path.Base(name)
	if slices.Contains([]string{"", ".", "/"}, fileName) {
		return errors.New("name contains invalid characters")
	}
	absPath, err := filepath.Abs(filepath.Join(".", "static", fmt.Sprintf("%s_light.svg", fileName)))
	if err != nil {
		return err
	}
	file, err := os.Create(absPath)
	if err != nil {
		return err
	}
	if agentIcon != nil {
		if _, err = file.Write(*agentIcon); err != nil {
			file.Close()
			return err
		}
	}
	if err = file.Close(); err != nil {
		return err
	}

	darkModeAbsPath, err := filepath.Abs(filepath.Join(".", "static", fmt.Sprintf("%s_dark.svg", fileName)))
	if err != nil {
		return err
	}
	darkModeFile, err := os.Create(darkModeAbsPath)
	if err != nil {
		return err
	}
	if darkModeAgentIcon != nil {
		if _, err = darkModeFile.Write(*darkModeAgentIcon); err != nil {
			darkModeFile.Close()
			return err
		}
	} else if agentIcon != nil {
		if _, err = darkModeFile.Write(*agentIcon); err != nil {
			darkModeFile.Close()
			return err
		}
	}
	return darkModeFile.Close()
}
