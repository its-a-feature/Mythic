import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import React, {useCallback, useContext} from 'react';
import {createPortal} from 'react-dom';
import {gql, useQuery, useSubscription, useMutation, useLazyQuery, useReactiveVar} from '@apollo/client';
import Typography from '@mui/material/Typography';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import MenuItem from '@mui/material/MenuItem';
import createLayout, {getSourcePosition, getTargetPosition} from "../Callbacks/C2PathDialog";
import {ReactFlow,
    applyEdgeChanges,
    applyNodeChanges,
    Controls,
    Handle,
    ReactFlowProvider,
    useReactFlow,
    useUpdateNodeInternals
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import {useTheme} from '@mui/material/styles';
import {MythicDialog} from "../../MythicComponents/MythicDialog";
import {snackActions} from "../../utilities/Snackbar";
import 'ace-builds/src-noconflict/mode-json';
import 'ace-builds/src-noconflict/theme-monokai';
import 'ace-builds/src-noconflict/theme-xcode';
import "ace-builds/src-noconflict/ext-searchbox";
import {MythicPageHeader} from "../../MythicComponents/MythicPageHeader";
import {MythicEmptyState, MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";
import {getMythicStatusConfig, MythicStatusChip} from "../../MythicComponents/MythicStatusChip";
import {MythicChip, SquareChip} from "../../MythicComponents/MythicChip";
import TextField from '@mui/material/TextField';
import {meState} from "../../../cache";
import { MythicTimestamp } from "../../MythicComponents/MythicTimestamp";
import {MeContext} from "../../App";
import {
    EventGroupInstanceDetailDialog,
    EventStepDetailDialog,
    EventStepInstanceDetailDialog
} from "./EventGroupInstanceDetailDialog";


const getEventSteps = gql`
query GetEventSteps($eventgroup_id: Int!) {
  eventstep(where: {eventgroup_id: {_eq: $eventgroup_id}, deleted: {_eq: false}}) {
    id
    environment
    name
    description
    depends_on
    action
    action_data
    inputs
    outputs
    user_interaction
    order
  }
}
 `;
const sub_eventstepinstance = gql`
subscription GetEventStepInstances($eventgroupinstance_id: Int!) {
  eventstepinstance_stream(cursor: {initial_value: {updated_at: "1970-01-01"}, ordering: ASC}, batch_size: 50, where: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}}) {
    id
    eventstep {
        name
        id
        description
        depends_on
        order
        action
        user_interaction
    }
    eventgroupinstance {
        operator {
            id
            username
            account_type
        }
    }
    eventgroupinstance_id
    created_at
    updated_at
    end_timestamp
    status
    order
    user_interaction
    user_interaction_response
    user_interaction_resolved_by
    user_interaction_resolved_at
  }
}
 `;


const retryFromEventStepMutation = gql`
mutation retryFromEventStep($eventstepinstance_id: Int!, $retry_all_groups: Boolean){
    eventingTriggerRetryFromStep(eventstepinstance_id: $eventstepinstance_id, retry_all_groups: $retry_all_groups){
        status
        error
    }
}
`;
const submitEventStepUserInteractionMutation = gql`
mutation submitEventStepUserInteraction($eventstepinstance_id: Int!, $approved: Boolean, $inputs: jsonb, $comment: String) {
    eventingStepUserInteractionSubmit(eventstepinstance_id: $eventstepinstance_id, approved: $approved, inputs: $inputs, comment: $comment) {
        status
        error
    }
}
`;
const getEventStepInstancesForUserInteraction = gql`
query getEventStepInstancesForUserInteraction($eventgroupinstance_id: Int!, $statuses: [String!]) {
    eventstepinstance(where: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}, status: {_in: $statuses}}, order_by: {order: asc}) {
        id
        eventstep {
            name
            id
            description
            depends_on
            order
            action
            user_interaction
        }
        eventgroupinstance {
            operator {
                id
                username
                account_type
            }
        }
        eventgroupinstance_id
        created_at
        updated_at
        end_timestamp
        status
        order
        user_interaction
        user_interaction_response
        user_interaction_resolved_by
        user_interaction_resolved_at
    }
}
`;

export const GetTimeDuration = ({data, customStyle}) => {
    const theme = useTheme();
    const me = useContext(MeContext);
    if(!data){
        return (
            <Typography style={{
                fontSize: theme.typography.pxToRem(12),
                color: theme.palette.text.secondary,
                float: "right",
                ...customStyle
            }}>
            </Typography>
        )
    }
    return (
        <Typography style={{
            fontSize: theme.typography.pxToRem(12),
            color: theme.palette.text.secondary,
            float: "right",
            ...customStyle
        }}>
            {data?.end_timestamp === null ? (
                data?.status === "queued" ? (
                    "Waiting..."
                ) : (
                    <MythicTimestamp
                        interval={1000}
                        withTitle
                        titleFormat={"YYYY-MM-DD HH:mm:ss"}
                        fromNow
                        ago
                    >
                        {data?.created_at + "Z"}
                    </MythicTimestamp>
                )

            ) : (
                <MythicTimestamp
                    duration
                    endTime={data?.end_timestamp ?? data.updated_at}
                    withTitle
                    serverSkew={me?.user?.server_skew}
                    titleFormat={"YYYY-MM-DD HH:mm:ss"}
                >
                    {data?.created_at + "Z"}
                </MythicTimestamp>
            )}
        </Typography>
    )
}
const getStatusClass = (status) => {
    switch(status || ""){
        case "success":
            return "success";
        case "running":
            return "running";
        case "error":
            return "error";
        case "cancelled":
            return "cancelled";
        case "skipped":
            return "skipped";
        case "awaiting_approval":
            return "awaiting_approval";
        case "input_needed":
            return "input_needed";
        default:
            return "waiting";
    }
}
const hasEventingStatus = (status) => status !== undefined && status !== null && status !== "";
const getEventingDisplayStatus = (status) => hasEventingStatus(status) ? status : "configured";
const getEventingStatusClass = (status) => hasEventingStatus(status) ? getStatusClass(status) : "configured";
export const EventingDetailSquareChipWrapper = ({label, value}) => (
    value === undefined || value === null || value === "" ? null :
        <SquareChip
            label={`${label}: ${value}`}
        />
)


export const eventingUserInteractionStatuses = ["awaiting_approval", "input_needed"];
export const eventStepNeedsUserInteraction = (step) => eventingUserInteractionStatuses.includes(step?.status);
const getUserInteractionConfig = (step) => {
    const config = step?.user_interaction || step?.eventstep?.user_interaction || {};
    return config && typeof config === "object" ? config : {};
}
const normalizeUserInteractionInputs = (config) => {
    const inputs = config?.inputs || [];
    if(Array.isArray(inputs)){
        return inputs.filter((input) => input && typeof input === "object").map((input) => ({...input}));
    }
    if(inputs && typeof inputs === "object"){
        return Object.entries(inputs).map(([name, value]) => {
            if(value && typeof value === "object" && !Array.isArray(value)){
                return {name, ...value};
            }
            return {name, default_value: value};
        });
    }
    return [];
}
const getInteractionInputDefault = (field) => {
    const defaultValue = field?.default_value;
    if(defaultValue === undefined || defaultValue === null){
        return "";
    }
    if(field?.type === "ChooseOne"){
        const serializedDefault = serializeUserInteractionValue(defaultValue);
        const matchingChoice = getUserInteractionChoiceOptions(field).find((choice) => choice.serializedValue === serializedDefault);
        return matchingChoice?.serializedValue || "";
    }
    if(typeof defaultValue === "string"){
        return defaultValue;
    }
    return JSON.stringify(defaultValue);
}
const serializeUserInteractionValue = (value) => {
    if(value === undefined || value === null){
        return "";
    }
    if(typeof value === "string"){
        return value;
    }
    try{
        return JSON.stringify(value);
    }catch(error){
        return String(value);
    }
}
const getUserInteractionChoiceOptions = (field) => {
    const choices = field?.choices || field?.options || [];
    const normalizeChoice = (choice, index) => {
        if(choice && typeof choice === "object" && !Array.isArray(choice)){
            const hasValue = Object.prototype.hasOwnProperty.call(choice, "value");
            const value = hasValue ? choice.value : choice;
            const label = choice.label === undefined || choice.label === null ? serializeUserInteractionValue(value) : String(choice.label);
            return {
                label,
                value,
                serializedValue: serializeUserInteractionValue(value),
            };
        }
        return {
            label: choice === undefined || choice === null ? `Choice ${index + 1}` : String(choice),
            value: choice,
            serializedValue: serializeUserInteractionValue(choice),
        };
    }
    if(Array.isArray(choices)){
        return choices.map(normalizeChoice);
    }
    if(choices && typeof choices === "object"){
        return Object.entries(choices).map(([label, value]) => ({
            label,
            value,
            serializedValue: serializeUserInteractionValue(value),
        }));
    }
    return [];
}
const coerceUserInteractionInputs = (fields, values) => {
    const coercedValues = {};
    for(const field of fields){
        const name = field?.name || "";
        if(name === ""){
            continue;
        }
        const value = values[name];
        const type = (field?.type || "string").toLowerCase();
        if(value === undefined || value === null || value === ""){
            coercedValues[name] = value || "";
            continue;
        }
        if(type === "number"){
            const numberValue = Number(value);
            if(Number.isNaN(numberValue)){
                throw new Error(`${name} must be a number`);
            }
            coercedValues[name] = numberValue;
        }else if(type === "boolean"){
            coercedValues[name] = value === true || String(value).toLowerCase() === "true";
        }else if(type === "json"){
            coercedValues[name] = JSON.parse(value);
        }else if(type === "ChooseOne"){
            const selectedChoice = getUserInteractionChoiceOptions(field).find((choice) => choice.serializedValue === value);
            if(selectedChoice === undefined){
                throw new Error(`${name} must be one of the available choices`);
            }
            coercedValues[name] = selectedChoice.value;
        }else{
            coercedValues[name] = value;
        }
    }
    return coercedValues;
}
const getUserInteractionStepName = (step) => step?.eventstep?.name || step?.name || `Step ${step?.id || ""}`.trim();
const getUserInteractionStepAction = (step) => step?.eventstep?.action || step?.action || "";
const getUserInteractionPrompt = (config, key, fallback) => {
    const value = config?.[key];
    return typeof value === "string" && value.trim().length > 0 ? value : fallback;
}
const getUserInteractionBotApprovalApprover = (config) => {
    const approver = config?.approval_policy?.bot_context?.approver;
    return approver === "lead" ? "lead" : "operator";
}
const getNextUserInteractionStepId = (steps, currentStepId) => {
    if(steps.length === 0){
        return 0;
    }
    const currentIndex = steps.findIndex((step) => `${step.id}` === `${currentStepId}`);
    if(currentIndex === -1 || currentIndex >= steps.length - 1){
        return steps[0].id;
    }
    return steps[currentIndex + 1].id;
}
export const EventStepUserInteractionDialog = ({onClose, onResolved, selectedEventGroupInstance, selectedStep, steps}) => {
    const me = useReactiveVar(meState);
    const [resolvedStepIds, setResolvedStepIds] = React.useState([]);
    const [selectedStepId, setSelectedStepId] = React.useState(selectedStep?.id || 0);
    const shouldFetchSteps = !steps && selectedEventGroupInstance > 0;
    const {data, loading, refetch} = useQuery(getEventStepInstancesForUserInteraction, {
        variables: {eventgroupinstance_id: selectedEventGroupInstance, statuses: eventingUserInteractionStatuses},
        fetchPolicy: "no-cache",
        skip: !shouldFetchSteps,
    });
    const sourceSteps = React.useMemo(() => {
        if(steps){
            return steps;
        }
        if(data?.eventstepinstance){
            return data.eventstepinstance;
        }
        if(selectedStep){
            return [selectedStep];
        }
        return [];
    }, [steps, data?.eventstepinstance, selectedStep]);
    const waitingSteps = React.useMemo(() => {
        return sourceSteps.filter((step) => eventStepNeedsUserInteraction(step) && !resolvedStepIds.includes(step.id));
    }, [sourceSteps, resolvedStepIds]);
    React.useEffect(() => {
        if(selectedStep?.id && waitingSteps.some((step) => `${step.id}` === `${selectedStep.id}`)){
            setSelectedStepId(selectedStep.id);
            return;
        }
        if(waitingSteps.length > 0 && !waitingSteps.some((step) => `${step.id}` === `${selectedStepId}`)){
            setSelectedStepId(waitingSteps[0].id);
        }
    }, [selectedStep?.id, waitingSteps, selectedStepId]);
    const activeStep = waitingSteps.find((step) => `${step.id}` === `${selectedStepId}`) || waitingSteps[0];
    const config = React.useMemo(() => getUserInteractionConfig(activeStep), [activeStep]);
    const inputFields = React.useMemo(() => normalizeUserInteractionInputs(config), [config]);
    const approvalRequired = Boolean(config?.approval_required);
    const inputRequired = Boolean(config?.input_required) || inputFields.length > 0;
    const [inputValues, setInputValues] = React.useState({});
    const [comment, setComment] = React.useState("");
    const [submitInteraction] = useMutation(submitEventStepUserInteractionMutation, {
        onCompleted: (data) => {
            if(data.eventingStepUserInteractionSubmit.status === "success"){
                snackActions.success("Submitted eventing step response");
            }else{
                snackActions.error(data.eventingStepUserInteractionSubmit.error);
            }
        },
        onError: (data) => {
            console.log(data);
            snackActions.error("Failed to submit eventing step response");
        }
    });
    React.useEffect(() => {
        const nextValues = inputFields.reduce((prev, field) => {
            if(!field?.name){
                return prev;
            }
            return {...prev, [field.name]: getInteractionInputDefault(field)};
        }, {});
        setInputValues(nextValues);
        setComment("");
    }, [activeStep?.id, inputFields]);
    if(loading && waitingSteps.length === 0){
        return (
            <>
                <EventingDialogTitle title="User Interaction" subtitle="Loading waiting eventing steps..." />
                <DialogContent dividers={true} className="mythic-eventing-user-interaction-dialog-content bg-surface-muted">
                    <MythicLoadingState compact title="Loading interaction request" description="Fetching waiting step details." minHeight={180} />
                </DialogContent>
                <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                    <MythicActionButton compact onClick={onClose} variant="outlined">Close</MythicActionButton>
                </DialogActions>
            </>
        )
    }
    if(waitingSteps.length === 0 || !activeStep){
        return (
            <>
                <EventingDialogTitle title="User Interaction" subtitle="No eventing steps are currently waiting for approval or input." />
                <DialogContent dividers={true} className="mythic-eventing-user-interaction-dialog-content bg-surface-muted">
                    <MythicEmptyState compact title="Nothing waiting" description="This workflow instance no longer has a step waiting for user interaction." minHeight={180} />
                </DialogContent>
                <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                    <MythicActionButton compact onClick={onClose} variant="outlined">Close</MythicActionButton>
                </DialogActions>
            </>
        )
    }
    const runOperator = activeStep?.eventgroupinstance?.operator;
    const currentUserID = me?.user?.id || me?.user?.user_id;
    const botApprovalApprover = getUserInteractionBotApprovalApprover(config);
    const currentUserViewMode = me?.user?.view_mode || "";
    const currentUserIsLead = currentUserViewMode === "lead";
    const currentUserCanRespondToInteraction = currentUserIsLead || currentUserViewMode === "operator";
    const canRespond = currentUserCanRespondToInteraction && (!runOperator ||
        (runOperator?.account_type === "bot" && (
            !approvalRequired ||
            (botApprovalApprover === "lead" ? currentUserIsLead : currentUserCanRespondToInteraction)
        )) ||
        `${runOperator?.id}` === `${currentUserID}`);
    const submitResponse = (approved) => {
        let coercedInputs = {};
        try{
            const shouldSubmitInputs = inputRequired && (!approvalRequired || approved);
            if(shouldSubmitInputs){
                for(const field of inputFields){
                    const name = field?.name || "";
                    if(!name || !field?.required){
                        continue;
                    }
                    const value = inputValues[name];
                    if(value === undefined || value === null || value === ""){
                        snackActions.error(`Missing required input ${name}`);
                        return;
                    }
                }
            }
            coercedInputs = shouldSubmitInputs ? coerceUserInteractionInputs(inputFields, inputValues) : {};
        }catch(error){
            snackActions.error(error.message);
            return;
        }
        submitInteraction({
            variables: {
                eventstepinstance_id: activeStep.id,
                approved: approvalRequired ? approved : null,
                inputs: coercedInputs,
                comment,
            }
        }).then(async (result) => {
            if(result?.data?.eventingStepUserInteractionSubmit?.status !== "success"){
                return;
            }
            const remainingSteps = waitingSteps.filter((step) => step.id !== activeStep.id);
            setResolvedStepIds((prev) => [...prev, activeStep.id]);
            if(refetch){
                await refetch();
            }
            if(onResolved){
                try{
                    await onResolved(activeStep);
                }catch(error){
                    console.log(error);
                }
            }
            if(remainingSteps.length === 0){
                onClose?.();
            }else{
                setSelectedStepId(getNextUserInteractionStepId(remainingSteps, activeStep.id));
            }
        });
    }
    const approvalPrompt = getUserInteractionPrompt(config, "approval_prompt", "Approval is required before this step can execute.");
    const inputPrompt = getUserInteractionPrompt(config, "input_prompt", "Additional input is required before this step can execute.");
    const stepName = getUserInteractionStepName(activeStep);
    const stepAction = getUserInteractionStepAction(activeStep);
    return (
        <>
            <EventingDialogTitle
                title="User Interaction"
                subtitle={`${waitingSteps.length} waiting step${waitingSteps.length === 1 ? "" : "s"} in this workflow instance`}
                statusData={activeStep}
            />
            <DialogContent dividers={true} className="mythic-eventing-user-interaction-dialog-content bg-surface-muted">
                <div className={`mythic-eventing-user-interaction-modal grid${waitingSteps.length === 1 ? " mythic-eventing-user-interaction-modal-single" : ""} min-w-0`.trim()}>
                    {waitingSteps.length > 1 &&
                        <div className="mythic-eventing-user-interaction-step-picker flex flex-column gap-3 min-w-0">
                            <div className="mythic-eventing-user-interaction-section-label text-2xs font-850 leading-110 text-muted">Waiting steps</div>
                            {waitingSteps.map((step) => (
                                <button
                                    className={`mythic-eventing-user-interaction-step-option py-4 px-5 flex flex-column gap-1 min-w-0 rounded cursor-pointer bg-surface border-subtle text-primary text-left${`${step.id}` === `${activeStep.id}` ? " mythic-eventing-user-interaction-step-option-active" : ""}`.trim()}
                                    key={`user-interaction-step-${step.id}`}
                                    onClick={() => setSelectedStepId(step.id)}
                                    type="button"
                                >
                                    <span className="mythic-eventing-user-interaction-step-name text-xs font-850 leading-120 truncate whitespace-nowrap">{getUserInteractionStepName(step)}</span>
                                    <span className="mythic-eventing-user-interaction-step-meta text-2xs font-700 leading-120 truncate text-muted whitespace-nowrap">{getMythicStatusConfig(getEventingDisplayStatus(step.status)).label}{getUserInteractionStepAction(step) ? ` - ${getUserInteractionStepAction(step)}` : ""}</span>
                                </button>
                            ))}
                        </div>
                    }
                    <div className="mythic-eventing-user-interaction-workspace flex flex-column gap-6 min-w-0">
                        <div className="mythic-eventing-user-interaction-step-summary p-6 items-start flex gap-6 justify-between min-w-0 rounded bg-surface border-subtle">
                            <div>
                                <div className="mythic-eventing-user-interaction-section-label text-2xs font-850 leading-110 text-muted">Step</div>
                                <div className="mythic-eventing-user-interaction-title text-base font-850 leading-120 wrap-anywhere text-primary">{stepName}</div>
                            </div>
                            <div className="mythic-eventing-user-interaction-summary-chips items-center flex flex-wrap gap-3 justify-end min-w-0">
                                <MythicStatusChip status={getEventingDisplayStatus(activeStep?.status)} variant="outlined" />
                                {stepAction &&
                                    <MythicChip compact label={stepAction} tone="info" />
                                }
                            </div>
                        </div>
                        {approvalRequired &&
                            <div className="mythic-eventing-user-interaction-section p-6 min-w-0 rounded bg-surface border-subtle">
                                <div className="mythic-eventing-user-interaction-section-title text-sm font-850 leading-120 text-primary">Approval</div>
                                <div className="mythic-eventing-user-interaction-prompt text-xs font-650 leading-135 wrap-anywhere text-primary whitespace-pre-wrap">{approvalPrompt}</div>
                                {runOperator?.account_type === "bot" &&
                                    <div className="mythic-eventing-user-interaction-policy-note text-xs font-700 leading-130 text-muted">
                                        {botApprovalApprover === "lead" ? "Requires operation lead approval." : "Operators and the operation lead can approve because this workflow is running as bot."}
                                    </div>
                                }
                            </div>
                        }
                        {inputRequired &&
                            <div className="mythic-eventing-user-interaction-section p-6 min-w-0 rounded bg-surface border-subtle">
                                <div className="mythic-eventing-user-interaction-section-title text-sm font-850 leading-120 text-primary">Inputs</div>
                                <div className="mythic-eventing-user-interaction-prompt text-xs font-650 leading-135 wrap-anywhere text-primary whitespace-pre-wrap">{inputPrompt}</div>
                                {inputFields.length > 0 &&
                                    <div className="mythic-eventing-user-interaction-inputs flex flex-column gap-5 min-w-0">
                                        {inputFields.map((field, index) => {
                                            const fieldType = field?.type;
                                            const choiceOptions = fieldType === "ChooseOne" ? getUserInteractionChoiceOptions(field) : [];
                                            return (
                                                <div className="mythic-eventing-user-interaction-input-row items-start gap-6 min-w-0 grid" key={`${activeStep.id}-${field.name || index}`}>
                                                    <div className="mythic-eventing-user-interaction-input-copy flex flex-column gap-1 min-w-0">
                                                        <div className="mythic-eventing-user-interaction-input-name text-xs font-850 leading-120 wrap-anywhere text-primary">
                                                            {field.name || "Input"}
                                                            {field.required &&
                                                                <MythicChip compact label="required" tone="warning" />
                                                            }
                                                        </div>
                                                        <div className="mythic-eventing-user-interaction-input-description text-xs font-650 leading-125 wrap-anywhere text-muted">
                                                            {field.description || field.type || "string"}
                                                        </div>
                                                    </div>
                                                    {fieldType === "ChooseOne" ? (
                                                        <TextField
                                                            disabled={choiceOptions.length === 0}
                                                            fullWidth
                                                            onChange={(event) => setInputValues({...inputValues, [field.name]: event.target.value})}
                                                            select
                                                            size="small"
                                                            value={inputValues[field.name] || ""}
                                                            SelectProps={{ displayEmpty: true }}
                                                        >
                                                            {choiceOptions.length === 0 ? (
                                                                <MenuItem value="" disabled>No choices available</MenuItem>
                                                            ) : (
                                                                [
                                                                    <MenuItem key={`${activeStep.id}-${field.name || index}-choice-empty`} value="" disabled>Select a choice</MenuItem>,
                                                                    ...choiceOptions.map((choice, choiceIndex) => (
                                                                        <MenuItem key={`${activeStep.id}-${field.name || index}-choice-${choiceIndex}`} value={choice.serializedValue}>
                                                                            {choice.label}
                                                                        </MenuItem>
                                                                    ))
                                                                ]
                                                            )}
                                                        </TextField>
                                                    ) : (
                                                        <TextField
                                                            size="small"
                                                            value={inputValues[field.name] || ""}
                                                            onChange={(event) => setInputValues({...inputValues, [field.name]: event.target.value})}
                                                            fullWidth
                                                        />
                                                    )}
                                                </div>
                                            )
                                        })}
                                    </div>
                                }
                            </div>
                        }
                        <div className="mythic-eventing-user-interaction-section p-6 min-w-0 rounded bg-surface border-subtle">
                            <div className="mythic-eventing-user-interaction-section-title text-sm font-850 leading-120 text-primary">Comment</div>
                            <TextField
                                size="small"
                                placeholder="Optional note for this response"
                                value={comment}
                                onChange={(event) => setComment(event.target.value)}
                                fullWidth
                            />
                            <div className="mythic-eventing-user-interaction-permission text-xs font-650 leading-135 wrap-anywhere text-muted">
                                {!currentUserCanRespondToInteraction ? (
                                    "Spectators cannot respond to user interaction steps."
                                ) : !runOperator ? (
                                    "Permission will be checked when this response is submitted."
                                ) : canRespond ? (
                                    runOperator?.account_type === "bot" ? (
                                        approvalRequired && botApprovalApprover === "lead" ? "You can respond because you are the operation lead." : (
                                            approvalRequired ? "You can respond because your operation role can approve this step." : "Operators and the operation lead can respond because this workflow is running as bot."
                                        )
                                    ) : `Waiting for ${runOperator?.username || "the run operator"}.`
                                ) : (
                                    runOperator?.account_type === "bot" && approvalRequired ? (
                                        botApprovalApprover === "lead" ? "Only the operation lead can approve this step." : "Only operators or the operation lead can approve this step."
                                    ) : `Only ${runOperator?.username || "the run operator"} can respond.`
                                )}
                            </div>
                        </div>
                    </div>
                </div>
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                {approvalRequired &&
                    <MythicActionButton
                        compact
                        tone="warning"
                        disabled={!canRespond}
                        onClick={() => submitResponse(false)}
                        size="small"
                        variant="outlined"
                    >
                        Deny
                    </MythicActionButton>
                }
                <MythicActionButton compact onClick={onClose} size="small" variant="outlined">
                    Close
                </MythicActionButton>
                <MythicActionButton
                    compact
                    tone="success"
                    disabled={!canRespond}
                    onClick={() => submitResponse(true)}
                    size="small"
                    variant="outlined"
                >
                    {approvalRequired ? (inputRequired ? "Approve and Submit" : "Approve") : "Submit Input"}
                </MythicActionButton>
            </DialogActions>
        </>
    )
}


export const EventingHeaderTitle = ({statusData, title}) => (
    <span className="mythic-eventing-header-title items-center inline-flex flex-wrap gap-4 min-w-0">
        {statusData && <MythicStatusChip status={getEventingDisplayStatus(statusData?.status)} variant="outlined" />}
        <span>{title}</span>
    </span>
)

export const EventingDialogTitle = ({actions, meta, statusData, subtitle, title}) => (
    <div className="mythic-eventing-dialog-header">
        <MythicPageHeader
            actions={actions}
            meta={meta}
            subtitle={subtitle}
            title={<EventingHeaderTitle statusData={statusData} title={title}/>}
            sx={{m: 0}}
        />
    </div>
)


function EventNode({data}) {
    const sourcePosition = getSourcePosition(data["elk.direction"]);
    const targetPosition = getTargetPosition(data["elk.direction"]);
    return (
        <>
            <Handle type={"source"} position={sourcePosition}/>
            <div className={`mythic-eventing-flow-node flex flex-column justify-start mythic-eventing-flow-node-${getEventingStatusClass(data?.status)} rounded bg-surface border-subtle text-primary h-full min-w-0 overflow-hidden w-full`.trim()}>
                <Typography className="mythic-eventing-flow-node-title text-sm font-850 overflow-hidden wrap-anywhere text-primary whitespace-normal" title={data.name}>
                    {data.name}
                </Typography>
                <div className="mythic-eventing-flow-node-main items-center flex flex-row flex-wrap justify-center min-w-0">
                    <MythicStatusChip status={getEventingDisplayStatus(data?.status)} variant="outlined" />
                </div>
                <div className="mythic-eventing-flow-node-meta items-center flex flex-wrap justify-between text-muted py-4">
                    {data.action &&
                        <MythicChip compact label={data.action} title={data.action}/>
                    }
                    {data.status &&
                        <GetTimeDuration data={data} customStyle={{float: "none", fontSize: "unset"}} />
                    }
                </div>

            </div>
            <Handle type={"target"} position={targetPosition}/>
        </>
    )
}

function GroupNode({data}) {
    const sourcePosition = getSourcePosition(data["elk.direction"]);
    const targetPosition = getTargetPosition(data["elk.direction"]);
    return (
        <>
            <Handle type={"source"} position={sourcePosition}/>
            <div className={"groupEventNode rounded border"} style={{width: data.width, height: data.height, margin: "auto"}}>

            </div>
            <Handle type={"target"} position={targetPosition}/>
        </>
    )
}

const nodeTypes = {"eventNode": EventNode, "groupEventNode rounded": GroupNode};

export const EventStepRenderFlowWithProvider = (props) => {
    return (
        <ReactFlowProvider>
            <EventStepRender {...props} />
        </ReactFlowProvider>
    )
}

function EventStepRender({selectedEventGroup, useSuppliedData}) {
    const theme = useTheme();
    const [steps, setSteps] = React.useState([]);
    const [nodes, setNodes] = React.useState([]);
    const [edges, setEdges] = React.useState([]);
    const currentEventStep = React.useRef(0);
    const [openEventStepDetails, setOpenEventStepDetails] = React.useState(false);
    const [graphData, setGraphData] = React.useState({nodes: [], edges: [], groups: []});
    const {fitView} = useReactFlow()
    const updateNodeInternals = useUpdateNodeInternals();
    const onNodesChange = useCallback(
        (changes) => setNodes((nds) => applyNodeChanges(changes, nds)),
        []
    );
    const onEdgesChange = useCallback(
        (changes) => setEdges((eds) => applyEdgeChanges(changes, eds)),
        []
    );
    const viewportRef = React.useRef(null);
    const [getEventStepsQuery] = useLazyQuery(getEventSteps, {
        variables: {eventgroup_id: selectedEventGroup.id},
        fetchPolicy: "no-cache",
        onCompleted: (data) => {
            setSteps(data.eventstep);
        },
        onError: (data) => {

        }
    });
    React.useEffect( () => {
        if(useSuppliedData){
            setSteps(selectedEventGroup.steps);
        } else {
            getEventStepsQuery();
        }
    }, [])
    const contextMenu = React.useMemo(() => {return [
        {
            title: 'View Details',
            onClick: function(node) {
                currentEventStep.current = node.id;
                setOpenEventStepDetails(true);
            }
        },
    ]}, []);
    const [openContextMenu, setOpenContextMenu] = React.useState(false);
    const [contextMenuCoord, setContextMenuCord] = React.useState({});
    const contextMenuNode = React.useRef(null);
    const getViewportContextMenuCoordinates = useCallback((event) => {
        return {
            top: event.clientY,
            left: event.clientX,
        };
    }, []);
    const onNodeContextMenu = useCallback( (event, node) => {
        if(!contextMenu){return}
        if(node.type === "groupEventNode rounded"){
            return;
        }
        event.preventDefault();
        contextMenuNode.current = {...node.data};
        setContextMenuCord(getViewportContextMenuCoordinates(event));
        setOpenContextMenu(true);
    }, [contextMenu, getViewportContextMenuCoordinates])
    const onPaneClick = useCallback( () => {
        setOpenContextMenu(false);

    }, []);
    React.useEffect(() => {
        const maxNameLength = steps.reduce( (prev, cur) => {
            if(prev[cur.order] === undefined){
                return {...prev, [cur.order]: cur.name.length};
            }
            if(prev[cur.order] < cur.name.length){
                return {...prev, [cur.order]: cur.name.length};
            }
            return {...prev};
        }, {});
        const tempNodes = steps.map(node => {
            return {
                id: useSuppliedData ? `${node.id}-${node.order}-${node.name}` : `${node.id}`,
                position: {x: 0, y: 0},
                type: "eventNode",
                maxNameLength: maxNameLength[node.order],
                data: {
                    label: node.name,
                    ...node,
                    graph_id: useSuppliedData ? `${node.id}-${node.order}-${node.name}` : `${node.id}`,
                    id: useSuppliedData ? `${node.id}-${node.order}-${node.name}` : `${node.id}`,
                }
            }
        });
        let tempEdges = [];
        let parentIds = [];
        for (let i = 0; i < tempNodes.length; i++) {
            let found = false;
            for (let j = 0; j < parentIds.length; j++) {
                if (parentIds[j].id === `groupEventNode-${tempNodes[i].data.order}`) {
                    found = true;
                    break;
                }
            }
            if (!found) {
                let count = 1;
                for (let j = 0; j < tempNodes.length; j++) {
                    if (tempNodes[j].data.order === tempNodes[i].data.order) {
                        count += 1;
                    }
                }
                parentIds.push({
                    id: `groupEventNode-${tempNodes[i].data.order}`,
                    position: {x: 110, y: 110},
                    type: "groupEventNode rounded",
                    width: 20,
                    height: 10,
                    groupHeight: count ,
                    data: {
                        label: "",
                    },

                });
            }
        }
        for (let i = 0; i < tempNodes.length; i++) {
            for (let j = 0; j < (tempNodes[i].data.depends_on?.length || 0); j++) {
                let source = tempNodes[i].data;
                let destination = {};
                for (let k = 0; k < tempNodes.length; k++) {
                    if (tempNodes[k].data.name === tempNodes[i].data.depends_on[j]) {
                        destination = tempNodes[k].data;
                        break;
                    }
                }
                let tmpEdge = {
                    id: `e${destination.id}-${source.id}`,
                    target: destination.graph_id || destination.id,
                    source: source.graph_id || source.id,
                    label: "",
                    animated: true,
                    data: {
                        source: {...destination},
                        target: {...source},
                    }
                };
                tmpEdge.markerEnd = {
                    color: theme.palette.info.main,
                }
                tmpEdge.style = {
                    stroke: theme.palette.info.main,
                    strokeWidth: 2,
                }
                tmpEdge.markerEnd.type = "arrowclosed"
                tmpEdge.labelBgStyle = {
                    fill: theme.tableHover,
                    fillOpacity: 0.6,
                }
                tmpEdge.labelStyle = {
                    fill: theme.palette.background.contrast,
                }
                tmpEdge.labelShowBg = true
                tmpEdge.zIndex = 20;
                let found = false;
                for (let k = 0; k < tempEdges.length; k++) {
                    if (tempEdges[k].id === tmpEdge.id) {
                        found = true;
                    }
                }
                if (!found) {
                    tempEdges.push(tmpEdge);
                }
            }
        }
        setGraphData({
            groups: [],
            nodes: tempNodes,
            edges: tempEdges
        })
    }, [steps]);
    React.useEffect(() => {
        (async () => {
            if (graphData.nodes.length > 0) {
                const {newNodes, newEdges} = await createLayout({
                    initialGroups: graphData.groups,
                    initialNodes: graphData.nodes,
                    initialEdges: graphData.edges,
                    alignment: "RL",
                    elkOverwrites: {
                        "elk.padding": '[top=2,left=10,right=10,bottom=2]',
                        "elk.spacing.nodeNode": 5,
                    }
                });
                setNodes(newNodes);
                setEdges(newEdges);
                window.requestAnimationFrame(() => {
                    for (let i = 0; i < newNodes.length; i++) {
                        updateNodeInternals(newNodes[i].id);
                    }
                    fitView();
                });
            }
        })();
    }, [graphData]);
    return (
        <div className="mythic-eventing-flow-canvas mythic-graph-canvas min-h-0 min-w-0 overflow-hidden h-full w-full rounded relative bg-surface border-subtle" ref={viewportRef}>
            <ReactFlow
                fitView
                onlyRenderVisibleElements={false}
                panOnScrollSpeed={30}
                maxZoom={100}
                minZoom={0}
                nodes={nodes}
                edges={edges}
                onNodesChange={onNodesChange}
                onEdgesChange={onEdgesChange}
                nodeTypes={nodeTypes}
                onNodeClick={onPaneClick}
                onPaneClick={onPaneClick}
                onNodeContextMenu={onNodeContextMenu}
            >
                {selectedEventGroup.id > 0 &&
                    <div className="mythic-eventing-flow-badge text-xs font-800 leading-100 items-center inline-flex rounded bg-surface border-subtle text-muted absolute">Event group {selectedEventGroup.id}</div>
                }
                <Controls showInteractive={false}>
                </Controls>
            </ReactFlow>
            {openContextMenu && typeof document !== "undefined" && createPortal(
                <div style={{...contextMenuCoord, position: "fixed"}} className="context-menu mythic-graph-context-menu rounded bg-surface border shadow-3 absolute">
                    {contextMenu.map( (m) => (
                        <MythicActionButton key={m.title} className="context-menu-button mythic-graph-context-menu-button w-full text-left" compact tone="info" variant="outlined" onClick={() => {
                            m.onClick(contextMenuNode.current);
                            setOpenContextMenu(false);
                        }}>{m.title}</MythicActionButton>
                    ))}
                </div>,
                document.body
            )}
            {openEventStepDetails &&
                <MythicDialog fullWidth={true} maxWidth="xl" open={openEventStepDetails}
                              onClose={() => {
                                  setOpenEventStepDetails(false);
                              }}
                              innerDialog={
                                  <EventStepDetailDialog onClose={() => { setOpenEventStepDetails(false); }}
                                                                 selectedEventStep={currentEventStep.current}
                                  />}
                />
            }
        </div>
    )
}

export const EventStepInstanceRenderFlowWithProvider = (props) => {
    return (
        <ReactFlowProvider>
            <EventStepInstanceRender {...props} />
        </ReactFlowProvider>
    )
}

function EventStepInstanceRender({selectedEventGroupInstance}) {
    const theme = useTheme();
    const [steps, setSteps] = React.useState([]);
    const [nodes, setNodes] = React.useState([]);
    const [edges, setEdges] = React.useState([]);
    const currentEventStepInstance = React.useRef(0);
    const selectedUserInteractionStep = React.useRef(null);
    const [openEventStepInstanceDetails, setOpenEventStepInstanceDetails] = React.useState(false);
    const [openEventGroupInstanceDetails, setOpenEventGroupInstanceDetails] = React.useState(false);
    const [openUserInteractionDialog, setOpenUserInteractionDialog] = React.useState(false);
    const [graphData, setGraphData] = React.useState({nodes: [], edges: [], groups: []});
    const {fitView} = useReactFlow()
    const updateNodeInternals = useUpdateNodeInternals();
    const selectedEventGroupInstanceRef = React.useRef(selectedEventGroupInstance);
    const [retryFromEventStep] = useMutation(retryFromEventStepMutation, {
        onCompleted: (data) => {
            if(data.eventingTriggerRetryFromStep.status === "success"){
                snackActions.success("Successfully restarted event group");
            } else {
                snackActions.error(data.eventingTriggerRetryFromStep.error);
            }
        },
        onError: (data) => {

        }
    })
    const onNodesChange = useCallback(
        (changes) => setNodes((nds) => applyNodeChanges(changes, nds)),
        []
    );
    const onEdgesChange = useCallback(
        (changes) => setEdges((eds) => applyEdgeChanges(changes, eds)),
        []
    );
    const viewportRef = React.useRef(null);
    React.useEffect(() => {
        selectedEventGroupInstanceRef.current = selectedEventGroupInstance;
        setSteps([]);
        setNodes([]);
        setEdges([]);
        setGraphData({nodes: [], edges: [], groups: []});
        setOpenContextMenu(false);
    }, [selectedEventGroupInstance]);
    useSubscription(sub_eventstepinstance, {
        variables: {eventgroupinstance_id: selectedEventGroupInstance},
        fetchPolicy: "no-cache",
        onData: ({data}) => {
            const activeEventGroupInstance = selectedEventGroupInstanceRef.current;
            setSteps((previousSteps) => {
                const incomingSteps = data.data.eventstepinstance_stream.filter((cur) => `${cur.eventgroupinstance_id}` === `${activeEventGroupInstance}`);
                const newSteps = incomingSteps.reduce( (prev, cur) => {
                    let indx = prev.findIndex( ({id}) => id === cur.id);
                    if(indx > -1){
                        let updatingPrev = [...prev];
                        updatingPrev[indx] = cur;
                        return [...updatingPrev];
                    }
                    return [...prev, cur];
                }, [...previousSteps]);
                newSteps.sort((a,b) => (a.id > b.id) ? -1 : ((b.id > a.id) ? 1 : 0));
                return newSteps;
            });
        }
    });
    const contextMenu = React.useMemo(() => {return [
        {
            title: 'Respond to approval / input',
            tone: 'success',
            shouldShow: function(node) {
                return eventStepNeedsUserInteraction(node);
            },
            onClick: function(node) {
                selectedUserInteractionStep.current = node;
                setOpenUserInteractionDialog(true);
            }
        },
        {
            title: 'View Details',
            onClick: function(node) {
                currentEventStepInstance.current = node.id;
                setOpenEventStepInstanceDetails(true);
            }
        },
        {
            title: "View Details From All Steps",
            onClick: function(node) {
                setOpenEventGroupInstanceDetails(true);
            }
        },
        {
            title: 'Re-run From Here',
            onClick: function(node) {
                retryFromEventStep({variables: {eventstepinstance_id: node.id}})
            }
        },
        {
            title: 'Re-run All Failed Instances From Here',
            onClick: function(node) {
                retryFromEventStep({variables: {eventstepinstance_id: node.id, retry_all_groups: true}})
            }
        },
    ]}, []);
    const [openContextMenu, setOpenContextMenu] = React.useState(false);
    const [contextMenuCoord, setContextMenuCord] = React.useState({});
    const contextMenuNode = React.useRef(null);
    const getViewportContextMenuCoordinates = useCallback((event) => {
        return {
            top: event.clientY,
            left: event.clientX,
        };
    }, []);
    const onNodeContextMenu = useCallback( (event, node) => {
        if(!contextMenu){return}
        if(node.type === "groupEventNode rounded"){
            return;
        }
        event.preventDefault();
        contextMenuNode.current = {...node.data};
        setContextMenuCord(getViewportContextMenuCoordinates(event));
        setOpenContextMenu(true);
    }, [contextMenu, getViewportContextMenuCoordinates])
    const onPaneClick = useCallback( () => {
        setOpenContextMenu(false);

    }, []);
    React.useEffect(() => {
        const maxNameLength = steps.reduce( (prev, cur) => {
            if(prev[cur.order] === undefined){
                return {...prev, [cur.order]: cur.eventstep.name.length};
            }
            if(prev[cur.order] < cur.eventstep.name.length){
                return {...prev, [cur.order]: cur.eventstep.name.length};
            }
            return {...prev};
        }, {});
        const tempNodes = steps.map(node => {
            return {
                id: `${node.id}`,
                position: {x: 0, y: 0},
                type: "eventNode",
                maxNameLength: maxNameLength[node.order],
                data: {
                    label: node.eventstep.name,
                    ...node,
                    ...node.eventstep,
                    graph_id: `${node.id}`,
                    id: node.id //preserve the ID being for the instance
                }
            }
        });
        let tempEdges = [];
        let parentIds = [];
        for (let i = 0; i < tempNodes.length; i++) {
            let found = false;
            for (let j = 0; j < parentIds.length; j++) {
                if (parentIds[j].id === `groupEventNode-${tempNodes[i].data.order}`) {
                    found = true;
                    break;
                }
            }
            if (!found) {
                let count = 1;
                for (let j = 0; j < tempNodes.length; j++) {
                    if (tempNodes[j].data.order === tempNodes[i].data.order) {
                        count += 1;
                    }
                }
                parentIds.push({
                    id: `groupEventNode-${tempNodes[i].data.order}`,
                    position: {x: 110, y: 110},
                    type: "groupEventNode rounded",
                    width: 20,
                    height: 10,
                    groupHeight: count ,
                    data: {
                        label: "",
                    },

                });
            }
        }
        for (let i = 0; i < tempNodes.length; i++) {
            for (let j = 0; j < tempNodes[i].data.depends_on.length; j++) {
                let source = tempNodes[i].data;
                let destination = {};
                for (let k = 0; k < tempNodes.length; k++) {
                    if (tempNodes[k].data.name === tempNodes[i].data.depends_on[j]) {
                        destination = tempNodes[k].data;
                        break;
                    }
                }
                let tmpEdge = {
                    id: `e${destination.id}-${source.id}`,
                    target: destination.graph_id || destination.id,
                    source: source.graph_id || source.id,
                    label: "",
                    animated: true,
                    data: {
                        source: {...destination},
                        target: {...source},
                    }
                };
                tmpEdge.markerEnd = {
                    color: theme.palette.info.main,
                }
                tmpEdge.style = {
                    stroke: theme.palette.info.main,
                    strokeWidth: 2,
                }
                tmpEdge.markerEnd.type = "arrowclosed"
                tmpEdge.labelBgStyle = {
                    fill: theme.tableHover,
                    fillOpacity: 0.6,
                }
                tmpEdge.labelStyle = {
                    fill: theme.palette.background.contrast,
                }
                tmpEdge.labelShowBg = true
                tmpEdge.zIndex = 20;
                let found = false;
                for (let k = 0; k < tempEdges.length; k++) {
                    if (tempEdges[k].id === tmpEdge.id) {
                        found = true;
                    }
                }
                if (!found) {
                    tempEdges.push(tmpEdge);
                }
            }
        }
        setGraphData({
            groups: [],
            nodes: tempNodes,
            edges: tempEdges
        })
    }, [steps]);
    React.useEffect(() => {
        (async () => {
            if (graphData.nodes.length > 0) {
                const {newNodes, newEdges} = await createLayout({
                    initialGroups: graphData.groups,
                    initialNodes: graphData.nodes,
                    initialEdges: graphData.edges,
                    alignment: "RL",
                    elkOverwrites: {
                        "elk.padding": '[top=2,left=10,right=10,bottom=2]',
                        "elk.spacing.nodeNode": 5,
                    }
                });
                setNodes(newNodes);
                setEdges(newEdges);
                window.requestAnimationFrame(() => {
                    for (let i = 0; i < newNodes.length; i++) {
                        updateNodeInternals(newNodes[i].id);
                    }
                    fitView();
                });
            } else {
                setNodes([]);
                setEdges([]);
            }
        })();
    }, [graphData]);
    return (
        <div className="mythic-eventing-flow-canvas mythic-graph-canvas min-h-0 min-w-0 overflow-hidden h-full w-full rounded relative bg-surface border-subtle" ref={viewportRef}>
            <ReactFlow
                fitView
                onlyRenderVisibleElements={false}
                panOnScrollSpeed={30}
                maxZoom={100}
                minZoom={0}
                nodes={nodes}
                edges={edges}
                onNodesChange={onNodesChange}
                onEdgesChange={onEdgesChange}
                nodeTypes={nodeTypes}
                onNodeClick={onPaneClick}
                onPaneClick={onPaneClick}
                onNodeContextMenu={onNodeContextMenu}
            >
                <div className="mythic-eventing-flow-badge text-xs font-800 leading-100 items-center inline-flex rounded bg-surface border-subtle text-muted absolute">Instance {selectedEventGroupInstance}</div>
                <Controls showInteractive={false}>
                </Controls>
            </ReactFlow>
            {openContextMenu && typeof document !== "undefined" && createPortal(
                <div style={{...contextMenuCoord, position: "fixed"}} className="context-menu mythic-graph-context-menu rounded bg-surface border shadow-3 absolute">
                    {contextMenu.filter((m) => !m.shouldShow || m.shouldShow(contextMenuNode.current)).map( (m) => (
                        <MythicActionButton key={m.title} className="context-menu-button mythic-graph-context-menu-button w-full text-left" compact tone={m.tone || "info"} variant="outlined" onClick={() => {
                            m.onClick(contextMenuNode.current);
                            setOpenContextMenu(false);
                        }}>{m.title}</MythicActionButton>
                    ))}
                </div>,
                document.body
            )}
            {openEventStepInstanceDetails &&
                <MythicDialog fullWidth={true} maxWidth="xl" open={openEventStepInstanceDetails}
                              onClose={() => {
                                  setOpenEventStepInstanceDetails(false);
                              }}
                              innerDialog={
                                  <EventStepInstanceDetailDialog onClose={() => { setOpenEventStepInstanceDetails(false); }}
                                                                 selectedEventStepInstance={currentEventStepInstance.current}
                                  />}
                />
            }
            {openUserInteractionDialog &&
                <MythicDialog fullWidth={true} maxWidth="md" open={openUserInteractionDialog}
                              onClose={() => {
                                  setOpenUserInteractionDialog(false);
                              }}
                              innerDialog={
                                  <EventStepUserInteractionDialog
                                      onClose={() => { setOpenUserInteractionDialog(false); }}
                                      selectedEventGroupInstance={selectedEventGroupInstance}
                                      selectedStep={selectedUserInteractionStep.current}
                                      steps={steps}
                                  />}
                />
            }
            {openEventGroupInstanceDetails &&
                <MythicDialog fullWidth={true} maxWidth="xl" open={openEventGroupInstanceDetails}
                              onClose={() => {
                                  setOpenEventGroupInstanceDetails(false);
                              }}
                              innerDialog={
                                  <EventGroupInstanceDetailDialog onClose={() => { setOpenEventGroupInstanceDetails(false); }}
                                                                 selectedEventGroupInstance={selectedEventGroupInstance}
                                  />}
                />
            }
        </div>
    )
}

export function EventStepRenderDialog({selectedEventGroup, onClose, useSuppliedData}) {
    return (
        <>
            <EventingDialogTitle
                title={selectedEventGroup.name}
                subtitle={selectedEventGroup.description}
            />
            <DialogContent dividers={true} className="mythic-eventing-render-dialog-content overflow-hidden">
                <EventStepRenderFlowWithProvider selectedEventGroup={selectedEventGroup} useSuppliedData={useSuppliedData}/>
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">
                    Close
                </MythicActionButton>
            </DialogActions>
        </>
    )
}
export function EventStepInstanceRenderDialog({selectedEventGroup, selectedEventGroupInstance, onClose}) {
    return (
        <>
            <EventingDialogTitle
                title={selectedEventGroup.name}
                subtitle={selectedEventGroup.description}
                meta={<EventingDetailSquareChipWrapper label="Instance" value={selectedEventGroupInstance} />}
            />
            <DialogContent dividers={true} className="mythic-eventing-render-dialog-content overflow-hidden">
                <EventStepInstanceRenderFlowWithProvider selectedEventGroupInstance={selectedEventGroupInstance}/>
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">
                    Close
                </MythicActionButton>
            </DialogActions>
        </>

    )
}
