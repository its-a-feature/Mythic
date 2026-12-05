package rabbitmq

import (
	"errors"
	"fmt"

	"github.com/its-a-feature/Mythic/database"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/mitchellh/mapstructure"
)

type agentMessageCheckin struct {
	User                 string                 `json:"user" mapstructure:"user"`
	Host                 string                 `json:"host" mapstructure:"host"`
	PID                  int                    `json:"pid" mapstructure:"pid"`
	IP                   string                 `json:"ip" mapstructure:"ip"`
	IPs                  []string               `json:"ips" mapstructure:"ips"`
	PayloadUUID          string                 `json:"uuid" mapstructure:"uuid"`
	IntegrityLevel       int                    `json:"integrity_level" mapstructure:"integrity_level"`
	OS                   string                 `json:"os" mapstructure:"os"`
	Domain               string                 `json:"domain" mapstructure:"domain"`
	Architecture         string                 `json:"architecture" mapstructure:"architecture"`
	ExternalIP           string                 `json:"external_ip" mapstructure:"external_ip"`
	ExtraInfo            string                 `json:"extra_info" mapstructure:"extra_info"`
	SleepInfo            string                 `json:"sleep_info" mapstructure:"sleep_info"`
	ProcessName          string                 `json:"process_name" mapstructure:"process_name"`
	EncKey               *[]byte                `json:"enc_key" mapstructure:"enc_key"`
	DecKey               *[]byte                `json:"dec_key" mapstructure:"dec_key"`
	Cwd                  *string                `json:"cwd,omitempty" mapstructure:"cwd,omitempty"`
	ImpersonationContext *string                `json:"impersonation_context,omitempty" mapstructure:"impersonation_context,omitempty"`
	Other                map[string]interface{} `json:"-" mapstructure:",remain"` // capture any 'other' keys that were passed in so we can reply back with them
}

func handleAgentMessageCheckin(incoming *map[string]interface{}, UUIDInfo *cachedUUIDInfo, remoteIP string) (map[string]interface{}, error) {
	// got message:
	/*
		{
		  "action": "checkin"
		}
	*/
	//logging.LogInfo("got a checkin message", "uuidtype", UUIDInfo.UUIDType, "uuid", UUIDInfo.UUID)
	if UUIDInfo.UUIDType == UUIDTYPECALLBACK {
		// this means we got a new `checkin` message from an existing callback
		// use this to simply update the callback information rather than creating a new callback
		// some agents use this a way to re-sync and re-establish p2p links with Mythic
		return handleAgentMessageUpdateInfo(incoming, UUIDInfo, remoteIP)
	}
	agentMessage := agentMessageCheckin{}
	mythicRPCCallbackCreateMessage := MythicRPCCallbackCreateMessage{}
	err := mapstructure.Decode(incoming, &agentMessage)
	if err != nil {
		logging.LogError(err, "Failed to decode agent message into struct")
		return nil, errors.New(fmt.Sprintf("Failed to decode agent message into agentMessageCheckin struct: %s", err.Error()))
	}
	err = mapstructure.Decode(incoming, &mythicRPCCallbackCreateMessage)
	if err != nil {
		logging.LogError(err, "Failed to decode agent message into MythicRPCCallbackCreateMessage")
		return nil, errors.New(fmt.Sprintf("Failed to decode agent message into MythicRPCCallbackCreateMessage struct: %s", err.Error()))
	}
	if err := bindCryptoProviderCheckin(UUIDInfo, *incoming, agentMessage.PayloadUUID, &mythicRPCCallbackCreateMessage); err != nil {
		return nil, err
	}
	// Bind enrollment to the payload authenticated by the outer identity.
	var authenticatedPayloadUUID string
	if err := database.DB.Get(&authenticatedPayloadUUID, `SELECT uuid FROM payload WHERE id=$1`, UUIDInfo.PayloadID); err != nil {
		return nil, err
	}
	if agentMessage.PayloadUUID != authenticatedPayloadUUID {
		return nil, errors.New("checkin payload does not match authenticated identity")
	}
	mythicRPCCallbackCreateMessage.PayloadUUID = authenticatedPayloadUUID
	mythicRPCCallbackCreateMessage.C2ProfileName = UUIDInfo.C2ProfileName
	newCryptoKeys := UUIDInfo.getAllKeys()
	if UUIDInfo.CryptoProviderBindingID == "" && len(newCryptoKeys) > 0 {
		if agentMessage.EncKey == nil || len(*agentMessage.EncKey) == 0 {
			mythicRPCCallbackCreateMessage.EncryptionKey = newCryptoKeys[0].EncKey
			mythicRPCCallbackCreateMessage.CryptoType = newCryptoKeys[0].Value
		}
		if agentMessage.DecKey == nil || len(*agentMessage.DecKey) == 0 {
			mythicRPCCallbackCreateMessage.DecryptionKey = newCryptoKeys[0].DecKey
			mythicRPCCallbackCreateMessage.CryptoType = newCryptoKeys[0].Value
		}
	}
	if mythicRPCCallbackCreateMessage.ExternalIP == "" {
		mythicRPCCallbackCreateMessage.ExternalIP = remoteIP
	}
	//logging.LogDebug("about to create a new callback with data", "callback", mythicRPCCallbackCreateMessage)
	mythicRPCCallbackCreateMessageResponse := MythicRPCCallbackCreate(mythicRPCCallbackCreateMessage, RabbitMQAuthContext{
		OperationID: UUIDInfo.OperationID,
	})
	if !mythicRPCCallbackCreateMessageResponse.Success {
		errorString := fmt.Sprintf("Failed to create new callback in MythicRPCCallbackCreate: %s", mythicRPCCallbackCreateMessageResponse.Error)
		logging.LogError(nil, errorString)
		return nil, errors.New(errorString)
	}
	response := map[string]interface{}{}
	response["id"] = mythicRPCCallbackCreateMessageResponse.AgentCallbackID
	response["status"] = "success"
	reflectBackOtherKeys(&response, &agentMessage.Other)
	// The payload/staging identity retains only enrollment authority. The next
	// message uses the returned callback UUID and loads its own cache entry.
	return response, nil

}
