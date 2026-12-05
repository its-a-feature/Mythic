package rabbitmq

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/its-a-feature/Mythic/authorization"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/utils"
	"github.com/mitchellh/mapstructure"
	amqp "github.com/rabbitmq/amqp091-go"
)

type MythicRPCPayloadCreateFromUUIDMessage struct {
	PayloadUUID    string  `json:"uuid"`
	TaskID         int     `json:"task_id"`
	NewDescription *string `json:"new_description"`
	NewFilename    *string `json:"new_filename"`
	RemoteHost     *string `json:"remote_host"`
}

// Every mythicRPC function call must return a response that includes the following two values
type MythicRPCPayloadCreateFromUUIDMessageResponse struct {
	Success        bool   `json:"success"`
	Error          string `json:"error"`
	NewPayloadUUID string `json:"new_payload_uuid"`
}

func init() {
	RabbitMQConnection.AddRPCQueue(RPCQueueStruct{
		Exchange:   MYTHIC_EXCHANGE,
		Queue:      MYTHIC_RPC_PAYLOAD_CREATE_FROM_UUID,   // swap out with queue in rabbitmq.constants.go file
		RoutingKey: MYTHIC_RPC_PAYLOAD_CREATE_FROM_UUID,   // swap out with routing key in rabbitmq.constants.go file
		Handler:    processMythicRPCPayloadCreateFromUUID, // points to function that takes in amqp.Delivery and returns interface{}
		Scopes:     []string{authorization.SCOPE_PAYLOAD_WRITE},
	})
}

// MYTHIC_RPC_OBJECT_ACTION - Say what the function does
func MythicRPCPayloadCreateFromUUID(input MythicRPCPayloadCreateFromUUIDMessage, authContext RabbitMQAuthContext) MythicRPCPayloadCreateFromUUIDMessageResponse {
	response := MythicRPCPayloadCreateFromUUIDMessageResponse{
		Success: false,
	}
	// first get all of the payload information
	payloadConfiguration := PayloadConfiguration{}
	payload := databaseStructs.Payload{}
	err := database.DB.Get(&payload, `SELECT
	payload.id, payload.description, payload.uuid, payload.os, payload.wrapped_payload_id, payload.operation_id,
	payloadtype.name "payloadtype.name",
	filemeta.filename "filemeta.filename" 
	FROM
	payload
	JOIN payloadtype ON payload.payload_type_id = payloadtype.id
	JOIN filemeta ON payload.file_id = filemeta.id
	WHERE 
	payload.uuid=$1 AND payload.operation_id=$2`, input.PayloadUUID, authContext.OperationID)
	if err != nil {
		logging.LogError(err, "Failed to get payload")
		response.Error = err.Error()
		return response
	}
	if input.NewDescription != nil {
		payloadConfiguration.Description = *input.NewDescription
	} else {
		payloadConfiguration.Description = payload.Description
	}
	if input.NewFilename != nil {
		payloadConfiguration.Filename = *input.NewFilename
	} else {
		payloadConfiguration.Filename = string(payload.Filemeta.Filename)
	}
	payloadConfiguration.SelectedOS = payload.Os
	payloadConfiguration.PayloadType = payload.Payloadtype.Name
	payloadConfiguration.C2Profiles = GetPayloadC2ProfileInformation(payload)
	payloadConfiguration.BuildParameters = GetBuildParameterInformation(payload.ID)
	payloadConfiguration.Commands = GetPayloadCommandInformation(payload)
	if payload.WrappedPayloadID.Valid {
		// get the associated UUID for the wrapped payload
		wrappedPayload := databaseStructs.Payload{}
		err = database.DB.Get(&wrappedPayload, `SELECT 
    		uuid 
			FROM payload 
			WHERE id=$1 AND operation_id=$2`, payload.WrappedPayloadID.Int64, authContext.OperationID)
		if err != nil {
			logging.LogError(err, "Failed to fetch wrapped payload information")
			response.Error = err.Error()
			return response
		}
		payloadConfiguration.WrappedPayloadUUID = wrappedPayload.UuID
	}
	task := databaseStructs.Task{}
	err = database.DB.Get(&task, `SELECT 
    	operator_id, apitokens_id, eventstepinstance_id 
		FROM task 
		WHERE id=$1 AND operation_id=$2`, input.TaskID, authContext.OperationID)
	if err != nil {
		logging.LogError(err, "Failed to get operator_id from task when generating payload")
		response.Error = err.Error()
		return response
	}
	payloadConfiguration.APITokensID = authContext.APITokensID
	payloadConfiguration.EventStepInstance = authContext.EventStepInstanceID
	newUUID, newID, err := RegisterNewPayload(payloadConfiguration, &databaseStructs.Operatoroperation{
		CurrentOperation: databaseStructs.Operation{ID: payload.OperationID},
		CurrentOperator:  databaseStructs.Operator{ID: task.OperatorID},
	}, authContext)
	if err != nil {
		response.Error = err.Error()
		return response
	}
	_, err = database.DB.Exec(`UPDATE payload SET auto_generated=true, task_id=$2 WHERE id=$1`, newID, input.TaskID)
	if err != nil {
		logging.LogError(err, "failed to update payload auto_generated status")
		response.Error = err.Error()
		return response
	}
	if input.RemoteHost != nil {
		if _, err := database.DB.Exec(`INSERT INTO payloadonhost 
					(host, payload_id, operation_id, task_id) 
					VALUES 
					($1, $2, $3, $4)`, strings.ToUpper(*input.RemoteHost), newID, payload.OperationID, input.TaskID); err != nil {
			logging.LogError(err, "Failed to register payload on host")
		}
	}
	response.NewPayloadUUID = newUUID
	response.Success = true
	return response
}
func processMythicRPCPayloadCreateFromUUID(msg amqp.Delivery) interface{} {
	incomingMessage := MythicRPCPayloadCreateFromUUIDMessage{}
	responseMsg := MythicRPCPayloadCreateFromUUIDMessageResponse{
		Success: false,
	}
	err := json.Unmarshal(msg.Body, &incomingMessage)
	if err != nil {
		logging.LogError(err, "Failed to unmarshal JSON into struct")
		responseMsg.Error = err.Error()
		return responseMsg
	}
	authContext, err := GetRabbitMQAuthContextFromHeaders(msg.Headers)
	if err != nil {
		responseMsg.Error = err.Error()
		return responseMsg
	}
	return MythicRPCPayloadCreateFromUUID(incomingMessage, authContext)
}

