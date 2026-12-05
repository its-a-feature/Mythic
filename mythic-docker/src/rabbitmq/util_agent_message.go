package rabbitmq

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mitchellh/mapstructure"

	"github.com/google/uuid"
	mythicCrypto "github.com/its-a-feature/Mythic/crypto"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/utils"
)

const (
	UUIDTYPECALLBACK               = "callback"
	UUIDTYPEPAYLOAD                = "payload"
	UUIDTYPESTAGING                = "staging"
	CRYPTO_LOCATION_CALLBACK       = "callback"
	CRYPTO_LOCATION_STAGING        = "staging"
	CRYPTO_LOCATION_C2             = "c2"
	CRYPTO_LOCATION_PAYLOAD        = "payload"
	CALLBACK_MESSAGE_KEY_RESPONSES = "responses"
	CALLBACK_MESSAGE_KEY_EDGES     = "edges"
	CALLBACK_MESSAGE_KEY_DELEGATES = "delegates"
	CALLBACK_MESSAGE_KEY_ALERTS    = "alerts"
)

type AgentMessageRawInput struct {
	RawMessage        *[]byte
	Base64Message     *[]byte
	C2Profile         string
	RemoteIP          string
	Base64Response    bool
	UpdateCheckinTime bool
	IsDelegate        bool // Internal marker for recursively processed delegate messages.
	TrackingID        string
	AuthContext       RabbitMQAuthContext
}

type cachedUUIDInfo struct {
	CryptoProviderBindingID      string
	CryptoProvider               *provider.Binding
	CryptoProviderRequestID      string
	PayloadUUID                  string
	stateMutex                   sync.RWMutex
	cryptoMutex                  sync.Mutex
	UUID                         string
	UUIDType                     string // payload, callback, staging
	C2ProfileName                string
	C2ProfileID                  int
	TranslationContainerID       int
	TranslationContainerName     string
	MythicEncrypts               bool
	CryptoType                   string
	C2CryptoType                 []string
	C2EncKey                     []*[]byte
	C2DecKey                     []*[]byte
	PayloadEncKey                *[]byte
	PayloadDecKey                *[]byte
	CallbackEncKey               *[]byte
	CallbackDecKey               *[]byte
	StagingEncKey                *[]byte
	StagingDecKey                *[]byte
	SuccessfulEncKeyOpt          *[]byte // if there are multiple options, track which one worked
	SuccessfulDecKeyOpt          *[]byte // if there are multiple options, track which one worked
	IsP2P                        bool
	PayloadID                    int
	PayloadTypeID                int
	PayloadTypeName              string
	PayloadTypeMessageFormat     string
	PayloadTypeMessageUUIDLength int
	LastCheckinTime              time.Time
	CallbackID                   int `json:"callback_id" db:"callback_id"`
	CallbackDisplayID            int `json:"callback_display_id" db:"display_id"`
	OperationID                  int `json:"operation_id" db:"operation_id"`
	// Active - tracking if the callback is active or not in a cached way
	Active                     bool
	TriggerOnCheckinAfterTime  int  `json:"trigger_on_checkin_after_time"`
	CallbackAllowedFromPayload bool `json:"callback_allowed_from_payload"`
	// EdgeId - tracking the edge id for this callback to make sure it's updated as needed
	EdgeId int
}

func (cache *cachedUUIDInfo) getAllKeys() []mythicCrypto.CryptoKeys {
	switch cache.UUIDType {
	case UUIDTYPECALLBACK:
		return []mythicCrypto.CryptoKeys{
			{
				EncKey:   cache.CallbackEncKey,
				DecKey:   cache.CallbackDecKey,
				Value:    cache.CryptoType,
				Location: CRYPTO_LOCATION_CALLBACK,
			},
		}
	case UUIDTYPESTAGING:
		return []mythicCrypto.CryptoKeys{
			{
				EncKey:   cache.StagingEncKey,
				DecKey:   cache.StagingDecKey,
				Value:    cache.CryptoType,
				Location: CRYPTO_LOCATION_STAGING,
			},
		}
	case UUIDTYPEPAYLOAD:
		options := []mythicCrypto.CryptoKeys{}
		if cache.C2EncKey != nil {
			for k := range cache.C2EncKey {
				options = append(options, mythicCrypto.CryptoKeys{
					EncKey:   cache.C2EncKey[k],
					DecKey:   cache.C2DecKey[k],
					Value:    cache.C2CryptoType[k],
					Location: CRYPTO_LOCATION_C2,
				})
			}
		}
		if cache.PayloadEncKey != nil {
			options = append(options, mythicCrypto.CryptoKeys{
				EncKey:   cache.PayloadEncKey,
				DecKey:   cache.PayloadDecKey,
				Value:    cache.CryptoType,
				Location: CRYPTO_LOCATION_PAYLOAD,
			})
		}
		return options
	default:
		logging.LogError(nil, "Unknown cache.UUIDType when getting all keys", "uuidtype", cache.UUIDType)
		return nil
	}
}
func (cache *cachedUUIDInfo) IterateAndAct(agentMessage *[]byte, action string) (*[]byte, error) {
	if cache.CryptoProvider != nil {
		return cryptoProviderIterateAndAct(cache, agentMessage, action)
	}
	keyOptions := cache.getAllKeys()
	var err error
	err = nil
	modified := agentMessage
	for _, keyOpt := range keyOptions {
		switch strings.ToLower(keyOpt.Value) {
		case "aes256_hmac":
			if action == "decrypt" {
				keyToUse := keyOpt.DecKey
				cache.cryptoMutex.Lock()
				if cache.SuccessfulDecKeyOpt != nil {
					keyToUse = cache.SuccessfulDecKeyOpt
				}
				cache.cryptoMutex.Unlock()
				if modified, err = mythicCrypto.DecryptAES256HMAC(*keyToUse, agentMessage); err == nil {
					// we successfully decrypted, so return
					// track the key actually used so that when we encrypt for the return message we can use the right one
					//logging.LogDebug("setting uuidInfo successfulDecKeyOpt")
					cache.cryptoMutex.Lock()
					cache.SuccessfulDecKeyOpt = keyToUse
					cache.SuccessfulEncKeyOpt = keyToUse
					cache.cryptoMutex.Unlock()
					//logging.LogDebug("just updated uuindInfo", "updated cache", cache)
					return modified, err
				}
			} else if action == "encrypt" {
				//logging.LogDebug("encrypting", "current cache", cache)
				keyToUse := keyOpt.EncKey
				cache.cryptoMutex.Lock()
				if cache.SuccessfulEncKeyOpt != nil {
					keyToUse = cache.SuccessfulEncKeyOpt
				}
				cache.cryptoMutex.Unlock()
				//logging.LogDebug("Encrypting message", "key", hex.EncodeToString(*keyToUse))

				modified, err = mythicCrypto.EncryptAES256HMAC(*keyToUse, agentMessage)
				if err == nil {
					// we successfully encrypted, so return
					cache.cryptoMutex.Lock()
					cache.SuccessfulDecKeyOpt = keyToUse
					cache.SuccessfulEncKeyOpt = keyToUse
					cache.cryptoMutex.Unlock()
					//logging.LogDebug("Encrypted message", "output", hex.EncodeToString(modified))
					return modified, err
				}
			} else {
				err := errors.New(fmt.Sprintf("Unknown action for aes256_hmac: %s", action))
				logging.LogError(err, "Failed IterateAndAct for an aes256_hmac key")
				return nil, err
			}
		case "":
			fallthrough
		case "none":
			return modified, nil
		default:
			err = errors.New(fmt.Sprintf("Unknown action for IterateAndAct: %s with value: %s", action, keyOpt.Value))
			logging.LogError(err, "Failed to determine type of crypto")
			return nil, err
		}
	}
	return modified, err
}

var cachedUUIDInfoMapMutex = &sync.RWMutex{}

func InvalidateAllCachedUUIDInfo() {
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	cachedUUIDInfoMap = make(map[string]*cachedUUIDInfo)
}

func InvalidateCachedUUIDInfo(uuid string) {
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	for key, _ := range cachedUUIDInfoMap {
		if strings.HasPrefix(key, uuid) {
			delete(cachedUUIDInfoMap, key)
		}
	}
}

var cachedUUIDInfoMap = make(map[string]*cachedUUIDInfo)

func getCachedUUIDInfo(c2profile string, messageUUID string) *cachedUUIDInfo {
	cachedUUIDInfoMapMutex.RLock()
	defer cachedUUIDInfoMapMutex.RUnlock()
	if uuidInfo, ok := cachedUUIDInfoMap[messageUUID+c2profile]; ok {
		return uuidInfo
	}
	if uuidInfo, ok := cachedUUIDInfoMap[messageUUID]; ok {
		return uuidInfo
	}
	return nil
}

