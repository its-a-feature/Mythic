import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import React, {useCallback, useContext} from 'react';
import {createPortal} from 'react-dom';
import {gql, useQuery, useSubscription, useMutation, useLazyQuery, useReactiveVar} from '@apollo/client';
import Typography from '@mui/material/Typography';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import {Link} from '@mui/material';
import MenuItem from '@mui/material/MenuItem';
import {FileDownloadLinkWithAuth} from "../../utilities/FileDownloadWithAuth";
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
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import MythicStyledTableCell from "../../MythicComponents/MythicTableCell";
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import {b64DecodeUnicode} from "../Callbacks/ResponseDisplay";
import {APITokenRow} from "../Settings/SettingsOperatorAPITokenRow";
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import {DetailedPayloadTable} from "../Payloads/DetailedPayloadTable";
import InfoIconOutline from '@mui/icons-material/InfoOutlined';
import {snackActions} from "../../utilities/Snackbar";
import AceEditor from 'react-ace';
import 'ace-builds/src-noconflict/mode-json';
import 'ace-builds/src-noconflict/theme-monokai';
import 'ace-builds/src-noconflict/theme-xcode';
import "ace-builds/src-noconflict/ext-searchbox";
import Accordion from '@mui/material/Accordion';
import AccordionDetails from '@mui/material/AccordionDetails';
import AccordionSummary from '@mui/material/AccordionSummary';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import {PayloadsTableRowBuildStatus} from "../Payloads/PayloadsTableRowBuildStatus";
import ArchiveIcon from '@mui/icons-material/Archive';
import {downloadBulkQuery, SnackMessage} from "../Search/FileMetaTable";
import {MythicConfirmDialog} from "../../MythicComponents/MythicConfirmDialog";
import {payloadsDelete} from "../Payloads/Payloads";
import DeleteIcon from '@mui/icons-material/Delete';
import {getStringSize} from "../Callbacks/ResponseDisplayTable";
import {MythicPageHeader} from "../../MythicComponents/MythicPageHeader";
import {MythicEmptyState, MythicErrorState, MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";
import {MythicClientSideTablePagination, useMythicClientPagination} from "../../MythicComponents/MythicTablePagination";
import {getMythicStatusConfig, MythicStatusChip} from "../../MythicComponents/MythicStatusChip";
import {MythicChip, SquareChip} from "../../MythicComponents/MythicChip";
import TextField from '@mui/material/TextField';
import {meState} from "../../../cache";
import { MythicTimestamp } from "../../MythicComponents/MythicTimestamp";
import {MeContext} from "../../App";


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
const get_eventstepinstance = gql`
query getEventStepInstanceDetails($eventstepinstance_id: Int!){
    eventstepinstance_by_pk(id: $eventstepinstance_id){
        environment
        inputs
        outputs
        user_interaction
        id
        status
        updated_at
        created_at
        order
        end_timestamp
        action_data
        user_interaction_response
        user_interaction_resolved_by
        user_interaction_resolved_at
        stdout
        stderr
        eventstep {
            action
            action_data
            description
            name
            inputs
            outputs
            user_interaction
            environment
            depends_on
        }
        apitokens {
          name
          id
          deleted
          active
          scopes
          token_type
          operator {
            username
          }
          created_by_operator {
            username
            id
          }
        }
        callbacks {
          display_id
          id
        }
        filemeta {
          agent_file_id
          filename_text
          id
          deleted
          full_remote_path_text
          comment
          size
        }
        payloads {
          payloadtype {
            name
          }
          id
          build_phase
          filemetum {
            filename_text
            agent_file_id
            id
          }
        }
        tasks (order_by: {id: asc}) {
            id
            command_name
            display_id
            display_params
            operator {
                username
            }
            callback {
                display_id
                payload {
                    payloadtype {
                        name
                    }
                }
            }
        }
    }
}
`;
const get_eventgroupinstance = gql`
query getEventStepInstanceDetails($eventgroupinstance_id: Int!){
    eventgroupinstance_by_pk(id: $eventgroupinstance_id){
        environment
        id
        status
        updated_at
        created_at
        trigger
        trigger_metadata
        eventgroup {
            name
            description
        }
    }
    apitokens(where: {eventstepinstance: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}}}) {
      name
      id
      deleted
      active
      scopes
      token_type
      operator {
        username
      }
      created_by_operator {
        username
        id
      }
    }
    callback(where: {eventstepinstance: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}}}) {
      display_id
      user
      host
      pid
      process_name
      id
    }
    filemeta(where: {eventstepinstance: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}}}) {
      agent_file_id
      filename_text
      id
      deleted
      full_remote_path_text
      comment
      size
    }
    payload(where: {eventstepinstance: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}}}) {
      payloadtype {
        name
      }
      id
      build_phase
      deleted
      filemetum {
        id
        filename_text
        agent_file_id
      }
    }
    task(where: {eventstepinstance: {eventgroupinstance_id: {_eq: $eventgroupinstance_id}}}, order_by: {id: asc}) {
        id
        command_name
        display_id
        display_params
        operator {
            username
        }
        callback {
            display_id
            payload {
                payloadtype {
                    name
                }
            }
        }
    }
}
`;
const getEventStep = gql`
query getEventStepInformation($eventstep_id: Int!){
    eventstep_by_pk(id: $eventstep_id) {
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

const GetTimeDuration = ({data, customStyle}) => {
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
const EventingDetailChip = ({label, value}) => (
    value === undefined || value === null || value === "" ? null :
        <SquareChip
            label={`${label}: ${value}`}
        />
)
const stringifyEventingValue = (value) => {
    if(value === undefined || value === null || value === ""){
        return "";
    }
    if(typeof value === "string"){
        return value;
    }
    try{
        return JSON.stringify(value, null, 2);
    }catch(error){
        return String(value);
    }
}
const EventingCodeBlock = ({value, emptyText="No data"}) => {
    const theme = useTheme();
    const displayValue = stringifyEventingValue(value);
    const formattedValue = React.useMemo(() => {
        if(displayValue === ""){
            return "";
        }
        try{
            return JSON.stringify(JSON.parse(displayValue), null, 2);
        }catch(error){
            return JSON.stringify(displayValue, null, 2);
        }
    }, [displayValue]);
    const lineCount = Math.max(3, Math.min(18, formattedValue.split("\n").length));
    return (
        <div className={`mythic-eventing-code-block bg-surface-muted text-primary${displayValue === "" ? " mythic-eventing-code-block-empty text-xs font-700 items-center flex text-muted" : ""} overflow-auto`.trim()}>
            {displayValue === "" ? (
                emptyText
            ) : (
                <AceEditor
                    mode="json"
                    theme={theme.palette.mode === "dark" ? "monokai" : "xcode"}
                    fontSize={13}
                    showGutter={true}
                    highlightActiveLine={false}
                    readOnly={true}
                    showPrintMargin={false}
                    value={formattedValue}
                    width="100%"
                    minLines={lineCount}
                    maxLines={18}
                    wrapEnabled={true}
                    setOptions={{
                        showLineNumbers: true,
                        tabSize: 2,
                        useWorker: false,
                    }}
                    editorProps={{$blockScrolling: true}}
                />
            )}
        </div>
    )
}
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
const EventingDetailSection = ({title, subtitle, count, actions, children, className = "", collapsible = false, defaultExpanded = false}) => {
    const [expanded, setExpanded] = React.useState(defaultExpanded);
    const isExpanded = collapsible ? expanded : true;
    const hasCount = count !== undefined && count !== null;
    const hasPositiveCount = Number(count) > 0;
    const toggleExpanded = () => {
        if(collapsible){
            setExpanded((expanded) => !expanded);
        }
    }
    return (
        <div className={`mythic-eventing-detail-section bg-surface border-subtle rounded${collapsible ? " mythic-eventing-detail-section-collapsible" : ""} ${isExpanded ? "mythic-eventing-detail-section-expanded" : "mythic-eventing-detail-section-collapsed"} ${className} min-w-0 overflow-hidden`.trim()}>
            <div className="mythic-eventing-detail-section-header items-center flex gap-6 justify-between bg-neutral-1 border-b-subtle">
                {collapsible ? (
                    <button
                        aria-expanded={isExpanded}
                        className="mythic-eventing-detail-section-toggle border-none items-center flex flex-fill gap-4 min-w-0 cursor-pointer text-primary text-left"
                        onClick={toggleExpanded}
                        type="button"
                    >
                        <ExpandMoreIcon className="mythic-eventing-detail-section-toggle-icon flex-none text-muted" fontSize="small" />
                        <span className="mythic-eventing-detail-section-title-stack flex flex-column min-w-0">
                            <span className="mythic-eventing-detail-section-title text-primary text-sm font-850 leading-120">{title}</span>
                            {subtitle &&
                                <span className="mythic-eventing-detail-section-subtitle text-xs font-600 text-muted">{subtitle}</span>
                            }
                        </span>
                    </button>
                ) : (
                    <div className="mythic-eventing-detail-section-title-stack flex flex-column min-w-0">
                        <div className="mythic-eventing-detail-section-title text-primary text-sm font-850 leading-120">{title}</div>
                        {subtitle &&
                            <div className="mythic-eventing-detail-section-subtitle text-xs font-600 text-muted">{subtitle}</div>
                        }
                    </div>
                )}
                <div className="mythic-eventing-detail-section-actions items-center flex flex-none gap-3 justify-end">
                    {hasCount &&
                        <span className={`mythic-eventing-detail-count text-xs font-850 leading-100 items-center inline-flex justify-center rounded${hasPositiveCount ? " mythic-eventing-detail-count-active mythic-tone-primary bg-tone-1 border border-tone-2 text-primary" : " mythic-eventing-detail-count-empty font-750 bg-neutral-1 border-subtle text-muted"}`}>{count}</span>
                    }
                    {actions}
                </div>
            </div>
            {isExpanded &&
                <div className="mythic-eventing-detail-section-body p-6 min-w-0">
                    {children}
                </div>
            }
        </div>
    )
}
const EventingSectionEmpty = ({title, description}) => (
    <div className="mythic-eventing-section-empty border-dashed-subtle overflow-hidden rounded bg-neutral-1">
        <MythicEmptyState compact title={title} description={description} minHeight={118} />
    </div>
)
const EventingMetadataPair = ({label, original, instance, originalLabel="Configured", instanceLabel="Runtime"}) => (
    <div className="mythic-eventing-metadata-pair min-w-0">
        <div className="mythic-eventing-metadata-pair-title text-muted text-xs font-850 leading-120">{label}</div>
        <div className="mythic-eventing-metadata-pair-grid gap-4 min-w-0 grid grid-cols-2">
            <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">{originalLabel}</div>
                <EventingCodeBlock value={original} />
            </div>
            <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">{instanceLabel}</div>
                <EventingCodeBlock value={instance} />
            </div>
        </div>
    </div>
)
const EventingHeaderTitle = ({statusData, title}) => (
    <span className="mythic-eventing-header-title items-center inline-flex flex-wrap gap-4 min-w-0">
        {statusData && <MythicStatusChip status={getEventingDisplayStatus(statusData?.status)} variant="outlined" />}
        <span>{title}</span>
    </span>
)
const EventingHeaderDuration = ({data}) => (
    <div className="mythic-eventing-header-duration leading-120 inline-flex flex-column gap-2 text-right">
        <span className="mythic-eventing-header-duration-label text-2xs font-850">Duration</span>
        <GetTimeDuration data={data} customStyle={{fontSize: "unset", marginLeft: 0}}/>
    </div>
)
const EventingDialogTitle = ({actions, meta, statusData, subtitle, title}) => (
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
const EventingDialogState = ({description, onClose, title, type = "loading"}) => {
    const StateComponent = type === "error" ? MythicErrorState : MythicLoadingState;
    return (
        <>
            <EventingDialogTitle title={title} />
            <DialogContent dividers={true} className="mythic-eventing-detail-dialog-content flex flex-column gap-6 mythic-eventing-detail-dialog-content-state items-stretch justify-center overflow-auto bg-page">
                <StateComponent compact title={title} description={description} minHeight={190} />
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">
                    Close
                </MythicActionButton>
            </DialogActions>
        </>
    )
}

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
                meta={<EventingDetailChip label="Instance" value={selectedEventGroupInstance} />}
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
function EventStepInstanceDetailDialog({selectedEventStepInstance, onClose}) {
    const theme = useTheme();
    const [data, setData] = React.useState({});
    const [deletePayload] = useMutation(payloadsDelete, {
        onCompleted: (completedData) => {
            if(completedData.deleteFile.status === "success"){
                const updatedPayloads = data.eventstepinstance_by_pk.payloads.map( p => {
                    if(completedData.deleteFile.payload_ids.includes(p.id)){
                        return {...p, deleted: true};
                    }else{
                        return {...p}
                    }
                });
                let tempData = {...data};
                tempData.eventstepinstance_by_pk.payloads = updatedPayloads;
                setData(tempData);
                snackActions.success("Successfully deleted");
            }else{
                snackActions.error(completedData.deleteFile.error);
            }
        },
        onError: (data) => {
            snackActions.warning("Failed to delete payload");
            console.log(data);
        }
    });
    const [expandStdout, setExpandStdout] = React.useState(false);
    const [expandStderr, setExpandStderr] = React.useState(false);
    const [expandStepTable, setExpandStepTable] = React.useState(false);
    const {loading} = useQuery(get_eventstepinstance, {
        fetchPolicy: "no-cache",
        variables: {eventstepinstance_id: selectedEventStepInstance},
        onCompleted: (completedData) => {
            setData(completedData);
        },
        onError: (data) => {
        }
    })
    if (loading){
        return <EventingDialogState title="Loading step details" description="Fetching runtime metadata and generated resources for this step." onClose={onClose} />
    }
    if (!data?.eventstepinstance_by_pk){
        return <EventingDialogState type="error" title="Unable to load step details" description="Mythic did not return data for this eventing step instance." onClose={onClose} />
    }
    const stepInstance = data.eventstepinstance_by_pk;
    const stepDefinition = stepInstance.eventstep;
    const hasStdout = stepInstance.stdout !== undefined && stepInstance.stdout !== null && stepInstance.stdout !== "";
    const hasStderr = stepInstance.stderr !== undefined && stepInstance.stderr !== null && stepInstance.stderr !== "";
    return (
        <>
            <EventingDialogTitle
                actions={<EventingHeaderDuration data={stepInstance} />}
                meta={
                    <>
                        <EventingDetailChip label="Action" value={stepDefinition.action} />
                        <EventingDetailChip label="Depends on" value={stepDefinition.depends_on?.length > 0 ? stepDefinition.depends_on.join(", ") : "None"} />
                    </>
                }
                statusData={stepInstance}
                subtitle={stepDefinition.description}
                title={stepDefinition.name}
            />
            <DialogContent dividers={true} className="mythic-eventing-detail-dialog-content flex flex-column gap-6 overflow-auto bg-page">
                <EventingDetailSection
                    title="Metadata"
                    subtitle="Compare configured step values with the values captured during this execution."
                >
                    <Accordion
                        className="mythic-eventing-detail-accordion bg-surface border-subtle mythic-eventing-metadata-accordion overflow-hidden rounded"
                        TransitionProps={{ unmountOnExit: true }}
                        defaultExpanded={false}
                        onChange={() => {setExpandStepTable(!expandStepTable)}} expanded={expandStepTable}
                    >
                        <AccordionSummary expandIcon={<ExpandMoreIcon />} aria-controls={`panel1c-metadata`}>
                            Original and runtime metadata
                        </AccordionSummary>
                        <AccordionDetails>
                            <div className="mythic-eventing-metadata-comparison flex flex-column gap-5">
                                <EventingMetadataPair label="Environment" original={stepDefinition.environment} instance={stepInstance.environment} />
                                <EventingMetadataPair label="Inputs" original={stepDefinition.inputs} instance={stepInstance.inputs} />
                                <EventingMetadataPair label="Outputs" original={stepDefinition.outputs} instance={stepInstance.outputs} />
                                <EventingMetadataPair label="Action data" original={stepDefinition.action_data} instance={stepInstance.action_data} />
                                <EventingMetadataPair label="User interaction" original={stepDefinition.user_interaction} instance={stepInstance.user_interaction_response} originalLabel="Configured" instanceLabel="Response" />
                            </div>
                        </AccordionDetails>
                    </Accordion>
                </EventingDetailSection>
                <EventingDetailSection
                    collapsible
                    count={(hasStdout ? 1 : 0) + (hasStderr ? 1 : 0)}
                    title="Execution output"
                    subtitle="Output streams captured while this step ran."
                >
                    {!hasStdout && !hasStderr ? (
                        <EventingSectionEmpty
                            title="No output captured"
                            description="This step did not write stdout or stderr."
                        />
                    ) : (
                        <>
                            {hasStdout && (
                                <Accordion className="mythic-eventing-detail-accordion bg-surface border-subtle overflow-hidden rounded" TransitionProps={{unmountOnExit: true}} defaultExpanded={false}
                                           onChange={() => {
                                               setExpandStdout(!expandStdout)
                                           }} expanded={expandStdout}
                                >
                                    <AccordionSummary
                                        expandIcon={<ExpandMoreIcon />}
                                        aria-controls={`panel1c-stdout`}
                                    >
                                        View stdout
                                    </AccordionSummary>
                                    <AccordionDetails>
                                        <AceEditor
                                            mode="text"
                                            theme={theme.palette.mode === "dark" ? "monokai" : "xcode"}
                                            fontSize={14}
                                            showGutter={true}
                                            height={"160px"}
                                            highlightActiveLine={true}
                                            value={stepInstance.stdout || ""}
                                            width={"100%"}
                                            minLines={4}
                                            maxLines={30}
                                            setOptions={{
                                                showLineNumbers: true,
                                                tabSize: 4,
                                                useWorker: false
                                            }}/>
                                    </AccordionDetails>
                                </Accordion>
                            )}
                            {hasStderr && (
                                <Accordion className="mythic-eventing-detail-accordion bg-surface border-subtle overflow-hidden rounded" TransitionProps={{ unmountOnExit: true }} defaultExpanded={false}
                                           onChange={() => {setExpandStderr(!expandStderr)}} expanded={expandStderr}
                                >
                                    <AccordionSummary
                                        expandIcon={<ExpandMoreIcon />}
                                        aria-controls={`panel1c-stderr`}
                                    >
                                        View stderr
                                    </AccordionSummary>
                                    <AccordionDetails>
                                        <AceEditor
                                            mode="text"
                                            theme={theme.palette.mode === "dark" ? "monokai" : "xcode"}
                                            fontSize={14}
                                            showGutter={true}
                                            height={"160px"}
                                            highlightActiveLine={true}
                                            value={stepInstance.stderr || ""}
                                            width={"100%"}
                                            minLines={4}
                                            maxLines={30}
                                            setOptions={{
                                                showLineNumbers: true,
                                                tabSize: 4,
                                                useWorker: false
                                            }}/>
                                    </AccordionDetails>
                                </Accordion>
                            )}
                        </>
                    )}
                </EventingDetailSection>
                <EventDetailsCallbacksTable callbacks={stepInstance.callbacks} />
                <EventDetailsFilesTable files={stepInstance.filemeta} />
                <EventDetailsPayloadsTable payloads={stepInstance.payloads} deletePayload={deletePayload} />
                <EventDetailsTaskTable tasks={stepInstance.tasks} />
                <EventDetailsAPITokensTable tokens={stepInstance.apitokens} />
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">
                    Close
                </MythicActionButton>
            </DialogActions>
        </>
    )
}
export function EventGroupInstanceDetailDialog({selectedEventGroupInstance, onClose}) {
    const [data, setData] = React.useState({});
    const {loading} = useQuery(get_eventgroupinstance, {
        fetchPolicy: "no-cache",
        variables: {eventgroupinstance_id: selectedEventGroupInstance},
        onCompleted: (completedData) => {
            setData(completedData);
        },
        onError: (data) => {
        }
    });
    const [deletePayload] = useMutation(payloadsDelete, {
        onCompleted: (completedData) => {
            if(completedData.deleteFile.status === "success"){
                const updatedPayloads = data.payload.map( p => {
                    if(completedData.deleteFile.payload_ids.includes(p.id)){
                        return {...p, deleted: true};
                    }else{
                        return {...p}
                    }
                });
                setData({...data, payload: updatedPayloads});
                snackActions.success("Successfully deleted");
            }else{
                snackActions.error(completedData.deleteFile.error);
            }

        },
        onError: (data) => {
            snackActions.warning("Failed to delete payload");
            console.log(data);
        }
    });
    if (loading){
        return <EventingDialogState title="Loading workflow instance" description="Fetching generated resources and trigger metadata for this workflow run." onClose={onClose} />
    }
    if (!data?.eventgroupinstance_by_pk){
        return <EventingDialogState type="error" title="Unable to load workflow instance" description="Mythic did not return data for this eventing workflow instance." onClose={onClose} />
    }
    const groupInstance = data.eventgroupinstance_by_pk;
    return (
        <>
            <EventingDialogTitle
                actions={<EventingHeaderDuration data={groupInstance} />}
                meta={
                    <>
                        <EventingDetailChip label="Instance" value={selectedEventGroupInstance} />
                        <EventingDetailChip label="Trigger" value={groupInstance.trigger} />
                    </>
                }
                statusData={groupInstance}
                subtitle={groupInstance.eventgroup?.description}
                title={groupInstance.eventgroup?.name}
            />
            <DialogContent dividers={true} className="mythic-eventing-detail-dialog-content flex flex-column gap-6 overflow-auto bg-page">
                <EventingDetailSection
                    title="Instance metadata"
                    subtitle="Runtime values captured for this workflow instance."
                >
                    <div className="mythic-eventing-metadata-comparison flex flex-column gap-5 mythic-eventing-metadata-comparison-single">
                        <EventingMetadataPair label="Environment" original={groupInstance.environment} instance={groupInstance.trigger_metadata} originalLabel="Environment" instanceLabel="Trigger metadata" />
                    </div>
                </EventingDetailSection>
                <EventDetailsCallbacksTable callbacks={data?.callback} includeContext />
                <EventDetailsFilesTable files={data?.filemeta} />
                <EventDetailsPayloadsTable payloads={data.payload} deletePayload={deletePayload} />
                <EventDetailsTaskTable tasks={data.task} />
                <EventDetailsAPITokensTable tokens={data?.apitokens} />
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">
                    Close
                </MythicActionButton>
            </DialogActions>
        </>
    )
}
function EventStepDetailDialog({selectedEventStep, onClose}) {
    const {loading, data} = useQuery(getEventStep, {
        fetchPolicy: "no-cache",
        variables: {eventstep_id: selectedEventStep},
        onCompleted: (completedData) => {
        },
        onError: (data) => {
        }
    })
    if (loading){
        return <EventingDialogState title="Loading step details" description="Fetching the configured values for this workflow step." onClose={onClose} />
    }
    if (!data?.eventstep_by_pk){
        return <EventingDialogState type="error" title="Unable to load step details" description="Mythic did not return data for this configured eventing step." onClose={onClose} />
    }
    const stepDefinition = data.eventstep_by_pk;
    return (
        <>
            <EventingDialogTitle
                meta={
                    <>
                        <EventingDetailChip label="Action" value={stepDefinition.action} />
                        <EventingDetailChip label="Depends on" value={stepDefinition.depends_on?.length > 0 ? stepDefinition.depends_on.join(", ") : "None"} />
                    </>
                }
                statusData={stepDefinition}
                subtitle={stepDefinition.description}
                title={stepDefinition.name}
            />
            <DialogContent dividers={true} className="mythic-eventing-detail-dialog-content flex flex-column gap-6 overflow-auto bg-page">
                <EventingDetailSection
                    title="Configured metadata"
                    subtitle="Values defined by this workflow step before any runtime substitutions occur."
                >
                    <div className="mythic-eventing-metadata-static-grid gap-4 min-w-0 grid grid-cols-2">
                        <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                            <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">Environment</div>
                            <EventingCodeBlock value={stepDefinition.environment} />
                        </div>
                        <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                            <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">Inputs</div>
                            <EventingCodeBlock value={stepDefinition.inputs} />
                        </div>
                        <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                            <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">Outputs</div>
                            <EventingCodeBlock value={stepDefinition.outputs} />
                        </div>
                        <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                            <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">Action data</div>
                            <EventingCodeBlock value={stepDefinition.action_data} />
                        </div>
                        <div className="mythic-eventing-metadata-panel bg-neutral-1 border-subtle min-w-0 overflow-hidden rounded">
                            <div className="mythic-eventing-metadata-panel-title text-2xs font-850 leading-120 bg-neutral-1 border-b-subtle text-muted">User interaction</div>
                            <EventingCodeBlock value={stepDefinition.user_interaction} />
                        </div>
                    </div>
                </EventingDetailSection>
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">
                    Close
                </MythicActionButton>
            </DialogActions>
        </>
    )
}
function EventDetailsCallbacksTable({callbacks, includeContext = false}){
    const callbackRows = callbacks || [];
    const callbackCount = callbackRows.length;
    const pagination = useMythicClientPagination({
        items: callbackRows,
        resetKey: includeContext ? "with-context" : "without-context",
    });
    return (
        <EventingDetailSection collapsible title="Callbacks generated" count={callbackCount}>
            {callbackCount === 0 ? (
                <EventingSectionEmpty
                    title="No callbacks generated"
                    description="This workflow has not produced any callbacks yet."
                />
            ) : (
                <>
                    <TableContainer className="mythic-eventing-detail-table-wrap mythic-fixed-row-table-wrap overflow-auto">
                        <Table style={{height: "auto"}}>
                            <TableHead>
                                <TableRow>
                                    <MythicStyledTableCell>Callback</MythicStyledTableCell>
                                    {includeContext &&
                                        <MythicStyledTableCell>
                                            Context
                                        </MythicStyledTableCell>
                                    }
                                </TableRow>
                            </TableHead>
                            <TableBody>
                                {pagination.pageData.map(trackedData => (
                                    <TableRow key={"callbacks" + trackedData.id} hover>
                                        <MythicStyledTableCell>
                                            <Link className="mythic-eventing-resource-link" color="textPrimary" underline="always" target="_blank"
                                                  href={"/new/callbacks/" + trackedData.display_id}>{trackedData.display_id}</Link>
                                        </MythicStyledTableCell>
                                        {includeContext &&
                                            <MythicStyledTableCell>
                                                <span className="mythic-eventing-resource-secondary text-muted text-xs font-650 leading-135">
                                                    {trackedData.user || "unknown"} @ {trackedData.host || "unknown"}
                                                    {trackedData.pid ? ` (${trackedData.pid})` : ""}
                                                    {trackedData.process_name ? ` - ${trackedData.process_name}` : ""}
                                                </span>
                                            </MythicStyledTableCell>
                                        }
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </TableContainer>
                    <MythicClientSideTablePagination pagination={pagination} />
                </>
            )}
        </EventingDetailSection>
    )
}
function EventDetailsAPITokensTable({tokens}){
    const tokenRows = tokens || [];
    const tokenCount = tokenRows.length;
    const pagination = useMythicClientPagination({items: tokenRows});
    return (
        <EventingDetailSection collapsible title="API tokens generated" count={tokenCount}>
            {tokenCount === 0 ? (
                <EventingSectionEmpty
                    title="No API tokens generated"
                    description="This workflow has not created any API tokens."
                />
            ) : (
                <>
                    <TableContainer className="mythic-eventing-detail-table-wrap mythic-fixed-row-table-wrap overflow-auto">
                        <Table style={{height: "auto"}}>
                            <TableHead>
                                <TableRow>
                                    <TableCell style={{width: "2rem"}}></TableCell>
                                    <TableCell style={{width: "5rem"}}>Active</TableCell>
                                    <TableCell style={{width: "12rem"}}>Created By</TableCell>
                                    <TableCell style={{width: "7rem"}}>Token</TableCell>
                                    <TableCell style={{width: "9rem"}}>Type</TableCell>
                                    <TableCell>Name</TableCell>
                                    <TableCell></TableCell>
                                </TableRow>
                            </TableHead>
                            <TableBody>
                                {pagination.pageData.map(trackedData => (
                                    <APITokenRow key={"apitoken" + trackedData.id} {...trackedData}
                                                 onToggleActive={() => {}}
                                                 onDeleteAPIToken={() =>{}}
                                    >
                                    </APITokenRow>
                                ))}
                            </TableBody>
                        </Table>
                    </TableContainer>
                    <MythicClientSideTablePagination pagination={pagination} />
                </>
            )}
        </EventingDetailSection>
    )
}
function EventDetailsPayloadsTable({payloads, deletePayload}){
    const payloadRows = payloads || [];
    const payloadCount = payloadRows.length;
    const pagination = useMythicClientPagination({items: payloadRows});
    const [openDetailedView, setOpenDetailedView] = React.useState(false);
    const [openDelete, setOpenDeleteDialog] = React.useState(false);
    const selectedPayloadRef = React.useRef({});
    const [downloadBulk] = useMutation(downloadBulkQuery, {
        onCompleted: (data) => {
            snackActions.dismiss();
            if(data.downloadBulk.status === "success"){
                snackActions.success(<SnackMessage
                    file_id={data.downloadBulk.file_id}
                />, {toastId: data.downloadBulk.file_id, autoClose: false, closeOnClick: false});
            }else{
                snackActions.error(data.downloadBulk.error);
            }
        },
        onError: (data) => {
            console.log(data);
            snackActions.error("Failed to zip up files");
        }
    });
    const onDownloadBulkPayloads = () => {
        snackActions.info("Zipping up files...");
        let fileIds = [];
        for(let i = 0; i < payloadRows.length; i++){
            if(payloadRows[i].build_phase === "success" && !payloadRows[i].deleted){
                fileIds.push(payloadRows[i].filemetum.agent_file_id);
            }
        }
        downloadBulk({variables:{files: fileIds}})
    }
    const onAcceptDelete = () => {
        deletePayload({variables: {id: selectedPayloadRef.current.filemetum.id}});
        setOpenDeleteDialog(false);
    }
    const onDeletePayload = (selectedData) => {
        selectedPayloadRef.current = selectedData;
        setOpenDeleteDialog(true);
    }
    const onViewDetailedData = (selectedData) => {
        selectedPayloadRef.current = selectedData;
        setOpenDetailedView(true);
    }
    return (
        <>
            {openDelete &&
                <MythicConfirmDialog onClose={() => {setOpenDeleteDialog(false);}} onSubmit={onAcceptDelete} open={openDelete}/>
            }
            {openDetailedView &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={openDetailedView}
                              onClose={()=>{setOpenDetailedView(false);}}
                              innerDialog={<DetailedPayloadTable {...selectedPayloadRef.current} payload_id={selectedPayloadRef.current.id} onClose={()=>{setOpenDetailedView(false);}} />}
                />
            }
            <EventingDetailSection
                collapsible
                title="Payloads generated"
                count={payloadCount}
                actions={
                    payloadCount > 0 &&
                    <MythicActionButton compact tone="info" size="small" onClick={onDownloadBulkPayloads}
                            variant="outlined" startIcon={<ArchiveIcon fontSize="small" />}
                    >
                        Zip and download
                    </MythicActionButton>
                }
            >
                {payloadCount === 0 ? (
                    <EventingSectionEmpty
                        title="No payloads generated"
                        description="This workflow has not generated any payloads."
                    />
                ) : (
                    <>
                    <TableContainer className="mythic-eventing-detail-table-wrap mythic-fixed-row-table-wrap overflow-auto">
                        <Table style={{height: "auto"}}>
                            <TableHead>
                                <TableRow>
                                    <MythicStyledTableCell style={{width: "2rem"}}></MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "60px"}}>Type</MythicStyledTableCell>
                                    <MythicStyledTableCell>Filename</MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "3rem"}}>Status</MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "3rem"}}></MythicStyledTableCell>
                                </TableRow>
                            </TableHead>
                            <TableBody>
                                {pagination.pageData.map(trackedData => (
                                    <TableRow key={"payloads" + trackedData.id} hover>
                                        <MythicStyledTableCell style={{width: "2rem"}}>
                                            {!trackedData.deleted &&
                                                <MythicStyledTooltip title={"Delete the payload from disk and mark as deleted. No new callbacks can be generated from this payload"}>
                                                    <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="error" size="small" disableFocusRipple={true}
                                                                disableRipple={true} onClick={()=>{onDeletePayload(trackedData)}}><DeleteIcon fontSize="small" /></MythicActionButton>
                                                </MythicStyledTooltip>
                                            }
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell style={{width: "60px"}}>
                                            <MythicStyledTooltip title={trackedData.payloadtype.name}>
                                                <MythicAgentSVGIcon payload_type={trackedData.payloadtype.name} style={{height: "40px"}}/>
                                            </MythicStyledTooltip>
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>{b64DecodeUnicode(trackedData.filemetum.filename_text)}</MythicStyledTableCell>
                                        <MythicStyledTableCell style={{width: "3rem"}}>
                                            <PayloadsTableRowBuildStatus {...trackedData} />
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell style={{width: "3rem"}}>
                                            <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="info" disableFocusRipple={true}
                                                        disableRipple={true} size="small" onClick={() => onViewDetailedData(trackedData)}>
                                                <InfoIconOutline fontSize="small" />
                                            </MythicActionButton>
                                        </MythicStyledTableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </TableContainer>
                    <MythicClientSideTablePagination pagination={pagination} />
                    </>
                )}
            </EventingDetailSection>
        </>
    )
}
function EventDetailsTaskTable({tasks}){
    const taskRows = tasks || [];
    const taskCount = taskRows.length;
    const pagination = useMythicClientPagination({items: taskRows});
    return (
        <EventingDetailSection collapsible title="Tasks issued" count={taskCount}>
            {taskCount === 0 ? (
                <EventingSectionEmpty
                    title="No tasks issued"
                    description="This workflow has not issued any tasks."
                />
            ) : (
                <>
                    <TableContainer className="mythic-eventing-detail-table-wrap mythic-fixed-row-table-wrap overflow-auto">
                        <Table style={{height: "auto"}}>
                            <TableHead>
                                <TableRow>
                                    <MythicStyledTableCell style={{width: "4rem"}}>Type</MythicStyledTableCell>
                                    <MythicStyledTableCell>Callback</MythicStyledTableCell>
                                    <MythicStyledTableCell>Task</MythicStyledTableCell>
                                    <MythicStyledTableCell>Command</MythicStyledTableCell>
                                    <MythicStyledTableCell>Operator</MythicStyledTableCell>
                                </TableRow>
                            </TableHead>
                            <TableBody>
                                {pagination.pageData.map(trackedData => (
                                    <TableRow key={"tasks" + trackedData.id} hover>
                                        <MythicStyledTableCell style={{width: "4rem"}}>
                                            {trackedData.callback?.payload?.payloadtype?.name &&
                                                <MythicAgentSVGIcon payload_type={trackedData.callback.payload.payloadtype.name}
                                                                    style={{height: "40px"}} />
                                            }
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            <Link className="mythic-eventing-resource-link" color="textPrimary" underline="always" target="_blank"
                                                  href={"/new/callbacks/" + trackedData.callback.display_id}>{trackedData.callback.display_id}</Link>
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            <Link className="mythic-eventing-resource-link" color={"textPrimary"} underline={"always"} target={"_blank"}
                                                  href={"/new/task/" + trackedData.display_id}>{trackedData.display_id}</Link>
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            <span className="mythic-eventing-resource-command font-850 text-primary">{trackedData.command_name}</span> {trackedData.display_params}
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            {trackedData.operator.username}
                                        </MythicStyledTableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </TableContainer>
                    <MythicClientSideTablePagination pagination={pagination} />
                </>
            )}
        </EventingDetailSection>
    )
}
function EventDetailsFilesTable({files}){
    const fileRows = files || [];
    const fileCount = fileRows.length;
    const pagination = useMythicClientPagination({items: fileRows});
    const [downloadBulk] = useMutation(downloadBulkQuery, {
        onCompleted: (data) => {
            snackActions.dismiss();
            if(data.downloadBulk.status === "success"){
                snackActions.success(<SnackMessage
                    file_id={data.downloadBulk.file_id}
                />, {toastId: data.downloadBulk.file_id, autoClose: false, closeOnClick: false});
            }else{
                snackActions.error(data.downloadBulk.error);
            }
        },
        onError: (data) => {
            console.log(data);
            snackActions.error("Failed to zip up files");
        }
    });
    const onDownloadBulkPayloads = () => {
        snackActions.info("Zipping up files...");
        let fileIds = [];
        for(let i = 0; i < fileRows.length; i++){
            if( !fileRows[i].deleted){
                fileIds.push(fileRows[i].agent_file_id);
            }
        }
        downloadBulk({variables:{files: fileIds}})
    }
    return (
        <EventingDetailSection
            collapsible
            title="Files tracked"
            count={fileCount}
            actions={
                fileCount > 0 &&
                <MythicActionButton compact tone="info" size="small" onClick={onDownloadBulkPayloads}
                        variant="outlined" startIcon={<ArchiveIcon fontSize="small" />}
                >
                    Zip and download
                </MythicActionButton>
            }
        >
            {fileCount === 0 ? (
                <EventingSectionEmpty
                    title="No files tracked"
                    description="This workflow has not tracked any files."
                />
            ) : (
                <>
                    <TableContainer className="mythic-eventing-detail-table-wrap mythic-fixed-row-table-wrap overflow-auto">
                        <Table style={{height: "auto"}}>
                            <TableHead>
                                <TableRow>
                                    <MythicStyledTableCell>File name</MythicStyledTableCell>
                                    <MythicStyledTableCell>Comment</MythicStyledTableCell>
                                    <MythicStyledTableCell>Size</MythicStyledTableCell>
                                </TableRow>
                            </TableHead>
                            <TableBody>
                                {pagination.pageData.map(trackedData => (
                                    <TableRow key={"filemeta" + trackedData.id} hover>
                                        <MythicStyledTableCell>
                                            {trackedData.deleted ? (
                                                <Typography variant="body2" style={{wordBreak: "break-all"}}>
                                                    {b64DecodeUnicode(trackedData.full_remote_path_text) === "" ?
                                                        b64DecodeUnicode(trackedData.filename_text) :
                                                        b64DecodeUnicode(trackedData.full_remote_path_text)}
                                                </Typography>
                                            ) : (
                                                <FileDownloadLinkWithAuth className="mythic-eventing-resource-link" color="textPrimary" underline="always" href={"/direct/download/" + trackedData.agent_file_id}>
                                                    {b64DecodeUnicode(trackedData.full_remote_path_text) === "" ?
                                                        b64DecodeUnicode(trackedData.filename_text) :
                                                        b64DecodeUnicode(trackedData.full_remote_path_text)}
                                                </FileDownloadLinkWithAuth>
                                            )
                                            }
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            {trackedData.comment}
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            {getStringSize({cellData: {"plaintext": trackedData.size}})}
                                        </MythicStyledTableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </TableContainer>
                    <MythicClientSideTablePagination pagination={pagination} />
                </>
            )}
        </EventingDetailSection>
    )
}