func associateBuildParametersWithPayload(databasePayload databaseStructs.Payload, buildParameters *[]PayloadConfigurationBuildParameter, authContext RabbitMQAuthContext) (map[string]interface{}, error) {
	logging.LogDebug("about to associate build parameters with payload", "buildParametersFromPayloadConfig", buildParameters)
	if buildParameters == nil {
		return nil, nil
	}
	finalBuildParameters := map[string]string{}
	returnBuildParameters := map[string]interface{}{}
	databaseBuildParameter := databaseStructs.Buildparameter{}
	rows, err := database.DB.NamedQuery(`SELECT
		*
		FROM buildparameter
		WHERE payload_type_id=:payload_type_id and deleted=false
	`, databasePayload)
	if err != nil {
		logging.LogError(err, "Failed to get build parameters from database when trying to build payload")
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		err = rows.StructScan(&databaseBuildParameter)
		if err != nil {
			logging.LogError(err, "Failed to get row from buildparameter when trying to build payload")
			return nil, err
		}
		logging.LogDebug("Got row from buildparameter", "row", databaseBuildParameter)
		// if we didn't get a value for something, use the default value
		found := false
		for _, suppliedBuildParam := range *buildParameters {
			if suppliedBuildParam.Name == databaseBuildParameter.Name {
				if suppliedBuildParam.Value == nil {
					// the value isn't good, so take the default one instead
					break
				} else {
					found = true
					// the user supplied an explicit value for this build parameter, so use it
					val, err := GetFinalStringForDatabaseInstanceValueFromUserSuppliedValue(databaseBuildParameter.ParameterType, suppliedBuildParam.Value)
					if err != nil {
						//if val, err := GetStrippedValueForBuildParameter(databaseBuildParameter, suppliedBuildParam.Value); err != nil {
						logging.LogError(err, "Failed to strip value of build parameter", "value", suppliedBuildParam.Value, "build_parameter", databaseBuildParameter)
						return nil, err
					}
					finalBuildParameters[databaseBuildParameter.Name] = val
					break
				}
			}
		}
		if !found {
			// the user didn't supply a value, so we'll take the default value
			val, err := getFinalStringForDatabaseInstanceValueFromDefaultDatabaseString(
				databaseBuildParameter.ParameterType, databaseBuildParameter.DefaultValue,
				databaseBuildParameter.Choices.StructValue(),
				databaseBuildParameter.Randomize, databaseBuildParameter.FormatString,
			)
			if err != nil {
				//if val, err := GetDefaultValueForBuildParameter(databaseBuildParameter); err != nil {
				logging.LogError(err, "Failed to get default value for build parameter", "build_parameter", databaseBuildParameter)
				return nil, err
			}
			finalBuildParameters[databaseBuildParameter.Name] = val
		}
		// create a buildparameterinstance entry to link this specific value to this payload for future reference
		databaseBuildParameterInstance := databaseStructs.Buildparameterinstance{
			PayloadID:        sql.NullInt64{Valid: true, Int64: int64(databasePayload.ID)},
			BuildParameterID: databaseBuildParameter.ID,
			Value:            finalBuildParameters[databaseBuildParameter.Name],
		}
		if databaseBuildParameter.IsCryptoType {
			if databasePayload.Payloadtype.TranslationContainerID.Valid && !databasePayload.Payloadtype.MythicEncrypts && !strings.HasPrefix(finalBuildParameters[databaseBuildParameter.Name], "provider:") {
				cryptoKeysResponse, err := RabbitMQConnection.SendTrRPCGenerateEncryptionKeys(TrGenerateEncryptionKeysMessage{
					TranslationContainerName: databasePayload.Payloadtype.Translationcontainer.Name,
					C2Name:                   "",
					CryptoParamValue:         finalBuildParameters[databaseBuildParameter.Name],
					CryptoParamName:          databaseBuildParameter.Name,
				}, authContext)
				if err != nil {
					logging.LogError(err, "Failed to contact translation container to generate crypto keys")
					return nil, errors.New(fmt.Sprintf("failed to contact translation container, %s, to generate encryption keys:\n %s", databasePayload.Payloadtype.Translationcontainer.Name, err.Error()))
				}
				if !cryptoKeysResponse.Success {
					logging.LogError(errors.New(cryptoKeysResponse.Error), "Failed to have translation container successfully generate keys")
					return nil, errors.New(fmt.Sprintf("failed to have translation container, %s, to successfully generate keys:\n %s", databasePayload.Payloadtype.Translationcontainer.Name, cryptoKeysResponse.Error))
				}
				if cryptoKeysResponse.EncryptionKey != nil {
					databaseBuildParameterInstance.EncKey = cryptoKeysResponse.EncryptionKey
				}
				if cryptoKeysResponse.DecryptionKey != nil {
					databaseBuildParameterInstance.DecKey = cryptoKeysResponse.DecryptionKey
				}
			} else {
				cryptoKeys, err := cryptoKeysForPayloadParameter(databasePayload.Payloadtype, finalBuildParameters[databaseBuildParameter.Name])
				if err != nil {
					logging.LogError(err, "Failed to generate crypto keys for payload")
					return nil, err
				}
				if cryptoKeys.EncKey != nil {
					databaseBuildParameterInstance.EncKey = cryptoKeys.EncKey
				}
				if cryptoKeys.DecKey != nil {
					databaseBuildParameterInstance.DecKey = cryptoKeys.DecKey
				}
			}
		}
		interfaceParam, err := GetInterfaceValueForContainer(
			databaseBuildParameter.ParameterType,
			finalBuildParameters[databaseBuildParameter.Name],
			databaseBuildParameterInstance.EncKey,
			databaseBuildParameterInstance.DecKey,
			databaseBuildParameter.IsCryptoType)
		if err != nil {
			logging.LogError(err, "Failed to convert build parameter into interface")
			return nil, err
		}
		returnBuildParameters[databaseBuildParameter.Name] = interfaceParam

		_, err = database.DB.NamedExec(`INSERT INTO 
				buildparameterinstance (payload_id, value, build_parameter_id, enc_key, dec_key)
				VALUES (:payload_id, :value, :build_parameter_id, :enc_key, :dec_key)`,
			databaseBuildParameterInstance)
		if err != nil {
			logging.LogError(err, "Failed to create new buildparameter instance mapping")
			return nil, err
		}
	}
	return returnBuildParameters, nil
}

