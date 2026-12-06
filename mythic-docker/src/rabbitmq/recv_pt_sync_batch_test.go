package rabbitmq

import (
	"testing"

	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

func TestPtSyncJSONSemanticEquality(t *testing.T) {
	// Postgres jsonb reorders keys by length then lexicographically and inserts spaces.
	pgJSONB := databaseStructs.MythicJSONText(`{"builtin": true, "load_only": false, "supported_os": ["windows", "linux"], "suggested_command": false, "filter_by_build_parameter": {"mode": "default", "arch": "x64"}}`)
	goJSON := databaseStructs.MythicJSONText(`{"builtin":true,"filter_by_build_parameter":{"arch":"x64","mode":"default"},"load_only":false,"suggested_command":false,"supported_os":["windows","linux"]}`)
	if !ptSyncJSONTextEqual(pgJSONB, goJSON) {
		t.Fatalf("expected semantically identical jsonb and compact json to compare equal")
	}

	// Changing a nested value must be detected.
	changedGoJSON := databaseStructs.MythicJSONText(`{"builtin":true,"filter_by_build_parameter":{"arch":"x86","mode":"default"},"load_only":false,"suggested_command":false,"supported_os":["windows","linux"]}`)
	if ptSyncJSONTextEqual(pgJSONB, changedGoJSON) {
		t.Fatalf("expected nested value change to compare unequal")
	}

	// JSON null vs empty object must compare unequal.
	if ptSyncJSONTextEqual(databaseStructs.MythicJSONText(`null`), databaseStructs.MythicJSONText(`{}`)) {
		t.Fatalf("expected json null and empty object to compare unequal")
	}

	// Empty MythicJSONText normalizes to "{}" via Value().
	if !ptSyncJSONTextEqual(databaseStructs.MythicJSONText(nil), databaseStructs.MythicJSONText(`{}`)) {
		t.Fatalf("expected empty MythicJSONText to equal empty object")
	}

	// MythicJSONArray normalizes nil/null/empty (< 5 bytes) to "[]" via Value().
	if !ptSyncJSONArrayEqual(databaseStructs.MythicJSONArray(`[]`), GetMythicJSONArrayFromStruct([]string(nil))) {
		t.Fatalf("expected empty jsonb array to equal nil string slice array")
	}
	if !ptSyncJSONArrayEqual(databaseStructs.MythicJSONArray(`["windows", "linux"]`), GetMythicJSONArrayFromStruct([]string{"windows", "linux"})) {
		t.Fatalf("expected jsonb spaced array to equal compact json array")
	}
	// Array element order is significant.
	if ptSyncJSONArrayEqual(databaseStructs.MythicJSONArray(`["windows", "linux"]`), GetMythicJSONArrayFromStruct([]string{"linux", "windows"})) {
		t.Fatalf("expected reordered array elements to compare unequal")
	}
}

func TestPtSyncCommandDiffing(t *testing.T) {
	syncCmd := Command{
		Name:                  "shell",
		NeedsAdminPermissions: false,
		HelpString:            "shell <cmd>",
		Description:           "Run a shell command",
		Version:               2,
		SupportedUIFeatures:   []string{"process_browser:list"},
		Author:                "tester",
		ScriptOnlyCommand:     false,
		CommandAttributes: CommandAttribute{
			SupportedOS:      []string{"linux"},
			CommandIsBuiltin: true,
			FilterCommandAvailabilityByAgentBuildParameters: map[string]string{"os": "linux"},
		},
	}
	desired := buildCommandRow(syncCmd, 7, 42)
	existing := desired
	// Simulate Postgres jsonb formatting read back from DB.
	existing.Attributes = databaseStructs.MythicJSONText(`{"builtin": true, "load_only": false, "supported_os": ["linux"], "suggested_command": false, "filter_by_build_parameter": {"os": "linux"}}`)
	existing.SupportedUiFeatures = databaseStructs.MythicJSONArray(`["process_browser:list"]`)

	if !commandUnchanged(existing, desired) {
		t.Fatalf("expected unchanged command with jsonb formatting to compare equal")
	}

	// Soft-deleted row coming back must trigger an update.
	existing.Deleted = true
	if commandUnchanged(existing, desired) {
		t.Fatalf("expected soft-deleted command returning in sync to require update")
	}
	existing.Deleted = false

	// Version bump must trigger an update.
	existing.Version = 1
	if commandUnchanged(existing, desired) {
		t.Fatalf("expected version change to require update")
	}
}

func TestPtSyncNormalizesCommandAttributeDefaults(t *testing.T) {
	want := databaseStructs.MythicJSONText(`{"supported_os":[],"filter_by_build_parameter":{},
		"builtin":false,"suggested_command":false,"load_only":false}`)
	for _, tc := range []struct {
		name string
		id   int
	}{
		{name: "insert"},
		{name: "update", id: 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := buildCommandRow(Command{}, 7, tc.id)
			if !ptSyncJSONTextEqual(command.Attributes, want) {
				t.Fatalf("command attributes = %s, want %s", command.Attributes, want)
			}

			parameter, err := buildCommandParameterRow(
				CommandParameter{ParameterType: COMMAND_PARAMETER_TYPE_STRING, DefaultValue: ""},
				ParameterGroupInfo{}, 7, tc.id,
			)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(parameter.ChoiceFilterByCommandAttributes); got != "{}" {
				t.Fatalf("parameter attribute filter = %s, want {}", got)
			}
		})
	}
}

