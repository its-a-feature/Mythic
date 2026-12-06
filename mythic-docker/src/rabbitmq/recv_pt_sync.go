package rabbitmq

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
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

func syncPayloadTypeDefinition(in PayloadType) (databaseStructs.Payloadtype, bool, error) {
	var existing databaseStructs.Payloadtype
	err := database.DB.Get(&existing, `SELECT * FROM payloadtype WHERE name = $1`, in.Name)
	newPayloadType := errors.Is(err, sql.ErrNoRows)
	if err != nil && !newPayloadType {
		return existing, false, fmt.Errorf("fetch payload type for sync: %w", err)
	}

	desired := existing
	applyPayloadTypeSyncFields(in, &desired)
	desired.Deleted = false
	if !newPayloadType && payloadTypeUnchanged(existing, desired) {
		return desired, false, nil
	}

	query, args, err := database.DB.BindNamed(`INSERT INTO payloadtype
		(name, author, container_running, file_extension, mythic_encrypts, note, supported_os,
		 supports_dynamic_loading, wrapper, agent_type, message_format, command_augment_supported_agents,
		 message_uuid_length, use_display_params_for_cli_history, c2_parameter_deviations, command_help_function,
		 supports_multiple_c2_in_build, supports_multiple_c2_instances_in_build, supported_c2, semver,
		 wrapper_payload_requirements, supported_translation_container, deleted)
		VALUES (:name, :author, :container_running, :file_extension, :mythic_encrypts, :note, :supported_os,
		 :supports_dynamic_loading, :wrapper, :agent_type, :message_format, :command_augment_supported_agents,
		 :message_uuid_length, :use_display_params_for_cli_history, :c2_parameter_deviations, :command_help_function,
		 :supports_multiple_c2_in_build, :supports_multiple_c2_instances_in_build, :supported_c2, :semver,
		 :wrapper_payload_requirements, :supported_translation_container, false)
		ON CONFLICT (name) DO UPDATE SET
			author = EXCLUDED.author, container_running = EXCLUDED.container_running,
			file_extension = EXCLUDED.file_extension, mythic_encrypts = EXCLUDED.mythic_encrypts,
			note = EXCLUDED.note, supported_os = EXCLUDED.supported_os,
			supports_dynamic_loading = EXCLUDED.supports_dynamic_loading, wrapper = EXCLUDED.wrapper,
			agent_type = EXCLUDED.agent_type, message_format = EXCLUDED.message_format,
			command_augment_supported_agents = EXCLUDED.command_augment_supported_agents,
			message_uuid_length = EXCLUDED.message_uuid_length,
			use_display_params_for_cli_history = EXCLUDED.use_display_params_for_cli_history,
			c2_parameter_deviations = EXCLUDED.c2_parameter_deviations, command_help_function = EXCLUDED.command_help_function,
			supports_multiple_c2_in_build = EXCLUDED.supports_multiple_c2_in_build,
			supports_multiple_c2_instances_in_build = EXCLUDED.supports_multiple_c2_instances_in_build,
			supported_c2 = EXCLUDED.supported_c2, semver = EXCLUDED.semver,
			wrapper_payload_requirements = EXCLUDED.wrapper_payload_requirements,
			supported_translation_container = EXCLUDED.supported_translation_container, deleted = false
		RETURNING id, translation_container_id`, desired)
	if err != nil {
		return desired, false, fmt.Errorf("bind payload type sync parameters: %w", err)
	}
	if err := database.DB.Get(&desired, query, args...); err != nil {
		return desired, false, fmt.Errorf("save payload type for sync: %w", err)
	}
	return desired, newPayloadType, nil
}

func syncPayloadTypeChildren(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	return runSyncFuncsConcurrently([]func() error{
		func() error { return updatePayloadTypeC2Profiles(in, payloadtype) },
		func() error { return updatePayloadTypeCommands(in, payloadtype) },
		func() error { return updatePayloadTypeBuildParameters(in, payloadtype) },
		func() error { return updatePayloadBuildSteps(in, payloadtype) },
	})
}