func associateC2ProfilesWithPayload(databasePayload databaseStructs.Payload, c2Profiles *[]PayloadConfigurationC2Profile, authContext RabbitMQAuthContext) ([]PayloadBuildC2Profile, error) {
	// associate c2 profiles and their parameters with the payload
	if c2Profiles == nil {
		return nil, errors.New("Creating a Payload without any C2 Profiles")
	}
	// finalC2Profiles will look like {"http": {"callback_host": "val", "callback_port": val2}}
	finalC2Profiles := make([]PayloadBuildC2Profile, 0)
	payloadType := databasePayload.Payloadtype
	err := database.DB.Get(&payloadType, `SELECT c2_parameter_deviations FROM payloadtype WHERE id=$1`, databasePayload.PayloadTypeID)
	if err != nil {
		return nil, err
	}
	deviations := make(map[string]map[string]C2ParameterDeviation)
	err = mapstructure.Decode(payloadType.C2ParameterDeviations.StructValue(), &deviations)
	if err != nil {
		return nil, err
	}
	for count, suppliedC2Profile := range *c2Profiles {
		databaseC2Profile := databaseStructs.C2profile{}
		err = database.DB.Get(&databaseC2Profile, "SELECT * FROM c2profile WHERE name=$1 and deleted=false", suppliedC2Profile.Name)
		if err != nil {
			logging.LogError(err, "Failed to find c2 profile")
			return nil, err
		}
		finalC2Profile := PayloadBuildC2Profile{
			Name:       databaseC2Profile.Name,
			IsP2P:      databaseC2Profile.IsP2p,
			ID:         databaseC2Profile.ID,
			Parameters: map[string]interface{}{},
		}
		databaseC2ProfileParameter := databaseStructs.C2profileparameters{}
		rows, err := database.DB.NamedQuery(`SELECT
			*
			FROM c2profileparameters
			WHERE c2_profile_id = :id and deleted=false
		`, databaseC2Profile)
		if err != nil {
			logging.LogError(err, "Failed to get c2 parameters from database when trying to build payload")
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			err = rows.StructScan(&databaseC2ProfileParameter)
			if err != nil {
				logging.LogError(err, "Failed to get row from c2profileparameters when trying to build payload")
				return nil, err
			}
			found := false
			paramStringVal := ""
			for suppliedParameterName, suppliedParameterValue := range suppliedC2Profile.Parameters {
				if suppliedParameterName == databaseC2ProfileParameter.Name {
					// we have a supplied parameter that matches the one we're looking at from the database for this c2 profile
					found = true
					strippedValue, err := GetFinalStringForDatabaseInstanceValueFromUserSuppliedValue(
						databaseC2ProfileParameter.ParameterType, suppliedParameterValue,
					)
					if err != nil {
						logging.LogError(err, "Failed to get stripped c2 profile parameter", "value", suppliedParameterValue)
						return nil, err
					}
					paramStringVal = strippedValue
					break
				}
			}
			if _, ok := deviations[suppliedC2Profile.Name]; ok {
				if _, ok = deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name]; ok {
					if !deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].Supported {
						// regardless of if the user provided a value, if it's not supported, skip it
						continue
					}
					if !found {
						// the user didn't provide a value, so see if we can get a default one from the deviations
						if len(deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].Choices) > 0 {
							if !slices.Contains(deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].Choices, paramStringVal) {
								// the user provided a value, but it wasn't a valid choice
								strippedValue, err := GetFinalStringForDatabaseInstanceValueFromUserSuppliedValue(
									databaseC2ProfileParameter.ParameterType,
									deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DefaultValue,
								)
								if err != nil {
									logging.LogError(err, "Failed to get stripped c2 profile parameter", "value", deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DefaultValue)
									return nil, err
								}
								paramStringVal = strippedValue
							}
						} else if len(deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DictionaryChoices) > 0 {
							defaultMap := make(map[string]interface{})
							for _, choice := range deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DictionaryChoices {
								if choice.DefaultShow {
									defaultMap[choice.Name] = choice.DefaultValue
								}
							}
							strippedValue, err := GetFinalStringForDatabaseInstanceValueFromUserSuppliedValue(
								databaseC2ProfileParameter.ParameterType,
								defaultMap,
							)
							if err != nil {
								logging.LogError(err, "Failed to get stripped c2 profile parameter", "value", deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DefaultValue)
								return nil, err
							}
							paramStringVal = strippedValue
						} else {
							strippedValue, err := GetFinalStringForDatabaseInstanceValueFromUserSuppliedValue(
								databaseC2ProfileParameter.ParameterType,
								deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DefaultValue,
							)
							if err != nil {
								logging.LogError(err, "Failed to get stripped c2 profile parameter", "value", deviations[suppliedC2Profile.Name][databaseC2ProfileParameter.Name].DefaultValue)
								return nil, err
							}
							paramStringVal = strippedValue
						}
						found = true
					}
				}
			}
			if !found {
				strippedValue, err := getFinalStringForDatabaseInstanceValueFromDefaultDatabaseString(
					databaseC2ProfileParameter.ParameterType, databaseC2ProfileParameter.DefaultValue,
					databaseC2ProfileParameter.Choices.StructValue(),
					databaseC2ProfileParameter.Randomize, databaseC2ProfileParameter.FormatString)
				if err != nil {
					logging.LogError(err, "Failed to get default c2 profile parameter", "parameter", databaseC2ProfileParameter)
					return nil, err
				}
				paramStringVal = strippedValue
			}
			c2ParameterInstance := databaseStructs.C2profileparametersinstance{
				PayloadID:             sql.NullInt64{Valid: true, Int64: int64(databasePayload.ID)},
				C2ProfileID:           databaseC2Profile.ID,
				C2ProfileParametersID: databaseC2ProfileParameter.ID,
				Value:                 paramStringVal,
				Count:                 count,
			}
			c2ParameterInstance.OperationID.Valid = true
			c2ParameterInstance.OperationID.Int64 = int64(databasePayload.OperationID)
			if databaseC2ProfileParameter.IsCryptoType {
				if databasePayload.Payloadtype.TranslationContainerID.Valid && !databasePayload.Payloadtype.MythicEncrypts && !strings.HasPrefix(paramStringVal, "provider:") {
					cryptoKeysResponse, err := RabbitMQConnection.SendTrRPCGenerateEncryptionKeys(TrGenerateEncryptionKeysMessage{
						TranslationContainerName: databasePayload.Payloadtype.Translationcontainer.Name,
						C2Name:                   "",
						CryptoParamValue:         paramStringVal,
						CryptoParamName:          databaseC2ProfileParameter.Name,
					}, authContext)
					if err != nil {
						logging.LogError(err, "Failed to contact translation container to generate crypto keys")
						return nil, errors.New(fmt.Sprintf("failed to contact translation container, %s, to generate encryption keys:\n %s", databasePayload.Payloadtype.Translationcontainer.Name, err.Error()))
					}
					if !cryptoKeysResponse.Success {
						logging.LogError(errors.New(cryptoKeysResponse.Error), "Failed to have translation container successfully generate keys")
						return nil, errors.New(fmt.Sprintf("failed to have translation container, %s, to successfully generate keys:\n %s", databasePayload.Payloadtype.Translationcontainer.Name, cryptoKeysResponse.Error))
					}
					if cryptoKeysResponse.EncryptionKey != nil {
						c2ParameterInstance.EncKey = cryptoKeysResponse.EncryptionKey
					}
					if cryptoKeysResponse.DecryptionKey != nil {
						c2ParameterInstance.DecKey = cryptoKeysResponse.DecryptionKey
					}
				} else {
					cryptoKeys, err := cryptoKeysForPayloadParameter(databasePayload.Payloadtype, paramStringVal)
					if err != nil {
						logging.LogError(err, "Failed to generate crypto keys for payload", "value", paramStringVal, "name", databaseC2ProfileParameter.Name)
						return nil, err
					}
					if cryptoKeys.EncKey != nil {
						c2ParameterInstance.EncKey = cryptoKeys.EncKey
					}
					if cryptoKeys.DecKey != nil {
						c2ParameterInstance.DecKey = cryptoKeys.DecKey
					}
				}
			}
			interfaceParam, err := GetInterfaceValueForContainer(
				databaseC2ProfileParameter.ParameterType,
				paramStringVal,
				c2ParameterInstance.EncKey,
				c2ParameterInstance.DecKey,
				databaseC2ProfileParameter.IsCryptoType,
			)
			if err != nil {
				logging.LogError(err, "Failed to convert c2 parameter to interface")
				return nil, err
			}
			finalC2Profile.Parameters[databaseC2ProfileParameter.Name] = interfaceParam
			_, err = database.DB.NamedExec(`INSERT INTO
							c2profileparametersinstance (payload_id, c2_profile_id, c2_profile_parameters_id, value, enc_key, dec_key, operation_id, count)
							VALUES (:payload_id, :c2_profile_id, :c2_profile_parameters_id, :value, :enc_key, :dec_key, :operation_id, :count)`,
				c2ParameterInstance)
			if err != nil {
				logging.LogError(err, "Failed to save c2 profile parameter instance into database")
				return nil, err
			}
		}
		// now map the c2 profile to the payload
		payloadC2Profile := databaseStructs.Payloadc2profiles{
			PayloadID:   databasePayload.ID,
			C2ProfileID: databaseC2Profile.ID,
		}
		_, err = database.DB.NamedExec(`INSERT INTO
		payloadc2profiles (payload_id, c2_profile_id)
		VALUES (:payload_id, :c2_profile_id)`,
			payloadC2Profile)
		if err != nil {
			logging.LogError(err, "Failed to save c2 profile payload mapping into database")
			return nil, err
		}
		finalC2Profiles = append(finalC2Profiles, finalC2Profile)
	}
	return finalC2Profiles, nil
}

