package rabbitmq

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/its-a-feature/Mythic/authorization"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"
)

// C2_SYNC STRUCTS
type C2ParameterType = string

type C2SyncMessageResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

type C2SyncMessage struct {
	Profile          C2Profile     `json:"c2_profile"`
	Parameters       []C2Parameter `json:"parameters"`
	ContainerVersion string        `json:"container_version"`
}

type C2Profile struct {
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	Author            string  `json:"author"`
	IsP2p             bool    `json:"is_p2p"`
	IsServerRouted    bool    `json:"is_server_routed"`
	SemVer            string  `json:"semver"`
	AgentIcon         *[]byte `json:"agent_icon,omitempty"`
	DarkModeAgentIcon *[]byte `json:"dark_mode_agent_icon,omitempty"`
}

const (
	C2_PARAMETER_TYPE_STRING            C2ParameterType = "String"
	C2_PARAMETER_TYPE_BOOLEAN                           = "Boolean"
	C2_PARAMETER_TYPE_CHOOSE_ONE                        = "ChooseOne"
	C2_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM                 = "ChooseOneCustom"
	C2_PARAMETER_TYPE_CHOOSE_MULTIPLE                   = "ChooseMultiple"
	C2_PARAMETER_TYPE_ARRAY                             = "Array"
	C2_PARAMETER_TYPE_DATE                              = "Date"
	C2_PARAMETER_TYPE_DICTIONARY                        = "Dictionary"
	C2_PARAMETER_TYPE_NUMBER                            = "Number"
	C2_PARAMETER_TYPE_FILE                              = "File"
	C2_PARAMETER_TYPE_FILE_MULTIPLE                     = "FileMultiple"
	C2_PARAMETER_TYPE_JSON_STRING                       = "JSONString"
)

type C2Parameter struct {
	Description          string                 `json:"description"`
	Name                 string                 `json:"name"`
	DefaultValue         interface{}            `json:"default_value"`
	Randomize            bool                   `json:"randomize"`
	FormatString         string                 `json:"format_string"`
	ParameterType        C2ParameterType        `json:"parameter_type"`
	Required             bool                   `json:"required"`
	VerifierRegex        string                 `json:"verifier_regex"`
	IsCryptoType         bool                   `json:"crypto_type"`
	Choices              []string               `json:"choices"`
	DictionaryChoices    []ParameterDictionary  `json:"dictionary_choices"`
	UIPosition           int                    `json:"ui_position"`
	GroupName            string                 `json:"group_name"`
	ChoicesDisplayNames  map[string]string      `json:"choices_display_names"`
	DisplayName          string                 `json:"display_name"`
	JSONStringSchema     map[string]interface{} `json:"json_string_schema"`
	HideConditions       []HideCondition        `json:"hide_conditions"`
	DynamicQueryFunction string                 `json:"dynamic_query_function"`
}

type ParameterDictionary struct {
	Name         string `json:"name" mapstructure:"name"`
	DefaultValue string `json:"default_value" mapstructure:"default_value"`
	DefaultShow  bool   `json:"default_show" mapstructure:"default_show"`
}

type SimplifiedParameterDictionary struct {
	Name  string `json:"name" mapstructure:"name"`
	Value string `json:"value" mapstructure:"value"`
	Key   string `json:"key" mapstructure:"key"`
}

func init() {
	RabbitMQConnection.AddRPCQueue(RPCQueueStruct{
		Exchange:   MYTHIC_EXCHANGE,
		Queue:      "mythic_consume_c2_sync",
		RoutingKey: C2_SYNC_ROUTING_KEY,
		Handler:    processC2SyncMessages,
		Scopes:     []string{},
	})
}

func processC2SyncMessages(msg amqp.Delivery) interface{} {
	//logging.LogInfo("got message", "routingKey", msg.RoutingKey, "data", msg)
	c2SyncMsg := C2SyncMessage{}

	err := json.Unmarshal(msg.Body, &c2SyncMsg)
	if err != nil {
		logging.LogError(err, "Failed to process c2 sync message")
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync c2 profile %s", err.Error()), 0, "", database.MESSAGE_LEVEL_INFO, true)
		return C2SyncMessageResponse{Success: false, Error: err.Error()}
	}
	response := C2SyncMessageResponse{}
	err = c2Sync(c2SyncMsg)
	if err != nil {
		// failed to sync message
		response.Success = false
		response.Error = fmt.Sprintf("Error: %v", err)
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync %s - %s", c2SyncMsg.Profile.Name, err.Error()), 0, c2SyncMsg.Profile.Name, database.MESSAGE_LEVEL_INFO, true)
		return response
	}
	// successfully synced
	response.Success = true
	logging.LogDebug("Finished processing c2 sync message")
	return response

}

