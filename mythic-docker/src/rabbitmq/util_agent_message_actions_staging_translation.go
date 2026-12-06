package rabbitmq

import (
	"errors"
	"fmt"
	"strings"

	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/mitchellh/mapstructure"
)

type agentMessageStagingTranslator struct {
	Action        string  `json:"action" mapstructure:"action"`
	SessionID     string  `json:"session_id" mapstructure:"session_id"` // unique random string to help prevent replays
	EncryptionKey *[]byte `json:"enc_key" mapstructure:"enc_key"`
	DecryptionKey *[]byte `json:"dec_key" mapstructure:"dec_key"`
	CryptoType    string  `json:"type" mapstructure:"type"`
	NextUUID      string  `json:"next_uuid" mapstructure:"next_uuid"`
	FinalMessage  *[]byte `json:"message" mapstructure:"message"`
}

func handleAgentMessageStagingTranslation(incoming *map[string]interface{}, uUIDInfo *cachedUUIDInfo) ([]byte, error) {
	// got message:
	/*
			# message back should have:
		        # {
				# 	"action": "staging_translation",
		        #   "session_id": "a string way if needed to tell two concurrently staging requests apart"
		        #   "enc_key": base64 of the encryption key to use for the next request
		        #   "dec_key": base64 of the decryption key to use for the next request
		        #   "type": "string crypto type"
		        #   "next_uuid": "string UUID that will be used for the next message to pull this information back from the database",
		        #   "message": the final message you want to actually go back to the agent
		        # }
	*/
	agentMessage := agentMessageStagingTranslator{}
	stagingDatabaseMessage := databaseStructs.Staginginfo{}
	err := mapstructure.Decode(incoming, &agentMessage)
	if err != nil {
		logging.LogError(err, "Failed to decode agent message into struct")
		return nil, fmt.Errorf("failed to decode agent message into struct: %w", err)
	}
	if agentMessage.FinalMessage == nil {
		return nil, errors.New("translation staging response is missing a final message")
	}
	if uUIDInfo.MythicEncrypts && strings.EqualFold(agentMessage.CryptoType, "aes256_hmac") &&
		(agentMessage.EncryptionKey == nil || len(*agentMessage.EncryptionKey) == 0 ||
			agentMessage.DecryptionKey == nil || len(*agentMessage.DecryptionKey) == 0) {
		return nil, errors.New("translation staging response is missing AES key material")
	}
	stagingDatabaseMessage.CryptoType = agentMessage.CryptoType
	stagingDatabaseMessage.EncKey = agentMessage.EncryptionKey
	stagingDatabaseMessage.DecKey = agentMessage.DecryptionKey
	stagingDatabaseMessage.SessionID = agentMessage.SessionID
	stagingDatabaseMessage.StagingUuID = agentMessage.NextUUID
	stagingDatabaseMessage.PayloadID = uUIDInfo.PayloadID
	_, err = database.DB.NamedExec(`INSERT INTO staginginfo 
		(session_id, enc_key, dec_key, crypto_type, payload_id, staging_uuid)
		VALUES (:session_id, :enc_key, :dec_key, :crypto_type, :payload_id, :staging_uuid)`, stagingDatabaseMessage)
	if err != nil {
		logging.LogError(err, "Failed to save staging information into database", "staginginfo", stagingDatabaseMessage)
		return nil, fmt.Errorf("failed to save staging information: %w", err)
	}
	return *agentMessage.FinalMessage, nil
}