func associateCommandsWithPayload(databasePayload databaseStructs.Payload, commands []string, commandGroups []string, buildParameters map[string]interface{}) ([]string, error) {
	// given the payload databasePayload, make sure that the commands exist and fit within the buildParameter specifications
	databaseCommands := []databaseStructs.Command{}
	finalCommands := []databaseStructs.Command{}
	finalCommandNames := []string{}
	// commands that explicitly can't go in the payload due to conflicting attribute requirements
	deniedCommandNames := []string{}
	err := database.DB.Select(&databaseCommands, `SELECT
		id, cmd, attributes, version, script_only
		FROM command
		WHERE payload_type_id=$1 and deleted=false
	`, databasePayload.PayloadTypeID)
	if err != nil {
		logging.LogError(err, "Failed to get commands from database when trying to build payload")
		return nil, err
	}
	for _, databaseCommand := range databaseCommands {
		if !databasePayload.Payloadtype.SupportsDynamicLoading {
			// the payload type doesn't support dynamic loading of commands, so we have to include all of the commands, regardless of what the user said
			finalCommands = append(finalCommands, databaseCommand)
			continue
		}
		// make sure that the commands attributes don't clash with the buildParameters. If they do, don't actually include it for the agent
		commandAttributes := CommandAttribute{}
		err = mapstructure.Decode(databaseCommand.Attributes.StructValue(), &commandAttributes)
		if err != nil {
			logging.LogError(err, "Failed to unmarshal command attributes", "command", databaseCommand)
			continue
		}
		// now that we have the command attributes, time to do some checks against the buildParameters to make sure all is good
		// first make sure that the command supports the operating system we selected
		if len(commandAttributes.SupportedOS) == 0 || utils.SliceContains(commandAttributes.SupportedOS, databasePayload.Os) {
			if commandAttributes.CommandIsBuiltin {
				// if the command is marked as built-in, we have to include it
				finalCommands = append(finalCommands, databaseCommand)
				finalCommandNames = append(finalCommandNames, databaseCommand.Cmd)
				continue
			}
			if commandAttributes.CommandCanOnlyBeLoadedLater {
				// can't be built in now, can only be loaded later
				//logging.LogInfo("excluding command, can only be loaded", "command", databaseCommand.Cmd)
				deniedCommandNames = append(deniedCommandNames, databaseCommand.Cmd)
				continue
			}
			if len(commandAttributes.FilterCommandAvailabilityByAgentBuildParameters) > 0 {
				includeCommand := true
				// loop through the key-value pairs for the command
				for key, value := range commandAttributes.FilterCommandAvailabilityByAgentBuildParameters {
					// check to see if the key we see in the command is in our build parameters
					if buildParamValue, ok := buildParameters[key]; ok {
						// make sure that the build parameter value matches what the command required
						if value != buildParamValue {
							// if there's a mismatch, don't include the command
							logging.LogInfo("excluded command by build parameter", "value", value, "buildParamValue", buildParamValue)
							includeCommand = false
						}
					}
				}
				if includeCommand && utils.SliceContains(commands, databaseCommand.Cmd) {
					// we aren't filtering out this command and the user specified it, so include it
					finalCommands = append(finalCommands, databaseCommand)
					finalCommandNames = append(finalCommandNames, databaseCommand.Cmd)
				} else if includeCommand && len(commands) == 0 && commandAttributes.CommandIsSuggested {
					// we aren't filtering out this command, but the user didn't specify any and this command is suggested, so include it
					finalCommands = append(finalCommands, databaseCommand)
					finalCommandNames = append(finalCommandNames, databaseCommand.Cmd)
				} else {
					//logging.LogInfo("excluded command", "includeCommand", includeCommand, "command", databaseCommand.Cmd, "len(commands)", len(commands), "suggested", commandAttributes.CommandIsSuggested)
					deniedCommandNames = append(deniedCommandNames, databaseCommand.Cmd)
				}
				continue
			}
			// if the user didn't specify any commands, then just do the required and recommended ones
			if len(commands) == 0 && commandAttributes.CommandIsSuggested {
				finalCommands = append(finalCommands, databaseCommand)
				finalCommandNames = append(finalCommandNames, databaseCommand.Cmd)
				continue
			}
			if utils.SliceContains(commands, databaseCommand.Cmd) {
				finalCommands = append(finalCommands, databaseCommand)
				finalCommandNames = append(finalCommandNames, databaseCommand.Cmd)
				continue
			}
		} else {
			deniedCommandNames = append(deniedCommandNames, databaseCommand.Cmd)
		}
	}
	// now that we have all the commands selected, we need to process for any dependencies that might not be satisfied
	madeMods := true
	// keep looping while we're adjusting the final commands because we might have multiple layers of dependencies to add
	for madeMods {
		madeMods = false
		for _, command := range finalCommands {
			commandAttributes := CommandAttribute{}
			err = mapstructure.Decode(command.Attributes.StructValue(), &commandAttributes)
			if err != nil {
				logging.LogError(err, "Failed to unmarshal command attributes", "command", command)
				continue
			}
			if len(commandAttributes.Dependencies) > 0 {
				for _, dependency := range commandAttributes.Dependencies {
					if !utils.SliceContains(finalCommandNames, dependency) {
						// we're missing the dependency so far, see if we can find it in all the commands
						if utils.SliceContains(deniedCommandNames, dependency) {
							// uh oh, we included a command that depends on a rejected command
							return nil, errors.New(fmt.Sprintf("%s depends on %s, but %s isn't allowed with the currently selected parameters",
								command.Cmd, dependency, dependency))
						}
						// the dependency we have isn't included, but isn't explicitly denied, so just add it
						finalCommandNames = append(finalCommandNames, dependency)
						found := false
						for _, databaseCommand := range databaseCommands {
							if databaseCommand.Cmd == dependency {
								finalCommands = append(finalCommands, databaseCommand)
								found = true
								madeMods = true
								break
							}
						}
						if !found {
							// we have a dependency for a command that doesn't exist
							return nil, errors.New(fmt.Sprintf("%s depends on %s, but there is no %s command",
								command.Cmd, dependency, dependency))
						}
					}
				}
			}
		}
	}

	finalCommandNames = []string{}
	for _, command := range finalCommands {
		payloadCommandInstance := databaseStructs.Payloadcommand{
			PayloadID: databasePayload.ID,
			CommandID: command.ID,
			Version:   command.Version,
		}
		if slices.Contains(finalCommandNames, command.Cmd) {
			continue
		}
		if _, err = database.DB.NamedExec(`INSERT INTO 
				payloadcommand (payload_id, command_id, version)
				VALUES (:payload_id, :command_id, :version)`,
			payloadCommandInstance); err != nil {
			logging.LogError(err, "Failed to create new command parameter instance mapping", "command", command.Cmd)
			continue
		}
		if !command.ScriptOnly {
			finalCommandNames = append(finalCommandNames, command.Cmd)
		}
	}
	logging.LogInfo("commands not included", "commands", deniedCommandNames)
	return finalCommandNames, nil
}