func c2Sync(in C2SyncMessage) error {
	//logging.LogDebug("Received connection to c2Sync", "syncMessage", in)
	c2Profile := databaseStructs.C2profile{}
	newProfile := false
	if in.Profile.Name == "" {
		logging.LogError(nil, "Can't have c2 container with empty name - bad sync")
		return errors.New("Can't have c2 container with empty name - bad sync")
	}
	if !isValidContainerVersion(in.ContainerVersion) {
		logging.LogError(nil, "attempting to sync bad payload container version", "c2 profile", in.Profile.Name)
		return errors.New(fmt.Sprintf("%s's version, %s, isn't supported. Only versions >= %s and < %s are supported. \nThis likely means your PyPi or Golang library is out of date compared to the Mythic server.",
			in.Profile.Name, in.ContainerVersion, validContainerVersionMin, validContainerVersionMax))
	}
	err := database.DB.Get(&c2Profile, `SELECT * FROM c2profile WHERE "name"=$1`, in.Profile.Name)
	if errors.Is(err, sql.ErrNoRows) {
		// this means we don't have the c2 profile, so we need to create it and all the associated components
		newProfile = true
		logging.LogDebug("Failed to find c2 profile, syncing new data", "c2_profile", c2Profile)
		c2Profile.Name = in.Profile.Name
		c2Profile.Author = in.Profile.Author
		c2Profile.ContainerRunning = true
		c2Profile.Running = false
		c2Profile.IsP2p = in.Profile.IsP2p
		c2Profile.IsServerRouted = in.Profile.IsServerRouted
		c2Profile.Description = in.Profile.Description
		c2Profile.Deleted = false
		c2Profile.SemVer = in.Profile.SemVer
		if (in.Profile.AgentIcon != nil && len(*in.Profile.AgentIcon) > 0) || (in.Profile.DarkModeAgentIcon != nil && len(*in.Profile.DarkModeAgentIcon) > 0) {
			c2Profile.HasLogo = true
		} else {
			c2Profile.HasLogo = false
		}
		statement, err := database.DB.PrepareNamed(`INSERT INTO c2profile 
			("name",author,container_running,is_p2p,is_server_routed,description, running, deleted, has_logo, semver) 
			VALUES (:name, :author, :container_running, :is_p2p, :is_server_routed, :description, :running, :deleted, :has_logo, :semver) 
			RETURNING id`,
		)
		if err != nil {
			logging.LogError(err, "Failed to create new c2 profile statement")
			return err
		}
		defer statement.Close()
		err = statement.Get(&c2Profile.ID, c2Profile)
		if err != nil {
			logging.LogError(err, "Failed to create new c2 profile")
			return err
		}
		logging.LogDebug("New c2 profile", "c2_profile", c2Profile)
	} else if err == nil {
		// the payload exists in the database, so we need to go down the track of updating/adding/removing information
		logging.LogDebug("Found c2 profile", "c2_profile", c2Profile)
		existing := c2Profile
		c2Profile.Author = in.Profile.Author
		c2Profile.ContainerRunning = true
		c2Profile.IsP2p = in.Profile.IsP2p
		c2Profile.Running = false
		c2Profile.IsServerRouted = in.Profile.IsServerRouted
		c2Profile.Description = in.Profile.Description
		c2Profile.Deleted = false
		c2Profile.SemVer = in.Profile.SemVer
		if (in.Profile.AgentIcon != nil && len(*in.Profile.AgentIcon) > 0) || (in.Profile.DarkModeAgentIcon != nil && len(*in.Profile.DarkModeAgentIcon) > 0) {
			c2Profile.HasLogo = true
		} else {
			c2Profile.HasLogo = false
		}
		if existing != c2Profile {
			_, err = database.DB.NamedExec(`UPDATE c2profile SET
				author=:author, container_running=:container_running, is_p2p=:is_p2p, is_server_routed=:is_server_routed,
				description=:description, running=:running, deleted=:deleted, has_logo=:has_logo, semver=:semver
				WHERE id=:id`, c2Profile,
			)
			if err != nil {
				logging.LogError(err, "Failed to update c2 profile in database")
				return err
			}
		}
	} else {
		return fmt.Errorf("fetch C2 profile for sync: %w", err)
	}
	err = updateC2Parameters(in, c2Profile)
	if err != nil {
		logging.LogError(err, "Failed to sync C2 profile")
		return err
	}
	go SendAllOperationsMessage(fmt.Sprintf("Successfully synced %s with container version %s", c2Profile.Name, in.ContainerVersion), 0, "debug", database.MESSAGE_LEVEL_DEBUG, false)
	go ResolveAllOperationsMessageBySource(getDownContainerSource(c2Profile.Name), 0)
	go autoStartC2Profile(c2Profile, false, RabbitMQAuthContext{
		SourceScopes: []string{authorization.SCOPE_C2_WRITE},
	})
	if newProfile {
		go reSyncPayloadTypes()
	}
	checkContainerStatusAddC2Channel <- c2Profile
	err = saveContainerIcons(in.Profile.Name, in.Profile.AgentIcon, in.Profile.DarkModeAgentIcon)
	if err != nil {
		logging.LogError(err, "Failed to save container icons")
	}
	return nil
}

