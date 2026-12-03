package rabbitmq

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/utils"
	"github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"
)

// PAYLOAD_SYNC STRUCTS
type PayloadTypeSyncMessageResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

type PayloadTypeSyncMessage struct {
	PayloadType      PayloadType `json:"payload_type"`
	CommandList      []Command   `json:"commands"`
	ContainerVersion string      `json:"container_version"`
	ForcedSync       bool        `json:"forced_resync"`
}
type BuildParameterType = string

const (
	BUILD_PARAMETER_TYPE_STRING            BuildParameterType = "String"
	BUILD_PARAMETER_TYPE_BOOLEAN                              = "Boolean"
	BUILD_PARAMETER_TYPE_CHOOSE_ONE                           = "ChooseOne"
	BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM                    = "ChooseOneCustom"
	BUILD_PARAMETER_TYPE_CHOOSE_MULTIPLE                      = "ChooseMultiple"
	BUILD_PARAMETER_TYPE_DATE                                 = "Date"
	BUILD_PARAMETER_TYPE_DICTIONARY                           = "Dictionary"
	BUILD_PARAMETER_TYPE_ARRAY                                = "Array"
	BUILD_PARAMETER_TYPE_NUMBER                               = "Number"
	BUILD_PARAMETER_TYPE_FILE                                 = "File"
	BUILD_PARAMETER_TYPE_FILE_MULTIPLE                        = "FileMultiple"
	BUILD_PARAMETER_TYPE_TYPED_ARRAY                          = "TypedArray"
	BUILD_PARAMETER_TYPE_JSON_STRING                          = "JSONString"
)

type HideCondition struct {
	Name    string      `json:"name"`
	Operand string      `json:"operand"` // eq, neq, in, nin
	Value   interface{} `json:"value"`
	Choices []string    `json:"choices"`
}
type BuildParameter struct {
	Name                 string                 `json:"name"`
	Description          string                 `json:"description"`
	Required             bool                   `json:"required"`
	VerifierRegex        string                 `json:"verifier_regex"`
	DefaultValue         interface{}            `json:"default_value"`
	ParameterType        BuildParameterType     `json:"parameter_type"`
	FormatString         string                 `json:"format_string"`
	Randomize            bool                   `json:"randomize"`
	IsCryptoType         bool                   `json:"crypto_type"`
	Choices              []string               `json:"choices"`
	DictionaryChoices    []ParameterDictionary  `json:"dictionary_choices"`
	SupportedOS          []string               `json:"supported_os"`
	UiPosition           int                    `json:"ui_position"`
	DynamicQueryFunction string                 `json:"dynamic_query_function"`
	GroupName            string                 `json:"group_name"`
	ChoicesDisplayNames  map[string]string      `json:"choices_display_names"`
	DisplayName          string                 `json:"display_name"`
	JSONStringSchema     map[string]interface{} `json:"json_string_schema"`
	HideConditions       []HideCondition        `json:"hide_conditions"`
}
type BuildStep struct {
	StepName        string `json:"step_name"`
	StepDescription string `json:"step_description"`
}

type C2ParameterDeviation struct {
	Supported         bool                  `json:"supported" mapstructure:"supported"`
	Choices           []string              `json:"choices" mapstructure:"choices"`
	DefaultValue      interface{}           `json:"default_value" mapstructure:"default_value"`
	DictionaryChoices []ParameterDictionary `json:"dictionary_choices" mapstructure:"dictionary_choices"`
}

// WrapperPayloadRequirement is a single OR branch.
//
//	Fields within When and Requires are exact, case-sensitive AND comparisons.
type WrapperPayloadRequirement struct {
	When     map[string]string `json:"when,omitempty"`
	Requires map[string]string `json:"requires"`
}

type PayloadType struct {
	Name                               string                                     `json:"name"`
	FileExtension                      string                                     `json:"file_extension"`
	Author                             string                                     `json:"author"`
	SupportedOS                        []string                                   `json:"supported_os"`
	Wrapper                            bool                                       `json:"wrapper"`
	WrapperPayloadRequirements         []WrapperPayloadRequirement                `json:"wrapper_payload_requirements"`
	SupportsDynamicLoading             bool                                       `json:"supports_dynamic_load"`
	Description                        string                                     `json:"description"`
	SupportedC2Profiles                []string                                   `json:"supported_c2_profiles"`
	TranslationContainerName           string                                     `json:"translation_container_name"`
	MythicEncryptsData                 bool                                       `json:"mythic_encrypts"`
	BuildParameters                    []BuildParameter                           `json:"build_parameters"`
	BuildSteps                         []BuildStep                                `json:"build_steps"`
	AgentIcon                          *[]byte                                    `json:"agent_icon,omitempty"`
	DarkModeAgentIcon                  *[]byte                                    `json:"dark_mode_agent_icon,omitempty"`
	MessageFormat                      string                                     `json:"message_format"`
	AgentType                          string                                     `json:"agent_type"`
	MessageUUIDLength                  int                                        `json:"message_uuid_length"`
	CommandAugmentSupportedAgents      []string                                   `json:"command_augment_supported_agents"`
	UseDisplayParamsForCLIHistory      bool                                       `json:"use_display_params_for_cli_history"`
	SupportsMultipleC2InBuild          bool                                       `json:"supports_multiple_c2_in_build"`
	SupportsMultipleC2InstancesInBuild bool                                       `json:"supports_multiple_c2_instances_in_build"`
	SemVer                             string                                     `json:"semver"`
	C2ParameterDeviations              map[string]map[string]C2ParameterDeviation `json:"c2_parameter_deviations"`
	CommandHelpFunction                string                                     `json:"command_help_function"`
}

type Command struct {
	Name                      string                      `json:"name"`
	NeedsAdminPermissions     bool                        `json:"needs_admin_permissions"`
	HelpString                string                      `json:"help_string"`
	Description               string                      `json:"description"`
	Version                   uint32                      `json:"version"`
	SupportedUIFeatures       []string                    `json:"supported_ui_features"`
	Author                    string                      `json:"author"`
	MitreAttackMappings       []string                    `json:"attack"`
	ScriptOnlyCommand         bool                        `json:"script_only"`
	CommandAttributes         CommandAttribute            `json:"attributes"`
	CommandParameters         []CommandParameter          `json:"parameters"`
	AssociatedBrowserScript   *BrowserScript              `json:"browserscript,omitempty"`
	TaskFunctionOPSECPre      PtTaskFunctionOPSECPre      `json:"-"`
	TaskFunctionCreateTasking PtTaskFunctionCreateTasking `json:"-"`
	TaskFunctionOPSECPost     PtTaskFunctionOPSECPost     `json:"-"`
}
type CommandParameterType = string

const (
	COMMAND_PARAMETER_TYPE_STRING            CommandParameterType = "String"
	COMMAND_PARAMETER_TYPE_BOOLEAN                                = "Boolean"
	COMMAND_PARAMETER_TYPE_CHOOSE_ONE                             = "ChooseOne"
	COMMAND_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM                      = "ChooseOneCustom"
	COMMAND_PARAMETER_TYPE_CHOOSE_MULTIPLE                        = "ChooseMultiple"
	COMMAND_PARAMETER_TYPE_FILE                                   = "File"
	COMMAND_PARAMETER_TYPE_FILE_MULTIPLE                          = "FileMultiple"
	COMMAND_PARAMETER_TYPE_ARRAY                                  = "Array"
	COMMAND_PARAMETER_TYPE_CREDENTIAL                             = "CredentialJson"
	COMMAND_PARAMETER_TYPE_NUMBER                                 = "Number"
	COMMAND_PARAMETER_TYPE_PAYLOAD_LIST                           = "PayloadList"
	COMMAND_PARAMETER_TYPE_CONNECTION_INFO                        = "AgentConnect"
	COMMAND_PARAMETER_TYPE_LINK_INFO                              = "LinkInfo"
	COMMAND_PARAMETER_TYPE_TYPED_ARRAY                            = "TypedArray"
)

type CommandParameter struct {
	Name                                    string                 `json:"name"`
	ModalDisplayName                        string                 `json:"display_name"`
	CLIName                                 string                 `json:"cli_name"`
	ParameterType                           CommandParameterType   `json:"parameter_type"`
	Description                             string                 `json:"description"`
	Choices                                 []string               `json:"choices"`
	DefaultValue                            interface{}            `json:"default_value"`
	SupportedAgents                         []string               `json:"supported_agents"`
	SupportedAgentBuildParameters           map[string]interface{} `json:"supported_agent_build_parameters"`
	ChoicesAreAllCommands                   bool                   `json:"choices_are_all_commands"`
	ChoicesAreLoadedCommands                bool                   `json:"choices_are_loaded_commands"`
	FilterCommandChoicesByCommandAttributes map[string]string      `json:"choice_filter_by_command_attributes"`
	DynamicQueryFunctionName                string                 `json:"dynamic_query_function"`
	ParameterGroupInformation               []ParameterGroupInfo   `json:"parameter_group_info"`
	LimitCredentialsByType                  []string               `json:"limit_credentials_by_type"`
	VerifierRegex                           string                 `json:"verifier_regex"`
}

type CommandAttribute struct {
	SupportedOS                                     []string               `json:"supported_os" mapstructure:"supported_os"`
	CommandIsBuiltin                                bool                   `json:"builtin" mapstructure:"builtin"`
	CommandIsSuggested                              bool                   `json:"suggested_command" mapstructure:"suggested_command"`
	CommandCanOnlyBeLoadedLater                     bool                   `json:"load_only" mapstructure:"load_only"`
	FilterCommandAvailabilityByAgentBuildParameters map[string]string      `json:"filter_by_build_parameter" mapstructure:"filter_by_build_parameter"`
	Dependencies                                    []string               `json:"dependencies" mapstructure:"dependencies"`
	Groups                                          []string               `json:"groups" mapstructure:"groups"`
	AdditionalAttributes                            map[string]interface{} `json:"additional_items" mapstructure:",remain"`
}