func TestPtSyncCommandParameterDiffing(t *testing.T) {
	param := CommandParameter{
		Name:          "target host",
		ParameterType: COMMAND_PARAMETER_TYPE_STRING,
		Description:   "Host to query",
		Choices:       nil,
		DefaultValue:  "localhost",
	}
	group := ParameterGroupInfo{
		ParameterIsRequired: true,
		GroupName:           "Default",
		UIModalPosition:     1,
	}
	desired, err := buildCommandParameterRow(param, group, 10, 99)
	if err != nil {
		t.Fatalf("buildCommandParameterRow failed: %v", err)
	}
	if desired.CliName != "target-host" || desired.DisplayName != "target host" {
		t.Fatalf("unexpected default CLI/display names: cli=%q display=%q", desired.CliName, desired.DisplayName)
	}

	existing := desired
	existing.Choices = databaseStructs.MythicJSONArray(`[]`)
	existing.SupportedAgents = databaseStructs.MythicJSONArray(`[]`)
	existing.LimitCredentialsByType = databaseStructs.MythicJSONArray(`[]`)
	existing.ChoiceFilterByCommandAttributes = databaseStructs.MythicJSONText(`{}`)
	existing.SupportedAgentBuildParameters = databaseStructs.MythicJSONText(`null`)

	if !commandParameterUnchanged(existing, desired) {
		t.Fatalf("expected unchanged command parameter to compare equal")
	}

	existing.VerifierRegex = "^[a-z]+$"
	if commandParameterUnchanged(existing, desired) {
		t.Fatalf("expected verifier_regex change to require update")
	}
}