func updateC2Parameters(in C2SyncMessage, c2Profile databaseStructs.C2profile) error {
	existing := []databaseStructs.C2profileparameters{}
	if err := database.DB.Select(&existing, `SELECT * FROM c2profileparameters WHERE c2_profile_id = $1`, c2Profile.ID); err != nil {
		return fmt.Errorf("fetch C2 profile parameters: %w", err)
	}
	existingByName := make(map[string]databaseStructs.C2profileparameters, len(existing))
	for _, row := range existing {
		existingByName[row.Name] = row
	}
	desired := make([]databaseStructs.C2profileparameters, 0, len(in.Parameters))
	indexByName := make(map[string]int, len(in.Parameters))
	for _, parameter := range in.Parameters {
		defaultValue, err := getSyncToDatabaseValueForDefaultValue(parameter.ParameterType, parameter.DefaultValue, parameter.Choices)
		if err != nil {
			return fmt.Errorf("C2 parameter %q default value: %w", parameter.Name, err)
		}
		choices, err := getSyncToDatabaseValueForChoices(parameter.ParameterType, parameter.Choices, parameter.DictionaryChoices)
		if err != nil {
			return fmt.Errorf("C2 parameter %q choices: %w", parameter.Name, err)
		}
		row := databaseStructs.C2profileparameters{
			C2ProfileID:          c2Profile.ID,
			Name:                 parameter.Name,
			Description:          parameter.Description,
			DefaultValue:         defaultValue,
			Randomize:            parameter.Randomize,
			FormatString:         parameter.FormatString,
			ParameterType:        parameter.ParameterType,
			Required:             parameter.Required,
			VerifierRegex:        parameter.VerifierRegex,
			IsCryptoType:         parameter.IsCryptoType,
			Choices:              choices,
			UiPosition:           parameter.UIPosition,
			GroupName:            parameter.GroupName,
			HideConditions:       GetMythicJSONArrayFromStruct(parameter.HideConditions),
			DynamicQueryFunction: parameter.DynamicQueryFunction,
			DisplayName:          parameter.DisplayName,
			ChoicesDisplayNames:  GetMythicJSONTextFromStruct(parameter.ChoicesDisplayNames),
			JSONStringSchema:     GetMythicJSONTextFromStruct(parameter.JSONStringSchema),
		}
		if index, ok := indexByName[row.Name]; ok {
			// Existing parameters used the last definition; duplicate new rows failed.
			if _, exists := existingByName[row.Name]; !exists {
				return fmt.Errorf("duplicate new C2 parameter %q", row.Name)
			}
			desired[index] = row
		} else {
			indexByName[row.Name] = len(desired)
			desired = append(desired, row)
		}
	}

	deleteIDs := []int{}
	for _, row := range existing {
		if _, ok := indexByName[row.Name]; !ok && !row.Deleted {
			deleteIDs = append(deleteIDs, row.ID)
		}
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`UPDATE c2profileparameters SET deleted = true WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			return fmt.Errorf("mark C2 profile parameters as deleted: %w", err)
		}
	}
	changed := make([]databaseStructs.C2profileparameters, 0, len(desired))
	for _, row := range desired {
		if previous, exists := existingByName[row.Name]; !exists || !c2ParameterUnchanged(previous, row) {
			changed = append(changed, row)
		}
	}
	for batch := range slices.Chunk(changed, ptSyncBatchSize) {
		_, err := database.DB.NamedExec(`INSERT INTO c2profileparameters
			(name, c2_profile_id, description, default_value, randomize, format_string, parameter_type, required,
			 verifier_regex, crypto_type, choices, ui_position, group_name, hide_conditions, dynamic_query_function,
			 display_name, choices_display_names, json_string_schema, deleted)
			VALUES (:name, :c2_profile_id, :description, :default_value, :randomize, :format_string, :parameter_type, :required,
			 :verifier_regex, :crypto_type, :choices, :ui_position, :group_name, :hide_conditions, :dynamic_query_function,
			 :display_name, :choices_display_names, :json_string_schema, false)
			ON CONFLICT (c2_profile_id, name) DO UPDATE SET
				description = EXCLUDED.description, default_value = EXCLUDED.default_value, randomize = EXCLUDED.randomize,
				format_string = EXCLUDED.format_string, parameter_type = EXCLUDED.parameter_type, required = EXCLUDED.required,
				verifier_regex = EXCLUDED.verifier_regex, crypto_type = EXCLUDED.crypto_type, choices = EXCLUDED.choices,
				ui_position = EXCLUDED.ui_position, group_name = EXCLUDED.group_name, hide_conditions = EXCLUDED.hide_conditions,
				dynamic_query_function = EXCLUDED.dynamic_query_function, display_name = EXCLUDED.display_name,
				choices_display_names = EXCLUDED.choices_display_names, json_string_schema = EXCLUDED.json_string_schema,
				deleted = false`, batch)
		if err != nil {
			return fmt.Errorf("save C2 profile parameters: %w", err)
		}
	}
	return nil
}

func c2ParameterUnchanged(existing, desired databaseStructs.C2profileparameters) bool {
	return !existing.Deleted &&
		existing.Description == desired.Description &&
		existing.DefaultValue == desired.DefaultValue &&
		existing.Randomize == desired.Randomize &&
		existing.FormatString == desired.FormatString &&
		existing.ParameterType == desired.ParameterType &&
		existing.Required == desired.Required &&
		existing.VerifierRegex == desired.VerifierRegex &&
		existing.IsCryptoType == desired.IsCryptoType &&
		ptSyncJSONArrayEqual(existing.Choices, desired.Choices) &&
		existing.UiPosition == desired.UiPosition &&
		existing.GroupName == desired.GroupName &&
		ptSyncJSONArrayEqual(existing.HideConditions, desired.HideConditions) &&
		existing.DynamicQueryFunction == desired.DynamicQueryFunction &&
		existing.DisplayName == desired.DisplayName &&
		ptSyncJSONTextEqual(existing.ChoicesDisplayNames, desired.ChoicesDisplayNames) &&
		ptSyncJSONTextEqual(existing.JSONStringSchema, desired.JSONStringSchema)
}

func autoStartC2Profile(c2Profile databaseStructs.C2profile, startC2Only bool, authContext RabbitMQAuthContext) *C2StartServerMessageResponse {
	// on a new sync, if it's not p2p, ask it to start
	var c2StartResp *C2StartServerMessageResponse
	c2StartResp = new(C2StartServerMessageResponse)
	c2StartResp.Success = true
	var err error
	if !startC2Only {
		CreateAPITokenAndSendOnStartMessage(c2Profile.Name)
	}
	if !c2Profile.IsP2p {
		c2StartResp, err = RabbitMQConnection.SendC2RPCStartServer(C2StartServerMessage{Name: c2Profile.Name}, authContext)
		time.Sleep(10 * time.Second) // give the server a chance to start back up
		if err != nil {
			logging.LogError(err, "Failed to send start message to C2 profile")
			c2StartResp.Error = err.Error()
		} else {
			UpdateC2ProfileRunningStatus(c2Profile, c2StartResp.InternalServerRunning)
			if !c2StartResp.InternalServerRunning {
				go SendAllOperationsMessage(fmt.Sprintf("Failed to start c2 profile %s:\n%s", c2Profile.Name, c2StartResp.Error), 0, "", database.MESSAGE_LEVEL_INFO, true)
			} else if !startC2Only {
				logging.LogInfo("Starting C2 hosted file resync", "c2_profile", c2Profile.Name)
				go ResyncHostedFilesForC2Profile(c2Profile)
			}
		}
	}
	return c2StartResp
}