type ParameterGroupInfo struct {
	ParameterIsRequired   bool                   `json:"required"`
	GroupName             string                 `json:"group_name"`
	UIModalPosition       uint32                 `json:"ui_position"`
	AdditionalInformation map[string]interface{} `json:"additional_info"`
}

type BrowserScript struct {
	Script string `json:"script"`
	Author string `json:"author"`
}

func init() {
	RabbitMQConnection.AddRPCQueue(RPCQueueStruct{
		Exchange:   MYTHIC_EXCHANGE,
		Queue:      PT_SYNC_ROUTING_KEY,
		RoutingKey: PT_SYNC_ROUTING_KEY,
		Handler:    processPayloadSyncMessages,
		Scopes:     []string{},
	})
}

func processPayloadSyncMessages(msg amqp.Delivery) interface{} {
	//logging.LogInfo("got message", "routingKey", msg.RoutingKey, "message", msg)
	response := PayloadTypeSyncMessageResponse{Success: false}
	payloadSyncMsg := PayloadTypeSyncMessage{}
	if err := json.Unmarshal(msg.Body, &payloadSyncMsg); err != nil {
		logging.LogError(err, "Failed to process payload sync message")
		response.Error = err.Error()
		go SendAllOperationsMessage(fmt.Sprintf("Failed to sync payload type container - %s", err.Error()), 0, "", database.MESSAGE_LEVEL_INFO, true)
	} else {

		if err := payloadTypeSync(payloadSyncMsg); err != nil {
			// failed to sync message
			logging.LogError(err, "Failed to fully sync payload type")
			response.Success = false
			response.Error = fmt.Sprintf("Error: %v", err)
			go SendAllOperationsMessage(response.Error, 0, payloadSyncMsg.PayloadType.Name, database.MESSAGE_LEVEL_INFO, true)
		} else {
			// successfully synced
			response.Success = true
		}
		//RabbitMQConnection.ReplyToMessageWithStruct(msg, response)
		logging.LogDebug("Finished processing payload sync message")

	}
	return response
}

var messageFormats = []string{"xml", "json"}
var agentTypes = []string{"agent", "wrapper", "service", "command_augment"}
var messageUUIDLengths = []int{16, 36}
var buildParameterMutex sync.Mutex
var c2ProfileMutex sync.Mutex
var commandsMutex sync.Mutex

func validateWrapperPayloadRequirements(payloadType PayloadType) error {
	if len(payloadType.WrapperPayloadRequirements) == 0 {
		return nil
	}
	if !payloadType.Wrapper {
		return errors.New("wrapper_payload_requirements can only be set on wrapper payload types")
	}

	buildParameters := make(map[string]BuildParameter, len(payloadType.BuildParameters))
	for _, parameter := range payloadType.BuildParameters {
		buildParameters[parameter.Name] = parameter
	}
	for ruleIndex, rule := range payloadType.WrapperPayloadRequirements {
		// A missing Requires field is invalid. An explicit empty object is the
		// intentional wildcard rule and must remain distinct from omission.
		if rule.Requires == nil {
			return fmt.Errorf("wrapper_payload_requirements[%d].requires is required", ruleIndex)
		}
		for key := range rule.Requires {
			if key == "" {
				return fmt.Errorf("wrapper_payload_requirements[%d].requires contains an empty key", ruleIndex)
			}
		}
		for parameterName := range rule.When {
			parameter, ok := buildParameters[parameterName]
			if !ok {
				return fmt.Errorf("wrapper_payload_requirements[%d].when references unknown build parameter %q", ruleIndex, parameterName)
			}
			if parameter.Randomize {
				return fmt.Errorf("wrapper_payload_requirements[%d].when cannot use randomized build parameter %q", ruleIndex, parameterName)
			}
			switch parameter.ParameterType {
			case BUILD_PARAMETER_TYPE_STRING,
				BUILD_PARAMETER_TYPE_BOOLEAN,
				BUILD_PARAMETER_TYPE_CHOOSE_ONE,
				BUILD_PARAMETER_TYPE_CHOOSE_ONE_CUSTOM,
				BUILD_PARAMETER_TYPE_DATE,
				BUILD_PARAMETER_TYPE_NUMBER:
			default:
				return fmt.Errorf("wrapper_payload_requirements[%d].when cannot use %s build parameter %q", ruleIndex, parameter.ParameterType, parameterName)
			}
		}
	}
	return nil
}

const ptSyncBatchSize = 500