func cacheUUIDInfo(c2profile string, messageUUID string, newCache *cachedUUIDInfo) (*cachedUUIDInfo, bool) {
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	if uuidInfo, ok := cachedUUIDInfoMap[messageUUID+c2profile]; ok {
		return uuidInfo, true
	}
	if uuidInfo, ok := cachedUUIDInfoMap[messageUUID]; ok {
		return uuidInfo, true
	}
	cachedUUIDInfoMap[messageUUID+c2profile] = newCache
	return newCache, false
}

func updateCachedCallbackCheckin(uuidInfo *cachedUUIDInfo, updateCheckinTime bool) {
	if updateCheckinTime && uuidInfo.UUIDType == UUIDTYPECALLBACK && uuidInfo.CryptoProviderBindingID == "" {
		UpdateCallbackEdgesAndCheckinTime(uuidInfo)
	}
}

func (cache *cachedUUIDInfo) callbackAllowedFromPayload() bool {
	cache.stateMutex.RLock()
	defer cache.stateMutex.RUnlock()
	return cache.CallbackAllowedFromPayload
}

func MarkCallbackInfoInactive(callbackID int) {
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	for _, uuidInfo := range cachedUUIDInfoMap {
		if uuidInfo.CallbackID == callbackID {
			uuidInfo.stateMutex.Lock()
			uuidInfo.Active = false
			uuidInfo.EdgeId = 0
			uuidInfo.stateMutex.Unlock()
		}
	}
}
func UpdateCallbackInfoTriggerOnCheckin(callbackID int, triggerOnCheckinAfterTime int) {
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	for _, uuidInfo := range cachedUUIDInfoMap {
		if uuidInfo.CallbackID == callbackID {
			uuidInfo.stateMutex.Lock()
			uuidInfo.TriggerOnCheckinAfterTime = triggerOnCheckinAfterTime
			uuidInfo.stateMutex.Unlock()
			return
		}
	}
}
func UpdatePayloadInfoCallbackAllowed(payloadID int, callbackAllowed bool) {
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	for _, uuidInfo := range cachedUUIDInfoMap {
		if uuidInfo.PayloadID == payloadID && uuidInfo.UUIDType != UUIDTYPECALLBACK {
			uuidInfo.stateMutex.Lock()
			uuidInfo.CallbackAllowedFromPayload = callbackAllowed
			uuidInfo.stateMutex.Unlock()
		}
	}
}

// this is coming in from an agent in the delegates field
type delegateMessage struct {
	Message       string `json:"message" mapstructure:"message" xml:"message"`
	SuppliedUuid  string `json:"uuid" mapstructure:"uuid" xml:"uuid"`
	C2ProfileName string `json:"c2_profile" mapstructure:"c2_profile" xml:"c2_profile"`
}

// this is what mythic is sending back in the delegates field
type delegateMessageResponse struct {
	Message       string `json:"message" mapstructure:"message" xml:"message"`
	SuppliedUuid  string `json:"uuid,omitempty" mapstructure:"uuid,omitempty" xml:"uuid,omitempty"`
	C2ProfileName string `json:"c2_profile" mapstructure:"c2_profile" xml:"c2_profile"`
	MythicUuid    string `json:"mythic_uuid,omitempty" mapstructure:"mythic_uuid,omitempty" xml:"mythic_uuid,omitempty"`
	NewUuid       string `json:"new_uuid,omitempty" mapstructure:"new_uuid,omitempty" xml:"new_uuid,omitempty"`
	// agentTaskIDs lists the tasks Message carries; never sent to the agent.
	agentTaskIDs []string
}

// flow:
/*
1. Get agent message
2. Base64 decode agent message
3. parse out UUID and body
4. Look up UUID to see if payload, callback, or staging piece
4. a. look up associated payload type
4. b. send off to translation container for processing if needed
5. look at "action" and process message
6. get response from processing the action
7. encrypt response (or send to translation container for processing if needed)
8. add UUID and base64 encode message
9. return message response
*/

type recursiveProcessAgentMessageResponse struct {
	Message             []byte
	NewCallbackUUID     string
	OuterUuid           string
	OuterUuidIsCallback bool
	Err                 error
	TrackingID          string
	AgentUUIDSize       int
	// carriedTaskIDs lists the tasks Message carries, its delegates' included;
	// see carriedTaskIDsInResponse.
	carriedTaskIDs []string
}

func unmarshalMessageForAgentFormat(uuidInfo *cachedUUIDInfo, messageBytes *[]byte, output *map[string]interface{}) error {
	switch uuidInfo.PayloadTypeMessageFormat {
	case "json":
		return json.Unmarshal(*messageBytes, output)
	case "xml":
		return xml.Unmarshal(*messageBytes, output)
	}
	return errors.New("unknown message format for agent")
}

func marshalMessageForAgentFormat(uuidInfo *cachedUUIDInfo, agentMessage map[string]interface{}) ([]byte, error) {
	switch uuidInfo.PayloadTypeMessageFormat {
	case "json":
		return json.Marshal(agentMessage)
	case "xml":
		return xml.Marshal(agentMessage)
	}
	return nil, errors.New("unknown message format for agent")
}

