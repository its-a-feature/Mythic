package rabbitmq

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/its-a-feature/Mythic/eventing"
	"github.com/mitchellh/mapstructure"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/authorization"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/utils"
)

// Build Parameter information for PayloadSyncing and Payload Building
func getSyncToDatabaseValueForChoices(parameterType string, choices []string, dictionaryChoices []ParameterDictionary) (databaseStructs.MythicJSONArray, error) {
	switch parameterType {
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM:
		fallthrough
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE:
		fallthrough
	case BUILD_PARAMETER_TYPE_ARRAY:
		fallthrough
	case BUILD_PARAMETER_TYPE_TYPED_ARRAY:
		fallthrough
	case BUILD_PARAMETER_TYPE_CHOOSE_MULTIPLE:
		return GetMythicJSONArrayFromStruct(choices), nil
	case BUILD_PARAMETER_TYPE_DICTIONARY:
		return GetMythicJSONArrayFromStruct(dictionaryChoices), nil
	case BUILD_PARAMETER_TYPE_STRING:
		fallthrough
	case BUILD_PARAMETER_TYPE_BOOLEAN:
		fallthrough
	case BUILD_PARAMETER_TYPE_NUMBER:
		fallthrough
	case BUILD_PARAMETER_TYPE_FILE:
		fallthrough
	case BUILD_PARAMETER_TYPE_FILE_MULTIPLE:
		fallthrough
	case BUILD_PARAMETER_TYPE_JSON_STRING:
		fallthrough
	case BUILD_PARAMETER_TYPE_DATE:
		return databaseStructs.MythicJSONArray{}, nil
	default:
		logging.LogError(nil, "bad parameter type for converting SyncToDatabaseValueForChoices", "parameter type", parameterType)
		return databaseStructs.MythicJSONArray{}, errors.New("bad type")
	}
}
func getSyncToDatabaseValueForDefaultValue(parameterType string, defaultValue interface{}, choices []string) (string, error) {
	switch parameterType {
	case BUILD_PARAMETER_TYPE_TYPED_ARRAY:
		switch v := defaultValue.(type) {
		case string:
			return v, nil
		case nil:
			if len(choices) > 0 {
				return choices[0], nil
			}
			return "", nil
		case []interface{}:
			if len(v) == 0 {
				return "", nil
			}
			return fmt.Sprintf("%v", v[0]), nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_TYPED_ARRAY: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_STRING", "value", v, "defaultValue", defaultValue)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_JSON_STRING:
		switch v := defaultValue.(type) {
		case string:
			return v, nil
		case nil:
			return "", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_JSON_STRING: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_JSON_STRING", "value", v, "defaultValue", defaultValue)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_STRING:
		switch v := defaultValue.(type) {
		case string:
			return v, nil
		case nil:
			if len(choices) > 0 {
				return choices[0], nil
			}
			return "", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_STRING: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_STRING", "value", v, "defaultValue", defaultValue)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_CHOOSE_MULTIPLE:
		fallthrough
	case BUILD_PARAMETER_TYPE_ARRAY:
		switch v := defaultValue.(type) {
		case []interface{}:
			if defaultBytes, err := json.Marshal(v); err != nil {
				logging.LogError(err, "Failed to marshal default array value", "value", v)
				return "", errors.New("Failed to marshal default array value")
			} else {
				return string(defaultBytes), nil
			}
		case nil:
			return "[]", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_ARRAY: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_ARRAY", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_FILE_MULTIPLE:
		return "[]", nil
	case BUILD_PARAMETER_TYPE_BOOLEAN:
		switch v := defaultValue.(type) {
		case bool:
			if v {
				return "true", nil
			} else {
				return "false", nil
			}
		case string:
			if strings.ToLower(v) == "false" || strings.ToLower(v) == "f" {
				return "false", nil
			} else if strings.ToLower(v) == "true" || strings.ToLower(v) == "t" {
				return "true", nil
			} else {
				tmpErr := errors.New("Boolean value not true or false")
				logging.LogError(tmpErr, "boolean default_value was supplied a string not 'true' or 'false'", "value", v)
				return "", tmpErr
			}
		case nil:
			return "false", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_BOOLEAN: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_BOOLEAN", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_NUMBER:
		switch v := defaultValue.(type) {
		case string:
			return strings.TrimSpace(v), nil
		case int64:
			return fmt.Sprintf("%v", v), nil
		case float64:
			return fmt.Sprintf("%v", int(math.Round(v))), nil
		case int:
			return fmt.Sprintf("%v", v), nil
		case nil:
			return "0", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_NUMBER: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_NUMBER", "type", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_DICTIONARY:
		return "", nil
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM:
		switch v := defaultValue.(type) {
		case string:
			return v, nil
		case nil:
			if len(choices) > 0 {
				return choices[0], nil
			} else {
				return "", nil
			}
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE:
		switch v := defaultValue.(type) {
		case string:
			if len(v) > 0 {
				// if the dev supplied an actual string default value that's not a choice, that's an issue
				if len(choices) == 0 {
					tmpErr := errors.New("parameter type choose one has no choices available")
					logging.LogError(tmpErr, "default value not in choices because choices for *_PARAMETER_TYPE_CHOOSE_ONE is empty")
					return "", tmpErr
				} else if !utils.SliceContains(choices, v) {
					tmpErr := errors.New(fmt.Sprintf("Parameter type choose one has a default value not in the choices: %v, %s", choices, v))
					logging.LogError(tmpErr, "default value for parameter type *_PARAMETER_TYPE_CHOOSE_ONE isn't in choices")
					return "", tmpErr
				} else {
					return v, nil
				}
			}
			// an empty string is fine though
			return "", nil
		case nil:
			if len(choices) > 0 {
				return choices[0], nil
			} else {
				return "", nil
			}
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_CHOOSE_ONE: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_CHOOSE_ONE", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_DATE:
		switch v := defaultValue.(type) {
		case float64:
			return fmt.Sprintf("%v", v), nil
		case int64:
			return fmt.Sprintf("%v", v), nil
		case int:
			return fmt.Sprintf("%v", v), nil
		case nil:
			return "1", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_DATE: %T", v))
			logging.LogError(tmpErr, "bad type of default value for parameter type *_PARAMETER_TYPE_DATE", "value", defaultValue)
			return "", tmpErr
		}
	case COMMAND_PARAMETER_TYPE_CONNECTION_INFO:
		fallthrough
	case COMMAND_PARAMETER_TYPE_LINK_INFO:
		fallthrough
	case COMMAND_PARAMETER_TYPE_CREDENTIAL:
		fallthrough
	case COMMAND_PARAMETER_TYPE_PAYLOAD_LIST:
		fallthrough
	case COMMAND_PARAMETER_TYPE_FILE:
		return "", nil
	default:
		logging.LogError(nil, "unknown parameter type", "type", parameterType)
		return "", errors.New("Unknown parameter type")
	}
}
func GetFinalStringForDatabaseInstanceValueFromUserSuppliedValue(parameterType string, userSuppliedValue interface{}) (string, error) {
	switch parameterType {
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE:
		fallthrough
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM:
		fallthrough
	case BUILD_PARAMETER_TYPE_JSON_STRING:
		fallthrough
	case BUILD_PARAMETER_TYPE_STRING:
		switch v := userSuppliedValue.(type) {
		case string:
			return strings.TrimSpace(v), nil
		case nil:
			return "", nil
		case map[string]interface{}:
			if val, ok := v["value"]; !ok {
				tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_STRING: %T", v))
				logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_STRING", "value", v)
				return "", tmpErr
			} else {
				return strings.TrimSpace(val.(string)), nil
			}
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_STRING: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_STRING", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_CHOOSE_MULTIPLE:
		fallthrough
	case BUILD_PARAMETER_TYPE_FILE_MULTIPLE:
		fallthrough
	case BUILD_PARAMETER_TYPE_ARRAY:
		switch v := userSuppliedValue.(type) {
		case []interface{}:
			if defaultBytes, err := json.Marshal(v); err != nil {
				logging.LogError(err, "Failed to marshal array value", "value", userSuppliedValue)
				return "", errors.New("Failed to marshal array value")
			} else {
				return string(defaultBytes), nil
			}
		case nil:
			return "[]", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_ARRAY: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_ARRAY", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_TYPED_ARRAY:
		switch v := userSuppliedValue.(type) {
		case [][]interface{}:
			if defaultBytes, err := json.Marshal(v); err != nil {
				logging.LogError(err, "Failed to marshal array value", "value", userSuppliedValue)
				return "", errors.New("Failed to marshal array value")
			} else {
				return string(defaultBytes), nil
			}
		case nil:
			return "[]", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_TYPED_ARRAY: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_TYPED_ARRAY", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_BOOLEAN:
		switch v := userSuppliedValue.(type) {
		case bool:
			if v {
				return "true", nil
			} else {
				return "false", nil
			}
		case string:
			if strings.ToLower(v) == "false" || strings.ToLower(v) == "f" {
				return "false", nil
			} else if strings.ToLower(v) == "true" || strings.ToLower(v) == "t" {
				return "true", nil
			} else {
				logging.LogError(nil, "boolean was supplied a string not 'true' or 'false'", "value", userSuppliedValue)
				return "", errors.New("Boolean value not true or false")
			}
		case nil:
			return "false", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_BOOLEAN: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_BOOLEAN", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_NUMBER:
		switch v := userSuppliedValue.(type) {
		case string:
			return strings.TrimSpace(v), nil
		case int64:
			return fmt.Sprintf("%v", v), nil
		case float64:
			return fmt.Sprintf("%v", int(math.Round(v))), nil
		case int:
			return fmt.Sprintf("%v", v), nil
		case nil:
			return "0", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_NUMBER: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_NUMBER", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_DICTIONARY:
		switch v := userSuppliedValue.(type) {
		case map[string]interface{}:
			if defaultBytes, err := json.Marshal(v); err != nil {
				logging.LogError(err, "Failed to marshal dictionary value", "value", userSuppliedValue)
				return "", errors.New("Failed to marshal dictionary value")
			} else {
				return string(defaultBytes), nil
			}
		case string:
			return strings.TrimSpace(v), nil
		case nil:
			return "{}", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_DICTIONARY: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_DICTIONARY", "value", v)
			return "", tmpErr
		}
	case BUILD_PARAMETER_TYPE_DATE:
		switch v := userSuppliedValue.(type) {
		case float64:
			newTime := time.Now().UTC().AddDate(0, 0, int(v)).Format(TIME_FORMAT_STRING_YYYY_MM_DD)
			return newTime, nil
		case string:
			if intVal, err := strconv.Atoi(v); err != nil {
				return strings.TrimSpace(v), nil
			} else {
				newTime := time.Now().UTC().AddDate(0, 0, intVal).Format(TIME_FORMAT_STRING_YYYY_MM_DD)
				return newTime, nil
			}
		case int64:
			newTime := time.Now().UTC().AddDate(0, 0, int(v)).Format(TIME_FORMAT_STRING_YYYY_MM_DD)
			return newTime, nil
		case nil:
			newTime := time.Now().UTC().AddDate(0, 0, 1).Format(TIME_FORMAT_STRING_YYYY_MM_DD)
			return newTime, nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_DATE: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_DATE", "value", v)
			return "", tmpErr
		}
	case COMMAND_PARAMETER_TYPE_FILE:
		switch v := userSuppliedValue.(type) {
		case string:
			return strings.TrimSpace(v), nil
		case nil:
			return "", nil
		default:
			tmpErr := errors.New(fmt.Sprintf("bad type for *_PARAMETER_TYPE_STRING: %T", v))
			logging.LogError(tmpErr, "bad type of value for parameter type *_PARAMETER_TYPE_STRING", "value", v)
			return "", tmpErr
		}
	case COMMAND_PARAMETER_TYPE_CONNECTION_INFO:
		fallthrough
	case COMMAND_PARAMETER_TYPE_LINK_INFO:
		fallthrough
	case COMMAND_PARAMETER_TYPE_CREDENTIAL:
		fallthrough
	case COMMAND_PARAMETER_TYPE_PAYLOAD_LIST:
		return "", nil
	default:
		logging.LogError(nil, "unknown parameter type", "type", parameterType)
		return "", errors.New("Unknown parameter type")
	}
}
func GetMythicJSONTextFromStruct(input interface{}) databaseStructs.MythicJSONText {
	newType := databaseStructs.MythicJSONText{}
	if err := newType.Scan(input); err != nil {
		logging.LogError(err, "Failed to marshal struct into databaseStructs.MythicJSONText")
	}
	return newType
}
func GetMythicJSONArrayFromStruct(input interface{}) databaseStructs.MythicJSONArray {
	newType := databaseStructs.MythicJSONArray{}
	if err := newType.Scan(input); err != nil {
		logging.LogError(err, "Failed to marshal struct into databaseStructs.MythicJSONArray")
	}
	return newType
}
func getFinalStringForDatabaseInstanceValueFromDefaultDatabaseString(parameterType string, defaultValue string, choices []interface{}, randomize bool, formatString string) (string, error) {
	if randomize {
		random, err := utils.Generate(formatString, 10)
		if err != nil {
			logging.LogError(err, "Failed to generate new randomized string", "randomizer", formatString)
			return "", err
		}
		return random, nil
	}
	switch parameterType {
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM:
		fallthrough
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE:
		if defaultValue == "" {
			stringChoices := make([]string, len(choices))
			for i, c := range choices {
				switch v := c.(type) {
				case string:
					stringChoices[i] = v
				default:
					logging.LogError(nil, "Got a non-string choice when tring to getFinalStringForDatabaseInstanceValueFromDefaultDatabaseString")
					return "", errors.New("Got non-string choice")
				}
			}
			if utils.SliceContains(stringChoices, defaultValue) {
				return defaultValue, nil
			}
			if len(stringChoices) > 0 {
				return stringChoices[0], nil
			}
			logging.LogError(nil, "Trying to get default value for ChooseOne for instance creation, but no choices and no value supplied")
			return defaultValue, nil
		}
		return strings.TrimSpace(defaultValue), nil
	case BUILD_PARAMETER_TYPE_FILE:
		fallthrough
	case BUILD_PARAMETER_TYPE_JSON_STRING:
		fallthrough
	case BUILD_PARAMETER_TYPE_STRING:
		return strings.TrimSpace(defaultValue), nil
	case BUILD_PARAMETER_TYPE_CHOOSE_MULTIPLE:
		// default value synced to database should be a json string
		fallthrough
	case BUILD_PARAMETER_TYPE_ARRAY:
		// default value synced to database should be a json string
		return strings.TrimSpace(defaultValue), nil
	case BUILD_PARAMETER_TYPE_TYPED_ARRAY:
		return "[]", nil
	case BUILD_PARAMETER_TYPE_BOOLEAN:
		return strings.TrimSpace(defaultValue), nil
	case BUILD_PARAMETER_TYPE_NUMBER:
		return strings.TrimSpace(defaultValue), nil
	case BUILD_PARAMETER_TYPE_DICTIONARY:
		// need to generate the base dictionary from the dictionary array choices and create a string
		//logging.LogInfo("default dictionary choices", "default_value", defaultValue, "choices", choices)
		var dictionaryChoices []ParameterDictionary
		if defaultValue == "" {
			// use choices
			err := mapstructure.Decode(choices, &dictionaryChoices)
			if err != nil {
				logging.LogError(err, "Failed to decode mapstructure of base dictionary choices")
				return "", err
			}
		} else {
			err := json.Unmarshal([]byte(defaultValue), &dictionaryChoices)
			if err != nil {
				logging.LogError(err, "Failed to unmarshal dictionary choices")
				return "", err
			}
		}
		dictionary := make(map[string]interface{})
		for _, opt := range dictionaryChoices {
			if opt.DefaultShow {
				dictionary[opt.Name] = opt.DefaultValue
			}
		}
		dictionaryBytes, err := json.Marshal(dictionary)
		if err != nil {
			logging.LogError(err, "Failed to convert default dictionary to string")
			return "", err
		}
		return string(dictionaryBytes), nil

	case BUILD_PARAMETER_TYPE_DATE:
		// date number is stored as the default value, so convert to new string
		number, err := strconv.Atoi(defaultValue)
		if err != nil {
			logging.LogError(err, "Failed to get default value for date")
			return "", err
		}
		newTime := time.Now().UTC().AddDate(0, 0, number).Format(TIME_FORMAT_STRING_YYYY_MM_DD)
		return newTime, nil
	default:
		logging.LogError(nil, "unknown parameter type", "type", parameterType)
		return "", errors.New("Unknown parameter type")
	}
}
func GetInterfaceValueForContainer(parameterType string, finalString string, encKey *[]byte, decKey *[]byte, cryptoType bool) (interface{}, error) {
	switch parameterType {
	case BUILD_PARAMETER_TYPE_CHOOSE_ONE:
		if cryptoType {
			return map[string]interface{}{
				"value":   strings.TrimSpace(finalString),
				"enc_key": encKey,
				"dec_key": decKey,
			}, nil
		}
		return strings.TrimSpace(finalString), nil

	case BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM:
		fallthrough
	case BUILD_PARAMETER_TYPE_JSON_STRING:
		fallthrough
	case BUILD_PARAMETER_TYPE_STRING:
		return strings.TrimSpace(finalString), nil
	case BUILD_PARAMETER_TYPE_CHOOSE_MULTIPLE:
		fallthrough
	case BUILD_PARAMETER_TYPE_FILE_MULTIPLE:
		fallthrough
	case BUILD_PARAMETER_TYPE_ARRAY:
		var arrayValues []interface{}
		err := json.Unmarshal([]byte(finalString), &arrayValues)
		if err != nil {
			logging.LogError(err, "Failed to convert final string back to array for container")
			return "[]", err
		}
		return arrayValues, nil

	case BUILD_PARAMETER_TYPE_TYPED_ARRAY:
		var arrayValues [][]interface{}
		err := json.Unmarshal([]byte(finalString), &arrayValues)
		if err != nil {
			logging.LogError(err, "Failed to convert final string back to an array of tuples for container")
			return "[]", err
		}
		return arrayValues, nil

	case BUILD_PARAMETER_TYPE_BOOLEAN:
		if strings.ToLower(finalString) == "false" || strings.ToLower(finalString) == "f" {
			return false, nil
		} else if strings.ToLower(finalString) == "true" || strings.ToLower(finalString) == "t" {
			return true, nil
		} else {
			logging.LogError(nil, "Failed to convert boolean string to boolean", "value", finalString)
			return false, errors.New("bad boolean value")
		}
	case BUILD_PARAMETER_TYPE_NUMBER:
		value, err := strconv.Atoi(finalString)
		if err != nil {
			logging.LogError(err, "Failed to convert number string back to int")
			return 0, err
		}
		return value, nil

	case BUILD_PARAMETER_TYPE_DICTIONARY:
		// need to generate the base dictionary from the dictionary array choices and create a string
		var dictionary map[string]interface{}
		err := json.Unmarshal([]byte(finalString), &dictionary)
		if err != nil {
			logging.LogError(err, "Failed to convert dictionary string to map")
			return "", err
		}
		return dictionary, nil

	case BUILD_PARAMETER_TYPE_DATE:
		return strings.TrimSpace(finalString), nil
	case BUILD_PARAMETER_TYPE_FILE:
		return strings.TrimSpace(finalString), nil
	default:
		logging.LogError(nil, "unknown parameter type", "type", parameterType)
		return "", errors.New("Unknown parameter type")
	}
}

// Payload information for exporting, rebuilding
func GetPayloadC2ProfileInformation(payload databaseStructs.Payload) *[]PayloadConfigurationC2Profile {
	c2profileParameterInstances := []databaseStructs.C2profileparametersinstance{}
	if err := database.DB.Select(&c2profileParameterInstances, `SELECT 
	c2profile.name "c2profile.name",
	c2profile.id "c2profile.id",
	c2profile.is_p2p "c2profile.is_p2p",
	value, enc_key, dec_key,
	c2profileparameters.crypto_type "c2profileparameters.crypto_type", 
	c2profileparameters.parameter_type "c2profileparameters.parameter_type",
	c2profileparameters.name "c2profileparameters.name"
	FROM c2profileparametersinstance 
	JOIN c2profileparameters ON c2profileparametersinstance.c2_profile_parameters_id = c2profileparameters.id 
	JOIN c2profile ON c2profileparametersinstance.c2_profile_id = c2profile.id
	WHERE payload_id=$1`, payload.ID); err != nil {
		logging.LogError(err, "Failed to fetch c2 profile parameters from database for payload", "payload_id", payload.ID)
		return nil
	}
	parametersMap := make(map[string][]databaseStructs.C2profileparametersinstance)
	for _, parameter := range c2profileParameterInstances {
		if _, ok := parametersMap[parameter.C2Profile.Name]; ok {
			// we've already seen parameter.C2Profile.Name before, add to the array
			parametersMap[parameter.C2Profile.Name] = append(parametersMap[parameter.C2Profile.Name], parameter)
		} else {
			// we haven't seen parameter.C2Profile.Name before, create the array
			parametersMap[parameter.C2Profile.Name] = []databaseStructs.C2profileparametersinstance{parameter}
		}
	}
	finalC2Profiles := []PayloadConfigurationC2Profile{}
	for c2ProfileName, c2ProfileGroup := range parametersMap {
		isP2P := false
		parametersValueDictionary := make(map[string]interface{})
		for _, parameter := range c2ProfileGroup {
			if parameter.C2Profile.IsP2p {
				isP2P = true
			}
			if interfaceParam, err := GetInterfaceValueForContainer(
				parameter.C2ProfileParameter.ParameterType,
				parameter.Value,
				parameter.EncKey,
				parameter.DecKey,
				parameter.C2ProfileParameter.IsCryptoType); err != nil {
				logging.LogError(err, "Failed to get c2 profile parameter instance interface")
				parametersValueDictionary[parameter.C2ProfileParameter.Name] = parameter.Value
			} else {
				parametersValueDictionary[parameter.C2ProfileParameter.Name] = interfaceParam
			}
		}
		finalC2Profiles = append(finalC2Profiles, PayloadConfigurationC2Profile{
			Name:       c2ProfileName,
			Parameters: parametersValueDictionary,
			IsP2P:      isP2P,
		})
	}
	return &finalC2Profiles
}
func GetCallbackC2ProfileInformation(callback databaseStructs.Callback) *[]PayloadConfigurationC2Profile {
	c2profileParameterInstances := []databaseStructs.C2profileparametersinstance{}
	if err := database.DB.Select(&c2profileParameterInstances, `SELECT 
	c2profile.name "c2profile.name",
	c2profile.id "c2profile.id",
	c2profile.is_p2p "c2profile.is_p2p",
	value, enc_key, dec_key,
	c2profileparameters.crypto_type "c2profileparameters.crypto_type", 
	c2profileparameters.parameter_type "c2profileparameters.parameter_type",
	c2profileparameters.name "c2profileparameters.name"
	FROM c2profileparametersinstance 
	JOIN c2profileparameters ON c2profileparametersinstance.c2_profile_parameters_id = c2profileparameters.id 
	JOIN c2profile ON c2profileparametersinstance.c2_profile_id = c2profile.id
	WHERE callback_id=$1`, callback.ID); err != nil {
		logging.LogError(err, "Failed to fetch c2 profile parameters from database for callback", "callback_id", callback.ID)
		return nil
	}
	parametersMap := make(map[string][]databaseStructs.C2profileparametersinstance)
	for _, parameter := range c2profileParameterInstances {
		if _, ok := parametersMap[parameter.C2Profile.Name]; ok {
			// we've already seen parameter.C2Profile.Name before, add to the array
			parametersMap[parameter.C2Profile.Name] = append(parametersMap[parameter.C2Profile.Name], parameter)
		} else {
			// we haven't seen parameter.C2Profile.Name before, create the array
			parametersMap[parameter.C2Profile.Name] = []databaseStructs.C2profileparametersinstance{parameter}
		}
	}
	finalC2Profiles := []PayloadConfigurationC2Profile{}
	for c2ProfileName, c2ProfileGroup := range parametersMap {
		parametersValueDictionary := make(map[string]interface{})
		isP2P := false
		for _, parameter := range c2ProfileGroup {
			if parameter.C2Profile.IsP2p {
				isP2P = true
			}
			if interfaceParam, err := GetInterfaceValueForContainer(
				parameter.C2ProfileParameter.ParameterType,
				parameter.Value,
				parameter.EncKey,
				parameter.DecKey,
				parameter.C2ProfileParameter.IsCryptoType); err != nil {
				logging.LogError(err, "Failed to get c2 profile parameter instance interface")
				parametersValueDictionary[parameter.C2ProfileParameter.Name] = parameter.Value
			} else {
				parametersValueDictionary[parameter.C2ProfileParameter.Name] = interfaceParam
			}
		}
		finalC2Profiles = append(finalC2Profiles, PayloadConfigurationC2Profile{
			Name:       c2ProfileName,
			Parameters: parametersValueDictionary,
			IsP2P:      isP2P,
		})
	}
	return &finalC2Profiles
}

func GetBuildParameterInformation(payloadID int) *[]PayloadConfigurationBuildParameter {
	buildParameters := []databaseStructs.Buildparameterinstance{}
	if err := database.DB.Select(&buildParameters, `SELECT
	buildparameterinstance.value,
	buildparameterinstance.enc_key,
	buildparameterinstance.dec_key,
	buildparameter.name "buildparameter.name",
	buildparameter.parameter_type "buildparameter.parameter_type",
	buildparameter.crypto_type "buildparameter.crypto_type"
	FROM
	buildparameterinstance
	JOIN buildparameter ON buildparameterinstance.build_parameter_id = buildparameter.id
	WHERE
	buildparameterinstance.payload_id=$1
	`, payloadID); err != nil {
		logging.LogError(err, "Failed to get build parameters for payload")
		return nil
	} else {
		buildValues := make([]PayloadConfigurationBuildParameter, len(buildParameters))
		for index, parameter := range buildParameters {
			buildValues[index].Name = parameter.BuildParameter.Name
			if interfaceParam, err := GetInterfaceValueForContainer(
				parameter.BuildParameter.ParameterType,
				parameter.Value,
				parameter.EncKey,
				parameter.DecKey,
				parameter.BuildParameter.IsCryptoType); err != nil {
				logging.LogError(err, "Failed to get c2 profile parameter instance interface")
				buildValues[index].Value = parameter.Value
			} else {
				buildValues[index].Value = interfaceParam
			}
		}
		return &buildValues
	}
}

func GetPayloadCommandInformation(payload databaseStructs.Payload) []string {
	commands := []databaseStructs.Payloadcommand{}
	if err := database.DB.Select(&commands, `SELECT 
	command.cmd "command.cmd" 
	FROM payloadcommand 
	JOIN command ON payloadcommand.command_id = command.id
	WHERE payloadcommand.payload_id=$1 ORDER BY command.cmd`, payload.ID); err != nil {
		logging.LogError(err, "Failed to fetch commands for payload")
		return []string{}
	} else {
		commandStrings := make([]string, len(commands))
		for index, command := range commands {
			commandStrings[index] = command.Command.Cmd
		}
		return commandStrings
	}
}
func GetCallbackCommandInformation(callback databaseStructs.Callback) []string {
	commands := []databaseStructs.Loadedcommands{}
	if err := database.DB.Select(&commands, `SELECT 
	command.cmd "command.cmd" 
	FROM loadedcommands 
	JOIN command ON loadedcommands.command_id = command.id
	WHERE loadedcommands.callback_id=$1 ORDER BY command.cmd`, callback.ID); err != nil {
		logging.LogError(err, "Failed to fetch commands for payload")
		return []string{}
	} else {
		commandStrings := make([]string, len(commands))
		for index, command := range commands {
			commandStrings[index] = command.Command.Cmd
		}
		return commandStrings
	}
}

var completionMutex sync.Mutex

// A task's agent work can be completed while its container handlers are still running.
const pendingTaskCompletionFunctions = `(completed=false
    OR (completed_callback_function != '' AND completed_callback_function_completed=false)
    OR (subtask_callback_function != '' AND subtask_callback_function_completed=false))`

const pendingTaskCompletionHandlers = `(` + pendingTaskCompletionFunctions + `
    OR (subtask_group_name != '' AND group_callback_function != '' AND group_callback_function_completed=false))`

func taskHasPendingCompletionChildren(taskID int) (bool, error) {
	var pending bool
	err := database.DB.Get(&pending, `SELECT EXISTS (
        SELECT 1 FROM task WHERE parent_task_id=$1 AND `+pendingTaskCompletionHandlers+`)`, taskID)
	return pending, err
}

func taskCompletionMessage(stage, function string, taskDisplayID int, group, message string) string {
	if group != "" {
		group = "; group " + group
	}
	return fmt.Sprintf("\n[Mythic %s completion: %s; task %d%s] %s\n", stage, function, taskDisplayID, group, message)
}

func appendTaskCompletionOutput(taskID int, stdout, stderr string) {
	if _, err := database.DB.Exec(`UPDATE task SET stdout=stdout || $2, stderr=stderr || $3 WHERE id=$1`,
		taskID, stdout, stderr); err != nil {
		logging.LogError(err, "Failed to append task completion output", "task_id", taskID)
	}
}

// In-memory authorization does not survive restart. Leave unfinished attempts
// claimed for explicit retry, and record the interruption without changing status.
func markInterruptedTaskCompletionHandlers() {
	_, err := database.DB.Exec(`UPDATE task SET stderr=stderr || format(
        E'\n[Mythic %s completion: %s; task %s] incomplete after server restart; retry the handler.\n',
        CASE WHEN completed_callback_function_started AND NOT completed_callback_function_completed THEN 'task'
             WHEN subtask_callback_function_started AND NOT subtask_callback_function_completed THEN 'subtask' ELSE 'group' END,
        CASE WHEN completed_callback_function_started AND NOT completed_callback_function_completed THEN completed_callback_function
             WHEN subtask_callback_function_started AND NOT subtask_callback_function_completed THEN subtask_callback_function
             ELSE group_callback_function || ' (group ' || subtask_group_name || ')' END, id)
        WHERE completed=true AND (
            (completed_callback_function_started AND NOT completed_callback_function_completed)
            OR (subtask_callback_function_started AND NOT subtask_callback_function_completed)
            OR (group_callback_function_started AND NOT group_callback_function_completed))`)
	if err != nil {
		logging.LogError(err, "Failed to record interrupted task completion handlers")
	}
}

func updateStdOutWithTaskCompletionFunctionStart(taskID int, taskDisplayID int, startedColumn string, completedColumn string, functionColumn string, stage string) bool {
	query := fmt.Sprintf(`UPDATE task
		SET %s=true, stdout=stdout || $2 || %s || $3
		WHERE id=$1
		AND completed=true
		AND %s != ''
		AND %s=false
		AND %s=false`, startedColumn, functionColumn, functionColumn, startedColumn, completedColumn)
	result, err := database.DB.Exec(query,
		taskID,
		fmt.Sprintf("\n[Mythic %s completion: ", stage),
		fmt.Sprintf("; task %d] started\n", taskDisplayID))
	if err != nil {
		logging.LogError(err, "Failed to claim task completion function start", "task_id", taskID, "started_column", startedColumn)
		return false
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		logging.LogError(err, "Failed to check task completion function claim result", "task_id", taskID, "started_column", startedColumn)
		return false
	}
	return rowsAffected == 1
}

func claimGroupCompletionFunctionStart(parentTaskID int64, groupName string, groupCallbackFunction string) bool {
	result, err := database.DB.Exec(`UPDATE task
		SET group_callback_function_started=true,
            stdout=stdout || format(E'\n[Mythic group completion: %s; task %s; group %s] started\n',
                group_callback_function, id, subtask_group_name)
		WHERE parent_task_id=$1
		AND subtask_group_name=$2
		AND group_callback_function=$3
		AND group_callback_function != ''
		AND completed=true
		AND group_callback_function_started=false
		AND group_callback_function_completed=false
		AND NOT EXISTS (
			SELECT 1 FROM task existing_group_task
			WHERE existing_group_task.parent_task_id=$1
			AND existing_group_task.subtask_group_name=$2
			AND existing_group_task.group_callback_function=$3
			AND (`+pendingTaskCompletionFunctions+`
				OR existing_group_task.group_callback_function_started=true
				OR existing_group_task.group_callback_function_completed=true)
		)`, parentTaskID, groupName, groupCallbackFunction)
	if err != nil {
		logging.LogError(err, "Failed to claim group completion function start", "parent_task_id", parentTaskID, "group_name", groupName)
		return false
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		logging.LogError(err, "Failed to check group completion function claim result", "parent_task_id", parentTaskID, "group_name", groupName)
		return false
	}
	return rowsAffected > 0
}

func ReissueTaskHandler(taskID int, authContext RabbitMQAuthContext) error {
	completionMutex.Lock()
	defer completionMutex.Unlock()
	task := databaseStructs.Task{}
	err := database.DB.Get(&task, `SELECT
		id, operation_id, status, completed, parent_task_id,
		subtask_callback_function, subtask_callback_function_completed, subtask_callback_function_started,
		group_callback_function, group_callback_function_completed, group_callback_function_started,
		completed_callback_function, completed_callback_function_completed, completed_callback_function_started,
		subtask_group_name
		FROM task
		WHERE id=$1 AND operation_id=$2`, taskID, authContext.OperationID)
	if err != nil {
		logging.LogError(err, "Failed to find task for completion handler retry", "task_id", taskID)
		return errors.New("failed to find task in current operation")
	}
	// Retry unfinished attempts before offering to rerun a successful handler,
	// including when a successful parent handler has an unfinished child.
	for _, onlyUnfinished := range []bool{true, false} {
		retryTaskID, retryErr := resetTaskCompletionHandlerForRetry(task, onlyUnfinished)
		if retryErr != nil {
			retryTaskID, retryErr = resetChildTaskCompletionHandlerForRetry(task, onlyUnfinished)
		}
		if retryErr == nil {
			go CheckAndProcessTaskCompletionHandlers(retryTaskID, authContext)
			return nil
		}
		err = retryErr
	}
	return err
}

func resetTaskCompletionHandlerForRetry(task databaseStructs.Task, onlyUnfinished bool) (int, error) {
	if !task.Completed {
		return 0, errors.New("task is not completed")
	}
	if task.CompletedCallbackFunction != "" && task.CompletedCallbackFunctionStarted && !task.CompletedCallbackFunctionCompleted {
		return resetCompletedCompletionHandlerForRetry(task)
	}
	if task.SubtaskCallbackFunction != "" && task.SubtaskCallbackFunctionStarted && !task.SubtaskCallbackFunctionCompleted {
		return resetSubtaskCompletionHandlerForRetry(task)
	}
	if task.SubtaskGroupName != "" && task.GroupCallbackFunction != "" && task.GroupCallbackFunctionStarted &&
		(!onlyUnfinished || !task.GroupCallbackFunctionCompleted) {
		return resetGroupCompletionHandlerForRetry(task)
	}
	if !onlyUnfinished {
		if task.SubtaskCallbackFunction != "" && task.SubtaskCallbackFunctionStarted {
			return resetSubtaskCompletionHandlerForRetry(task)
		}
		if task.CompletedCallbackFunction != "" && task.CompletedCallbackFunctionStarted {
			return resetCompletedCompletionHandlerForRetry(task)
		}
	}
	return 0, errors.New("task does not have a retryable completion handler")
}

func resetCompletedCompletionHandlerForRetry(task databaseStructs.Task) (int, error) {
	if _, err := database.DB.Exec(`UPDATE task SET
		completed_callback_function_started=false,
		completed_callback_function_completed=false WHERE id=$1`, task.ID); err != nil {
		logging.LogError(err, "Failed to reset task completion function for retry", "task_id", task.ID)
		return 0, err
	}
	return task.ID, nil
}

func resetSubtaskCompletionHandlerForRetry(task databaseStructs.Task) (int, error) {
	if _, err := database.DB.Exec(`UPDATE task SET
		subtask_callback_function_started=false,
		subtask_callback_function_completed=false WHERE id=$1`, task.ID); err != nil {
		logging.LogError(err, "Failed to reset subtask completion handler for retry", "task_id", task.ID)
		return 0, err
	}
	return task.ID, nil
}

func resetGroupCompletionHandlerForRetry(task databaseStructs.Task) (int, error) {
	if !task.ParentTaskID.Valid {
		return 0, errors.New("group completion handler retry requires a parent task")
	}
	if _, err := database.DB.Exec(`UPDATE task SET
		group_callback_function_started=false,
		group_callback_function_completed=false
		WHERE parent_task_id=$1 AND subtask_group_name=$2 AND group_callback_function=$3`,
		task.ParentTaskID.Int64, task.SubtaskGroupName, task.GroupCallbackFunction); err != nil {
		logging.LogError(err, "Failed to reset group completion handler for retry", "task_id", task.ID)
		return 0, err
	}
	return task.ID, nil
}

func resetChildTaskCompletionHandlerForRetry(parentTask databaseStructs.Task, onlyUnfinished bool) (int, error) {
	childTask := databaseStructs.Task{}
	err := database.DB.Get(&childTask, `SELECT
		id, completed, parent_task_id,
		subtask_callback_function, subtask_callback_function_completed, subtask_callback_function_started,
		group_callback_function, group_callback_function_completed, group_callback_function_started,
		completed_callback_function, completed_callback_function_completed, completed_callback_function_started,
		subtask_group_name
		FROM task WHERE parent_task_id=$1 AND operation_id=$2 AND completed=true
        AND (completed_callback_function_started OR subtask_callback_function_started OR group_callback_function_started)
        AND ($3=false OR (completed_callback_function_started AND NOT completed_callback_function_completed)
            OR (subtask_callback_function_started AND NOT subtask_callback_function_completed)
            OR (group_callback_function_started AND NOT group_callback_function_completed))
        ORDER BY ((completed_callback_function_started AND NOT completed_callback_function_completed)
            OR (subtask_callback_function_started AND NOT subtask_callback_function_completed)
            OR (group_callback_function_started AND NOT group_callback_function_completed)) DESC, id DESC
		LIMIT 1`, parentTask.ID, parentTask.OperationID, onlyUnfinished)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			logging.LogError(err, "Failed to find child completion handler for retry", "parent_task_id", parentTask.ID)
		}
		return 0, errors.New("failed to find child completion handler for retry")
	}
	return resetTaskCompletionHandlerForRetry(childTask, onlyUnfinished)
}

// Helper functions for getting information for sending Task data to a container
func CheckAndProcessTaskCompletionHandlers(taskId int, authContext RabbitMQAuthContext) {
	// check if this task has a completion function
	logging.LogDebug("starting task completion handler processing, waiting for lock")
	completionMutex.Lock()
	logging.LogDebug("starting task completion handler processing with lock")
	defer func() {
		completionMutex.Unlock()
		logging.LogDebug("exiting task completion handler processing and releasing lock")
	}()
	checkAndProcessTaskCompletionHandlers(taskId, authContext)
}

// The caller holds completionMutex, including when continuing a parent's chain.
func checkAndProcessTaskCompletionHandlers(taskId int, authContext RabbitMQAuthContext) {
	// Completion processing must retain the caller's operation and scope ceiling.
	// An empty context must never turn into interactive/full authority.
	grants := authContext.ScopeSet()
	if authContext.OperationID == 0 || (!grants[authorization.SCOPE_ALL] && !grants[authorization.SCOPE_TASK_WRITE]) {
		logging.LogError(nil, "Missing operation or task.write authority for task completion handlers", "task_id", taskId)
		return
	}
	task := databaseStructs.Task{}
	parentTask := databaseStructs.Task{}
	err := database.DB.Get(&task, `SELECT
		parent_task_id, completed, operation_id,
		subtask_callback_function, subtask_callback_function_completed,
		subtask_callback_function_started,
		group_callback_function, group_callback_function_completed, completed_callback_function,
		group_callback_function_started,
		completed_callback_function_completed, completed_callback_function_started,
		subtask_group_name, id, status, display_id
		FROM task WHERE id=$1 AND operation_id=$2`, taskId, authContext.OperationID)
	if err != nil {
		logging.LogError(err, "Failed to check for completion functions for task")
		return
	}
	if !task.Completed {
		return
	}
	pendingChildren, err := taskHasPendingCompletionChildren(task.ID)
	if err != nil {
		logging.LogError(err, "Failed to check child completion handlers")
		return
	}
	if pendingChildren {
		return
	}
	if task.ParentTaskID.Valid {
		err = database.DB.Get(&parentTask, `SELECT
			task.id, task.status, task.completed, task.eventstepinstance_id, task.operator_id, task.operation_id,
			task.display_id,
			COALESCE(c.script_only, false) "command.script_only"
			FROM task
			LEFT JOIN command c ON task.command_id = c.id
			WHERE task.id=$1 AND task.operation_id=$2`, task.ParentTaskID.Int64, authContext.OperationID)
		if err != nil {
			logging.LogError(err, "Failed to get parent task information")
			return
		}
	}
	// now we have info for both the current task that finished something and the parent task (if there is one)
	if task.CompletedCallbackFunction != "" && !task.CompletedCallbackFunctionCompleted {
		// indicate that we're starting a task completion function in the stdout of the task
		if !updateStdOutWithTaskCompletionFunctionStart(task.ID,
			task.DisplayID,
			"completed_callback_function_started",
			"completed_callback_function_completed",
			"completed_callback_function",
			"task") {
			return
		}
		// this task has a completion function set, and it hasn't been executed, so run it
		// ex in create_tasking: completionFunctionName := "shellCompleted"
		//	response.CompletionFunctionName = &completionFunctionName
		// this function is executed for the TASK
		taskMessage := PTTaskCompletionFunctionMessage{
			TaskData:               GetTaskConfigurationForContainer(task.ID),
			CompletionFunctionName: task.CompletedCallbackFunction,
		}
		err = RabbitMQConnection.SendPtTaskCompletionFunction(taskMessage, authContext)
		if err != nil {
			logging.LogError(err, "Failed to send task completion function message to container")
			appendTaskCompletionOutput(task.ID,
				"",
				taskCompletionMessage("task",
					task.CompletedCallbackFunction,
					task.DisplayID,
					"",
					"dispatch failed: "+err.Error()+"; retry the handler."))
			expireAPITokensForTask(task.ID)
		}
		return
	}
	if task.SubtaskCallbackFunction != "" && !task.SubtaskCallbackFunctionCompleted {
		if !task.ParentTaskID.Valid {
			logging.LogError(nil, "Task has subtask callback function but no parent task", "task_id", task.ID)
			return
		}
		if !updateStdOutWithTaskCompletionFunctionStart(task.ID,
			task.DisplayID,
			"subtask_callback_function_started",
			"subtask_callback_function_completed",
			"subtask_callback_function",
			"subtask") {
			return
		}
		appendTaskCompletionOutput(parentTask.ID,
			taskCompletionMessage("subtask",
				task.SubtaskCallbackFunction,
				task.DisplayID,
				"",
				"started"),
			"")
		// this task has a subtask callback function, and that subtask function hasn't completed successfully
		// ex in create_tasking:
		//	completionFunctionName := "pwdCompleted"
		//	if responseCreate, err := mythicrpc.SendMythicRPCTaskCreateSubtask(mythicrpc.MythicRPCTaskCreateSubtaskMessage{
		//		TaskID:      taskData.Task.ID,
		//		CommandName: "pwd",
		//		SubtaskCallbackFunction: &completionFunctionName,
		//	});
		// this function is executed for the PARENT_TASK
		subtaskData := GetTaskConfigurationForContainer(task.ID)
		taskMessage := PTTaskCompletionFunctionMessage{
			TaskData:               GetTaskConfigurationForContainer(int(task.ParentTaskID.Int64)),
			SubtaskData:            &subtaskData,
			CompletionFunctionName: task.SubtaskCallbackFunction,
		}
		err = RabbitMQConnection.SendPtTaskCompletionFunction(taskMessage, authContext)
		if err != nil {
			logging.LogError(err, "Failed to send task completion function message to container")
			message := taskCompletionMessage("subtask",
				task.SubtaskCallbackFunction,
				task.DisplayID,
				"",
				"dispatch failed: "+err.Error()+"; retry the handler.")
			appendTaskCompletionOutput(task.ID, "", message)
			appendTaskCompletionOutput(parentTask.ID, "", message)
			expireAPITokensForTask(task.ID)
		}
		return
	}
	if task.SubtaskGroupName != "" && task.GroupCallbackFunction != "" && !task.GroupCallbackFunctionCompleted {
		if !task.ParentTaskID.Valid {
			logging.LogError(nil, "Task has group callback function but no parent task", "task_id", task.ID)
			return
		}
		// we have a subtask group name, we have a group callback function defined, and that group callback function is done
		// need to check if we're the last one in the group to finish - if so, we need to call the function, if not do nothing
		// this function is executed for the PARENT_TASK
		// only call this function to get executed if all within the group are done
		logging.LogInfo("sending SendPtTaskCompletionFunction to container", "taskId", task.ParentTaskID.Int64, "subtaskid", task.ID)
		groupTasks := []databaseStructs.Task{}
		err = database.DB.Select(&groupTasks, `SELECT id 
			FROM task 
			WHERE parent_task_id=$1 AND subtask_group_name=$2 AND `+pendingTaskCompletionFunctions,
			task.ParentTaskID.Int64, task.SubtaskGroupName)
		if err != nil {
			logging.LogError(err, "Failed to fetch other group tasks")
			return
		}
		if len(groupTasks) == 0 {
			if !claimGroupCompletionFunctionStart(task.ParentTaskID.Int64, task.SubtaskGroupName, task.GroupCallbackFunction) {
				return
			}
			appendTaskCompletionOutput(parentTask.ID,
				taskCompletionMessage("group",
					task.GroupCallbackFunction,
					task.DisplayID,
					task.SubtaskGroupName,
					"started"),
				"")
			subtaskData := GetTaskConfigurationForContainer(task.ID)
			taskMessage := PTTaskCompletionFunctionMessage{
				TaskData:               GetTaskConfigurationForContainer(int(task.ParentTaskID.Int64)),
				SubtaskData:            &subtaskData,
				CompletionFunctionName: task.GroupCallbackFunction,
				SubtaskGroup:           &task.SubtaskGroupName,
			}
			logging.LogInfo("subtask completed, parent task completion function going to run", "taskId", task.ParentTaskID.Int64, "subtaskid", task.ID)
			err = RabbitMQConnection.SendPtTaskCompletionFunction(taskMessage, authContext)
			if err != nil {
				logging.LogError(err, "Failed to send task completion function message to container")
				message := taskCompletionMessage("group",
					task.GroupCallbackFunction,
					task.DisplayID,
					task.SubtaskGroupName,
					"dispatch failed: "+err.Error()+"; retry the handler.")
				var groupTaskIDs []int
				err = database.DB.Select(&groupTaskIDs, `UPDATE task SET stderr=stderr || $4
                    WHERE parent_task_id=$1 AND subtask_group_name=$2 AND group_callback_function=$3 RETURNING id`,
					task.ParentTaskID.Int64, task.SubtaskGroupName, task.GroupCallbackFunction, message)
				if err != nil {
					logging.LogError(err, "Failed to record group completion dispatch failure")
				}
				appendTaskCompletionOutput(parentTask.ID, "", message)
				for _, taskID := range groupTaskIDs {
					expireAPITokensForTask(taskID)
				}
			}
		}
		return
	}
	// Keep task-scoped authority alive until its completion handlers finish too.
	expireAPITokensForTask(taskId)
	if !task.ParentTaskID.Valid {
		return
	}
	pendingChildren, err = taskHasPendingCompletionChildren(parentTask.ID)
	if err != nil {
		logging.LogError(err, "Failed to check parent task's child completion handlers")
		return
	}
	if pendingChildren {
		return
	}
	if !parentTask.Completed {
		if parentTask.Status != PT_TASK_FUNCTION_STATUS_DELEGATING {
			return
		}
		if !parentTask.Command.ScriptOnly {
			_, err = database.DB.Exec(`UPDATE task SET status=$1 WHERE id=$2`,
				PT_TASK_FUNCTION_STATUS_SUBMITTED, parentTask.ID)
			if err != nil {
				logging.LogError(err, "Failed to update parent task information to submitted")
				return
			}
			submittedTasksAwaitingFetching.addTaskById(parentTask.ID)
			return
		}
		_, err = database.DB.Exec(`UPDATE task SET status=$1, completed=true WHERE id=$2`,
			PT_TASK_FUNCTION_STATUS_COMPLETED, parentTask.ID)
		if err != nil {
			logging.LogError(err, "Failed to complete script-only parent task")
			return
		}
		go func() {
			EventingChannel <- EventNotification{
				Trigger:             eventing.TriggerTaskFinish,
				OperationID:         parentTask.OperationID,
				OperatorID:          parentTask.OperatorID,
				EventStepInstanceID: int(parentTask.EventStepInstanceID.Int64),
				TaskID:              parentTask.ID,
				ActionSuccess:       true,
			}
		}()
	}
	// Reuse the normal pipeline for nested subtasks, groups, and token cleanup.
	// The parent's authority can differ from the child that just finished.
	parentAuthContext, err := GetRabbitMQAuthContextForTaskID(parentTask.ID)
	if err != nil {
		logging.LogError(err, "Failed to get parent task authorization")
		return
	}
	checkAndProcessTaskCompletionHandlers(parentTask.ID, parentAuthContext)
}

func GetTaskMessageCommandList(callbackID int) []string {
	commands := []databaseStructs.Loadedcommands{}
	if err := database.DB.Select(&commands, `SELECT
	command.cmd "command.cmd"
	FROM loadedcommands
	JOIN command on loadedcommands.command_id = command.id
	WHERE loadedcommands.callback_id=$1`, callbackID); err != nil {
		logging.LogError(err, "Failed to get list of loaded commands in callback")
		return []string{}
	} else {
		commandStrings := make([]string, len(commands))
		for index, command := range commands {
			commandStrings[index] = command.Command.Cmd
		}
		return commandStrings
	}
}

func GetTaskMessageCallbackC2ProfileInformation(callbackID int) []PayloadConfigurationC2Profile {
	c2profileParameterInstances := []databaseStructs.C2profileparametersinstance{}
	if err := database.DB.Select(&c2profileParameterInstances, `SELECT 
		c2profile.name "c2profile.name",
		c2profile.id "c2profile.id",
		value, enc_key, dec_key,
		c2profileparameters.crypto_type "c2profileparameters.crypto_type", 
		c2profileparameters.parameter_type "c2profileparameters.parameter_type",
		c2profileparameters.name "c2profileparameters.name"
		FROM c2profileparametersinstance 
		JOIN c2profileparameters ON c2profileparametersinstance.c2_profile_parameters_id = c2profileparameters.id 
		JOIN c2profile ON c2profileparametersinstance.c2_profile_id = c2profile.id
		WHERE callback_id=$1`, callbackID); err != nil {
		logging.LogError(err, "Failed to fetch c2 profile parameters from database for callback", "callback_id", callbackID)
		return nil
	}
	parametersMap := make(map[string][]databaseStructs.C2profileparametersinstance)
	for _, parameter := range c2profileParameterInstances {
		if _, ok := parametersMap[parameter.C2Profile.Name]; ok {
			// we've already seen parameter.C2Profile.Name before, add to the array
			parametersMap[parameter.C2Profile.Name] = append(parametersMap[parameter.C2Profile.Name], parameter)
		} else {
			// we haven't seen parameter.C2Profile.Name before, create the array
			parametersMap[parameter.C2Profile.Name] = []databaseStructs.C2profileparametersinstance{parameter}
		}
	}
	finalC2Profiles := []PayloadConfigurationC2Profile{}
	for c2ProfileName, c2ProfileGroup := range parametersMap {
		parametersValueDictionary := make(map[string]interface{})
		for _, parameter := range c2ProfileGroup {
			if interfaceParam, err := GetInterfaceValueForContainer(
				parameter.C2ProfileParameter.ParameterType,
				parameter.Value,
				parameter.EncKey,
				parameter.DecKey,
				parameter.C2ProfileParameter.IsCryptoType); err != nil {
				logging.LogError(err, "Failed to get c2 profile parameter instance interface")
				parametersValueDictionary[parameter.C2ProfileParameter.Name] = parameter.Value
			} else {
				parametersValueDictionary[parameter.C2ProfileParameter.Name] = interfaceParam
			}
		}
		finalC2Profiles = append(finalC2Profiles, PayloadConfigurationC2Profile{
			Name:       c2ProfileName,
			Parameters: parametersValueDictionary,
		})
	}
	return finalC2Profiles
}

func GetTaskMessageCallbackInformation(callbackID int) PTTaskMessageCallbackData {
	data := PTTaskMessageCallbackData{}
	databaseData := databaseStructs.Callback{}
	err := database.DB.Get(&databaseData, `SELECT 
    	callback.*,
    	operator.username "operator.username",
    	operation.name "operation.name"
		FROM callback 
		JOIN operation ON callback.operation_id = operation.id
		JOIN operator ON callback.operator_id = operator.id
		WHERE callback.id=$1`,
		callbackID)
	if err != nil {
		logging.LogError(err, "Failed to get callback information")
		return data
	}
	data.ID = databaseData.ID
	data.DisplayID = databaseData.DisplayID
	data.AgentCallbackID = databaseData.AgentCallbackID
	data.InitCallback = databaseData.InitCallback.String()
	data.LastCheckin = databaseData.LastCheckin.String()
	data.User = databaseData.User
	data.Host = databaseData.Host
	data.PID = databaseData.PID
	data.IP = databaseData.IP
	err = json.Unmarshal([]byte(databaseData.IP), &data.IPs)
	if err != nil {
		logging.LogError(err, "Failed to unmarshal IP string back to array")
	}
	data.ExternalIp = databaseData.ExternalIp
	data.ProcessName = databaseData.ProcessName
	data.Description = databaseData.Description
	data.OperatorID = databaseData.OperatorID
	data.OperatorUsername = databaseData.Operator.Username
	data.Active = databaseData.Active
	data.RegisteredPayloadID = databaseData.RegisteredPayloadID
	data.IntegrityLevel = databaseData.IntegrityLevel
	data.Locked = databaseData.Locked
	data.OperationID = databaseData.OperationID
	data.OperationName = databaseData.Operation.Name
	data.CryptoType = databaseData.CryptoType
	if databaseData.DecKey != nil {
		data.DecKey = *databaseData.DecKey
	}
	if databaseData.EncKey != nil {
		data.DecKey = *databaseData.EncKey
	}
	data.Os = databaseData.Os
	data.Architecture = databaseData.Architecture
	data.Domain = databaseData.Domain
	data.ExtraInfo = databaseData.ExtraInfo
	data.SleepInfo = databaseData.SleepInfo
	data.Cwd = databaseData.Cwd
	data.ImpersonationContext = databaseData.ImpersonationContext
	return data
}

func GetTaskMessageTaskInformation(taskID int) PTTaskMessageTaskData {
	data := PTTaskMessageTaskData{}
	databaseTask := databaseStructs.Task{}
	// select task data, then marshal/unmarshal it as a quick way to filter out attributes
	err := database.DB.Get(&databaseTask, `SELECT 
    	task.*,
    	callback.display_id "callback.display_id",
		operator.username "operator.username",
		payloadtype.name "callback.payload.payloadtype.name"
    	FROM task 
    	JOIN operator ON task.operator_id = operator.id
    	JOIN callback ON task.callback_id = callback.id
    	JOIN payload ON callback.registered_payload_id = payload.id
    	JOIN payloadtype ON payload.payload_type_id = payloadtype.id
    	WHERE task.id=$1`, taskID)
	if err != nil {
		logging.LogError(err, "Failed to get task information")
		return data
	}
	if !utils.SliceContains(NonPayloadCommands, databaseTask.CommandName) && databaseTask.ProcessAtOriginalCommand {
		// update the command name to be what was originally issued instead of whatever the task changed it to
		err = database.DB.Get(&databaseTask.CommandName, `SELECT cmd FROM command WHERE id=$1`, databaseTask.CommandID)
		if err != nil {
			logging.LogError(err, "Failed to get command name for task information")
			return data
		}
	}
	keywordResolution := []PTTaskKeywordResolution{}
	if err = databaseTask.KeywordResolution.Unmarshal(&keywordResolution); err != nil {
		logging.LogError(err, "Failed to unmarshal keyword resolution for task information")
		keywordResolution = []PTTaskKeywordResolution{}
	}
	data = PTTaskMessageTaskData{
		ID:                                 databaseTask.ID,
		DisplayID:                          databaseTask.DisplayID,
		AgentTaskID:                        databaseTask.AgentTaskID,
		CommandName:                        databaseTask.CommandName,
		Params:                             databaseTask.Params,
		Timestamp:                          databaseTask.Timestamp.String(),
		CallbackID:                         databaseTask.CallbackID,
		CallbackDisplayID:                  databaseTask.Callback.DisplayID,
		PayloadType:                        databaseTask.CommandPayloadType,
		Status:                             databaseTask.Status,
		OriginalParams:                     databaseTask.OriginalParams,
		DisplayParams:                      databaseTask.DisplayParams,
		MythicParsedParams:                 databaseTask.MythicParsedParams,
		KeywordResolution:                  keywordResolution,
		Comment:                            databaseTask.Comment,
		Stdout:                             databaseTask.Stdout,
		Stderr:                             databaseTask.Stderr,
		Completed:                          databaseTask.Completed,
		OperatorUsername:                   databaseTask.Operator.Username,
		OperatorID:                         databaseTask.OperatorID,
		OpsecPreBlocked:                    databaseTask.OpsecPreBlocked.Bool,
		OpsecPreMessage:                    databaseTask.OpsecPreMessage,
		OpsecPreBypassed:                   databaseTask.OpsecPreBypassed,
		OpsecPreBypassRole:                 databaseTask.OpsecPreBypassRole,
		OpsecPostBlocked:                   databaseTask.OpsecPostBlocked.Bool,
		OpsecPostMessage:                   databaseTask.OpsecPostMessage,
		OpsecPostBypassed:                  databaseTask.OpsecPostBypassed,
		OpsecPostBypassRole:                databaseTask.OpsecPostBypassRole,
		ParentTaskID:                       int(databaseTask.ParentTaskID.Int64),
		SubtaskCallbackFunction:            databaseTask.SubtaskCallbackFunction,
		SubtaskCallbackFunctionCompleted:   databaseTask.SubtaskCallbackFunctionCompleted,
		GroupCallbackFunction:              databaseTask.GroupCallbackFunction,
		GroupCallbackFunctionCompleted:     databaseTask.GroupCallbackFunctionCompleted,
		CompletedCallbackFunction:          databaseTask.CompletedCallbackFunction,
		CompletedCallbackFunctionCompleted: databaseTask.CompletedCallbackFunctionCompleted,
		SubtaskGroupName:                   databaseTask.SubtaskGroupName,
		TaskingLocation:                    databaseTask.TaskingLocation,
		ParameterGroupName:                 databaseTask.ParameterGroupName,
		IsInteractiveTask:                  databaseTask.IsInteractiveTask,
		InteractiveTaskType:                int(databaseTask.InteractiveTaskType.Int64),
		EventStepInstanceId:                int(databaseTask.EventStepInstanceID.Int64),
	}
	if databaseTask.TokenID.Valid {
		err = database.DB.Get(&data.TokenID, `SELECT token_id FROM token WHERE id=$1`, databaseTask.TokenID.Int64)
		if err != nil {
			logging.LogError(err, "Failed to get token information")
		}
	}
	return data
}

func getTaskMessagePayloadInformation(payloadID int) PTTaskMessagePayloadData {
	data := PTTaskMessagePayloadData{}
	databaseData := databaseStructs.Payload{}
	if err := database.DB.Get(&databaseData, `SELECT 
	payload.*,
	payloadtype.name "payloadtype.name" 
	FROM payload
	JOIN payloadtype ON payload.payload_type_id = payloadtype.id
	WHERE payload.id=$1`,
		payloadID); err != nil {
		logging.LogError(err, "Failed to get task information")
		return data
	} else if callbackJSON, err := json.Marshal(databaseData); err != nil {
		logging.LogError(err, "Failed to marshal task data into JSON")
		return data
	} else if err := json.Unmarshal(callbackJSON, &data); err != nil {
		logging.LogError(err, "Failed to unmarshal task JSON data to GetTaskMessageTaskInformation ")
	}
	data.PayloadType = databaseData.Payloadtype.Name
	return data
}
func GetSecrets(userID int, eventStepInstanceId int) map[string]interface{} {
	secrets := make(map[string]interface{})

	user := databaseStructs.Operator{}
	err := database.DB.Get(&user, `SELECT secrets FROM operator WHERE id=$1`, userID)
	if err != nil {
		logging.LogError(err, "Failed to get user secrets", "user_id", userID)
	} else {
		maps.Copy(secrets, user.Secrets.StructValue())
	}
	if eventStepInstanceId > 0 {
		eventStepInstance := databaseStructs.EventStepInstance{}
		err = database.DB.Get(&eventStepInstance, `SELECT environment, inputs FROM eventstepinstance WHERE id=$1`, eventStepInstanceId)
		if err != nil {
			logging.LogError(err, "failed to get event step instance environment and inputs")
		} else {
			maps.Copy(secrets, eventStepInstance.Environment.StructValue())
			maps.Copy(secrets, eventStepInstance.Inputs.StructValue())
			secrets["EVENT_STEP_INSTANCE_ID"] = eventStepInstanceId
		}
	}
	return secrets
}
func GetTaskConfigurationForContainer(taskID int) PTTaskMessageAllData {
	taskMessage := PTTaskMessageAllData{
		Task: GetTaskMessageTaskInformation(taskID),
	}
	taskMessage.Secrets = GetSecrets(taskMessage.Task.OperatorID, taskMessage.Task.EventStepInstanceId)
	taskMessage.Callback = GetTaskMessageCallbackInformation(taskMessage.Task.CallbackID)
	taskMessage.Payload = getTaskMessagePayloadInformation(taskMessage.Callback.RegisteredPayloadID)
	taskMessage.Commands = GetTaskMessageCommandList(taskMessage.Task.CallbackID)
	taskMessage.C2Profiles = GetTaskMessageCallbackC2ProfileInformation(taskMessage.Task.CallbackID)
	taskMessage.BuildParameters = *GetBuildParameterInformation(taskMessage.Callback.RegisteredPayloadID)
	taskMessage.PayloadType = taskMessage.Payload.PayloadType
	taskMessage.CommandPayloadType = taskMessage.Task.PayloadType
	/*
			commandPayloadType := databaseStructs.Task{}
			err := database.DB.Get(&commandPayloadType, `SELECT
		    payloadtype.name "command.payloadtype.name"
		    FROM task
		    JOIN command ON task.command_id = command.id
		    JOIN payloadtype ON command.payload_type_id = payloadtype.id
		    WHERE task.id=$1`, taskID)
			if err != nil {
				logging.LogError(err, "failed to get payload type information from task")
				taskMessage.CommandPayloadType = taskMessage.PayloadType
			} else {
				taskMessage.CommandPayloadType = commandPayloadType.Command.Payloadtype.Name
			}

	*/

	return taskMessage
}
func GetOnNewCallbackConfigurationForContainer(callbackId int) PTOnNewCallbackAllData {
	callbackMessage := PTOnNewCallbackAllData{}
	callbackMessage.Callback = GetTaskMessageCallbackInformation(callbackId)
	callbackMessage.Payload = getTaskMessagePayloadInformation(callbackMessage.Callback.RegisteredPayloadID)
	callbackMessage.Commands = GetTaskMessageCommandList(callbackId)
	callbackMessage.C2Profiles = GetTaskMessageCallbackC2ProfileInformation(callbackId)
	callbackMessage.BuildParameters = *GetBuildParameterInformation(callbackMessage.Callback.RegisteredPayloadID)
	callbackMessage.PayloadType = callbackMessage.Payload.PayloadType
	callbackMessage.Secrets = GetSecrets(callbackMessage.Callback.OperatorID, 0)
	return callbackMessage
}

// save file to disk
func GetSaveFilePath() (string, string, error) {
	// create the base file information in the database for the new payload
	newUUID := uuid.New().String()
	payloadFilePath := filepath.Join(".", "files", newUUID)
	// create the file or make sure we can create it
	for range 10 {
		_, err := os.Stat(payloadFilePath)
		if os.IsNotExist(err) {
			if f, err := os.Create(payloadFilePath); err != nil {
				logging.LogError(err, "Failed to create new path on disk, trying a new one")
				continue
			} else {
				f.Close()
				return newUUID, payloadFilePath, nil
			}
		} else {
			logging.LogError(err, "Failed to create new path on disk, trying a new one")
		}
		newUUID = uuid.New().String()
		payloadFilePath = filepath.Join(".", "files", newUUID)
	}
	return "", "", errors.New("Failed to create file on disk")
}

var operationsMap = make(map[int]databaseStructs.Operation)
var operationsMapMutex sync.RWMutex
var unresolvedErrors = make(map[int]map[string]map[string]int)
var lastUpdateTime = time.Now()

func InvalidateOperationEventLogCacheMap() {
	operationsMapMutex.Lock()
	defer operationsMapMutex.Unlock()
	operationsMap = make(map[int]databaseStructs.Operation)
	var operations []databaseStructs.Operation
	err := database.DB.Select(&operations, `SELECT id, "name", webhook, channel FROM operation WHERE complete=false`)
	if err != nil {
		logging.LogError(err, "Failed to get operations for InvalidateOperationEventLogCacheMap")
		return
	}
	for _, operation := range operations {
		operationsMap[operation.ID] = operation
	}
}
func checkUnresolvedError(operationID int, source string, level string) int {
	if _, ok := unresolvedErrors[operationID]; !ok {
		return 0
	}
	if _, ok := unresolvedErrors[operationID][source]; !ok {
		return 0
	}
	if _, ok := unresolvedErrors[operationID][source][level]; !ok {
		return 0
	}
	return unresolvedErrors[operationID][source][level]
}
func addUnresolvedError(operationID int, source string, level string, messageID int) {
	if _, ok := unresolvedErrors[operationID]; !ok {
		unresolvedErrors[operationID] = make(map[string]map[string]int)
	}
	if _, ok := unresolvedErrors[operationID][source]; !ok {
		unresolvedErrors[operationID][source] = make(map[string]int)
	}
	unresolvedErrors[operationID][source][level] = messageID
}
func removeUnresolvedError(operationID int) {
	delete(unresolvedErrors, operationID)
}
func removeUnresolvedErrorSource(operationID int, source string) {
	if _, ok := unresolvedErrors[operationID]; !ok {
		return
	}
	delete(unresolvedErrors[operationID], source)
	if len(unresolvedErrors[operationID]) == 0 {
		delete(unresolvedErrors, operationID)
	}
}
func normalizeOperationMessageWarningLevel(level database.MESSAGE_TYPE, warning bool) (database.MESSAGE_TYPE, bool) {
	if level == "warning" {
		return database.MESSAGE_LEVEL_INFO, true
	}
	return level, warning
}

type operationMessage struct {
	action          string
	message         string
	operationID     int
	source          string
	messageLevel    database.MESSAGE_TYPE
	warning         bool
	warningCategory database.OperationWarningCategory
	authContext     RabbitMQAuthContext
}

var operationMessageChannel = make(chan operationMessage, 1000)

func listenForOperationsEventLogMessages(messages <-chan operationMessage) {
	timer := time.NewTimer(time.Second * 10)
	defer timer.Stop()
	for {
		select {
		case msg, open := <-messages:
			if !open {
				return
			}
			/*
				Resolve a message in all operation's event logs if operationID is 0, otherwise just resolve it to the specific operation.
			*/
			var operations []databaseStructs.Operation
			operationsMapMutex.RLock()
			if msg.operationID == 0 {
				for _, operation := range operationsMap {
					operations = append(operations, operation)
				}
			} else {
				operation, ok := operationsMap[msg.operationID]
				if !ok {
					operationsMapMutex.RUnlock()
					logging.LogError(nil, "unknown operation id, can't send message", "operation_id", msg.operationID)
					continue
				}
				operations = append(operations, operation)
			}
			operationsMapMutex.RUnlock()
			switch msg.action {
			case "send":
				sourceString := msg.source
				if sourceString == "" {
					sourceString = uuid.NewString()
				}
				storedMessageLevel, warning := normalizeOperationMessageWarningLevel(msg.messageLevel, msg.warning)
				if warning && database.ShouldSuppressWarning(msg.warningCategory, sourceString) {
					continue
				}

				// hitting concurrency issues where like-messages aren't getting collapsed like they should
				var err error
				for _, operation := range operations {
					if msg.operationID == 0 || operation.ID == msg.operationID {
						// this is the operation we're interested in
						if warning {
							existingMessage := databaseStructs.Operationeventlog{}
							existingMessage.ID = checkUnresolvedError(operation.ID, sourceString, storedMessageLevel)
							if existingMessage.ID == 0 {
								err = database.DB.Get(&existingMessage, `
									SELECT id, count, "message", source, "level" FROM operationeventlog WHERE
									warning=true and resolved=false and deleted=false and source=$1 and operation_id=$2 and "level"=$3
									`, sourceString, operation.ID, storedMessageLevel)
								if !errors.Is(err, sql.ErrNoRows) && err != nil {
									logging.LogError(err, "Failed to query existing event log message")
									continue
								}
								if errors.Is(err, sql.ErrNoRows) {
									var utf8Message = strings.ToValidUTF8(string(bytes.ReplaceAll([]byte(msg.message), []byte{0}, []byte{})), "*")
									newMessage := databaseStructs.Operationeventlog{
										Source:      sourceString,
										Level:       storedMessageLevel,
										Warning:     warning,
										Message:     utf8Message,
										OperationID: operation.ID,
										Count:       1,
									}
									if msg.authContext.APITokensID > 0 {
										newMessage.APITokensID.Valid = true
										newMessage.APITokensID.Int64 = int64(msg.authContext.APITokensID)
									}
									err = database.DB.QueryRowx(`INSERT INTO operationeventlog
										(source, "level", "message", operation_id, count, warning, apitokens_id)
										VALUES
										($1, $2, $3, $4, $5, $6, $7)
										RETURNING id`,
										newMessage.Source, newMessage.Level, newMessage.Message, newMessage.OperationID, newMessage.Count, newMessage.Warning, newMessage.APITokensID,
									).Scan(&newMessage.ID)
									if err != nil {
										logging.LogError(err, "Failed to create new operationeventlog message")
										continue
									}
									go RabbitMQConnection.EmitWebhookMessage(WebhookMessage{
										OperationID:      operation.ID,
										OperationName:    operation.Name,
										OperationWebhook: operation.Webhook,
										OperationChannel: operation.Channel,
										OperatorUsername: "",
										Action:           WEBHOOK_TYPE_ALERT,
										Data: map[string]interface{}{
											"message":   newMessage.Message,
											"source":    newMessage.Source,
											"count":     newMessage.Count,
											"timestamp": time.Now().UTC(),
										},
									})
									EventingChannel <- EventNotification{
										Trigger:     eventing.TriggerAlert,
										OperationID: operation.ID,
										Outputs: map[string]interface{}{
											"alert": newMessage.Message,
										},
									}
									addUnresolvedError(operation.ID, sourceString, storedMessageLevel, newMessage.ID)
									continue
								}
								addUnresolvedError(operation.ID, sourceString, storedMessageLevel, existingMessage.ID)
							}
							if time.Now().Sub(lastUpdateTime).Seconds() > 1 {
								lastUpdateTime = time.Now()
								// don't bother trying to update if it's less than once a second
								_, err = database.DB.NamedExec(`UPDATE operationeventlog SET 
									"count"="count" + 1 WHERE id=:id`, existingMessage)
								if err != nil {
									logging.LogError(err, "Failed to increase count on operationeventlog")
									continue
								}
							}

							/*
								go RabbitMQConnection.EmitWebhookMessage(WebhookMessage{
									OperationID:      operation.ID,
									OperationName:    operation.Name,
									OperationWebhook: operation.Webhook,
									OperationChannel: operation.Channel,
									OperatorUsername: "",
									Action:           WEBHOOK_TYPE_ALERT,
									Data: map[string]interface{}{
										"message":   existingMessage.Message,
										"source":    existingMessage.Source,
										"count":     existingMessage.Count,
										"timestamp": time.Now().UTC(),
									},
								})

							*/
							continue
						}
						var utf8Message = strings.ToValidUTF8(string(bytes.ReplaceAll([]byte(msg.message), []byte{0}, []byte{})), "*")
						newMessage := databaseStructs.Operationeventlog{
							Source:      sourceString,
							Level:       storedMessageLevel,
							Warning:     warning,
							Message:     utf8Message,
							OperationID: operation.ID,
							Count:       1,
						}
						if msg.authContext.APITokensID > 0 {
							newMessage.APITokensID.Valid = true
							newMessage.APITokensID.Int64 = int64(msg.authContext.APITokensID)
						}
						if _, err := database.DB.NamedExec(`INSERT INTO operationeventlog
							(source, "level", "message", operation_id, count, warning, apitokens_id)
							VALUES
							(:source, :level, :message, :operation_id, :count, :warning, :apitokens_id)`, newMessage); err != nil {
							logging.LogError(err, "Failed to create new operationeventlog message")
						}
					}
				}
			case "remove":
				for _, operation := range operations {
					if msg.operationID == 0 || operation.ID == msg.operationID {
						// this is the operation we're interested in
						updateObject := databaseStructs.Operationeventlog{
							Message:     msg.message,
							OperationID: msg.operationID,
							Level:       database.MESSAGE_LEVEL_INFO,
						}
						if msg.operationID == 0 {
							updateObject.OperationID = operation.ID
						}
						if _, err := database.DB.NamedExec(`UPDATE operationeventlog SET  resolved=true  
                         WHERE warning=true AND resolved=false AND deleted=false AND message=:message AND operation_id=:operation_id`, updateObject); err != nil {
							logging.LogError(err, "Failed to resolve message")
						}
						removeUnresolvedError(operation.ID)
					}
				}
			case "remove_source":
				if msg.source == "" {
					continue
				}
				if msg.operationID == 0 {
					rows, err := database.DB.Queryx(`UPDATE operationeventlog SET resolved=true
						WHERE warning=true AND resolved=false AND deleted=false AND source=$1
						RETURNING operation_id`, msg.source)
					if err != nil {
						logging.LogError(err, "Failed to resolve messages by source")
						continue
					}
					for rows.Next() {
						operationID := 0
						if err := rows.Scan(&operationID); err != nil {
							logging.LogError(err, "Failed to read resolved operation id")
							continue
						}
						removeUnresolvedErrorSource(operationID, msg.source)
					}
					if err := rows.Err(); err != nil {
						logging.LogError(err, "Failed to iterate resolved operation ids")
					}
					if err := rows.Close(); err != nil {
						logging.LogError(err, "Failed to close resolve messages by source rows")
					}
					continue
				}
				rows, err := database.DB.Queryx(`UPDATE operationeventlog SET resolved=true
					WHERE warning=true AND resolved=false AND deleted=false AND source=$1 AND operation_id=$2
					RETURNING operation_id`, msg.source, msg.operationID)
				if err != nil {
					logging.LogError(err, "Failed to resolve operation message by source")
					continue
				}
				for rows.Next() {
					operationID := 0
					if err := rows.Scan(&operationID); err != nil {
						logging.LogError(err, "Failed to read resolved operation id")
						continue
					}
					removeUnresolvedErrorSource(operationID, msg.source)
				}
				if err := rows.Err(); err != nil {
					logging.LogError(err, "Failed to iterate resolved operation ids")
				}
				if err := rows.Close(); err != nil {
					logging.LogError(err, "Failed to close resolve operation message by source rows")
				}
			}
		case <-timer.C:
			if len(unresolvedErrors) > 0 {
				unresolvedErrors = make(map[int]map[string]map[string]int)
			}
			timer.Reset(30 * time.Second)
		}
	}
}
func SendAllOperationsMessage(message string, operationID int, source string, messageLevel database.MESSAGE_TYPE, warning bool) {
	SendAllOperationsMessageWithAuth(message, operationID, source, messageLevel, warning, RabbitMQAuthContext{
		OperationID: operationID,
	})
}
func SendAllOperationsMessageWithAuth(message string, operationID int, source string, messageLevel database.MESSAGE_TYPE, warning bool, authContext RabbitMQAuthContext) {
	sendOperationMessage(message, operationID, source, messageLevel, warning, database.UncategorizedWarning, authContext)
}

func SendAgentMessageError(message string, operationID int, source string) {
	sendOperationMessage(message, operationID, source, database.MESSAGE_LEVEL_AGENT_MESSGAGE, true, database.AgentMessageErrorWarning, RabbitMQAuthContext{
		OperationID: operationID,
	})
}

func sendOperationMessage(message string, operationID int, source string, messageLevel database.MESSAGE_TYPE, warning bool, category database.OperationWarningCategory, authContext RabbitMQAuthContext) {
	select {
	case operationMessageChannel <- operationMessage{
		action:          "send",
		message:         message,
		source:          source,
		operationID:     operationID,
		messageLevel:    messageLevel,
		warning:         warning,
		warningCategory: category,
		authContext:     authContext,
	}:
	}
}
func ResolveAllOperationsMessageBySource(source string, operationID int) {
	select {
	case operationMessageChannel <- operationMessage{
		action:      "remove_source",
		operationID: operationID,
		source:      source,
		authContext: RabbitMQAuthContext{
			OperationID: operationID,
		},
	}:
	}
}