func payloadTypeSync(in PayloadTypeSyncMessage) error {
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
	payloadtype, newPayloadType, err := syncPayloadTypeDefinition(in.PayloadType)
	if err != nil {
		return err
	}
	if newPayloadType {
		go reSyncPayloadTypes()
	}
	if err := syncPayloadTypeChildren(in, payloadtype); err != nil {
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

func updatePayloadTypeBuildParameters(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	buildParameterMutex.Lock()
	defer buildParameterMutex.Unlock()

	var existing []databaseStructs.Buildparameter
	if err := database.DB.Select(&existing, `SELECT * FROM buildparameter WHERE payload_type_id = $1`, payloadtype.ID); err != nil {
		return fmt.Errorf("fetch build parameters for payload type sync: %w", err)
	}
	existingByName := make(map[string]databaseStructs.Buildparameter, len(existing))
	for _, row := range existing {
		existingByName[row.Name] = row
	}

	changed := make([]databaseStructs.Buildparameter, 0, len(in.PayloadType.BuildParameters))
	seenNames := make(map[string]bool, len(in.PayloadType.BuildParameters))
	for _, parameter := range in.PayloadType.BuildParameters {
		// Keep the first definition for each name, as for existing parameters.
		if seenNames[parameter.Name] {
			continue
		}
		seenNames[parameter.Name] = true

		previous, exists := existingByName[parameter.Name]
		desired, err := buildBuildParameterRow(parameter, payloadtype.ID, previous.ID)
		if err != nil {
			return fmt.Errorf("prepare build parameter %q: %w", parameter.Name, err)
		}
		if !exists || !buildParameterUnchanged(previous, desired) {
			changed = append(changed, desired)
		}
	}

	var deleteIDs []int
	for _, row := range existing {
		if !seenNames[row.Name] && !row.Deleted {
			deleteIDs = append(deleteIDs, row.ID)
		}
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`UPDATE buildparameter SET deleted = true WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			return fmt.Errorf("mark build parameters as deleted: %w", err)
		}
	}

	for batch := range slices.Chunk(changed, ptSyncBatchSize) {
		_, err := database.DB.NamedExec(`INSERT INTO buildparameter
			(name, description, default_value, verifier_regex, deleted, required, parameter_type, payload_type_id,
			 choices, crypto_type, randomize, format_string, group_name, supported_os, hide_conditions, ui_position,
			 dynamic_query_function, choices_display_names, json_string_schema, display_name)
			VALUES (:name, :description, :default_value, :verifier_regex, false, :required, :parameter_type, :payload_type_id,
			 :choices, :crypto_type, :randomize, :format_string, :group_name, :supported_os, :hide_conditions, :ui_position,
			 :dynamic_query_function, :choices_display_names, :json_string_schema, :display_name)
			ON CONFLICT (payload_type_id, name) DO UPDATE SET
				description = EXCLUDED.description, default_value = EXCLUDED.default_value,
				verifier_regex = EXCLUDED.verifier_regex, deleted = false, required = EXCLUDED.required,
				parameter_type = EXCLUDED.parameter_type, choices = EXCLUDED.choices, crypto_type = EXCLUDED.crypto_type,
				randomize = EXCLUDED.randomize, format_string = EXCLUDED.format_string, group_name = EXCLUDED.group_name,
				supported_os = EXCLUDED.supported_os, hide_conditions = EXCLUDED.hide_conditions,
				ui_position = EXCLUDED.ui_position, dynamic_query_function = EXCLUDED.dynamic_query_function,
				choices_display_names = EXCLUDED.choices_display_names, json_string_schema = EXCLUDED.json_string_schema,
				display_name = EXCLUDED.display_name`, batch)
		if err != nil {
			return fmt.Errorf("save build parameters for payload type sync: %w", err)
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
	if attrs.SupportedOS == nil {
		attrs.SupportedOS = []string{}
	}
	if attrs.FilterCommandAvailabilityByAgentBuildParameters == nil {
		attrs.FilterCommandAvailabilityByAgentBuildParameters = map[string]string{}
	}
	attributes := map[string]any{
		"supported_os":              attrs.SupportedOS,
		"builtin":                   attrs.CommandIsBuiltin,
		"suggested_command":         attrs.CommandIsSuggested,
		"load_only":                 attrs.CommandCanOnlyBeLoadedLater,
		"filter_by_build_parameter": attrs.FilterCommandAvailabilityByAgentBuildParameters,
	}
	maps.Copy(attributes, attrs.AdditionalAttributes)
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

func batchUpsertCommands(commands []databaseStructs.Command) (map[string]int, error) {
	idsByName := make(map[string]int, len(commands))
	for batch := range slices.Chunk(commands, ptSyncBatchSize) {
		rows, err := database.DB.NamedQuery(`INSERT INTO command
			(cmd, payload_type_id, needs_admin, help_cmd, description, "version",
			 supported_ui_features, author, deleted, script_only, attributes)
			VALUES (:cmd, :payload_type_id, :needs_admin, :help_cmd, :description, :version,
			 :supported_ui_features, :author, false, :script_only, :attributes)
			ON CONFLICT (cmd, payload_type_id) DO UPDATE SET
				needs_admin = EXCLUDED.needs_admin, help_cmd = EXCLUDED.help_cmd,
				description = EXCLUDED.description, "version" = EXCLUDED."version",
				supported_ui_features = EXCLUDED.supported_ui_features, author = EXCLUDED.author,
				deleted = false, script_only = EXCLUDED.script_only, attributes = EXCLUDED.attributes
			RETURNING id, cmd`, batch)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int
			var name string
			err = rows.Scan(&id, &name)
			if err != nil {
				rows.Close()
				return nil, err
			}
			idsByName[name] = id
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	for _, command := range commands {
		if _, ok := idsByName[command.Cmd]; !ok {
			return nil, fmt.Errorf("upsert did not return an ID for command %q", command.Cmd)
		}
	}
	return idsByName, nil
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
	if filterAttrs == nil {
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
		Type:                            newParameter.ParameterType,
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

func syncAllCommandParameters(syncedCommands []syncedCommandPair, paramsByCmdID map[int][]databaseStructs.Commandparameters) error {
	var deleteIDs []int
	var changed []databaseStructs.Commandparameters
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
					changed = append(changed, desired)
				}
			} else {
				deleteIDs = append(deleteIDs, dbParam.ID)
			}
		}
		seenNewKeys := make(map[cmdParamKey]bool)
		for _, newParam := range pair.syncCmd.CommandParameters {
			for _, newGroup := range newParam.ParameterGroupInformation {
				key := cmdParamKey{name: newParam.Name, groupName: newGroup.GroupName}
				if matchedKeys[key] {
					continue
				}
				if seenNewKeys[key] {
					return fmt.Errorf("duplicate new parameter %q in group %q for command %q",
						newParam.Name, newGroup.GroupName, pair.syncCmd.Name)
				}
				seenNewKeys[key] = true
				desired, err := buildCommandParameterRow(newParam, newGroup, pair.dbCmd.ID, 0)
				if err != nil {
					logging.LogError(err, "Failed to getSyncToDatabaseValueForDefaultValue for brand new command parameter", "newParameter", newParam)
					return err
				}
				changed = append(changed, desired)
			}
		}
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM commandparameters WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			logging.LogError(err, "Failed to delete commandparameter mappings")
		}
	}
	for batch := range slices.Chunk(changed, ptSyncBatchSize) {
		_, err := database.DB.NamedExec(`INSERT INTO commandparameters
			(name, command_id, parameter_group_name, display_name, cli_name, description, choices, default_value,
			 supported_agents, choices_are_all_commands, choices_are_loaded_commands, required, ui_position, "type",
			 choice_filter_by_command_attributes, dynamic_query_function, supported_agent_build_parameters,
			 limit_credentials_by_type, verifier_regex)
			VALUES (:name, :command_id, :parameter_group_name, :display_name, :cli_name, :description, :choices, :default_value,
			 :supported_agents, :choices_are_all_commands, :choices_are_loaded_commands, :required, :ui_position, :type,
			 :choice_filter_by_command_attributes, :dynamic_query_function, :supported_agent_build_parameters,
			 :limit_credentials_by_type, :verifier_regex)
			ON CONFLICT (command_id, name, parameter_group_name) DO UPDATE SET
				display_name = EXCLUDED.display_name, cli_name = EXCLUDED.cli_name, description = EXCLUDED.description,
				choices = EXCLUDED.choices, default_value = EXCLUDED.default_value, supported_agents = EXCLUDED.supported_agents,
				choices_are_all_commands = EXCLUDED.choices_are_all_commands, choices_are_loaded_commands = EXCLUDED.choices_are_loaded_commands,
				required = EXCLUDED.required, ui_position = EXCLUDED.ui_position, "type" = EXCLUDED."type",
				choice_filter_by_command_attributes = EXCLUDED.choice_filter_by_command_attributes,
				dynamic_query_function = EXCLUDED.dynamic_query_function,
				supported_agent_build_parameters = EXCLUDED.supported_agent_build_parameters,
				limit_credentials_by_type = EXCLUDED.limit_credentials_by_type, verifier_regex = EXCLUDED.verifier_regex`, batch)
		if err != nil {
			return fmt.Errorf("save command parameters for payload type sync: %w", err)
		}
	}
	return nil
}

func batchUpsertBrowserScripts(scripts []databaseStructs.Browserscript) error {
	for batch := range slices.Chunk(scripts, ptSyncBatchSize) {
		_, err := database.DB.NamedExec(`INSERT INTO browserscript AS current
			(author, script, container_version, container_version_author, command_id, payload_type_id,
			 active, user_modified, for_new_ui, operator_id)
			VALUES (:author, :script, :container_version, :container_version_author, :command_id, :payload_type_id,
			 :active, :user_modified, :for_new_ui, :operator_id)
			ON CONFLICT (command_id, operator_id, for_new_ui) DO UPDATE SET
				author = CASE
					WHEN current.operator_id IS NOT NULL AND current.author = current.container_version_author
					THEN EXCLUDED.container_version_author
					ELSE current.author
				END,
				script = CASE
					WHEN current.operator_id IS NOT NULL AND NOT current.user_modified
					THEN EXCLUDED.container_version
					ELSE current.script
				END,
				container_version = EXCLUDED.container_version,
				container_version_author = EXCLUDED.container_version_author`, batch)
		if err != nil {
			return fmt.Errorf("save browserscripts for payload type sync: %w", err)
		}
	}
	return nil
}

func syncAllCommandBrowserScripts(
	syncedCommands []syncedCommandPair,
	baseScriptByCmdID map[int]databaseStructs.Browserscript,
	opScriptsByCmdID map[int][]databaseStructs.Browserscript,
) error {
	var deleteCmdIDs, scriptCmdIDs []int
	var changed []databaseStructs.Browserscript

	for _, pair := range syncedCommands {
		commandID := pair.dbCmd.ID
		incoming := pair.syncCmd.AssociatedBrowserScript
		base, exists := baseScriptByCmdID[commandID]
		if incoming == nil {
			if exists {
				deleteCmdIDs = append(deleteCmdIDs, commandID)
			}
			continue
		}

		scriptCmdIDs = append(scriptCmdIDs, commandID)
		if !exists {
			changed = append(changed, databaseStructs.Browserscript{
				Author:                 incoming.Author,
				Script:                 incoming.Script,
				ContainerVersion:       incoming.Script,
				ContainerVersionAuthor: incoming.Author,
				CommandID:              commandID,
				PayloadTypeID:          pair.dbCmd.PayloadTypeID,
				Active:                 true,
				ForNewUi:               true,
			})
			continue
		}
		if base.ContainerVersion != incoming.Script || base.ContainerVersionAuthor != incoming.Author {
			base.ContainerVersion = incoming.Script
			base.ContainerVersionAuthor = incoming.Author
			changed = append(changed, base)
		}
		for _, operatorScript := range opScriptsByCmdID[commandID] {
			updated := operatorScript
			if updated.Author == updated.ContainerVersionAuthor {
				updated.Author = base.Author
			}
			if !updated.UserModified {
				updated.Script = incoming.Script
			}
			updated.ContainerVersion = incoming.Script
			updated.ContainerVersionAuthor = base.Author
			if updated.Author != operatorScript.Author || updated.Script != operatorScript.Script ||
				updated.ContainerVersion != operatorScript.ContainerVersion ||
				updated.ContainerVersionAuthor != operatorScript.ContainerVersionAuthor {
				changed = append(changed, updated)
			}
		}
	}

	if len(deleteCmdIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM browserscript WHERE command_id = ANY($1)`, pq.Array(deleteCmdIDs)); err != nil {
			return fmt.Errorf("delete browserscript mappings: %w", err)
		}
	}
	if err := batchUpsertBrowserScripts(changed); err != nil {
		return err
	}
	if len(scriptCmdIDs) > 0 {
		// Base scripts must exist before reading operators. Account creation can
		// also insert copies, so leave any row created concurrently in place.
		_, err := database.DB.Exec(`INSERT INTO browserscript
			(author, script, container_version, container_version_author, command_id, payload_type_id, for_new_ui, operator_id)
			SELECT base.container_version_author, base.container_version, base.container_version,
				base.container_version_author, base.command_id, base.payload_type_id, true, op.id
			FROM browserscript AS base
			CROSS JOIN operator AS op
			WHERE base.command_id = ANY($1) AND base.operator_id IS NULL AND base.for_new_ui
				AND NOT EXISTS (
					SELECT 1 FROM browserscript AS existing
					WHERE existing.command_id = base.command_id AND existing.operator_id = op.id AND existing.for_new_ui
				)
			ON CONFLICT (command_id, operator_id, for_new_ui) DO NOTHING`, pq.Array(scriptCmdIDs))
		if err != nil {
			logging.LogError(err, "Failed to fill in missing operator browserscripts")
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
	for batch := range slices.Chunk(toInsert, ptSyncBatchSize) {
		_, err := database.DB.NamedExec(`INSERT INTO attackcommand (attack_id, command_id)
			VALUES (:attack_id, :command_id)
			ON CONFLICT (command_id, attack_id) DO NOTHING`, batch)
		if err != nil {
			return fmt.Errorf("save MITRE ATT&CK mappings for payload type sync: %w", err)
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
	baseScriptByCmdID := make(map[int]databaseStructs.Browserscript)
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
				baseScriptByCmdID[b.CommandID] = b
			}
		}
		for _, a := range allAttacks {
			attackByCmdID[a.CommandID] = append(attackByCmdID[a.CommandID], a)
		}
	}

	existingByName := make(map[string]databaseStructs.Command, len(existingCommands))
	for _, command := range existingCommands {
		existingByName[command.Cmd] = command
	}
	seen := make(map[string]bool, len(in.CommandList))
	syncedCommands := make([]syncedCommandPair, 0, len(in.CommandList))
	changed := make([]databaseStructs.Command, 0, len(in.CommandList))
	for _, command := range in.CommandList {
		if command.Name == "" {
			continue
		}
		previous, exists := existingByName[command.Name]
		if seen[command.Name] {
			if !exists {
				return fmt.Errorf("duplicate new command %q", command.Name)
			}
			continue
		}
		seen[command.Name] = true
		desired := buildCommandRow(command, payloadtype.ID, previous.ID)
		if !exists || !commandUnchanged(previous, desired) {
			changed = append(changed, desired)
		}
		syncedCommands = append(syncedCommands, syncedCommandPair{syncCmd: command, dbCmd: desired})
	}

	var deleteIDs []int
	for _, command := range existingCommands {
		if !seen[command.Cmd] && !command.Deleted {
			deleteIDs = append(deleteIDs, command.ID)
		}
	}
	if len(deleteIDs) > 0 {
		if _, err := database.DB.Exec(`UPDATE command SET deleted = true WHERE id = ANY($1)`, pq.Array(deleteIDs)); err != nil {
			return fmt.Errorf("mark commands as deleted: %w", err)
		}
	}
	idsByName, err := batchUpsertCommands(changed)
	if err != nil {
		return fmt.Errorf("save commands for payload type sync: %w", err)
	}
	for i := range syncedCommands {
		if id, ok := idsByName[syncedCommands[i].dbCmd.Cmd]; ok {
			syncedCommands[i].dbCmd.ID = id
		}
	}

	if len(syncedCommands) == 0 {
		return nil
	}
	return runSyncFuncsConcurrently([]func() error{
		func() error { return syncAllCommandParameters(syncedCommands, paramsByCmdID) },
		func() error {
			return syncAllCommandBrowserScripts(syncedCommands, baseScriptByCmdID, opScriptsByCmdID)
		},
		func() error { return syncAllCommandMitreAttack(in.PayloadType.Name, syncedCommands, attackByCmdID) },
	})
}

func updatePayloadBuildSteps(in PayloadTypeSyncMessage, payloadtype databaseStructs.Payloadtype) error {
	var existing []databaseStructs.PayloadBuildStep
	if err := database.DB.Select(&existing, `SELECT id, step_number, step_name, step_description
		FROM payload_build_step WHERE payloadtype_id = $1 AND payload_id IS NULL`, payloadtype.ID); err != nil {
		return fmt.Errorf("fetch payload build step templates: %w", err)
	}

	steps := in.PayloadType.BuildSteps
	unchanged := make([]bool, len(steps))
	var obsoleteIDs []int
	for _, previous := range existing {
		position := previous.StepNumber
		if position < 0 || position >= len(steps) {
			obsoleteIDs = append(obsoleteIDs, previous.ID)
			continue
		}
		step := steps[position]
		unchanged[position] = previous.StepName == step.StepName && previous.StepDescription == step.StepDescription
	}
	if len(obsoleteIDs) > 0 {
		if _, err := database.DB.Exec(`DELETE FROM payload_build_step
			WHERE payloadtype_id = $1 AND payload_id IS NULL AND id = ANY($2)`,
			payloadtype.ID, pq.Array(obsoleteIDs)); err != nil {
			return fmt.Errorf("remove obsolete payload build step templates: %w", err)
		}
	}

	var changed []databaseStructs.PayloadBuildStep
	for position, step := range steps {
		if !unchanged[position] {
			changed = append(changed, databaseStructs.PayloadBuildStep{
				PayloadTypeID:   sql.NullInt64{Int64: int64(payloadtype.ID), Valid: true},
				StepNumber:      position,
				StepName:        step.StepName,
				StepDescription: step.StepDescription,
			})
		}
	}
	for batch := range slices.Chunk(changed, ptSyncBatchSize) {
		_, err := database.DB.NamedExec(`INSERT INTO payload_build_step
			(payloadtype_id, payload_id, step_number, step_name, step_description)
			VALUES (:payloadtype_id, NULL, :step_number, :step_name, :step_description)
			ON CONFLICT (payloadtype_id, step_number) WHERE payload_id IS NULL AND payloadtype_id IS NOT NULL
			DO UPDATE SET step_name = EXCLUDED.step_name, step_description = EXCLUDED.step_description`, batch)
		if err != nil {
			return fmt.Errorf("save payload build step templates: %w", err)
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