func processAgentMessageContent(agentMessageInput *AgentMessageRawInput, uuidInfo *cachedUUIDInfo, decryptedMessage map[string]interface{}, instanceResponse *recursiveProcessAgentMessageResponse) map[string]interface{} {
	instanceResponse.OuterUuid = uuidInfo.UUID
	var err error
	response := make(map[string]interface{})
	if _, ok := decryptedMessage["action"]; !ok {
		errorMessage := fmt.Sprintf("Missing action in message:\n%s\n", decryptedMessage)
		errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
		instanceResponse.Err = errors.New(errorMessage)
		return response
	}
	// make sure UUID lookup matches an action that makes sense
	if err := validateAgentIdentityAction(uuidInfo, decryptedMessage); err != nil {
		instanceResponse.Err = err
		return response
	}
	//logging.LogDebug("Parsing message from agent", "step 3", decryptedMessage)
	if utils.MythicConfig.DebugAgentMessage {
		stringMsg, err := json.Marshal(decryptedMessage)
		if err != nil {
			logging.LogError(err, "Failed to convert JSON to string for debug printing")
		} else {
			logging.LogDebug("Parsing agent message", "step 3", decryptedMessage)
			SendAllOperationsMessage(fmt.Sprintf("Parsing agent message - step 3 (decrypted and parsed JSON): \n%s",
				string(stringMsg)),
				uuidInfo.OperationID, "debug", database.MESSAGE_LEVEL_AGENT_MESSGAGE, false)
		}
	}
	delegateResponses := []delegateMessageResponse{}
	getDelegateMessages := uuidInfo.UUIDType == UUIDTYPECALLBACK // only callbacks can exchange delegated traffic
	switch decryptedMessage["action"] {
	case "checkin":
		{
			response, err = handleAgentMessageCheckin(&decryptedMessage, uuidInfo, agentMessageInput.RemoteIP)
			if err == nil {
				instanceResponse.NewCallbackUUID = response["id"].(string)
				instanceResponse.OuterUuid = uuidInfo.UUID
			} else {
				go SendAllOperationsMessage(err.Error(), uuidInfo.OperationID, "agent_message_bad_checkin", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			}
		}
	case "get_tasking":
		{
			response, err = handleAgentMessageGetTasking(&decryptedMessage, uuidInfo.CallbackID)
			instanceResponse.OuterUuid = uuidInfo.UUID // this is what our message UUID was coming into this parsing
			if shouldAgentMessageGetDelegateTasks(decryptedMessage) {
				// this means we should try to get some delegated tasks if they exist for our callback
				delegateResponses = append(delegateResponses, getDelegateTaskMessages(uuidInfo.CallbackID, instanceResponse.AgentUUIDSize, agentMessageInput.UpdateCheckinTime)...)
			} else {
				// if the agent is doing a get_tasking and explicitly asking to not get delegate messages, then don't get any, even for proxy data
				getDelegateMessages = false
			}
			delete(decryptedMessage, "get_delegate_tasks")
			if err != nil {
				go SendAllOperationsMessage(err.Error(), uuidInfo.OperationID, "agent_message_bad_get_tasking", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			}
		}
	case "post_response":
		{
			response, err = handleAgentMessagePostResponse(&decryptedMessage, uuidInfo)
			instanceResponse.OuterUuid = uuidInfo.UUID // this is what our message UUID was coming into this parsing
		}
	case "update_info":
		{
			response, err = handleAgentMessageUpdateInfo(&decryptedMessage, uuidInfo, agentMessageInput.RemoteIP)
			instanceResponse.OuterUuid = uuidInfo.UUID // this is what our message UUID was coming into this parsing
			if err != nil {
				go SendAllOperationsMessage(err.Error(), uuidInfo.OperationID, "agent_message_bad_update_info", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			}
		}
	case "staging_rsa":
		{
			response, err = handleAgentMessageStagingRSA(&decryptedMessage, uuidInfo)
			if err != nil {
				go SendAllOperationsMessage(err.Error(), uuidInfo.OperationID, "agent_message_bad_staging", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			}
			/*
				if err == nil {
					outerUUID = response["uuid"].(string)
				}
			*/
		}
	case "staging_translation":
		{
			finalBytes, err := handleAgentMessageStagingTranslation(&decryptedMessage, uuidInfo)
			if err != nil {
				logging.LogError(err, "Failed to handle translation staging function")
				go SendAllOperationsMessage(err.Error(), uuidInfo.OperationID, "agent_message_bad_staging", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
				instanceResponse.Err = err
				return response
			}
			instanceResponse.Message = *finalBytes
			return response
		}
	default:
		{
			logging.LogError(nil, "Unknown action in message from agent", "action", decryptedMessage["action"])
			err = errors.New("unknown action in message from agent")
			go SendAllOperationsMessage(err.Error(), uuidInfo.OperationID, "agent_message_bad_staging", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		}
	}
	if err != nil && agentMessageInput.C2Profile == "MythicRPC" {
		logging.LogError(err, "Failed to process message from Mythic")
		instanceResponse.Err = err
		return response
	}
	if response == nil {
		response = map[string]interface{}{
			"status": "error",
		}
		if err != nil {
			response["error"] = err.Error()
		}
	}
	//logging.LogInfo("decrypted message after post response", "decrypted", decryptedMessage)
	if _, ok := decryptedMessage[CALLBACK_MESSAGE_KEY_RESPONSES]; ok && uuidInfo.UUIDType == UUIDTYPECALLBACK {
		// this means we got response data outside the post_response key, so handle it
		if postResponseMap, postResponseMapErr := handleAgentMessagePostResponse(&decryptedMessage, uuidInfo); postResponseMapErr != nil {
			logging.LogError(postResponseMapErr, "Failed to process 'responses' key in non-standard action")
			response["status"] = "error"
		} else {
			for key, val := range postResponseMap {
				response[key] = val
			}
		}
	}

	if uuidInfo.UUIDType == UUIDTYPECALLBACK && uuidInfo.CallbackID > 0 {
		pendingAgentRPCResults := pendingAgentRPCResponses.drain(uuidInfo.CallbackID)
		appendPendingAgentRPCResponses(&response, pendingAgentRPCResults)
	}

	if _, ok := decryptedMessage[CALLBACK_MESSAGE_KEY_EDGES]; ok {
		// this means we have some sort of add/remove announcement
		edges := []agentMessagePostResponseEdges{}
		if err := mapstructure.Decode(decryptedMessage[CALLBACK_MESSAGE_KEY_EDGES], &edges); err != nil {
			logging.LogError(err, "Failed to process out edge information")
		} else {
			go handleAgentMessagePostResponseEdges(uuidInfo, &edges)
		}
	}
	if _, ok := decryptedMessage[CALLBACK_MESSAGE_KEY_DELEGATES]; ok {
		// this means we have some delegate messages to process recursively
		delegates := []delegateMessage{}
		if err := mapstructure.Decode(decryptedMessage[CALLBACK_MESSAGE_KEY_DELEGATES], &delegates); err != nil {
			logging.LogError(err, "Failed to parse delegate messages")
		} else {
			for _, delegate := range delegates {
				if utils.MythicConfig.DebugAgentMessage {
					logging.LogDebug("Parsing agent message", "step 7", delegate)
					SendAllOperationsMessage(fmt.Sprintf("Parsing agent message - step 7 (delegate messages): \n%v", delegate),
						uuidInfo.OperationID, "debug", database.MESSAGE_LEVEL_AGENT_MESSGAGE, false)
				}
				currentDelegateMessage := AgentMessageRawInput{
					C2Profile:  delegate.C2ProfileName,
					RemoteIP:   agentMessageInput.RemoteIP,
					IsDelegate: true,
				}
				currentDelegateMessageBytes := []byte(delegate.Message)
				currentDelegateMessage.Base64Message = &currentDelegateMessageBytes
				if delegateResponse := recursiveProcessAgentMessage(&currentDelegateMessage); delegateResponse.Err != nil {
					logging.LogError(delegateResponse.Err, "Failed to process delegate message")
				} else {
					newResponse := delegateMessageResponse{
						Message:       string(delegateResponse.Message),
						C2ProfileName: delegate.C2ProfileName,
						SuppliedUuid:  delegate.SuppliedUuid,
						agentTaskIDs:  delegateResponse.carriedTaskIDs,
					}
					if delegateResponse.NewCallbackUUID != "" && delegateResponse.NewCallbackUUID != delegate.SuppliedUuid {
						newResponse.MythicUuid = delegateResponse.NewCallbackUUID
						newResponse.NewUuid = delegateResponse.NewCallbackUUID
						// we got an implicit new callback relationship, mark it
						go callbackGraph.AddByAgentIds(instanceResponse.OuterUuid, delegateResponse.NewCallbackUUID, delegate.C2ProfileName, uuidInfo.OperationID)
					} else {
						if delegateResponse.OuterUuid != "" && delegateResponse.OuterUuid != delegate.SuppliedUuid {
							newResponse.MythicUuid = delegateResponse.OuterUuid
							newResponse.NewUuid = delegateResponse.OuterUuid
						} else {
							newResponse.SuppliedUuid = delegate.SuppliedUuid
						}
						go callbackGraph.AddByAgentIds(instanceResponse.OuterUuid, delegateResponse.OuterUuid, delegate.C2ProfileName, uuidInfo.OperationID)
					}
					//go callbackGraph.AddByAgentIds(outerUUID, delegateResponse.OuterUuid, delegate.C2ProfileName)
					delegateResponses = append(delegateResponses, newResponse)
				}
			}
		}
	}
	if _, ok := decryptedMessage[CALLBACK_MESSAGE_KEY_ALERTS]; ok {
		alerts := []agentMessagePostResponseAlert{}
		if err := mapstructure.Decode(decryptedMessage[CALLBACK_MESSAGE_KEY_ALERTS], &alerts); err != nil {
			logging.LogError(err, "Failed to parse alert messages")
		} else {
			go handleAgentMessagePostResponseAlerts(uuidInfo.OperationID, uuidInfo.CallbackID, uuidInfo.CallbackDisplayID, &alerts)
		}
	}
	if _, ok := decryptedMessage[CALLBACK_PORT_TYPE_SOCKS]; ok {
		socksMessages := []proxyFromAgentMessage{}
		//logging.LogDebug("got socks data from agent", "data", decryptedMessage[CALLBACK_PORT_TYPE_SOCKS])
		if err = mapstructure.Decode(decryptedMessage[CALLBACK_PORT_TYPE_SOCKS], &socksMessages); err != nil {
			logging.LogError(err, "Failed to convert agent socks message to proxyFromAgentMessage struct")
		} else {
			//logging.LogDebug("got socks data from agent mapped into struct", "data", socksMessages)
			proxyPorts.SendDataToCallbackIdPortType(uuidInfo.CallbackID, uuidInfo.OperationID, CALLBACK_PORT_TYPE_SOCKS, socksMessages)
		}
	}
	if _, ok := decryptedMessage[CALLBACK_PORT_TYPE_RPORTFWD]; ok {
		rpfwdMessages := []proxyFromAgentMessage{}
		if err = mapstructure.Decode(decryptedMessage[CALLBACK_PORT_TYPE_RPORTFWD], &rpfwdMessages); err != nil {
			logging.LogError(err, "Failed to convert agent socks message to proxyFromAgentMessage struct")
		} else {
			//logging.LogDebug("got rpfwd data from agent mapped into struct", "data", socksMessages)
			proxyPorts.SendDataToCallbackIdPortType(uuidInfo.CallbackID, uuidInfo.OperationID, CALLBACK_PORT_TYPE_RPORTFWD, rpfwdMessages)
		}
	}
	if _, ok := decryptedMessage[CALLBACK_PORT_TYPE_INTERACTIVE]; ok {
		interactiveMessages := []agentMessagePostResponseInteractive{}
		if err = mapstructure.Decode(decryptedMessage[CALLBACK_PORT_TYPE_INTERACTIVE], &interactiveMessages); err != nil {
			logging.LogError(err, "Failed to convert agent interactive message to agentMessagePostResponseInteractive")
		} else {
			proxyPorts.SendInteractiveDataToCallbackIdPortType(uuidInfo.CallbackID, uuidInfo.OperationID, CALLBACK_PORT_TYPE_INTERACTIVE, interactiveMessages)
		}
	}
	// regardless of the message type, get proxy data if it exists (for both socks and rpfwd)
	// Only the outer response collects proxy delegates so nested callbacks cannot drain upstream data.
	if getDelegateMessages && !agentMessageInput.IsDelegate {
		delegateResponses = append(delegateResponses, getDelegateProxyMessages(uuidInfo.CallbackID, instanceResponse.AgentUUIDSize, agentMessageInput.UpdateCheckinTime)...)
	}
	if len(delegateResponses) > 0 {
		response["delegates"] = delegateResponses
	}
	// get first order proxy data not for delegate callbacks
	if proxyData, err := proxyPorts.GetDataForCallbackIdAllTypes(uuidInfo.CallbackID); err != nil {
		logging.LogError(err, "Failed to get proxy data")
	} else {
		proxyData.AddToResponse(response)
	}
	response["action"] = decryptedMessage["action"]
	// reflect back any non-standard key at the top level
	reflectBackOtherKeys(&response, &decryptedMessage)
	// set this for push style c2 notifications
	if uuidInfo.UUIDType == "callback" {
		instanceResponse.OuterUuidIsCallback = true
	}
	//logging.LogDebug("message mythic back to agent", "response", response)
	if utils.MythicConfig.DebugAgentMessage {
		stringMsg, err := json.Marshal(response)
		if err != nil {
			logging.LogError(err, "Failed to convert JSON to string for debug printing")
		} else {
			logging.LogDebug("Parsing agent message", "step final", response)
			SendAllOperationsMessage(fmt.Sprintf("Parsing agent message - step final (Response JSON): \n%s",
				string(stringMsg)),
				uuidInfo.OperationID, "debug", database.MESSAGE_LEVEL_AGENT_MESSGAGE, false)
		}
	}
	if err != nil {
		logging.LogError(err, "Failed to process agent message's action")
		instanceResponse.Err = err
		return response
	}
	return response
}

func recursiveProcessAgentMessage(agentMessageInput *AgentMessageRawInput) recursiveProcessAgentMessageResponse {
	instanceResponse := recursiveProcessAgentMessageResponse{TrackingID: agentMessageInput.TrackingID}
	var messageUUID uuid.UUID
	var err error
	var base64DecodedMessage []byte
	// 1. Get message
	if utils.MythicConfig.DebugAgentMessage {
		logging.LogDebug("Parsing agent message", "step 1", agentMessageInput)
		if agentMessageInput.Base64Message != nil {
			SendAllOperationsMessage(fmt.Sprintf("Parsing agent message - step 1 (get data): \n%s",
				string(*agentMessageInput.Base64Message)),
				0, "debug", database.MESSAGE_LEVEL_AGENT_MESSGAGE, false)
		} else {
			SendAllOperationsMessage(fmt.Sprintf("Parsing agent message - step 1 (get data): \n%s",
				base64.StdEncoding.EncodeToString(*agentMessageInput.RawMessage)),
				0, "debug", database.MESSAGE_LEVEL_AGENT_MESSGAGE, false)
		}

	}
	// 2. Base64 decode agent message
	if agentMessageInput.Base64Message != nil {
		base64DecodedMessage, err = base64.StdEncoding.DecodeString(string(*agentMessageInput.Base64Message))
		if err != nil {
			errMsg := err.Error()
			base64DecodedMessage, err = base64.URLEncoding.DecodeString(string(*agentMessageInput.Base64Message))
			if err != nil {
				errorMessage := fmt.Sprintf("Failed to base64 decode message\nTried to process base64 message as standard encoding and url safe encoding:")
				errorMessage += fmt.Sprintf("StdBase64 Error: %s\nURLEncoded Base64 Error: %s\n", errMsg, err.Error())
				errorMessage += fmt.Sprintf("message: %s\n", string(*agentMessageInput.Base64Message))
				errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
				logging.LogError(err, "Failed to base64 decode agent message")
				go SendAllOperationsMessage(errorMessage, 0, "agent_message_base64", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
				instanceResponse.Err = err
				return instanceResponse
			}
		}
	} else if agentMessageInput.RawMessage != nil {
		base64DecodedMessage = *agentMessageInput.RawMessage
	} else {
		errorMessage := fmt.Sprintf("Failed to get message from %s profile\n", agentMessageInput.C2Profile)
		errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
		logging.LogError(err, "Failed to get agent message")
		go SendAllOperationsMessage(errorMessage, 0, "agent_message_base64", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		instanceResponse.Err = err
		return instanceResponse
	}
	totalBase64Bytes := len(base64DecodedMessage)
	var agentUUIDLength = 36
	// 36 is the length of a UUID string and 16 is the length of a UUID in raw bytes
	base64DecodedMessageLength := len(base64DecodedMessage)
	if base64DecodedMessageLength < 36 {
		if base64DecodedMessageLength < 16 {
			// if a message is less than 16 bytes, then it can't possibly have a UUID in it
			errorMessage := fmt.Sprintf("Message length too short\n")
			errorMessage += fmt.Sprintf("Message: %s\n", string(base64DecodedMessage))
			errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
			go SendAllOperationsMessage(errorMessage, 0, "agent_message_length", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			logging.LogError(nil, "Message length too short")
			instanceResponse.Err = errors.New("message too short")
			return instanceResponse
		}
		// if a message is between 16 and 36 bytes, then it might have a 16 byte UUID
		if messageUUID, err = uuid.FromBytes(base64DecodedMessage[:16]); err != nil {
			logging.LogError(err, "Failed to parse UUID from beginning of message")
			errorMessage := fmt.Sprintf("Failed to parse a valid UUID from the beginning of an agent message\nMessage: %s\n", string(base64DecodedMessage))
			errorMessage += "This likely happens if somme sort of traffic came through your C2 profile (ports too open) that isn't actually an agent message\n"
			errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
			go SendAllOperationsMessage(errorMessage, 0, "agent_message_uuid", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			instanceResponse.Err = err
			return instanceResponse
		} else {
			agentUUIDLength = 16
		}
		// 3. Parse out UUID and body
	} else if messageUUID, err = uuid.Parse(string(base64DecodedMessage[:36])); err != nil {
		if messageUUID, err = uuid.FromBytes(base64DecodedMessage[:16]); err != nil {
			logging.LogError(err, "Failed to parse UUID from beginning of message")
			errorMessage := fmt.Sprintf("Failed to parse a valid UUID from the beginning of an agent message\nMessage: %s\n", string(base64DecodedMessage))
			errorMessage += "This likely happens if somme sort of traffic came through your C2 profile (ports too open) that isn't actually an agent message\n"
			errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
			go SendAllOperationsMessage(errorMessage, 0, "agent_message_uuid", database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			instanceResponse.Err = err
			return instanceResponse
		} else {
			agentUUIDLength = 16
		}
	}
	if utils.MythicConfig.DebugAgentMessage {
		logging.LogDebug("Processing agent message", "step 2", messageUUID.String())
		SendAllOperationsMessage(fmt.Sprintf("Parsing agent message - step 2 (get uuid): \n%s",
			messageUUID.String()),
			0, "debug", database.MESSAGE_LEVEL_AGENT_MESSGAGE, false)
	}
	instanceResponse.AgentUUIDSize = agentUUIDLength
	// 4. look up c2 profile and information about UUID
	uuidInfo, err := LookupEncryptionData(agentMessageInput.C2Profile, messageUUID.String(), agentMessageInput.UpdateCheckinTime)
	if err != nil {
		if processCryptoProviderLookupFallback(&instanceResponse, agentMessageInput, messageUUID.String(), base64DecodedMessage[agentUUIDLength:]) {
			return instanceResponse
		}
		errorMessage := err.Error() + "\n"
		errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
		go SendAllOperationsMessage(errorMessage, uuidInfo.OperationID, messageUUID.String(), database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		logging.LogError(err, errorMessage)
		instanceResponse.Err = errors.New(errorMessage)
		return instanceResponse
	}
	if !uuidInfo.callbackAllowedFromPayload() {
		payload := databaseStructs.Payload{}
		err = database.DB.Get(&payload, `SELECT
			payload.description, 
			filemeta.filename "filemeta.filename"
			FROM payload
			JOIN filemeta on payload.file_id = filemeta.id
			WHERE payload.uuid=$1`, messageUUID.String())
		errorMessage := fmt.Sprintf("Payload (%s) - %s\n", string(payload.Filemeta.Filename), payload.Description)
		errorMessage += fmt.Sprintf("Registered as not allowing new callbacks, so messages are blocked. If this isn't intended, allow this from the payloads page.\n")
		errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
		go SendAllOperationsMessage(errorMessage, uuidInfo.OperationID, messageUUID.String(), database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		instanceResponse.Err = errors.New("can't generate callback from payload")
		return instanceResponse
	}
	messageProcessingAuthContext := getMessageProcessingAuthContext(uuidInfo, agentMessageInput.AuthContext)
	decryptBytes := base64DecodedMessage[agentUUIDLength:totalBase64Bytes]
	if uuidInfo.CryptoProvider != nil {
		return processCryptoProviderMessage(instanceResponse, agentMessageInput, uuidInfo, decryptBytes, messageProcessingAuthContext)
	}
	decryptedMessage, err := DecryptMessageWithAuthContext(uuidInfo, &decryptBytes, messageProcessingAuthContext)
	if err != nil {
		logging.LogError(err, "Failed to decrypt message and process as JSON")
		errorMessage := fmt.Sprintf("Failed to decrypt message due to: %s\n", err.Error())
		errorMessage += fmt.Sprintf("Message: %s\n", string(base64DecodedMessage[agentUUIDLength:totalBase64Bytes]))
		errorMessage += fmt.Sprintf("Connection from %s via %s\n", agentMessageInput.RemoteIP, agentMessageInput.C2Profile)
		go SendAllOperationsMessage(errorMessage, uuidInfo.OperationID, messageUUID.String(), database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		instanceResponse.Err = err
		return instanceResponse
	}
	// try to force the garbage collection on the base64 decoded message
	base64DecodedMessage = make([]byte, 0)
	response := processAgentMessageContent(agentMessageInput, uuidInfo, decryptedMessage, &instanceResponse)
	if instanceResponse.Err != nil {
		return instanceResponse
	}
	instanceResponse.carriedTaskIDs = carriedTaskIDsInResponse(response)
	if instanceResponse.Message == nil {
		instanceResponse.Message, err = EncryptMessageWithAuthContext(uuidInfo, instanceResponse.OuterUuid, response, true, messageProcessingAuthContext)
		if err != nil {
			logging.LogError(err, "Failed to encrypt message in agent_message")
			instanceResponse.Err = err
			return instanceResponse
		}
	}
	if uuidInfo.UUIDType == UUIDTYPESTAGING {
		removeCachedEntry(uuidInfo)
	}
	return instanceResponse
}

func ProcessAgentMessage(agentMessageInput *AgentMessageRawInput) ([]byte, error) {
	response := recursiveProcessAgentMessage(agentMessageInput)
	return response.Message, response.Err
}

func LookupEncryptionData(c2profile string, messageUUID string, updateCheckinTime bool) (*cachedUUIDInfo, error) {
	//logging.LogDebug("Looking up encryption information for message", "uuid", messageUUID, "updateCheckinTime", updateCheckinTime, "c2profile", c2profile)
	//logging.LogDebug("Getting encryption data", "cachemap", cachedUUIDInfoMap)
	newCache := cachedUUIDInfo{}

	if uuidInfo := getCachedUUIDInfo(c2profile, messageUUID); uuidInfo != nil {
		if err := validatePayloadAndStagingCanCreateCallbacks(uuidInfo); err != nil {
			return nil, err
		}
		updateCachedCallbackCheckin(uuidInfo, updateCheckinTime)
		return uuidInfo, nil
	}

	// get the associated c2 profile
	databaseC2Profile := databaseStructs.C2profile{}
	if err := database.DB.Get(&databaseC2Profile, `
		SELECT id, "name", is_p2p 
		FROM c2profile
		WHERE "name"=$1`, c2profile); err != nil {
		logging.LogError(err, "Failed to get c2 profile in LookupEncryptionData", "c2profile", c2profile, "uuid", messageUUID)
		errorMessage := fmt.Sprintf("Failed to find agent's C2 profile: %s\n", c2profile)
		errorMessage += fmt.Sprintf("This could be from a C2 Profile forwarding traffic to Mythic that Mythic isn't tracking.\n")
		errorMessage += fmt.Sprintf("Potentially look into installing the c2 profile")
		go SendAllOperationsMessage(errorMessage, 0, messageUUID, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		return &newCache, err
	}
	if messageUUID == "00000000-0000-0000-0000-000000000000" {
		errorMessage := fmt.Sprintf("[*] Detected Testing message!\nConnectivity to Mythic through C2 Profile %s confirmed", databaseC2Profile.Name)
		return &newCache, errors.New(errorMessage)
	}
	newCache.C2ProfileID = databaseC2Profile.ID
	newCache.C2ProfileName = databaseC2Profile.Name
	newCache.IsP2P = databaseC2Profile.IsP2p
	// find out what type of UUID we're looking at
	callback := databaseStructs.Callback{}
	payload := databaseStructs.Payload{}
	stager := databaseStructs.Staginginfo{}
	if err := database.DB.Get(&callback, `SELECT
		callback.id, callback.enc_key, callback.dec_key, callback.crypto_type, callback.operation_id, callback.last_checkin, callback.display_id, callback.trigger_on_checkin_after_time, callback.active,callback.crypto_provider_binding_id,
		payload.id "payload.id", payload.uuid "payload.uuid",
		payloadtype.id "payload.payloadtype.id", 
		payloadtype.name "payload.payloadtype.name", 
		payloadtype.mythic_encrypts "payload.payloadtype.mythic_encrypts",
		payloadtype.translation_container_id "payload.payloadtype.translation_container_id",
		payloadtype.message_format "payload.payloadtype.message_format",
		payloadtype.message_uuid_length "payload.payloadtype.message_uuid_length"
		FROM callback
		JOIN payload ON callback.registered_payload_id = payload.id
		JOIN payloadtype ON payload.payload_type_id = payloadtype.id
		WHERE callback.agent_callback_id=$1`, messageUUID); err == nil {
		// we are looking at a callback
		newCache.UUID = messageUUID
		newCache.CallbackAllowedFromPayload = true
		newCache.UUIDType = UUIDTYPECALLBACK
		newCache.PayloadID = callback.Payload.ID
		newCache.PayloadTypeID = callback.Payload.Payloadtype.ID
		newCache.PayloadTypeName = callback.Payload.Payloadtype.Name
		newCache.PayloadTypeMessageFormat = callback.Payload.Payloadtype.MessageFormat
		newCache.PayloadTypeMessageUUIDLength = callback.Payload.Payloadtype.MessageUUIDLength
		newCache.MythicEncrypts = callback.Payload.Payloadtype.MythicEncrypts
		if callback.Payload.Payloadtype.TranslationContainerID.Valid {
			newCache.TranslationContainerID = int(callback.Payload.Payloadtype.TranslationContainerID.Int64)
		}
		newCache.CallbackEncKey = callback.EncKey
		newCache.CallbackDecKey = callback.DecKey
		newCache.CryptoType = callback.CryptoType
		newCache.CryptoProviderBindingID = callback.CryptoProviderBindingID.String
		newCache.PayloadUUID = callback.Payload.UuID
		newCache.CallbackID = callback.ID
		newCache.CallbackDisplayID = callback.DisplayID
		newCache.LastCheckinTime = callback.LastCheckin
		newCache.OperationID = callback.OperationID
		newCache.TriggerOnCheckinAfterTime = callback.TriggerOnCheckinAfterTime
		newCache.Active = callback.Active
	} else if err = database.DB.Get(&payload, `SELECT
		payload.id, payload.operation_id,
		payload.deleted, payload.description, payload.uuid, payload.callback_allowed,
		payloadtype.id "payloadtype.id",
		payloadtype.name "payloadtype.name", 
		payloadtype.mythic_encrypts "payloadtype.mythic_encrypts",
		payloadtype.translation_container_id "payloadtype.translation_container_id",
		payloadtype.message_format "payloadtype.message_format",
		payloadtype.message_uuid_length "payloadtype.message_uuid_length"
		FROM payload
		JOIN payloadtype on payload.payload_type_id = payloadtype.id
		WHERE payload.uuid=$1`, messageUUID); err == nil {
		// we're looking at a payload message
		if err = validatePayloadCryptoProviderRoute(payload.ID, c2profile); err != nil {
			return &newCache, err
		}
		newCache.UUID = messageUUID
		newCache.UUIDType = UUIDTYPEPAYLOAD
		newCache.CallbackAllowedFromPayload = payload.CallbackAllowed
		newCache.PayloadID = payload.ID
		newCache.PayloadUUID = payload.UuID
		newCache.PayloadTypeID = payload.Payloadtype.ID
		newCache.PayloadTypeName = payload.Payloadtype.Name
		newCache.PayloadTypeMessageFormat = payload.Payloadtype.MessageFormat
		newCache.PayloadTypeMessageUUIDLength = payload.Payloadtype.MessageUUIDLength
		newCache.MythicEncrypts = payload.Payloadtype.MythicEncrypts
		if payload.Payloadtype.TranslationContainerID.Valid {
			newCache.TranslationContainerID = int(payload.Payloadtype.TranslationContainerID.Int64)
		}
		newCache.CallbackID = 0
		newCache.CallbackDisplayID = 0
		newCache.LastCheckinTime = time.Now().UTC()
		newCache.OperationID = payload.OperationID
		newCache.TriggerOnCheckinAfterTime = 0
		// we also need to get the crypto keys from the c2 profile for this payload
		foundCryptoParam := false
		cryptoParam := []databaseStructs.C2profileparametersinstance{}
		if err = database.DB.Select(&cryptoParam, `SELECT
			c2profileparametersinstance.crypto_provider_binding_id,
			c2profileparametersinstance.enc_key, 
			c2profileparametersinstance.dec_key, 
			c2profileparametersinstance.value,
			c2profileparameters.crypto_type "c2profileparameters.crypto_type"
			FROM c2profileparametersinstance
			JOIN c2profileparameters ON c2profileparametersinstance.c2_profile_parameters_id = c2profileparameters.id
			WHERE c2profileparameters.crypto_type=true AND c2profileparametersinstance.payload_id=$1 AND
			      c2profileparameters.c2_profile_id=$2`, payload.ID, databaseC2Profile.ID); errors.Is(err, sql.ErrNoRows) {
			logging.LogDebug("payload has no associated c2 profile parameter instance with a crypto type")
			newCache.CryptoType = "none"
		} else if err != nil {
			logging.LogError(err, "Failed to fetch c2profileparametersinstance crypto values for payload")
			return &newCache, err
		} else {
			foundCryptoParam = true
			newCache.C2EncKey = make([]*[]byte, len(cryptoParam))
			newCache.C2DecKey = make([]*[]byte, len(cryptoParam))
			newCache.C2CryptoType = make([]string, len(cryptoParam))
			for i := range cryptoParam {
				newCache.C2EncKey[i] = cryptoParam[i].EncKey
				newCache.C2DecKey[i] = cryptoParam[i].DecKey
				newCache.C2CryptoType[i] = cryptoParam[i].Value
			}
		}
		payloadCryptoParam := databaseStructs.Buildparameterinstance{}
		if err = database.DB.Get(&payloadCryptoParam, `SELECT
			enc_key, dec_key, value
			FROM buildparameterinstance
			WHERE dec_key IS NOT NULL AND payload_id=$1`, payload.ID); err == sql.ErrNoRows {
			logging.LogDebug("payload has no associated build parameter instance with a crypto type")
			if !foundCryptoParam {
				// only set this to "none" if we didn't find a c2 profile with a crypto param
				newCache.CryptoType = "none"
			}

		} else if err != nil {
			logging.LogError(err, "Failed to fetch buildparameterinstance crypto values for payload")
			return &newCache, err
		} else {
			newCache.PayloadDecKey = payloadCryptoParam.DecKey
			newCache.PayloadEncKey = payloadCryptoParam.EncKey
			newCache.CryptoType = payloadCryptoParam.Value
		}
		if err = selectPayloadCryptoProviderBinding(&newCache, cryptoParam); err != nil {
			return &newCache, err
		}
	} else if err = database.DB.Get(&stager, `SELECT
		staginginfo.id, staginginfo.enc_key, staginginfo.dec_key, staginginfo.crypto_type,staginginfo.crypto_provider_binding_id,
		payload.id "payload.id",payload.uuid "payload.uuid",
		payload.operation_id "payload.operation_id",
		payload.callback_allowed "payload.callback_allowed",
		payloadtype.id "payload.payloadtype.id", 
		payloadtype.name "payload.payloadtype.name", 
		payloadtype.mythic_encrypts "payload.payloadtype.mythic_encrypts",
		payloadtype.translation_container_id "payload.payloadtype.translation_container_id",
		payloadtype.message_format "payload.payloadtype.message_format",
		payloadtype.message_uuid_length "payload.payloadtype.message_uuid_length"
		FROM staginginfo
		JOIN payload ON staginginfo.payload_id = payload.id
		JOIN payloadtype ON payload.payload_type_id = payloadtype.id
		WHERE staginginfo.staging_uuid=$1`, messageUUID); err == nil {
		// we're looking at a staging message
		newCache.UUID = messageUUID
		newCache.CallbackAllowedFromPayload = stager.Payload.CallbackAllowed
		newCache.UUIDType = UUIDTYPESTAGING
		newCache.StagingEncKey = stager.EncKey
		newCache.StagingDecKey = stager.DecKey
		newCache.CryptoType = stager.CryptoType
		newCache.CryptoProviderBindingID = stager.CryptoProviderBindingID.String
		newCache.PayloadUUID = stager.Payload.UuID
		newCache.PayloadID = stager.Payload.ID
		newCache.PayloadTypeID = stager.Payload.Payloadtype.ID
		newCache.PayloadTypeName = stager.Payload.Payloadtype.Name
		newCache.PayloadTypeMessageFormat = stager.Payload.Payloadtype.MessageFormat
		newCache.PayloadTypeMessageUUIDLength = stager.Payload.Payloadtype.MessageUUIDLength
		newCache.MythicEncrypts = stager.Payload.Payloadtype.MythicEncrypts
		if stager.Payload.Payloadtype.TranslationContainerID.Valid {
			newCache.TranslationContainerID = int(stager.Payload.Payloadtype.TranslationContainerID.Int64)
		}
		newCache.CallbackID = 0
		newCache.CallbackDisplayID = 0
		newCache.TriggerOnCheckinAfterTime = 0
		newCache.LastCheckinTime = time.Now().UTC()
		newCache.OperationID = stager.Payload.OperationID
	} else {
		// we couldn't find a match for the UUID
		logging.LogError(err, "Failed to find UUID in callbacks, staging, or payloads")
		errorMessage := fmt.Sprintf("Failed to correlate UUID, %s, to something Mythic knows.\n", messageUUID)
		errorMessage += fmt.Sprintf("%s is likely a Callback or Payload from a Mythic instance that was deleted or had the database reset.\n", messageUUID)
		return &newCache, errors.New(errorMessage)
	}
	if newCache.CryptoProviderBindingID != "" {
		var bindingErr error
		newCache.CryptoProvider, bindingErr = loadCryptoProviderBinding(newCache.CryptoProviderBindingID, newCache.OperationID)
		if bindingErr != nil {
			return &newCache, bindingErr
		}
		newCache.MythicEncrypts = true
	}
	if newCache.TranslationContainerID > 0 {
		if err := database.DB.Get(&newCache.TranslationContainerName, `SELECT
		"name"
		FROM translationcontainer
		WHERE id=$1`, newCache.TranslationContainerID); err != nil {
			logging.LogError(err, "Tried to fetch translation container name")
			return &newCache, nil
		}
	}
	if err := validatePayloadAndStagingCanCreateCallbacks(&newCache); err != nil {
		return nil, err
	}
	uuidInfo, alreadyCached := cacheUUIDInfo(c2profile, messageUUID, &newCache)
	if alreadyCached {
		updateCachedCallbackCheckin(uuidInfo, updateCheckinTime)
	} else {
		logging.LogDebug("New cache value for agent connection", "newcache", uuidInfo)
	}
	return uuidInfo, nil
}

func getMessageProcessingAuthContext(uuidInfo *cachedUUIDInfo, authContext RabbitMQAuthContext) RabbitMQAuthContext {
	if authContext.IsEmpty() {
		return RabbitMQAuthContext{OperationID: uuidInfo.OperationID}
	}
	if authContext.OperationID == 0 {
		authContext.OperationID = uuidInfo.OperationID
	}
	return authContext
}

func DecryptMessageWithAuthContext(uuidInfo *cachedUUIDInfo, agentMessage *[]byte, authContext RabbitMQAuthContext) (map[string]interface{}, error) {
	authContext = getMessageProcessingAuthContext(uuidInfo, authContext)
	var jsonAgentMessage map[string]interface{}
	if uuidInfo.MythicEncrypts {
		if uuidInfo.TranslationContainerName == "" {
			// we decrypt and return the JSON bytes
			//logging.LogTrace("about to decrypt", "key", hex.EncodeToString(*uuidInfo.DecKey), "agentMessage", hex.EncodeToString(agentMessage))
			decrypted, err := uuidInfo.IterateAndAct(agentMessage, "decrypt")
			if err != nil {
				return nil, err
			}
			err = unmarshalMessageForAgentFormat(uuidInfo, decrypted, &jsonAgentMessage)
			//err = json.Unmarshal(decrypted, &jsonAgentMessage)
			if err != nil {
				return nil, err
			}
			return jsonAgentMessage, nil
		}
		// we decrypt, but then need to pass to translation container
		decrypted, err := uuidInfo.IterateAndAct(agentMessage, "decrypt")
		if err != nil {
			logging.LogError(err, "Failed to get decryption keys and decrypt")
			return nil, err
		}
		convertedResponse, err := RabbitMQConnection.SendTrRPCCustomMessageToMythicC2(TrCustomMessageToMythicC2FormatMessage{
			TranslationContainerName: uuidInfo.TranslationContainerName,
			C2Name:                   uuidInfo.C2ProfileName,
			Message:                  *decrypted,
			UUID:                     uuidInfo.UUID,
			MythicEncrypts:           uuidInfo.MythicEncrypts,
			CryptoKeys:               uuidInfo.getAllKeys(),
		}, authContext)
		if err != nil {
			//logging.LogError(err, "Failed to send response to translate custom message to Mythic C2")
			//go SendAllOperationsMessage(fmt.Sprintf("Failed to have translation container process message: %s\n%s", uuidInfo.TranslationContainerName, err.Error()), uuidInfo.OperationID,
			//	"c2_to_mythic_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_WARNING)
			return nil, err
		}
		if !convertedResponse.Success {
			logging.LogError(errors.New(convertedResponse.Error), "Failed to have translation container process custom message from agent")
			go SendAllOperationsMessage(fmt.Sprintf("Failed to have translation container process message: %s\n%s", uuidInfo.TranslationContainerName, convertedResponse.Error), uuidInfo.OperationID,
				"c2_to_mythic_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			return nil, errors.New(convertedResponse.Error)
		}
		return convertedResponse.Message, nil
	}
	// we don't decrypt
	if uuidInfo.TranslationContainerName == "" {
		// no translation container and we're not in charge of decrypting, so just return it
		err := unmarshalMessageForAgentFormat(uuidInfo, agentMessage, &jsonAgentMessage)
		//err := json.Unmarshal(agentMessage, &jsonAgentMessage)
		if err != nil {
			return nil, err
		}
		return jsonAgentMessage, nil

	}
	// we don't decrypt and there's a translation container
	// translation container should decrypt and convert
	convertedResponse, err := RabbitMQConnection.SendTrRPCCustomMessageToMythicC2(TrCustomMessageToMythicC2FormatMessage{
		TranslationContainerName: uuidInfo.TranslationContainerName,
		C2Name:                   uuidInfo.C2ProfileName,
		Message:                  *agentMessage,
		UUID:                     uuidInfo.UUID,
		MythicEncrypts:           uuidInfo.MythicEncrypts,
		CryptoKeys:               uuidInfo.getAllKeys(),
	}, authContext)
	if err != nil {
		//logging.LogError(err, "Failed to send response to translate custom message to Mythic C2")
		//go SendAllOperationsMessage(fmt.Sprintf("Failed to have translation container process message: %s\n%s", uuidInfo.TranslationContainerName, err.Error()), uuidInfo.OperationID,
		//	"c2_to_mythic_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_WARNING)
		return nil, err
	}
	if !convertedResponse.Success {
		logging.LogError(errors.New(convertedResponse.Error), "Failed to have translation container process custom message from agent")
		go SendAllOperationsMessage(fmt.Sprintf("Failed to have translation container process message: %s\n%s", uuidInfo.TranslationContainerName, convertedResponse.Error), uuidInfo.OperationID,
			"c2_to_mythic_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		return nil, errors.New(convertedResponse.Error)
	}
	return convertedResponse.Message, nil
}

func EncryptMessageWithAuthContext(uuidInfo *cachedUUIDInfo, outerUUID string, agentMessage map[string]interface{}, shouldBase64Encode bool, authContext RabbitMQAuthContext) ([]byte, error) {
	authContext = getMessageProcessingAuthContext(uuidInfo, authContext)
	//logging.LogDebug("Sending back final message", "response", agentMessage)
	if uuidInfo.MythicEncrypts {
		if uuidInfo.TranslationContainerName == "" {
			// we encrypt the JSON bytes and return raw bytes
			jsonBytes, err := marshalMessageForAgentFormat(uuidInfo, agentMessage)
			//jsonBytes, err := json.Marshal(agentMessage)
			if err != nil {
				logging.LogError(err, "Failed to marshal the final agent message before encrypting")
				return nil, err
			}
			encryptedBytes, err := uuidInfo.IterateAndAct(&jsonBytes, "encrypt")
			if err != nil {
				logging.LogError(err, "Failed to encrypt bytes")
				return nil, err
			}
			uuidBytes, err := GetUUIDBytes(outerUUID, uuidInfo.PayloadTypeMessageUUIDLength)
			if err != nil {
				logging.LogError(err, "Failed to get UUID for final message")
				return nil, err
			}
			finalBytes := append(uuidBytes, *encryptedBytes...)
			if shouldBase64Encode {
				return []byte(base64.StdEncoding.EncodeToString(finalBytes)), nil
			}
			return finalBytes, nil
		}
		convertedResponse, err := RabbitMQConnection.SendTrRPCMythicC2ToCustomMessage(TrMythicC2ToCustomMessageFormatMessage{
			TranslationContainerName: uuidInfo.TranslationContainerName,
			C2Name:                   uuidInfo.C2ProfileName,
			Message:                  agentMessage,
			UUID:                     uuidInfo.UUID,
			MythicEncrypts:           uuidInfo.MythicEncrypts,
			CryptoKeys:               uuidInfo.getAllKeys(),
		}, authContext)
		if err != nil {
			// we send to translation container to convert to c2 specific format, then we encrypt
			//logging.LogError(err, "Failed to send agent message response to translation container")
			//go SendAllOperationsMessage(fmt.Sprintf("Failed to send agent message response to translation container: %s\n%s", uuidInfo.TranslationContainerName, err.Error()), uuidInfo.OperationID,
			//	"mythic_to_c2_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_WARNING)
			return nil, err
		}
		if !convertedResponse.Success {
			logging.LogError(errors.New(convertedResponse.Error), "Failed to have translation container process message from Mythic->Custom C2")
			go SendAllOperationsMessage(fmt.Sprintf("Failed to have translation container process message from Mythic->Custom C2: %s\n%s", uuidInfo.TranslationContainerName, convertedResponse.Error), uuidInfo.OperationID,
				"mythic_to_c2_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			return nil, errors.New(convertedResponse.Error)
		}
		if len(convertedResponse.Message) == 0 {
			logging.LogError(nil, "empty message from Mythic->C2 translation")
			return nil, errors.New("empty message from Mythic->C2 translation")
		}
		encryptedBytes, err := uuidInfo.IterateAndAct(&convertedResponse.Message, "encrypt")
		if err != nil {
			logging.LogError(err, "Failed to encrypt bytes")
			go SendAllOperationsMessage(fmt.Sprintf("Failed to encrypt bytes:\n%s", err.Error()), uuidInfo.OperationID,
				"mythic_to_c2_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			return nil, err
		}
		uuidBytes, err := GetUUIDBytes(outerUUID, uuidInfo.PayloadTypeMessageUUIDLength)
		if err != nil {
			logging.LogError(err, "Failed to generate UUID for final message")
			go SendAllOperationsMessage(fmt.Sprintf("Failed to generate UUID for final bytes:\n%s", err.Error()), uuidInfo.OperationID,
				"mythic_to_c2_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
			return nil, err
		}
		finalBytes := append(uuidBytes, *encryptedBytes...)
		if shouldBase64Encode {
			return []byte(base64.StdEncoding.EncodeToString(finalBytes)), nil
		}
		return finalBytes, nil
	}
	if uuidInfo.TranslationContainerName == "" {
		// mythic doesn't encrypt, but there's no translation container, so just return it
		jsonBytes, err := marshalMessageForAgentFormat(uuidInfo, agentMessage)
		//jsonBytes, err := json.Marshal(agentMessage)
		if err != nil {
			logging.LogError(err, "Failed to marshal agent message into json")
			return nil, err
		}
		uuidBytes, err := GetUUIDBytes(outerUUID, uuidInfo.PayloadTypeMessageUUIDLength)
		if err != nil {
			logging.LogError(err, "Failed to generate final UUID bytes")
			return nil, err
		}
		finalBytes := append(uuidBytes, jsonBytes...)
		if shouldBase64Encode {
			return []byte(base64.StdEncoding.EncodeToString(finalBytes)), nil
		}
		return finalBytes, nil

	}
	convertedResponse, err := RabbitMQConnection.SendTrRPCMythicC2ToCustomMessage(TrMythicC2ToCustomMessageFormatMessage{
		TranslationContainerName: uuidInfo.TranslationContainerName,
		C2Name:                   uuidInfo.C2ProfileName,
		Message:                  agentMessage,
		UUID:                     uuidInfo.UUID,
		MythicEncrypts:           uuidInfo.MythicEncrypts,
		CryptoKeys:               uuidInfo.getAllKeys(),
	}, authContext)
	if err != nil {
		//go SendAllOperationsMessage(fmt.Sprintf("Failed to send agent message response to translation container:\n%s", err.Error()), uuidInfo.OperationID,
		//	"mythic_to_c2_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_WARNING)
		return nil, err
	}
	if !convertedResponse.Success {
		go SendAllOperationsMessage(fmt.Sprintf("Failed to send agent message response to translation container:\n%s", convertedResponse.Error), uuidInfo.OperationID,
			"mythic_to_c2_"+uuidInfo.TranslationContainerName, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true)
		return nil, errors.New(convertedResponse.Error)
	}
	return convertedResponse.Message, nil
}

func RecursivelyEncryptMessage(path []cbGraphAdjMatrixEntry, message map[string]interface{}, updateCheckinTime bool) ([]byte, error) {
	// recursively craft all the delegate messages and encrypt them except for the last one
	// for a path of 1 -> 2 -> 4, where we're 1 and the task is for 4, we should encrypt for 4 and 2
	currentMessage := message
	//logging.LogDebug("recursively encrypting message", "path", path)
	for i := 0; i < len(path)-1; i++ {
		logging.LogDebug("Recursively encrypting and prepping tasks for delegates", "target_id", path[i].DestinationId, "c2", path[i].C2ProfileName)
		targetUuidInfo, err := LookupEncryptionData(path[i].C2ProfileName, path[i].DestinationAgentId, updateCheckinTime)
		if err != nil {
			logging.LogError(err, "Failed to lookup encryption data for target", "target", path[i].DestinationAgentId, "target_id", path[i].DestinationId)
			return nil, err
		}
		encryptedBytes, err := EncryptMessageWithAuthContext(targetUuidInfo, path[i].DestinationAgentId, currentMessage, true,
			getMessageProcessingAuthContext(targetUuidInfo, RabbitMQAuthContext{}))
		if err != nil {
			logging.LogError(err, "Failed to encrypt message when trying to prep tasks for delegates")
			return nil, err
		}
		currentMessage = map[string]interface{}{
			"action": "get_tasking",
			"tasks":  []string{},
			"delegates": []map[string]interface{}{
				{
					"message":    string(encryptedBytes),
					"c2_profile": path[i].C2ProfileName,
					"uuid":       path[i].DestinationAgentId,
				},
			},
		}
	}
	// final encrypt of the message
	i := len(path) - 1
	if i >= 0 {
		targetUuidInfo, err := LookupEncryptionData(path[i].C2ProfileName, path[i].DestinationAgentId, updateCheckinTime)
		if err != nil {
			logging.LogError(err, "Failed to lookup encryption data for target", "target", path[i].DestinationAgentId, "target_id", path[i].DestinationId)
			return nil, err
		}
		encryptedBytes, err := EncryptMessageWithAuthContext(targetUuidInfo, path[i].DestinationAgentId, currentMessage, true,
			getMessageProcessingAuthContext(targetUuidInfo, RabbitMQAuthContext{}))
		if err != nil {
			logging.LogError(err, "Failed to encrypt message when trying to prep tasks for delegates")
			return nil, err
		}
		return encryptedBytes, nil
	}
	logging.LogError(nil, "Can't encrypt final time for delegate task wrapping", "index", i)
	return nil, errors.New("failed to do final encrypt")
}

func reflectBackOtherKeys(response *map[string]interface{}, other *map[string]interface{}) {
	reservedOtherKeys := map[string]int{
		"socks":                 1,
		"edges":                 1,
		"delegates":             1,
		"responses":             1,
		"action":                1,
		"rpfwd":                 1,
		"alerts":                1,
		"ips":                   1,
		"os":                    1,
		"user":                  1,
		"architecture":          1,
		"domain":                1,
		"external_ip":           1,
		"ip":                    1,
		"host":                  1,
		"pid":                   1,
		"process_name":          1,
		"extra_info":            1,
		"sleep_info":            1,
		"integrity_level":       1,
		"uuid":                  1,
		"interactive":           1,
		"file_id":               1,
		"cwd":                   1,
		"impersonation_context": 1,
	}
	//logging.LogInfo("other keys", "other", *other)
	for key, val := range *other {
		if _, ok := reservedOtherKeys[key]; !ok {
			(*response)[key] = val
		}
	}
}

// collectOtherKeys mirrors mapstructure's ",remain" behavior for handlers that
// decode only the fields they actually consume.
func collectOtherKeys(message map[string]interface{}, consumedKeys ...string) map[string]interface{} {
	consumed := make(map[string]struct{}, len(consumedKeys))
	for _, key := range consumedKeys {
		consumed[key] = struct{}{}
	}
	other := make(map[string]interface{}, len(message))
	for key, val := range message {
		if _, ok := consumed[key]; ok {
			continue
		}
		other[key] = val
	}
	return other
}

func GetUUIDBytes(outerUUID string, agentUUIDLength int) ([]byte, error) {
	switch agentUUIDLength {
	case 36:
		return []byte(outerUUID), nil
	case 16:
		if uuidVal, err := uuid.Parse(outerUUID); err != nil {
			logging.LogError(err, "Failed to parse UUID string when trying to create response")
			return nil, err
		} else if uuidBytes, err := uuidVal.MarshalBinary(); err != nil {
			logging.LogError(err, "Failed to marshal UUID into binary")
			return nil, err
		} else {
			return uuidBytes, nil
		}
	default:
		return nil, errors.New("unknown UUID length")
	}
}

func removeCachedEntry(uuidInfo *cachedUUIDInfo) {
	// try to prevent the cache from growing indefinitely by removing staging entries after use
	cachedUUIDInfoMapMutex.Lock()
	defer cachedUUIDInfoMapMutex.Unlock()
	for k, _ := range cachedUUIDInfoMap {
		if cachedUUIDInfoMap[k].UUID == uuidInfo.UUID && cachedUUIDInfoMap[k].UUIDType == UUIDTYPESTAGING {
			delete(cachedUUIDInfoMap, k)
		}
	}
}

func validatePayloadAndStagingCanCreateCallbacks(info *cachedUUIDInfo) error {
	if info.UUIDType == UUIDTYPECALLBACK {
		return nil
	}
	var allowed bool
	err := database.DB.Get(&allowed, `SELECT 
    p.callback_allowed AND 
    NOT p.deleted AND 
    NOT o.complete
 	FROM payload p 
 	JOIN operation o ON o.id=p.operation_id
 	WHERE p.id=$1`, info.PayloadID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("payload enrollment has been revoked")
	}
	return nil
}

func validateAgentIdentityAction(info *cachedUUIDInfo, message map[string]interface{}) error {
	action, ok := message["action"].(string)
	if !ok {
		return errors.New("invalid agent action")
	}
	switch info.UUIDType {
	case UUIDTYPECALLBACK:
		if info.CallbackID <= 0 || action == "staging_rsa" || action == "staging_translation" {
			return errors.New("invalid action for callback uuid")
		}
	case UUIDTYPEPAYLOAD, UUIDTYPESTAGING:
		if action != "checkin" && action != "staging_rsa" && action != "staging_translation" {
			return errors.New("action requires a callback uuid")
		}
		for _, key := range []string{CALLBACK_PORT_TYPE_SOCKS, CALLBACK_PORT_TYPE_RPORTFWD, CALLBACK_PORT_TYPE_INTERACTIVE} {
			if _, ok := message[key]; ok {
				return errors.New("proxy traffic requires a callback uuid")
			}
		}
		if _, ok := message[CALLBACK_MESSAGE_KEY_RESPONSES]; ok {
			return errors.New("responses require a callback uuid")
		}
		if _, ok := message[CALLBACK_MESSAGE_KEY_EDGES]; ok {
			return errors.New("edges require a callback uuid")
		}
		if _, ok := message[CALLBACK_MESSAGE_KEY_ALERTS]; ok {
			return errors.New("alerts require a callback uuid")
		}
		if _, ok := message["delegates"]; ok {
			return errors.New("delegates require a callback uuid")
		}
	default:
		return errors.New("unknown agent uuid type")
	}
	return nil
}