func runSyncFuncsConcurrently(fns []func() error) error {
	errs := make([]error, len(fns))
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func(idx int, f func() error) {
			defer wg.Done()
			errs[idx] = f()
		}(i, fn)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func ptSyncJSONBytesEqual(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var va, vb interface{}
	decA := json.NewDecoder(bytes.NewReader(a))
	decA.UseNumber()
	if err := decA.Decode(&va); err != nil {
		return false
	}
	decB := json.NewDecoder(bytes.NewReader(b))
	decB.UseNumber()
	if err := decB.Decode(&vb); err != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

func ptSyncJSONArrayDBString(j databaseStructs.MythicJSONArray) (string, error) {
	v, err := j.Value()
	if err != nil {
		return "", err
	}
	switch val := v.(type) {
	case string:
		return val, nil
	case []byte:
		return string(val), nil
	default:
		return "", fmt.Errorf("unexpected MythicJSONArray driver value %T", v)
	}
}

func ptSyncJSONTextDBString(j databaseStructs.MythicJSONText) (string, error) {
	v, err := j.Value()
	if err != nil {
		return "", err
	}
	switch val := v.(type) {
	case string:
		return val, nil
	case []byte:
		return string(val), nil
	default:
		return "", fmt.Errorf("unexpected MythicJSONText driver value %T", v)
	}
}

func ptSyncJSONArrayEqual(a, b databaseStructs.MythicJSONArray) bool {
	sa, err := ptSyncJSONArrayDBString(a)
	if err != nil {
		return false
	}
	sb, err := ptSyncJSONArrayDBString(b)
	if err != nil {
		return false
	}
	return ptSyncJSONBytesEqual([]byte(sa), []byte(sb))
}

func ptSyncJSONTextEqual(a, b databaseStructs.MythicJSONText) bool {
	sa, err := ptSyncJSONTextDBString(a)
	if err != nil {
		return false
	}
	sb, err := ptSyncJSONTextDBString(b)
	if err != nil {
		return false
	}
	return ptSyncJSONBytesEqual([]byte(sa), []byte(sb))
}

func applyPayloadTypeSyncFields(in PayloadType, target *databaseStructs.Payloadtype) {
	target.Name = in.Name
	target.Author = in.Author
	target.ContainerRunning = true
	target.FileExtension = in.FileExtension
	target.MythicEncrypts = in.MythicEncryptsData
	target.Note = in.Description
	target.SupportedOs = GetMythicJSONArrayFromStruct(in.SupportedOS)
	target.SupportsDynamicLoading = in.SupportsDynamicLoading
	target.Wrapper = in.Wrapper
	target.UseDisplayParamsForCLIHistory = in.UseDisplayParamsForCLIHistory
	if in.MessageFormat == "" {
		target.MessageFormat = "json"
	} else if utils.SliceContains(messageFormats, in.MessageFormat) {
		target.MessageFormat = in.MessageFormat
	} else {
		logging.LogError(nil, "Unknown message format", "message_format", in.MessageFormat)
		target.MessageFormat = "json"
	}
	if in.AgentType == "" {
		target.AgentType = "agent"
	} else if utils.SliceContains(agentTypes, in.AgentType) {
		target.AgentType = in.AgentType
		if target.AgentType == "wrapper" {
			target.Wrapper = true
		}
	} else {
		logging.LogError(nil, "Unknown agent type", "agent_type", in.AgentType)
		target.AgentType = "agent"
	}
	target.CommandAugmentSupportedAgents = GetMythicJSONArrayFromStruct(in.CommandAugmentSupportedAgents)
	if in.MessageUUIDLength == 0 {
		target.MessageUUIDLength = 36
	} else if utils.SliceContains(messageUUIDLengths, in.MessageUUIDLength) {
		target.MessageUUIDLength = in.MessageUUIDLength
	} else {
		logging.LogError(nil, "Unknown message UUID length", "MessageUUIDLength", in.MessageUUIDLength)
		target.MessageUUIDLength = 36
	}
	target.C2ParameterDeviations = GetMythicJSONTextFromStruct(in.C2ParameterDeviations)
	target.CommandHelpFunction = in.CommandHelpFunction
	target.SemVer = in.SemVer
	target.SupportedC2 = GetMythicJSONArrayFromStruct(in.SupportedC2Profiles)
	target.WrapperPayloadRequirements = GetMythicJSONArrayFromStruct(in.WrapperPayloadRequirements)
	target.SupportsMultipleC2InBuild = in.SupportsMultipleC2InBuild
	target.SupportsMultipleC2InstancesInBuild = in.SupportsMultipleC2InstancesInBuild
	target.SupportedTranslationContainer = in.TranslationContainerName
}

func payloadTypeUnchanged(existing, desired databaseStructs.Payloadtype) bool {
	return existing.Author == desired.Author &&
		existing.ContainerRunning == desired.ContainerRunning &&
		existing.FileExtension == desired.FileExtension &&
		existing.MythicEncrypts == desired.MythicEncrypts &&
		existing.Note == desired.Note &&
		ptSyncJSONArrayEqual(existing.SupportedOs, desired.SupportedOs) &&
		existing.SupportsDynamicLoading == desired.SupportsDynamicLoading &&
		existing.Wrapper == desired.Wrapper &&
		existing.Deleted == desired.Deleted &&
		existing.AgentType == desired.AgentType &&
		existing.MessageFormat == desired.MessageFormat &&
		ptSyncJSONArrayEqual(existing.CommandAugmentSupportedAgents, desired.CommandAugmentSupportedAgents) &&
		existing.MessageUUIDLength == desired.MessageUUIDLength &&
		existing.UseDisplayParamsForCLIHistory == desired.UseDisplayParamsForCLIHistory &&
		ptSyncJSONTextEqual(existing.C2ParameterDeviations, desired.C2ParameterDeviations) &&
		existing.CommandHelpFunction == desired.CommandHelpFunction &&
		existing.SupportsMultipleC2InBuild == desired.SupportsMultipleC2InBuild &&
		existing.SupportsMultipleC2InstancesInBuild == desired.SupportsMultipleC2InstancesInBuild &&
		ptSyncJSONArrayEqual(existing.SupportedC2, desired.SupportedC2) &&
		existing.SemVer == desired.SemVer &&
		ptSyncJSONArrayEqual(existing.WrapperPayloadRequirements, desired.WrapperPayloadRequirements) &&
		existing.SupportedTranslationContainer == desired.SupportedTranslationContainer
}

func payloadTypeSync(in PayloadTypeSyncMessage) error {
	//logging.LogDebug("Received connection to PayloadTypeSync", "syncMessage", in)
	payloadtype := databaseStructs.Payloadtype{}
	if in.PayloadType.Name == "" {
		logging.LogError(nil, "Can't have payload container with empty name - bad sync")
		return errors.New("Can't have payload container with empty name - bad sync")
	}
	if !isValidContainerVersion(in.ContainerVersion) {
		logging.LogError(nil, "attempting to sync bad payload container version", "payload_type", in.PayloadType.Name)
		return errors.New(fmt.Sprintf("%s's version, %s, isn't supported. Only versions >= %s and < %s are supported. \nThis likely means your PyPi or Golang library is out of date compared to the Mythic server.",
			in.PayloadType.Name, in.ContainerVersion, validContainerVersionMin, validContainerVersionMax))
	}
	err := validateWrapperPayloadRequirements(in.PayloadType)
	if err != nil {
		return err
	}
	err = database.DB.Get(&payloadtype, `SELECT * FROM payloadtype WHERE "name"=$1`, in.PayloadType.Name)
	if errors.Is(err, sql.ErrNoRows) {
		// this means we don't have the payload, so we need to create it and all the associated components
		logging.LogDebug("Failed to find payload type, syncing new data", "payload", payloadtype)
		applyPayloadTypeSyncFields(in.PayloadType, &payloadtype)
		statement, err := database.DB.PrepareNamed(`INSERT INTO payloadtype 
			("name",author,container_running,file_extension,mythic_encrypts,note,supported_os,supports_dynamic_loading,wrapper,agent_type,message_format,command_augment_supported_agents,message_uuid_length,use_display_params_for_cli_history,
			 c2_parameter_deviations, command_help_function, supports_multiple_c2_in_build, supports_multiple_c2_instances_in_build, supported_c2, semver, wrapper_payload_requirements, supported_translation_container)
			VALUES (:name, :author, :container_running, :file_extension, :mythic_encrypts, :note, :supported_os, :supports_dynamic_loading, :wrapper,:agent_type, :message_format, :command_augment_supported_agents, :message_uuid_length, :use_display_params_for_cli_history,
			        :c2_parameter_deviations, :command_help_function, :supports_multiple_c2_in_build, :supports_multiple_c2_instances_in_build, :supported_c2, :semver, :wrapper_payload_requirements, :supported_translation_container)
			RETURNING id`,
		)
		if err != nil {
			logging.LogError(err, "Failed to create new payloadtype statement")
			return err
		}
		defer statement.Close()
		err = statement.Get(&payloadtype.ID, payloadtype)
		if err != nil {
			logging.LogError(err, "Failed to create new payloadtype")
			return err
		}
		// resync payloads that might support it
		go reSyncPayloadTypes()

	} else if err == nil {
		// the payload exists in the database, so we need to go down the track of updating/adding/removing information
		//logging.LogDebug("Found payload", "payload", payloadtype)
		updated := payloadtype
		applyPayloadTypeSyncFields(in.PayloadType, &updated)
		updated.Deleted = false
		if !payloadTypeUnchanged(payloadtype, updated) {
			_, err = database.DB.NamedExec(`UPDATE payloadtype SET
				author=:author, container_running=:container_running, file_extension=:file_extension, mythic_encrypts=:mythic_encrypts,
				note=:note, supported_os=:supported_os, supports_dynamic_loading=:supports_dynamic_loading, wrapper=:wrapper, deleted=:deleted,
				agent_type=:agent_type, message_format=:message_format, command_augment_supported_agents=:command_augment_supported_agents,
				message_uuid_length=:message_uuid_length, use_display_params_for_cli_history=:use_display_params_for_cli_history,
				c2_parameter_deviations=:c2_parameter_deviations, command_help_function=:command_help_function,
				supports_multiple_c2_in_build=:supports_multiple_c2_in_build, supports_multiple_c2_instances_in_build=:supports_multiple_c2_instances_in_build,
				supported_c2=:supported_c2, semver=:semver, wrapper_payload_requirements=:wrapper_payload_requirements, supported_translation_container=:supported_translation_container
				WHERE id=:id`, updated,
			)
			if err != nil {
				logging.LogError(err, "Failed to update payloadtype in database")
				return err
			}
		}
		payloadtype = updated
	} else {
		logging.LogError(err, "Failed to fetch payloadtype in database while syncing")
		return err
	}
	if err := runSyncFuncsConcurrently([]func() error{
		func() error { return updatePayloadTypeC2Profiles(in, payloadtype) },
		func() error { return updatePayloadTypeCommands(in, payloadtype) },
		func() error { return updatePayloadTypeBuildParameters(in, payloadtype) },
		func() error { return updatePayloadBuildSteps(in, payloadtype) },
	}); err != nil {
		return err
	}
	err = saveContainerIcons(in.PayloadType.Name, in.PayloadType.AgentIcon, in.PayloadType.DarkModeAgentIcon)
	if err != nil {
		logging.LogError(err, "Failed to save container icons")
	}
	if in.PayloadType.TranslationContainerName != "" {
		translationContainer := databaseStructs.Translationcontainer{
			Name: in.PayloadType.TranslationContainerName,
		}
		if err := database.DB.Get(&translationContainer, `SELECT id FROM translationcontainer WHERE "name"=$1`, translationContainer.Name); err != nil {
			logging.LogError(err, "Failed to find corresponding translation container for payload type")
			go SendAllOperationsMessage(fmt.Sprintf("Failed to find translation container, %s, for %s", translationContainer.Name, payloadtype.Name), 0, "", database.MESSAGE_LEVEL_INFO, true)
		} else {
			if !payloadtype.TranslationContainerID.Valid || payloadtype.TranslationContainerID.Int64 != int64(translationContainer.ID) {
				if _, err = database.DB.Exec(`UPDATE payloadtype SET translation_container_id=$1 WHERE id=$2`, translationContainer.ID, payloadtype.ID); err != nil {
					logging.LogError(err, "Failed to associate translation container with payload type")
				} else {
					InvalidateAllCachedUUIDInfo()
				}
			} else {
				InvalidateAllCachedUUIDInfo()
			}
		}
	} else if payloadtype.TranslationContainerID.Valid {
		if _, err := database.DB.Exec(`UPDATE payloadtype SET translation_container_id=NULL WHERE id=$1`, payloadtype.ID); err != nil {
			logging.LogError(err, "Failed to update translation container status back to null")
		} else {
			InvalidateAllCachedUUIDInfo()
		}
	} else {
		InvalidateAllCachedUUIDInfo()
	}
	go SendAllOperationsMessage(fmt.Sprintf("Successfully synced %s with container version %s", payloadtype.Name, in.ContainerVersion), 0, "debug", database.MESSAGE_LEVEL_DEBUG, false)
	go ResolveAllOperationsMessageBySource(getDownContainerSource(payloadtype.Name), 0)
	checkContainerStatusAddPtChannel <- payloadtype
	if !in.ForcedSync {
		go CreateAPITokenAndSendOnStartMessage(payloadtype.Name)
	}
	if in.PayloadType.AgentType == "command_augment" {
		go updateAllCallbacksWithCommandAugments()
	}
	return nil
}

func buildBuildParameterRow(newParameter BuildParameter, payloadTypeID int, id int) (databaseStructs.Buildparameter, error) {
	row := databaseStructs.Buildparameter{
		ID:                   id,
		Name:                 newParameter.Name,
		Description:          newParameter.Description,
		Randomize:            newParameter.Randomize,
		FormatString:         newParameter.FormatString,
		VerifierRegex:        newParameter.VerifierRegex,
		Deleted:              false,
		IsCryptoType:         newParameter.IsCryptoType,
		Required:             newParameter.Required,
		ParameterType:        newParameter.ParameterType,
		PayloadTypeID:        payloadTypeID,
		GroupName:            newParameter.GroupName,
		UiPosition:           newParameter.UiPosition,
		DynamicQueryFunction: newParameter.DynamicQueryFunction,
		SupportedOS:          GetMythicJSONArrayFromStruct(newParameter.SupportedOS),
		HideConditions:       GetMythicJSONArrayFromStruct(newParameter.HideConditions),
		ChoicesDisplayNames:  GetMythicJSONTextFromStruct(newParameter.ChoicesDisplayNames),
		JSONStringSchema:     GetMythicJSONTextFromStruct(newParameter.JSONStringSchema),
		DisplayName:          newParameter.DisplayName,
	}
	defaultVal, err := getSyncToDatabaseValueForDefaultValue(newParameter.ParameterType, newParameter.DefaultValue, newParameter.Choices)
	if err != nil {
		return row, err
	}
	row.DefaultValue = defaultVal
	choices, err := getSyncToDatabaseValueForChoices(newParameter.ParameterType, newParameter.Choices, newParameter.DictionaryChoices)
	if err != nil {
		return row, err
	}
	row.Choices = choices
	return row, nil
}

func buildParameterUnchanged(existing, desired databaseStructs.Buildparameter) bool {
	return existing.Description == desired.Description &&
		existing.DefaultValue == desired.DefaultValue &&
		ptSyncJSONArrayEqual(existing.Choices, desired.Choices) &&
		existing.ParameterType == desired.ParameterType &&
		existing.Required == desired.Required &&
		existing.Randomize == desired.Randomize &&
		existing.VerifierRegex == desired.VerifierRegex &&
		existing.Deleted == desired.Deleted &&
		existing.FormatString == desired.FormatString &&
		existing.IsCryptoType == desired.IsCryptoType &&
		existing.GroupName == desired.GroupName &&
		ptSyncJSONArrayEqual(existing.SupportedOS, desired.SupportedOS) &&
		ptSyncJSONArrayEqual(existing.HideConditions, desired.HideConditions) &&
		existing.UiPosition == desired.UiPosition &&
		existing.DynamicQueryFunction == desired.DynamicQueryFunction &&
		ptSyncJSONTextEqual(existing.ChoicesDisplayNames, desired.ChoicesDisplayNames) &&
		ptSyncJSONTextEqual(existing.JSONStringSchema, desired.JSONStringSchema) &&
		existing.DisplayName == desired.DisplayName
}

func batchUpdateBuildParameters(params []databaseStructs.Buildparameter) error {
	for start := 0; start < len(params); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(params) {
			end = len(params)
		}
		chunk := params[start:end]
		var sb strings.Builder
		sb.WriteString(`UPDATE buildparameter AS bp SET
			description = v.description, default_value = v.default_value, choices = v.choices,
			parameter_type = v.parameter_type, required = v.required, randomize = v.randomize,
			verifier_regex = v.verifier_regex, deleted = v.deleted, format_string = v.format_string,
			crypto_type = v.crypto_type, group_name = v.group_name, supported_os = v.supported_os,
			hide_conditions = v.hide_conditions, ui_position = v.ui_position, dynamic_query_function = v.dynamic_query_function,
			choices_display_names = v.choices_display_names, json_string_schema = v.json_string_schema, display_name = v.display_name
			FROM (VALUES `)
		args := make([]interface{}, 0, len(chunk)*19)
		for i, p := range chunk {
			choicesStr, err := ptSyncJSONArrayDBString(p.Choices)
			if err != nil {
				return err
			}
			supportedOSStr, err := ptSyncJSONArrayDBString(p.SupportedOS)
			if err != nil {
				return err
			}
			hideConditionsStr, err := ptSyncJSONArrayDBString(p.HideConditions)
			if err != nil {
				return err
			}
			choicesDisplayNamesStr, err := ptSyncJSONTextDBString(p.ChoicesDisplayNames)
			if err != nil {
				return err
			}
			jsonStringSchemaStr, err := ptSyncJSONTextDBString(p.JSONStringSchema)
			if err != nil {
				return err
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*19 + 1
			fmt.Fprintf(&sb,
				"($%d::integer,$%d::text,$%d::text,$%d::jsonb,$%d::text,$%d::boolean,$%d::boolean,$%d::text,$%d::boolean,$%d::text,$%d::boolean,$%d::text,$%d::jsonb,$%d::jsonb,$%d::integer,$%d::text,$%d::jsonb,$%d::jsonb,$%d::text)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7,
				base+8, base+9, base+10, base+11, base+12, base+13, base+14, base+15,
				base+16, base+17, base+18,
			)
			args = append(args,
				p.ID, p.Description, p.DefaultValue, choicesStr,
				p.ParameterType, p.Required, p.Randomize, p.VerifierRegex,
				p.Deleted, p.FormatString, p.IsCryptoType, p.GroupName,
				supportedOSStr, hideConditionsStr, p.UiPosition, p.DynamicQueryFunction,
				choicesDisplayNamesStr, jsonStringSchemaStr, p.DisplayName,
			)
		}
		sb.WriteString(`) AS v(id, description, default_value, choices, parameter_type, required, randomize, verifier_regex, deleted, format_string, crypto_type, group_name, supported_os, hide_conditions, ui_position, dynamic_query_function, choices_display_names, json_string_schema, display_name)
			WHERE bp.id = v.id`)
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func batchInsertBuildParameters(params []databaseStructs.Buildparameter) error {
	for start := 0; start < len(params); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(params) {
			end = len(params)
		}
		chunk := params[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO buildparameter
			(name, description, default_value, verifier_regex, deleted,
			 required, parameter_type, payload_type_id, choices, crypto_type, randomize, format_string,
			 group_name, supported_os, hide_conditions, ui_position, dynamic_query_function,
			 choices_display_names, json_string_schema, display_name)
			VALUES `)
		args := make([]interface{}, 0, len(chunk)*20)
		for i, p := range chunk {
			choicesStr, err := ptSyncJSONArrayDBString(p.Choices)
			if err != nil {
				return err
			}
			supportedOSStr, err := ptSyncJSONArrayDBString(p.SupportedOS)
			if err != nil {
				return err
			}
			hideConditionsStr, err := ptSyncJSONArrayDBString(p.HideConditions)
			if err != nil {
				return err
			}
			choicesDisplayNamesStr, err := ptSyncJSONTextDBString(p.ChoicesDisplayNames)
			if err != nil {
				return err
			}
			jsonStringSchemaStr, err := ptSyncJSONTextDBString(p.JSONStringSchema)
			if err != nil {
				return err
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*20 + 1
			fmt.Fprintf(&sb,
				"($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9,
				base+10, base+11, base+12, base+13, base+14, base+15, base+16, base+17, base+18, base+19,
			)
			args = append(args,
				p.Name, p.Description, p.DefaultValue, p.VerifierRegex, p.Deleted,
				p.Required, p.ParameterType, p.PayloadTypeID, choicesStr, p.IsCryptoType, p.Randomize, p.FormatString,
				p.GroupName, supportedOSStr, hideConditionsStr, p.UiPosition, p.DynamicQueryFunction,
				choicesDisplayNamesStr, jsonStringSchemaStr, p.DisplayName,
			)
		}
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func updatePayloadTypeBuildParameters(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	// get all currently associated parameters for the payload build parameter
	// if a parameter is in the database but not in the sync message, delete it
	// if a parameter is in the sync message, but not in the database, add it
	// if a parameter is in both, update it
	buildParameterMutex.Lock()
	defer buildParameterMutex.Unlock()
	syncingParameters := in.PayloadType.BuildParameters
	existingParams := []databaseStructs.Buildparameter{}
	if err := database.DB.Select(&existingParams, `SELECT * FROM buildparameter WHERE payload_type_id = $1`, payloadtype.ID); err != nil {
		logging.LogError(err, "Failed to fetch build parameters for payloadtype when syncing")
		return err
	}
	syncByName := make(map[string]BuildParameter, len(syncingParameters))
	for _, p := range syncingParameters {
		if _, exists := syncByName[p.Name]; !exists {
			syncByName[p.Name] = p
		}
	}
	seenNames := make(map[string]bool, len(existingParams))
	paramsToUpdate := []databaseStructs.Buildparameter{}
	deleteIDs := []int{}
	for _, dbParam := range existingParams {
		if newParameter, ok := syncByName[dbParam.Name]; ok && !seenNames[dbParam.Name] {
			seenNames[dbParam.Name] = true
			desired, err := buildBuildParameterRow(newParameter, payloadtype.ID, dbParam.ID)
			if err != nil {
				logging.LogError(err, "Failed to prepare build parameter for update", "name", newParameter.Name)
				return err
			}
			if !buildParameterUnchanged(dbParam, desired) {
				paramsToUpdate = append(paramsToUpdate, desired)
			}
		} else {
			seenNames[dbParam.Name] = true
			if !dbParam.Deleted {
				deleteIDs = append(deleteIDs, dbParam.ID)
			}
		}
	}
	paramsToInsert := []databaseStructs.Buildparameter{}
	for _, newParameter := range syncingParameters {
		if seenNames[newParameter.Name] {
			continue
		}
		desired, err := buildBuildParameterRow(newParameter, payloadtype.ID, 0)
		if err != nil {
			logging.LogError(err, "Failed to prepare brand new build parameter", "name", newParameter.Name)
			return err
		}
		paramsToInsert = append(paramsToInsert, desired)
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`UPDATE buildparameter SET deleted=true WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			logging.LogError(err, "Failed to mark build parameters as deleted")
			return err
		}
	}
	if len(paramsToUpdate) > 0 {
		if err := batchUpdateBuildParameters(paramsToUpdate); err != nil {
			logging.LogError(err, "Failed to batch update build parameters in database")
			return err
		}
	}
	if len(paramsToInsert) > 0 {
		if err := batchInsertBuildParameters(paramsToInsert); err != nil {
			logging.LogError(err, "Failed to batch insert build parameters")
			return err
		}
	}
	return nil
}

func updatePayloadTypeC2Profiles(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	// get all currently associated c2 profiles from database
	// if profile in database but not in sync message, delete it
	// if profile in sync message, but not in database, add it
	c2ProfileMutex.Lock()
	defer c2ProfileMutex.Unlock()
	existingRows := []databaseStructs.Payloadtypec2profile{}
	if err := database.DB.Select(&existingRows, `SELECT
		payloadtypec2profile.id,
		c2profile.name "c2profile.name"
		FROM payloadtypec2profile
		JOIN c2profile ON payloadtypec2profile.c2_profile_id = c2profile.id
		WHERE payload_type_id = $1
	`, payloadtype.ID); err != nil {
		logging.LogError(err, "Failed to get payloadtypec2profile from database")
		return err
	}
	desiredSet := make(map[string]bool, len(in.PayloadType.SupportedC2Profiles))
	for _, name := range in.PayloadType.SupportedC2Profiles {
		desiredSet[name] = true
	}
	existingNames := make(map[string]bool, len(existingRows))
	deleteIDs := []int{}
	for _, row := range existingRows {
		if desiredSet[row.C2profile.Name] {
			existingNames[row.C2profile.Name] = true
		} else {
			deleteIDs = append(deleteIDs, row.ID)
		}
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM payloadtypec2profile WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			logging.LogError(err, "Failed to delete payloadtypec2profile mappings")
			return err
		}
	}
	missingNames := []string{}
	seenMissing := make(map[string]bool)
	for _, name := range in.PayloadType.SupportedC2Profiles {
		if !existingNames[name] && !seenMissing[name] {
			seenMissing[name] = true
			missingNames = append(missingNames, name)
		}
	}
	if len(missingNames) == 0 {
		return nil
	}
	foundProfiles := []databaseStructs.C2profile{}
	if err := database.DB.Select(&foundProfiles, `SELECT id, name FROM c2profile WHERE name = ANY($1)`, pq.Array(missingNames)); err != nil {
		logging.LogError(err, "Failed to get c2profiles to associate with payloadtype", "c2profiles", missingNames)
		return nil
	}
	foundByName := make(map[string]int, len(foundProfiles))
	for _, p := range foundProfiles {
		foundByName[p.Name] = p.ID
	}
	insertC2IDs := []int{}
	for _, name := range missingNames {
		if id, ok := foundByName[name]; ok {
			insertC2IDs = append(insertC2IDs, id)
		} else {
			logging.LogError(nil, "Payload Type supports C2 Profile that's not yet installed", "c2profile", name, "payloadtype", payloadtype.Name)
		}
	}
	for start := 0; start < len(insertC2IDs); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(insertC2IDs) {
			end = len(insertC2IDs)
		}
		chunk := insertC2IDs[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO payloadtypec2profile (payload_type_id, c2_profile_id) VALUES `)
		args := make([]interface{}, 0, len(chunk)*2)
		for i, c2ID := range chunk {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*2 + 1
			fmt.Fprintf(&sb, "($%d,$%d)", base, base+1)
			args = append(args, payloadtype.ID, c2ID)
		}
		sb.WriteString(` ON CONFLICT (payload_type_id, c2_profile_id) DO NOTHING`)
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			logging.LogError(err, "Failed to create new payloadtypec2profile mappings")
		}
	}
	return nil
}

func updatePayloadTypeTranslationContainer(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	if in.PayloadType.TranslationContainerName != "" {
		translationContainer := databaseStructs.Translationcontainer{
			Name: in.PayloadType.TranslationContainerName,
		}
		err := database.DB.Get(&translationContainer, `SELECT id FROM translationcontainer WHERE "name"=$1`, translationContainer.Name)
		if err != nil {
			logging.LogError(err, "Failed to find corresponding translation container for payload type")
			return err
		}
		if !payloadtype.TranslationContainerID.Valid || payloadtype.TranslationContainerID.Int64 != int64(translationContainer.ID) {
			_, err = database.DB.Exec(`UPDATE payloadtype SET translation_container_id=$1 WHERE id=$2`, translationContainer.ID, payloadtype.ID)
			if err != nil {
				logging.LogError(err, "Failed to associate translation container with payload type")
				return err
			}
		}
		// translation container information potentially changed, invalidate all the caches and re-do them with the updates
		InvalidateAllCachedUUIDInfo()
		return nil
	}
	if payloadtype.TranslationContainerID.Valid {
		_, err := database.DB.Exec(`UPDATE payloadtype SET translation_container_id=NULL WHERE id=$1`, payloadtype.ID)
		if err != nil {
			logging.LogError(err, "Failed to update translation container status back to null")
			return err
		}
	}
	// translation container information potentially changed, invalidate all the caches and re-do them with the updates
	InvalidateAllCachedUUIDInfo()
	return nil
}

type syncedCommandPair struct {
	syncCmd Command
	dbCmd   databaseStructs.Command
}

type cmdParamKey struct {
	name      string
	groupName string
}

func buildCommandAttributes(attrs CommandAttribute) databaseStructs.MythicJSONText {
	supportedOS := attrs.SupportedOS
	if len(supportedOS) == 0 {
		supportedOS = make([]string, 0)
	}
	filterByBuildParam := attrs.FilterCommandAvailabilityByAgentBuildParameters
	if len(filterByBuildParam) == 0 {
		filterByBuildParam = make(map[string]string)
	}
	attributes := map[string]interface{}{
		"supported_os":              supportedOS,
		"builtin":                   attrs.CommandIsBuiltin,
		"suggested_command":         attrs.CommandIsSuggested,
		"load_only":                 attrs.CommandCanOnlyBeLoadedLater,
		"filter_by_build_parameter": filterByBuildParam,
	}
	for k, v := range attrs.AdditionalAttributes {
		attributes[k] = v
	}
	return GetMythicJSONTextFromStruct(attributes)
}

func buildCommandRow(newCommand Command, payloadTypeID int, id int) databaseStructs.Command {
	return databaseStructs.Command{
		ID:                  id,
		Cmd:                 newCommand.Name,
		NeedsAdmin:          newCommand.NeedsAdminPermissions,
		HelpCmd:             newCommand.HelpString,
		Description:         newCommand.Description,
		PayloadTypeID:       payloadTypeID,
		Version:             int(newCommand.Version),
		SupportedUiFeatures: GetMythicJSONArrayFromStruct(newCommand.SupportedUIFeatures),
		Author:              newCommand.Author,
		Deleted:             false,
		ScriptOnly:          newCommand.ScriptOnlyCommand,
		Attributes:          buildCommandAttributes(newCommand.CommandAttributes),
	}
}

func commandUnchanged(existing, desired databaseStructs.Command) bool {
	return existing.NeedsAdmin == desired.NeedsAdmin &&
		existing.HelpCmd == desired.HelpCmd &&
		existing.Description == desired.Description &&
		existing.Version == desired.Version &&
		ptSyncJSONTextEqual(existing.Attributes, desired.Attributes) &&
		ptSyncJSONArrayEqual(existing.SupportedUiFeatures, desired.SupportedUiFeatures) &&
		existing.Author == desired.Author &&
		existing.Deleted == desired.Deleted &&
		existing.ScriptOnly == desired.ScriptOnly
}

func batchUpdateCommands(cmds []databaseStructs.Command) error {
	for start := 0; start < len(cmds); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(cmds) {
			end = len(cmds)
		}
		chunk := cmds[start:end]
		var sb strings.Builder
		sb.WriteString(`UPDATE command AS c SET
			needs_admin = v.needs_admin, help_cmd = v.help_cmd, description = v.description,
			"version" = v.version, attributes = v.attributes, supported_ui_features = v.supported_ui_features,
			author = v.author, deleted = v.deleted, script_only = v.script_only
			FROM (VALUES `)
		args := make([]interface{}, 0, len(chunk)*10)
		for i, cmd := range chunk {
			attrsStr, err := ptSyncJSONTextDBString(cmd.Attributes)
			if err != nil {
				return err
			}
			featuresStr, err := ptSyncJSONArrayDBString(cmd.SupportedUiFeatures)
			if err != nil {
				return err
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*10 + 1
			fmt.Fprintf(&sb,
				"($%d::integer,$%d::boolean,$%d::text,$%d::text,$%d::integer,$%d::jsonb,$%d::jsonb,$%d::text,$%d::boolean,$%d::boolean)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9,
			)
			args = append(args,
				cmd.ID, cmd.NeedsAdmin, cmd.HelpCmd, cmd.Description,
				cmd.Version, attrsStr, featuresStr, cmd.Author, cmd.Deleted, cmd.ScriptOnly,
			)
		}
		sb.WriteString(`) AS v(id, needs_admin, help_cmd, description, version, attributes, supported_ui_features, author, deleted, script_only)
			WHERE c.id = v.id`)
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func batchInsertCommands(pairs []syncedCommandPair) error {
	for start := 0; start < len(pairs); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(pairs) {
			end = len(pairs)
		}
		chunk := pairs[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO command
			(cmd, needs_admin, help_cmd, description, payload_type_id, "version", supported_ui_features, author, deleted, script_only, attributes)
			VALUES `)
		args := make([]interface{}, 0, len(chunk)*11)
		idxByCmd := make(map[string]int, len(chunk))
		for i, pair := range chunk {
			cmd := pair.dbCmd
			featuresStr, err := ptSyncJSONArrayDBString(cmd.SupportedUiFeatures)
			if err != nil {
				return err
			}
			attrsStr, err := ptSyncJSONTextDBString(cmd.Attributes)
			if err != nil {
				return err
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*11 + 1
			fmt.Fprintf(&sb,
				"($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10,
			)
			args = append(args,
				cmd.Cmd, cmd.NeedsAdmin, cmd.HelpCmd, cmd.Description,
				cmd.PayloadTypeID, cmd.Version, featuresStr, cmd.Author,
				cmd.Deleted, cmd.ScriptOnly, attrsStr,
			)
			idxByCmd[cmd.Cmd] = start + i
		}
		sb.WriteString(` RETURNING id, cmd`)
		rows, err := database.DB.Queryx(sb.String(), args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int
			var cmdName string
			if err := rows.Scan(&id, &cmdName); err != nil {
				rows.Close()
				return err
			}
			if idx, ok := idxByCmd[cmdName]; ok {
				pairs[idx].dbCmd.ID = id
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	return nil
}

func buildCommandParameterRow(newParameter CommandParameter, newParameterGroup ParameterGroupInfo, commandID int, id int) (databaseStructs.Commandparameters, error) {
	cliName := newParameter.CLIName
	if cliName == "" {
		cliName = strings.ReplaceAll(newParameter.Name, " ", "-")
	}
	displayName := newParameter.ModalDisplayName
	if displayName == "" {
		displayName = newParameter.Name
	}
	filterAttrs := newParameter.FilterCommandChoicesByCommandAttributes
	if len(filterAttrs) == 0 {
		filterAttrs = make(map[string]string)
	}
	row := databaseStructs.Commandparameters{
		ID:                              id,
		Name:                            newParameter.Name,
		DisplayName:                     displayName,
		CliName:                         cliName,
		Description:                     newParameter.Description,
		Choices:                         GetMythicJSONArrayFromStruct(newParameter.Choices),
		LimitCredentialsByType:          GetMythicJSONArrayFromStruct(newParameter.LimitCredentialsByType),
		SupportedAgents:                 GetMythicJSONArrayFromStruct(newParameter.SupportedAgents),
		ChoicesAreAllCommands:           newParameter.ChoicesAreAllCommands,
		ChoicesAreLoadedCommands:        newParameter.ChoicesAreLoadedCommands,
		Required:                        newParameterGroup.ParameterIsRequired,
		UiPosition:                      int(newParameterGroup.UIModalPosition),
		Type:                            string(newParameter.ParameterType),
		ParameterGroupName:              newParameterGroup.GroupName,
		CommandID:                       commandID,
		DynamicQueryFunction:            newParameter.DynamicQueryFunctionName,
		VerifierRegex:                   newParameter.VerifierRegex,
		ChoiceFilterByCommandAttributes: GetMythicJSONTextFromStruct(filterAttrs),
		SupportedAgentBuildParameters:   GetMythicJSONTextFromStruct(newParameter.SupportedAgentBuildParameters),
	}
	defaultVal, err := getSyncToDatabaseValueForDefaultValue(newParameter.ParameterType, newParameter.DefaultValue, newParameter.Choices)
	if err != nil {
		return row, err
	}
	row.DefaultValue = defaultVal
	return row, nil
}

func commandParameterUnchanged(existing, desired databaseStructs.Commandparameters) bool {
	return existing.CliName == desired.CliName &&
		existing.DisplayName == desired.DisplayName &&
		existing.Description == desired.Description &&
		ptSyncJSONArrayEqual(existing.Choices, desired.Choices) &&
		existing.DefaultValue == desired.DefaultValue &&
		ptSyncJSONArrayEqual(existing.SupportedAgents, desired.SupportedAgents) &&
		ptSyncJSONTextEqual(existing.SupportedAgentBuildParameters, desired.SupportedAgentBuildParameters) &&
		existing.ChoicesAreAllCommands == desired.ChoicesAreAllCommands &&
		existing.ChoicesAreLoadedCommands == desired.ChoicesAreLoadedCommands &&
		ptSyncJSONTextEqual(existing.ChoiceFilterByCommandAttributes, desired.ChoiceFilterByCommandAttributes) &&
		existing.DynamicQueryFunction == desired.DynamicQueryFunction &&
		existing.Required == desired.Required &&
		existing.UiPosition == desired.UiPosition &&
		existing.Type == desired.Type &&
		ptSyncJSONArrayEqual(existing.LimitCredentialsByType, desired.LimitCredentialsByType) &&
		existing.VerifierRegex == desired.VerifierRegex
}

func batchUpdateCommandParameters(params []databaseStructs.Commandparameters) error {
	for start := 0; start < len(params); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(params) {
			end = len(params)
		}
		chunk := params[start:end]
		var sb strings.Builder
		sb.WriteString(`UPDATE commandparameters AS cp SET
			cli_name = v.cli_name, display_name = v.display_name, description = v.description,
			choices = v.choices, default_value = v.default_value, supported_agents = v.supported_agents,
			supported_agent_build_parameters = v.supported_agent_build_parameters,
			choices_are_all_commands = v.choices_are_all_commands, choices_are_loaded_commands = v.choices_are_loaded_commands,
			choice_filter_by_command_attributes = v.choice_filter_by_command_attributes,
			dynamic_query_function = v.dynamic_query_function, required = v.required, ui_position = v.ui_position,
			"type" = v.type, limit_credentials_by_type = v.limit_credentials_by_type, verifier_regex = v.verifier_regex
			FROM (VALUES `)
		args := make([]interface{}, 0, len(chunk)*17)
		for i, p := range chunk {
			choicesStr, err := ptSyncJSONArrayDBString(p.Choices)
			if err != nil {
				return err
			}
			supportedAgentsStr, err := ptSyncJSONArrayDBString(p.SupportedAgents)
			if err != nil {
				return err
			}
			supportedBuildParamsStr, err := ptSyncJSONTextDBString(p.SupportedAgentBuildParameters)
			if err != nil {
				return err
			}
			choiceFilterStr, err := ptSyncJSONTextDBString(p.ChoiceFilterByCommandAttributes)
			if err != nil {
				return err
			}
			limitCredsStr, err := ptSyncJSONArrayDBString(p.LimitCredentialsByType)
			if err != nil {
				return err
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*17 + 1
			fmt.Fprintf(&sb,
				"($%d::integer,$%d::text,$%d::text,$%d::text,$%d::jsonb,$%d::text,$%d::jsonb,$%d::jsonb,$%d::boolean,$%d::boolean,$%d::jsonb,$%d::text,$%d::boolean,$%d::integer,$%d::text,$%d::jsonb,$%d::text)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8,
				base+9, base+10, base+11, base+12, base+13, base+14, base+15, base+16,
			)
			args = append(args,
				p.ID, p.CliName, p.DisplayName, p.Description,
				choicesStr, p.DefaultValue, supportedAgentsStr, supportedBuildParamsStr,
				p.ChoicesAreAllCommands, p.ChoicesAreLoadedCommands, choiceFilterStr,
				p.DynamicQueryFunction, p.Required, p.UiPosition, p.Type, limitCredsStr, p.VerifierRegex,
			)
		}
		sb.WriteString(`) AS v(id, cli_name, display_name, description, choices, default_value, supported_agents, supported_agent_build_parameters, choices_are_all_commands, choices_are_loaded_commands, choice_filter_by_command_attributes, dynamic_query_function, required, ui_position, type, limit_credentials_by_type, verifier_regex)
			WHERE cp.id = v.id`)
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func batchInsertCommandParameters(params []databaseStructs.Commandparameters) error {
	for start := 0; start < len(params); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(params) {
			end = len(params)
		}
		chunk := params[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO commandparameters
			("name", display_name, cli_name, description, command_id, choices, default_value, supported_agents, choices_are_all_commands,
			 choices_are_loaded_commands, required, ui_position, "type", choice_filter_by_command_attributes, dynamic_query_function, supported_agent_build_parameters, parameter_group_name,
			 limit_credentials_by_type, verifier_regex)
			VALUES `)
		args := make([]interface{}, 0, len(chunk)*19)
		for i, p := range chunk {
			choicesStr, err := ptSyncJSONArrayDBString(p.Choices)
			if err != nil {
				return err
			}
			supportedAgentsStr, err := ptSyncJSONArrayDBString(p.SupportedAgents)
			if err != nil {
				return err
			}
			choiceFilterStr, err := ptSyncJSONTextDBString(p.ChoiceFilterByCommandAttributes)
			if err != nil {
				return err
			}
			supportedBuildParamsStr, err := ptSyncJSONTextDBString(p.SupportedAgentBuildParameters)
			if err != nil {
				return err
			}
			limitCredsStr, err := ptSyncJSONArrayDBString(p.LimitCredentialsByType)
			if err != nil {
				return err
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*19 + 1
			fmt.Fprintf(&sb,
				"($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9,
				base+10, base+11, base+12, base+13, base+14, base+15, base+16, base+17, base+18,
			)
			args = append(args,
				p.Name, p.DisplayName, p.CliName, p.Description, p.CommandID,
				choicesStr, p.DefaultValue, supportedAgentsStr, p.ChoicesAreAllCommands,
				p.ChoicesAreLoadedCommands, p.Required, p.UiPosition, p.Type,
				choiceFilterStr, p.DynamicQueryFunction, supportedBuildParamsStr, p.ParameterGroupName,
				limitCredsStr, p.VerifierRegex,
			)
		}
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func syncAllCommandParameters(syncedCommands []syncedCommandPair, paramsByCmdID map[int][]databaseStructs.Commandparameters) error {
	deleteIDs := []int{}
	toUpdate := []databaseStructs.Commandparameters{}
	toInsert := []databaseStructs.Commandparameters{}
	for _, pair := range syncedCommands {
		existingParams := paramsByCmdID[pair.dbCmd.ID]
		syncParamsByKey := make(map[cmdParamKey]struct {
			param CommandParameter
			group ParameterGroupInfo
		})
		for _, newParam := range pair.syncCmd.CommandParameters {
			for _, newGroup := range newParam.ParameterGroupInformation {
				syncParamsByKey[cmdParamKey{name: newParam.Name, groupName: newGroup.GroupName}] = struct {
					param CommandParameter
					group ParameterGroupInfo
				}{param: newParam, group: newGroup}
			}
		}
		matchedKeys := make(map[cmdParamKey]bool, len(existingParams))
		for _, dbParam := range existingParams {
			key := cmdParamKey{name: dbParam.Name, groupName: dbParam.ParameterGroupName}
			if match, ok := syncParamsByKey[key]; ok {
				matchedKeys[key] = true
				desired, err := buildCommandParameterRow(match.param, match.group, pair.dbCmd.ID, dbParam.ID)
				if err != nil {
					logging.LogError(err, "Failed to getSyncToDatabaseValueForDefaultValue for updating command parameter")
					return err
				}
				if !commandParameterUnchanged(dbParam, desired) {
					toUpdate = append(toUpdate, desired)
				}
			} else {
				deleteIDs = append(deleteIDs, dbParam.ID)
			}
		}
		for _, newParam := range pair.syncCmd.CommandParameters {
			for _, newGroup := range newParam.ParameterGroupInformation {
				key := cmdParamKey{name: newParam.Name, groupName: newGroup.GroupName}
				if matchedKeys[key] {
					continue
				}
				desired, err := buildCommandParameterRow(newParam, newGroup, pair.dbCmd.ID, 0)
				if err != nil {
					logging.LogError(err, "Failed to getSyncToDatabaseValueForDefaultValue for brand new command parameter", "newParameter", newParam)
					return err
				}
				toInsert = append(toInsert, desired)
			}
		}
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM commandparameters WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			logging.LogError(err, "Failed to delete commandparameter mappings")
		}
	}
	if len(toUpdate) > 0 {
		if err := batchUpdateCommandParameters(toUpdate); err != nil {
			logging.LogError(err, "Failed to batch update command parameters in database")
			return err
		}
	}
	if len(toInsert) > 0 {
		if err := batchInsertCommandParameters(toInsert); err != nil {
			logging.LogError(err, "Failed to batch insert command parameters")
			return err
		}
	}
	return nil
}

func batchUpdateBaseBrowserScripts(scripts []databaseStructs.Browserscript) error {
	for start := 0; start < len(scripts); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(scripts) {
			end = len(scripts)
		}
		chunk := scripts[start:end]
		var sb strings.Builder
		sb.WriteString(`UPDATE browserscript AS b SET
			container_version = v.container_version,
			container_version_author = v.container_version_author
			FROM (VALUES `)
		args := make([]interface{}, 0, len(chunk)*3)
		for i, s := range chunk {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*3 + 1
			fmt.Fprintf(&sb, "($%d::integer,$%d::text,$%d::text)", base, base+1, base+2)
			args = append(args, s.ID, s.ContainerVersion, s.ContainerVersionAuthor)
		}
		sb.WriteString(`) AS v(id, container_version, container_version_author) WHERE b.id = v.id`)
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func batchUpdateOperatorBrowserScripts(scripts []databaseStructs.Browserscript) error {
	for start := 0; start < len(scripts); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(scripts) {
			end = len(scripts)
		}
		chunk := scripts[start:end]
		var sb strings.Builder
		sb.WriteString(`UPDATE browserscript AS b SET
			author = v.author,
			script = v.script,
			container_version = v.container_version,
			container_version_author = v.container_version_author
			FROM (VALUES `)
		args := make([]interface{}, 0, len(chunk)*5)
		for i, s := range chunk {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*5 + 1
			fmt.Fprintf(&sb, "($%d::integer,$%d::text,$%d::text,$%d::text,$%d::text)", base, base+1, base+2, base+3, base+4)
			args = append(args, s.ID, s.Author, s.Script, s.ContainerVersion, s.ContainerVersionAuthor)
		}
		sb.WriteString(`) AS v(id, author, script, container_version, container_version_author) WHERE b.id = v.id`)
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func batchInsertBrowserScripts(scripts []databaseStructs.Browserscript) error {
	for start := 0; start < len(scripts); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(scripts) {
			end = len(scripts)
		}
		chunk := scripts[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO browserscript
			(author, script, container_version, container_version_author, command_id, payload_type_id, active, user_modified, for_new_ui, operator_id)
			VALUES `)
		args := make([]interface{}, 0, len(chunk)*10)
		for i, s := range chunk {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*10 + 1
			fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base, base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9)
			args = append(args,
				s.Author, s.Script, s.ContainerVersion, s.ContainerVersionAuthor,
				s.CommandID, s.PayloadTypeID, s.Active, s.UserModified, s.ForNewUi, s.OperatorID,
			)
		}
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func syncAllCommandBrowserScripts(
	syncedCommands []syncedCommandPair,
	baseScriptsByCmdID map[int][]databaseStructs.Browserscript,
	opScriptsByCmdID map[int][]databaseStructs.Browserscript,
) error {
	deleteCmdIDs := []int{}
	baseToUpdate := []databaseStructs.Browserscript{}
	opToUpdate := []databaseStructs.Browserscript{}
	newBaseScripts := []databaseStructs.Browserscript{}

	for _, pair := range syncedCommands {
		baseScripts := baseScriptsByCmdID[pair.dbCmd.ID]
		if len(baseScripts) > 0 {
			if pair.syncCmd.AssociatedBrowserScript != nil {
				syncScript := pair.syncCmd.AssociatedBrowserScript.Script
				syncAuthor := pair.syncCmd.AssociatedBrowserScript.Author
				var lastBase databaseStructs.Browserscript
				for _, base := range baseScripts {
					if base.ContainerVersion != syncScript || base.ContainerVersionAuthor != syncAuthor {
						updated := base
						updated.ContainerVersion = syncScript
						updated.ContainerVersionAuthor = syncAuthor
						baseToUpdate = append(baseToUpdate, updated)
					}
					lastBase = base
				}
				for _, opScript := range opScriptsByCmdID[pair.dbCmd.ID] {
					updated := opScript
					if updated.ContainerVersionAuthor == updated.Author {
						updated.Author = lastBase.Author
					}
					if !updated.UserModified {
						updated.Script = syncScript
					}
					updated.ContainerVersion = syncScript
					updated.ContainerVersionAuthor = lastBase.Author
					if updated.Author != opScript.Author ||
						updated.Script != opScript.Script ||
						updated.ContainerVersion != opScript.ContainerVersion ||
						updated.ContainerVersionAuthor != opScript.ContainerVersionAuthor {
						opToUpdate = append(opToUpdate, updated)
					}
				}
			} else {
				deleteCmdIDs = append(deleteCmdIDs, pair.dbCmd.ID)
			}
		} else if pair.syncCmd.AssociatedBrowserScript != nil {
			newBaseScripts = append(newBaseScripts, databaseStructs.Browserscript{
				Author:                 pair.syncCmd.AssociatedBrowserScript.Author,
				Script:                 pair.syncCmd.AssociatedBrowserScript.Script,
				ContainerVersion:       pair.syncCmd.AssociatedBrowserScript.Script,
				ContainerVersionAuthor: pair.syncCmd.AssociatedBrowserScript.Author,
				CommandID:              pair.dbCmd.ID,
				PayloadTypeID:          pair.dbCmd.PayloadTypeID,
				Active:                 true,
				UserModified:           false,
				ForNewUi:               true,
			})
		}
	}

	if len(deleteCmdIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM browserscript WHERE command_id = ANY($1)`, pq.Array(deleteCmdIDs)); err != nil {
			logging.LogError(err, "Failed to delete browserscript mappings")
			return err
		}
	}
	if len(baseToUpdate) > 0 {
		if err := batchUpdateBaseBrowserScripts(baseToUpdate); err != nil {
			logging.LogError(err, "Failed to batch update command browserscripts in database")
			return err
		}
	}
	if len(opToUpdate) > 0 {
		if err := batchUpdateOperatorBrowserScripts(opToUpdate); err != nil {
			logging.LogError(err, "Failed to batch update operator browserscripts in database")
			return err
		}
	}
	if len(newBaseScripts) > 0 {
		operatorIDs := []int{}
		if err := database.DB.Select(&operatorIDs, `SELECT id FROM operator`); err != nil {
			logging.LogError(err, "Failed to get operators")
			return err
		}
		allToInsert := make([]databaseStructs.Browserscript, 0, len(newBaseScripts)*(1+len(operatorIDs)))
		for _, base := range newBaseScripts {
			allToInsert = append(allToInsert, base)
			for _, opID := range operatorIDs {
				opRow := base
				opRow.OperatorID = sql.NullInt64{Valid: true, Int64: int64(opID)}
				allToInsert = append(allToInsert, opRow)
			}
		}
		if err := batchInsertBrowserScripts(allToInsert); err != nil {
			logging.LogError(err, "Failed to batch insert browserscript mappings")
			return err
		}
	}
	return nil
}

func syncAllCommandMitreAttack(
	payloadTypeName string,
	syncedCommands []syncedCommandPair,
	attackByCmdID map[int][]databaseStructs.Attackcommand,
) error {
	deleteIDs := []int{}
	type pendingAttack struct {
		cmdID   int
		cmdName string
		tNum    string
	}
	missing := []pendingAttack{}
	neededTNumsSet := make(map[string]bool)
	neededTNums := []string{}

	for _, pair := range syncedCommands {
		seenTNums := make(map[string]bool)
		for _, dbAttack := range attackByCmdID[pair.dbCmd.ID] {
			if utils.SliceContains(pair.syncCmd.MitreAttackMappings, dbAttack.Attack.TNum) {
				seenTNums[dbAttack.Attack.TNum] = true
			} else {
				deleteIDs = append(deleteIDs, dbAttack.ID)
			}
		}
		for _, tNum := range pair.syncCmd.MitreAttackMappings {
			if !seenTNums[tNum] {
				seenTNums[tNum] = true
				missing = append(missing, pendingAttack{cmdID: pair.dbCmd.ID, cmdName: pair.syncCmd.Name, tNum: tNum})
				if !neededTNumsSet[tNum] {
					neededTNumsSet[tNum] = true
					neededTNums = append(neededTNums, tNum)
				}
			}
		}
	}

	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM attackcommand WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			logging.LogError(err, "Failed to delete attackcommand mappings")
			return err
		}
	}
	if len(missing) == 0 {
		return nil
	}
	foundAttacks := []databaseStructs.Attack{}
	if err := database.DB.Select(&foundAttacks, `SELECT id, t_num FROM attack WHERE t_num = ANY($1)`, pq.Array(neededTNums)); err != nil {
		logging.LogError(err, "Failed to fetch ATT&CK TNums", "t_nums", neededTNums)
		return err
	}
	attackIDByTNum := make(map[string]int, len(foundAttacks))
	for _, a := range foundAttacks {
		attackIDByTNum[a.TNum] = a.ID
	}
	toInsert := []databaseStructs.Attackcommand{}
	for _, item := range missing {
		attackID, ok := attackIDByTNum[item.tNum]
		if !ok {
			logging.LogError(sql.ErrNoRows, "Failed to find ATT&CK TNum", "t_num", item.tNum)
			SendAllOperationsMessage(
				fmt.Sprintf("%s:%s - Failed to find ATT&CK TNum: %s", payloadTypeName, item.cmdName, item.tNum),
				0, "", database.MESSAGE_LEVEL_INFO, true)
			continue
		}
		toInsert = append(toInsert, databaseStructs.Attackcommand{
			AttackID:  attackID,
			CommandID: item.cmdID,
		})
	}
	for start := 0; start < len(toInsert); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(toInsert) {
			end = len(toInsert)
		}
		chunk := toInsert[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO attackcommand (attack_id, command_id) VALUES `)
		args := make([]interface{}, 0, len(chunk)*2)
		for i, ac := range chunk {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*2 + 1
			fmt.Fprintf(&sb, "($%d,$%d)", base, base+1)
			args = append(args, ac.AttackID, ac.CommandID)
		}
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			logging.LogError(err, "Failed to batch insert MITRE ATT&CK mappings")
			return err
		}
	}
	return nil
}

func updatePayloadTypeCommands(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	// get all currently associated commands from the database
	// if a command is in the database but not in the sync message, delete it
	// if command is in the sync message, but not in the database, then add it
	// if command is in both, update it
	commandsMutex.Lock()
	defer commandsMutex.Unlock()
	existingCommands := []databaseStructs.Command{}
	if err := database.DB.Select(&existingCommands, `SELECT * FROM command WHERE payload_type_id = $1`, payloadtype.ID); err != nil {
		logging.LogError(err, "Failed to fetch commands for payloadtype when syncing")
		return err
	}

	paramsByCmdID := make(map[int][]databaseStructs.Commandparameters)
	baseScriptsByCmdID := make(map[int][]databaseStructs.Browserscript)
	opScriptsByCmdID := make(map[int][]databaseStructs.Browserscript)
	attackByCmdID := make(map[int][]databaseStructs.Attackcommand)
	if len(existingCommands) > 0 {
		var allParams []databaseStructs.Commandparameters
		var allScripts []databaseStructs.Browserscript
		var allAttacks []databaseStructs.Attackcommand
		if err := runSyncFuncsConcurrently([]func() error{
			func() error {
				if err := database.DB.Select(&allParams, `SELECT cp.*
					FROM commandparameters cp
					JOIN command c ON cp.command_id = c.id
					WHERE c.payload_type_id = $1`, payloadtype.ID); err != nil {
					logging.LogError(err, "Failed to fetch command parameters for payloadtype when syncing")
					return err
				}
				return nil
			},
			func() error {
				if err := database.DB.Select(&allScripts, `SELECT b.*
					FROM browserscript b
					JOIN command c ON b.command_id = c.id
					WHERE c.payload_type_id = $1`, payloadtype.ID); err != nil {
					logging.LogError(err, "Failed to fetch browserscripts for payloadtype when syncing")
					return err
				}
				return nil
			},
			func() error {
				if err := database.DB.Select(&allAttacks, `SELECT
					ac.id, ac.attack_id, ac.command_id, a.t_num "attack.t_num"
					FROM attackcommand ac
					JOIN attack a ON ac.attack_id = a.id
					JOIN command c ON ac.command_id = c.id
					WHERE c.payload_type_id = $1`, payloadtype.ID); err != nil {
					logging.LogError(err, "Failed to fetch attackcommand mappings for payloadtype when syncing")
					return err
				}
				return nil
			},
		}); err != nil {
			return err
		}
		for _, p := range allParams {
			paramsByCmdID[p.CommandID] = append(paramsByCmdID[p.CommandID], p)
		}
		for _, b := range allScripts {
			if b.OperatorID.Valid {
				opScriptsByCmdID[b.CommandID] = append(opScriptsByCmdID[b.CommandID], b)
			} else if b.ForNewUi {
				baseScriptsByCmdID[b.CommandID] = append(baseScriptsByCmdID[b.CommandID], b)
			}
		}
		for _, a := range allAttacks {
			attackByCmdID[a.CommandID] = append(attackByCmdID[a.CommandID], a)
		}
	}

	syncCmdByName := make(map[string]Command, len(in.CommandList))
	for _, cmd := range in.CommandList {
		if cmd.Name == "" {
			continue
		}
		if _, exists := syncCmdByName[cmd.Name]; !exists {
			syncCmdByName[cmd.Name] = cmd
		}
	}

	seenCmdNames := make(map[string]bool, len(existingCommands))
	syncedCommands := make([]syncedCommandPair, 0, len(in.CommandList))
	cmdsToUpdate := []databaseStructs.Command{}
	cmdIDsToDelete := []int{}
	for _, dbCmd := range existingCommands {
		seenCmdNames[dbCmd.Cmd] = true
		if syncCmd, ok := syncCmdByName[dbCmd.Cmd]; ok {
			desired := buildCommandRow(syncCmd, payloadtype.ID, dbCmd.ID)
			if !commandUnchanged(dbCmd, desired) {
				cmdsToUpdate = append(cmdsToUpdate, desired)
			}
			syncedCommands = append(syncedCommands, syncedCommandPair{syncCmd: syncCmd, dbCmd: desired})
		} else if !dbCmd.Deleted {
			cmdIDsToDelete = append(cmdIDsToDelete, dbCmd.ID)
		}
	}

	newCmdPairs := []syncedCommandPair{}
	for _, syncCmd := range in.CommandList {
		if syncCmd.Name == "" || seenCmdNames[syncCmd.Name] {
			continue
		}
		desired := buildCommandRow(syncCmd, payloadtype.ID, 0)
		newCmdPairs = append(newCmdPairs, syncedCommandPair{syncCmd: syncCmd, dbCmd: desired})
	}

	if len(cmdIDsToDelete) > 0 {
		if _, err := database.DB.Exec(`UPDATE command SET deleted=true WHERE id = ANY($1)`, pq.Array(cmdIDsToDelete)); err != nil {
			logging.LogError(err, "Failed to mark commands as deleted in database")
			return err
		}
	}
	if len(cmdsToUpdate) > 0 {
		if err := batchUpdateCommands(cmdsToUpdate); err != nil {
			logging.LogError(err, "Failed to batch update commands in database")
			return err
		}
	}
	if len(newCmdPairs) > 0 {
		if err := batchInsertCommands(newCmdPairs); err != nil {
			logging.LogError(err, "Failed to batch insert new commands")
			return err
		}
		syncedCommands = append(syncedCommands, newCmdPairs...)
	}

	if len(syncedCommands) == 0 {
		return nil
	}
	return runSyncFuncsConcurrently([]func() error{
		func() error { return syncAllCommandParameters(syncedCommands, paramsByCmdID) },
		func() error {
			return syncAllCommandBrowserScripts(syncedCommands, baseScriptsByCmdID, opScriptsByCmdID)
		},
		func() error { return syncAllCommandMitreAttack(in.PayloadType.Name, syncedCommands, attackByCmdID) },
	})
}

func buildStepsEqual(existing []databaseStructs.PayloadBuildStep, incoming []BuildStep) bool {
	if len(existing) != len(incoming) {
		return false
	}
	for i, step := range incoming {
		if existing[i].StepNumber != i ||
			existing[i].StepName != step.StepName ||
			existing[i].StepDescription != step.StepDescription {
			return false
		}
	}
	return true
}

func updatePayloadBuildSteps(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	existingSteps := []databaseStructs.PayloadBuildStep{}
	if err := database.DB.Select(&existingSteps, `SELECT id, step_name, step_description, step_number
		FROM payload_build_step
		WHERE payloadtype_id = $1 AND payload_id IS NULL
		ORDER BY step_number ASC, id ASC`, payloadtype.ID); err != nil {
		logging.LogError(err, "Failed to fetch existing build steps")
		return err
	}
	if buildStepsEqual(existingSteps, in.PayloadType.BuildSteps) {
		return nil
	}
	if len(existingSteps) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM payload_build_step
			WHERE payloadtype_id = $1 AND payload_id IS NULL`, payloadtype.ID); err != nil {
			logging.LogError(err, "Failed to remove old build steps")
			return err
		}
	}
	for start := 0; start < len(in.PayloadType.BuildSteps); start += ptSyncBatchSize {
		end := start + ptSyncBatchSize
		if end > len(in.PayloadType.BuildSteps) {
			end = len(in.PayloadType.BuildSteps)
		}
		chunk := in.PayloadType.BuildSteps[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO payload_build_step
			(payloadtype_id, step_name, step_description, start_time, step_number)
			VALUES `)
		args := make([]interface{}, 0, len(chunk)*5)
		for i, step := range chunk {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i*5 + 1
			fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d)", base, base+1, base+2, base+3, base+4)
			args = append(args, payloadtype.ID, step.StepName, step.StepDescription, sql.NullTime{}, start+i)
		}
		if _, err := database.DB.Exec(sb.String(), args...); err != nil {
			logging.LogError(err, "Failed to batch create payload build steps")
			return err
		}
	}
	return nil
}

func updateAllCallbacksWithCommandAugments() {
	callbacks := []databaseStructs.Callback{}
	err := database.DB.Select(&callbacks, `SELECT
    	callback.id, callback.operator_id,
    	payload.os "payload.os",
    	payloadtype.Name "payload.payloadtype.name"
    	FROM callback
    	JOIN payload on callback.registered_payload_id = payload.id
    	JOIN payloadtype ON payload.payload_type_id = payloadtype.id`)
	if err != nil {
		logging.LogError(err, "failed to get callbacks for updating with newly synced command augmentation container")
		return
	}
	for _, callback := range callbacks {
		addCommandAugmentsToCallback(callback.ID, callback.Payload.Os, callback.Payload.Payloadtype.Name, callback.OperatorID, RabbitMQAuthContext{})
	}

}
func reSyncPayloadTypes() {
	payloadTypes := []databaseStructs.Payloadtype{}
	err := database.DB.Select(&payloadTypes, `SELECT
		"name", supported_c2, id, supported_translation_container, translation_container_id
		FROM payloadtype`)
	if err != nil {
		logging.LogError(err, "Failed to fetch payload types from database")
		return
	}
	for _, pt := range payloadTypes {
		if len(pt.SupportedC2.StructValue()) > 0 {
			err = updatePayloadTypeC2Profiles(PayloadTypeSyncMessage{
				PayloadType: PayloadType{
					Name:                pt.Name,
					SupportedC2Profiles: pt.SupportedC2.StructStringValue(),
				},
			},
				pt,
			)
			if err != nil {
				logging.LogError(err, "Failed to update payload type c2 mapping")
			}
		}
		err = updatePayloadTypeTranslationContainer(PayloadTypeSyncMessage{
			PayloadType: PayloadType{
				Name:                     pt.Name,
				TranslationContainerName: pt.SupportedTranslationContainer,
			},
		}, pt)
		if err != nil {
			logging.LogError(err, "Failed to update payload type translation mapping")
		}
	}
}
