import React from "react";
import {useMutation} from "@apollo/client";
import {MythicDialog} from "../../MythicComponents/MythicDialog";
import {snackActions} from "../../utilities/Snackbar";
import {createTaskingMutation} from "./CallbackMutations";
import {TaskParametersDialog} from "./TaskParametersDialog";
import {useTaskReferenceSubmitter} from "./taskingReferences";

function hasParsedParameter(parameter, parsed) {
    return [parameter.cli_name, parameter.name, parameter.display_name].some(name => name in parsed);
}

function getTaskReferenceEditParameters(params) {
    try {
        const parsed = JSON.parse(params);
        if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
            return parsed;
        }
    } catch {
        // The task has no structured parameters to restore.
    }
    return {};
}

export function useCallbackTaskSubmission({
    callbackID, displayID, payloadtype, payloadtype_id, operation_id, callbackDisplayIDs, onTaskCreated,
}) {
    const [parameterDraft, setParameterDraft] = React.useState(null);
    const [tokenID, setTokenID] = React.useState(undefined);
    const [createTask] = useMutation(createTaskingMutation, {
        update: (_cache, {data}, {variables}) => {
            if (data.createTask.status === "error") {
                snackActions.error(data.createTask.error);
            } else {
                onTaskCreated?.(data.createTask.id, variables);
            }
        },
        onError: console.error,
    });
    const {submitTask, dialog: taskReferenceDialog} = useTaskReferenceSubmitter(createTask);

    const changeSelectedToken = (token) => setTokenID(token?.token_id);
    const targetVariables = callbackDisplayIDs === undefined
        ? {callback_display_id: displayID, token_id: tokenID}
        : {callback_display_ids: callbackDisplayIDs, token_id: tokenID};

    const submit = (target, task, commandInfo) => {
        submitTask({
            variables: {...target, ...task},
            onTaskReferenceReviewCancel: commandInfo?.id ? (pendingVariables) => {
                setParameterDraft({
                    target,
                    commandInfo: {
                        ...commandInfo,
                        parsedParameters: getTaskReferenceEditParameters(pendingVariables.params),
                        groupName: pendingVariables.parameter_group_name || commandInfo.groupName,
                        taskReferenceOptions: {
                            ...commandInfo.taskReferenceOptions,
                            selected_task_references: pendingVariables.selected_task_references ??
                                commandInfo.taskReferenceOptions?.selected_task_references ?? [],
                        },
                    },
                });
            } : undefined,
        });
    };

    const onSubmitCommandLine = (message, cmd, parsed, forcePopup, groupNames, previousLocation, referenceOptions = {}) => {
        if (callbackDisplayIDs?.length === 0) {
            return;
        }
        const params = message.trim().split(" ").slice(1).join(" ").trim();
        let taskingLocation = "parsed_cli";
        if (previousLocation.includes("modal")) {
            taskingLocation = "modal_modified";
        } else if (previousLocation.includes("browserscript")) {
            taskingLocation = "browserscript_modified";
        }
        const task = {
            command: cmd.cmd,
            tasking_location: taskingLocation,
            payload_type: cmd.payloadtype?.name,
            selected_task_references: referenceOptions.selected_task_references,
        };
        if (cmd.commandparameters.length === 0) {
            submit(targetVariables, {...task, params, parameter_group_name: "Default"});
            return;
        }

        const [groupName] = groupNames;
        const needsParameters = cmd.commandparameters.some(parameter =>
            groupNames.includes(parameter.parameter_group_name) &&
            (parameter.parameter_type === "File" || (groupNames.length === 1 && parameter.required)) &&
            !hasParsedParameter(parameter, parsed)
        );
        if (forcePopup || groupNames.length > 1 || needsParameters) {
            setParameterDraft({
                target: targetVariables,
                commandInfo: {...cmd, parsedParameters: parsed, groupName, taskReferenceOptions: referenceOptions},
            });
            return;
        }

        const parsedParameters = {...parsed};
        delete parsedParameters._;
        submit(targetVariables, {
            ...task,
            params: JSON.stringify(parsedParameters),
            original_params: params,
            parameter_group_name: groupName,
        }, {...cmd, parsedParameters, groupName, taskReferenceOptions: referenceOptions});
    };

    const onSubmitAliasCommandLine = (message, alias) => {
        if (callbackDisplayIDs?.length === 0) {
            return;
        }
        const trimmed = message.trim();
        const [command] = trimmed.split(/\s+/, 1);
        submit(targetVariables, {
            command,
            params: trimmed.slice(command.length).trim(),
            parameter_group_name: "Default",
            tasking_location: "alias",
            payload_type: alias?.payloadtype?.name || payloadtype,
        });
    };

    const closeParameters = () => setParameterDraft(null);
    const submitParameters = (command, params, files, groupName, payloadType, metadata = {}) => {
        const {target, commandInfo} = parameterDraft;
        closeParameters();
        submit(target, {
            command,
            params,
            files,
            tasking_location: "modal",
            parameter_group_name: groupName,
            payload_type: payloadType,
            selected_task_references: [
                ...(commandInfo.taskReferenceOptions?.selected_task_references || []),
                ...(metadata.selectedTaskReferences || []),
            ],
        }, commandInfo);
    };

    const taskingDialogs = (
        <>
            {taskReferenceDialog}
            {parameterDraft &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={true} onClose={closeParameters}
                    innerDialog={<TaskParametersDialog command={parameterDraft.commandInfo} callback_id={callbackID}
                        callback_display_id={displayID} payloadtype_id={payloadtype_id} operation_id={operation_id}
                        onSubmit={submitParameters} onClose={closeParameters}
                    />}
                />
            }
        </>
    );
    return {taskingInputProps: {onSubmitCommandLine, onSubmitAliasCommandLine, changeSelectedToken}, taskingDialogs};
}
