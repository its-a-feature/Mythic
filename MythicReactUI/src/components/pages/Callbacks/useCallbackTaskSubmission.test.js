import React, {act} from "react";
import {createRoot} from "react-dom/client";
import {useMutation} from "@apollo/client";
import {TaskParametersDialog} from "./TaskParametersDialog";
import {useTaskReferenceSubmitter} from "./taskingReferences";
import {useCallbackTaskSubmission} from "./useCallbackTaskSubmission";

jest.mock("@apollo/client", () => ({
    gql: jest.fn(),
    useMutation: jest.fn(),
}));
jest.mock("../../MythicComponents/MythicDialog", () => ({
    MythicDialog: ({innerDialog}) => innerDialog,
}));
jest.mock("../../utilities/Snackbar", () => ({snackActions: {error: jest.fn()}}));
jest.mock("./TaskParametersDialog", () => ({
    TaskParametersDialog: jest.fn(() => null),
}));
jest.mock("./taskingReferences", () => ({
    useTaskReferenceSubmitter: jest.fn(),
}));

const command = {
    id: 1,
    cmd: "example",
    payloadtype: {name: "command-payload"},
    commandparameters: [
        {name: "value", cli_name: "v", display_name: "Value", parameter_group_name: "Custom", required: true},
    ],
};
const callback = {callbackID: 10, displayID: 5, payloadtype: "callback-payload"};

describe("callback task submission", () => {
    const submitTask = jest.fn();
    let root;
    let input;
    let previousActEnvironment;

    function TaskingHarness(props) {
        const {taskingInputProps, taskingDialogs} = useCallbackTaskSubmission(props);
        input = taskingInputProps;
        return taskingDialogs;
    }

    function render(options = {}) {
        // eslint-disable-next-line testing-library/no-unnecessary-act -- ReactDOM requires act around root.render.
        act(() => root.render(<TaskingHarness {...callback} {...options} />));
    }

    beforeEach(() => {
        previousActEnvironment = window.IS_REACT_ACT_ENVIRONMENT;
        window.IS_REACT_ACT_ENVIRONMENT = true;
        jest.clearAllMocks();
        root = createRoot(document.createElement("div"));
        useMutation.mockReturnValue([jest.fn()]);
        useTaskReferenceSubmitter.mockReturnValue({submitTask, dialog: null});
    });

    afterEach(() => {
        act(() => root.unmount());
        window.IS_REACT_ACT_ENVIRONMENT = previousActEnvironment;
    });

    test("preserves edited CLI metadata and references when submitting to multiple callbacks", () => {
        render({callbackDisplayIDs: [12, 13]});
        act(() => input.changeSelectedToken({token_id: 7}));
        const parsed = {v: "example value", _: []};
        const references = [{example: "reference"}];
        act(() => input.onSubmitCommandLine(
            'example -v "example value"', command, parsed, false, ["Custom"], "modal",
            {selected_task_references: references},
        ));
        expect(submitTask).toHaveBeenCalledWith(expect.objectContaining({
            variables: {
                callback_display_ids: [12, 13],
                token_id: 7,
                command: "example",
                params: '{"v":"example value"}',
                original_params: '-v "example value"',
                parameter_group_name: "Custom",
                payload_type: "command-payload",
                tasking_location: "modal_modified",
                selected_task_references: references,
            },
        }));
        expect(parsed).toHaveProperty("_");
    });

    test("opens the parameter dialog for missing arguments and restores it after reference review", () => {
        render({callbackDisplayIDs: [12, 13]});
        act(() => input.onSubmitCommandLine("example", command, {}, false, ["Custom"], "parsed_cli"));
        expect(submitTask).not.toHaveBeenCalled();
        render({callbackDisplayIDs: [14]});
        const [dialog] = TaskParametersDialog.mock.calls.at(-1);
        expect(dialog.command).toMatchObject({id: command.id, parsedParameters: {}, groupName: "Custom"});
        const references = [{example: "reference"}];
        act(() => dialog.onSubmit("example", '{"v":"value"}', ["file"], "Custom", "command-payload", {
            selectedTaskReferences: references,
        }));
        const [{variables, onTaskReferenceReviewCancel}] = submitTask.mock.calls[0];
        expect(variables).toMatchObject({
            callback_display_ids: [12, 13],
            files: ["file"],
            parameter_group_name: "Custom",
            tasking_location: "modal",
            selected_task_references: references,
        });
        act(() => onTaskReferenceReviewCancel(variables));
        const [reopenedDialog] = TaskParametersDialog.mock.calls.at(-1);
        expect(reopenedDialog.command).toMatchObject({
            parsedParameters: {v: "value"},
            groupName: "Custom",
            taskReferenceOptions: {selected_task_references: references},
        });
    });

    test.each([
        [undefined, {callback_display_id: 5}, undefined, "callback-payload"],
        [[12, 13], {callback_display_ids: [12, 13]}, {payloadtype: {name: "alias-payload"}}, "alias-payload"],
    ])("submits aliases for callback selection %j", (callbackDisplayIDs, target, alias, payloadType) => {
        render({callbackDisplayIDs});
        act(() => input.onSubmitAliasCommandLine("  alias-name\t argument  ", alias));
        expect(submitTask).toHaveBeenCalledWith(expect.objectContaining({
            variables: expect.objectContaining({
                ...target,
                command: "alias-name",
                params: "argument",
                parameter_group_name: "Default",
                tasking_location: "alias",
                payload_type: payloadType,
            }),
        }));
    });

    test("preserves empty arguments for parameterless commands and blocks an empty bulk selection", () => {
        const parameterless = {...command, commandparameters: []};
        render();
        act(() => input.onSubmitCommandLine("example", parameterless, {}, false, [], "browserscript"));
        expect(submitTask).toHaveBeenCalledWith(expect.objectContaining({
            variables: expect.objectContaining({
                callback_display_id: 5,
                params: "",
                parameter_group_name: "Default",
                tasking_location: "browserscript_modified",
            }),
        }));

        render({callbackDisplayIDs: []});
        act(() => input.onSubmitCommandLine("example", parameterless, {}, false, [], "parsed_cli"));
        act(() => input.onSubmitAliasCommandLine("alias-name"));
        expect(submitTask).toHaveBeenCalledTimes(1);
    });
});