func TestPtSyncBuildParameterDiffing(t *testing.T) {
	param := BuildParameter{
		Name:                "mode",
		DisplayName:         "Execution Mode",
		Description:         "Select build mode",
		Required:            true,
		ParameterType:       BUILD_PARAMETER_TYPE_CHOOSE_ONE,
		Choices:             []string{"exe", "dll"},
		DefaultValue:        "exe",
		GroupName:           "Output",
		SupportedOS:         []string{"Windows"},
		UiPosition:          2,
		ChoicesDisplayNames: map[string]string{"exe": "Executable", "dll": "Dynamic Library"},
		JSONStringSchema:    map[string]interface{}{"type": "object", "required": []string{"mode"}},
		HideConditions:      []HideCondition{{Name: "arch", Operand: "eq", Value: "x86"}},
	}
	desired, err := buildBuildParameterRow(param, 3, 15)
	if err != nil {
		t.Fatalf("buildBuildParameterRow failed: %v", err)
	}

	existing := desired
	// Simulate Postgres jsonb key reordering and spacing.
	existing.Choices = databaseStructs.MythicJSONArray(`["exe", "dll"]`)
	existing.SupportedOS = databaseStructs.MythicJSONArray(`["Windows"]`)
	existing.HideConditions = databaseStructs.MythicJSONArray(`[{"name": "arch", "value": "x86", "choices": null, "operand": "eq"}]`)
	existing.ChoicesDisplayNames = databaseStructs.MythicJSONText(`{"dll": "Dynamic Library", "exe": "Executable"}`)
	existing.JSONStringSchema = databaseStructs.MythicJSONText(`{"type": "object", "required": ["mode"]}`)

	if !buildParameterUnchanged(existing, desired) {
		t.Fatalf("expected unchanged v4 build parameter with jsonb formatting to compare equal")
	}

	// Each v4-added buildparameter field must trigger an update when changed.
	changedDisplay := existing
	changedDisplay.DisplayName = "Build Mode"
	if buildParameterUnchanged(changedDisplay, desired) {
		t.Fatalf("expected display_name change to require update")
	}

	changedChoiceLabels := existing
	changedChoiceLabels.ChoicesDisplayNames = databaseStructs.MythicJSONText(`{"dll": "DLL", "exe": "Executable"}`)
	if buildParameterUnchanged(changedChoiceLabels, desired) {
		t.Fatalf("expected choices_display_names change to require update")
	}

	changedSchema := existing
	changedSchema.JSONStringSchema = databaseStructs.MythicJSONText(`{"type": "string"}`)
	if buildParameterUnchanged(changedSchema, desired) {
		t.Fatalf("expected json_string_schema change to require update")
	}

	// Soft-deleted row returning must trigger an update.
	deletedRow := existing
	deletedRow.Deleted = true
	if buildParameterUnchanged(deletedRow, desired) {
		t.Fatalf("expected soft-deleted build parameter returning in sync to require update")
	}
}

func TestPtSyncPayloadTypeDiffing(t *testing.T) {
	in := PayloadType{
		Name:          "athena",
		FileExtension: "exe",
		Author:        "checkymander",
		SupportedOS:   []string{"Windows", "Linux"},
		Wrapper:       true,
		WrapperPayloadRequirements: []WrapperPayloadRequirement{
			{When: map[string]string{"arch": "x64"}, Requires: map[string]string{"format": "shellcode"}},
		},
		Description:               "Athena agent",
		SupportedC2Profiles:       []string{"http", "websocket"},
		MythicEncryptsData:        true,
		SupportsDynamicLoading:    true,
		MessageFormat:             "",
		AgentType:                 "",
		MessageUUIDLength:         0,
		SemVer:                    "1.4.3",
		SupportsMultipleC2InBuild: true,
	}
	desired := databaseStructs.Payloadtype{ID: 1}
	applyPayloadTypeSyncFields(in, &desired)

	existing := desired
	existing.SupportedOs = databaseStructs.MythicJSONArray(`["Windows", "Linux"]`)
	existing.SupportedC2 = databaseStructs.MythicJSONArray(`["http", "websocket"]`)
	existing.CommandAugmentSupportedAgents = databaseStructs.MythicJSONArray(`[]`)
	existing.WrapperPayloadRequirements = databaseStructs.MythicJSONArray(`[{"when": {"arch": "x64"}, "requires": {"format": "shellcode"}}]`)
	existing.C2ParameterDeviations = databaseStructs.MythicJSONText(`null`)

	if !payloadTypeUnchanged(existing, desired) {
		t.Fatalf("expected unchanged payloadtype to compare equal")
	}

	// Changing v4 wrapper_payload_requirements must trigger an update.
	changedReq := existing
	changedReq.WrapperPayloadRequirements = databaseStructs.MythicJSONArray(`[{"when": {"arch": "x86"}, "requires": {"format": "shellcode"}}]`)
	if payloadTypeUnchanged(changedReq, desired) {
		t.Fatalf("expected wrapper_payload_requirements change to require update")
	}

	// Container returning after being marked down must trigger an update.
	existing.ContainerRunning = false
	if payloadTypeUnchanged(existing, desired) {
		t.Fatalf("expected container_running transition from false to true to require update")
	}
}
