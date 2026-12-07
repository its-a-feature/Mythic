import {useTheme} from "@mui/material/styles";
import React from "react";
import {gql, useMutation, useQuery} from "@apollo/client";
import {payloadsDelete} from "../Payloads/Payloads";
import {snackActions} from "../../utilities/Snackbar";
import DialogContent from "@mui/material/DialogContent";
import Accordion from "@mui/material/Accordion";
import AccordionSummary from "@mui/material/AccordionSummary";
import ExpandMoreIcon from "@mui/icons-material/ExpandMore";
import AccordionDetails from "@mui/material/AccordionDetails";
import AceEditor from "react-ace";
import DialogActions from "@mui/material/DialogActions";
import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import {EventingDetailSquareChipWrapper, EventingDialogTitle, GetTimeDuration} from "./EventStepRender";
import {MythicEmptyState, MythicErrorState, MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";
import {MythicClientSideTablePagination, useMythicClientPagination} from "../../MythicComponents/MythicTablePagination";
import TableContainer from "@mui/material/TableContainer";
import Table from "@mui/material/Table";
import TableHead from "@mui/material/TableHead";
import TableRow from "@mui/material/TableRow";
import MythicStyledTableCell from "../../MythicComponents/MythicTableCell";
import TableBody from "@mui/material/TableBody";
import {Link, Typography} from "@mui/material";
import {APITokenRow} from "../Settings/SettingsOperatorAPITokenRow";
import {MythicConfirmDialog} from "../../MythicComponents/MythicConfirmDialog";
import {MythicDialog} from "../../MythicComponents/MythicDialog";
import {DetailedPayloadTable} from "../Payloads/DetailedPayloadTable";
import ArchiveIcon from "@mui/icons-material/Archive";
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import DeleteIcon from "@mui/icons-material/Delete";
import {b64DecodeUnicode} from "../Callbacks/ResponseDisplay";
import {PayloadsTableRowBuildStatus} from "../Payloads/PayloadsTableRowBuildStatus";
import InfoIconOutline from "@mui/icons-material/InfoOutlined";
import {FileDownloadLinkWithAuth} from "../../utilities/FileDownloadWithAuth";
import {downloadBulkQuery, SnackMessage} from "../Search/FileMetaTable";
import {getStringSize} from "../Callbacks/ResponseDisplayTable";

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
const EventingHeaderDuration = ({data}) => (
    <div className="mythic-eventing-header-duration leading-120 inline-flex flex-column gap-2 text-right">
        <span className="mythic-eventing-header-duration-label text-2xs font-850">Duration</span>
        <GetTimeDuration data={data} customStyle={{fontSize: "unset", marginLeft: 0}}/>
    </div>
)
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
export function EventStepInstanceDetailDialog({selectedEventStepInstance, onClose}) {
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
                        <EventingDetailSquareChipWrapper label="Action" value={stepDefinition.action} />
                        <EventingDetailSquareChipWrapper label="Depends on" value={stepDefinition.depends_on?.length > 0 ? stepDefinition.depends_on.join(", ") : "None"} />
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
                        <EventingDetailSquareChipWrapper label="Instance" value={selectedEventGroupInstance} />
                        <EventingDetailSquareChipWrapper label="Trigger" value={groupInstance.trigger} />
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
export function EventStepDetailDialog({selectedEventStep, onClose}) {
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
                        <EventingDetailSquareChipWrapper label="Action" value={stepDefinition.action} />
                        <EventingDetailSquareChipWrapper label="Depends on" value={stepDefinition.depends_on?.length > 0 ? stepDefinition.depends_on.join(", ") : "None"} />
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
                                    <MythicStyledTableCell style={{width: "2rem"}}></MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "5rem"}}>Active</MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "12rem"}}>Created By</MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "7rem"}}>Token</MythicStyledTableCell>
                                    <MythicStyledTableCell style={{width: "9rem"}}>Type</MythicStyledTableCell>
                                    <MythicStyledTableCell>Name</MythicStyledTableCell>
                                    <MythicStyledTableCell></MythicStyledTableCell>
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