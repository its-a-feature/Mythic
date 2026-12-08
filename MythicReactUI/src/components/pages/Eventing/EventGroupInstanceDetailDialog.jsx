import {useTheme} from "@mui/material/styles";
import React from "react";
import {gql, useMutation, useQuery} from "@apollo/client";
import Split from "react-split";
import {payloadsDelete} from "../Payloads/Payloads";
import {snackActions} from "../../utilities/Snackbar";
import DialogContent from "@mui/material/DialogContent";
import AceEditor from "react-ace";
import DialogActions from "@mui/material/DialogActions";
import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import {MythicPageTabs} from "../../MythicComponents/MythicPageTabs";
import {MythicSearchField} from "../../MythicComponents/MythicTableToolbar";
import {getMythicStatusConfig, MythicStatusChip, MythicStatusIcon} from "../../MythicComponents/MythicStatusChip";
import {MythicTimestamp} from "../../MythicComponents/MythicTimestamp";
import {EventingDetailSquareChipWrapper, EventingDialogTitle, GetTimeDuration} from "./EventStepRender";
import {MythicEmptyState, MythicErrorState, MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";
import {MythicClientSideTablePagination, useMythicClientPagination} from "../../MythicComponents/MythicTablePagination";
import TableContainer from "@mui/material/TableContainer";
import Table from "@mui/material/Table";
import TableHead from "@mui/material/TableHead";
import TableRow from "@mui/material/TableRow";
import MythicStyledTableCell from "../../MythicComponents/MythicTableCell";
import TableBody from "@mui/material/TableBody";
import {Link, ListItemButton, Tab, Typography} from "@mui/material";
import {MythicConfirmDialog} from "../../MythicComponents/MythicConfirmDialog";
import {MythicDialog} from "../../MythicComponents/MythicDialog";
import {DetailedPayloadTable} from "../Payloads/DetailedPayloadTable";
import ArchiveIcon from "@mui/icons-material/Archive";
import DeleteIcon from "@mui/icons-material/Delete";
import LayersOutlinedIcon from "@mui/icons-material/LayersOutlined";
import DescriptionOutlinedIcon from "@mui/icons-material/DescriptionOutlined";
import BoltOutlinedIcon from "@mui/icons-material/BoltOutlined";
import LinkIcon from "@mui/icons-material/Link";
import TaskAltIcon from "@mui/icons-material/TaskAlt";
import KeyOutlinedIcon from "@mui/icons-material/KeyOutlined";
import {b64DecodeUnicode} from "../Callbacks/ResponseDisplay";
import {PayloadsTableRowBuildStatus} from "../Payloads/PayloadsTableRowBuildStatus";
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

const getEventGroupRun = gql`
query GetEventGroupRunInspector($eventgroup_instance_id: Int!){
    eventgroupinstance_by_pk(id: $eventgroup_instance_id) {
        id
        status
        created_at
        updated_at
        end_timestamp
        trigger
        trigger_metadata
        environment
        eventgroup {
            name
            description
        }
        eventstepinstances(order_by: [{order: asc}, {id: asc}]) {
            id
            status
            created_at
            updated_at
            end_timestamp
            environment
            inputs
            outputs
            action_data
            user_interaction
            user_interaction_response
            user_interaction_resolved_at
            user_interaction_resolver {
                username
            }
            stdout
            stderr
            eventstep {
                name
                description
                action
                depends_on
                environment
                inputs
                outputs
                action_data
            }
            callbacks(order_by: {id: asc}) {
                id
                display_id
                user
                host
                pid
                process_name
            }
            filemeta(order_by: {id: asc}) {
                id
                agent_file_id
                filename_text
                full_remote_path_text
                deleted
                comment
                size
            }
            payloads(order_by: {id: asc}) {
                id
                uuid
                build_phase
                deleted
                payloadtype {
                    name
                }
                filemetum {
                    id
                    filename_text
                    agent_file_id
                }
            }
            tasks(order_by: {id: asc}) {
                id
                display_id
                command_name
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
            apitokens(order_by: {id: asc}) {
                id
                name
                deleted
                active
                scopes
                token_type
                created_by_operator {
                    username
                }
            }
        }
    }
}
`;

const inspectorViews = [
    {name: "Output", Icon: DescriptionOutlinedIcon},
    {name: "Effects", Icon: BoltOutlinedIcon},
];
const waitingStepStatuses = ["queued", "awaiting_approval", "input_needed"];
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
const EventingDetailSection = ({title, subtitle, children}) => (
    <div className="mythic-eventing-detail-section mythic-eventing-detail-section-expanded bg-surface border-subtle rounded min-w-0 overflow-hidden">
        <div className="mythic-eventing-detail-section-header flex items-center bg-neutral-1 border-b-subtle">
            <div className="mythic-eventing-detail-section-title-stack flex flex-column min-w-0">
                <div className="mythic-eventing-detail-section-title text-primary text-sm font-850 leading-120">{title}</div>
                {subtitle && <div className="mythic-eventing-detail-section-subtitle text-xs font-600 text-muted">{subtitle}</div>}
            </div>
        </div>
        <div className="mythic-eventing-detail-section-body p-6 min-w-0">{children}</div>
    </div>
)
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

export function EventGroupInstanceDetailDialog({selectedEventGroupInstance, initialStepId = null, onClose}) {
    const [selectedStepId, setSelectedStepId] = React.useState(initialStepId);
    const [view, setView] = React.useState("Output");
    const [outputTab, setOutputTab] = React.useState(initialStepId === null ? "Logs" : "Values");
    const [rawJson, setRawJson] = React.useState(false);
    const outputPanelId = React.useId();
    const {data, loading, error, refetch} = useQuery(getEventGroupRun, {
        fetchPolicy: "no-cache",
        variables: {eventgroup_instance_id: selectedEventGroupInstance},
    });
    const run = data?.eventgroupinstance_by_pk;

    if (!run) {
        return loading ? (
            <EventingDialogState title="Loading workflow instance" description="Fetching this run and its steps." onClose={onClose} />
        ) : (
            <EventingDialogState type="error" title="Unable to load workflow instance"
                description={error?.message || "Mythic did not return this workflow instance."} onClose={onClose} />
        );
    }

    const steps = run.eventstepinstances;
    const selectedStep = steps.find(step => step.id === selectedStepId);
    const visibleSteps = selectedStepId === null ? steps : steps.filter(step => step.id === selectedStepId);

    return (
        <>
            <EventingDialogTitle
                title={run.eventgroup?.name}
                subtitle={run.eventgroup?.description}
                actions={<EventingHeaderDuration data={run} />}
                meta={
                    <>
                        <EventingDetailSquareChipWrapper label="Instance" value={run.id} />
                        <EventingDetailSquareChipWrapper label="Trigger" value={run.trigger} />
                    </>
                }
            />
            <DialogContent dividers className="mythic-eventing-detail-dialog-content overflow-hidden bg-page">
                <Split direction="horizontal" sizes={[30, 70]} minSize={[100, 100]} gutterSize={8} snapOffset={0}
                       className="mythic-horizontal-split flex h-full min-h-0 min-w-0 overflow-hidden w-full">
                    <div className="flex flex-column gap-4 min-w-0 overflow-auto p-4 bg-surface border-subtle rounded">
                        <nav aria-label="Inspector view" className="flex flex-column">
                            <Typography className="px-3 text-muted" variant="body2">View</Typography>
                            {inspectorViews.map(({name, Icon}) => (
                                <ListItemButton key={name} selected={view === name} aria-current={view === name ? "true" : undefined}
                                                className={`gap-4 border-b-subtle${view === name ? " mythic-eventing-list-item-selected rounded" : ""}`}
                                                onClick={() => setView(name)}>
                                    <Icon fontSize="small" />
                                    {name}
                                </ListItemButton>
                            ))}
                        </nav>
                        <nav aria-label="Step scope" className="flex flex-column">
                            <Typography className="px-3 text-muted" variant="body2">Scope</Typography>
                            <ListItemButton selected={selectedStepId === null} aria-current={selectedStepId === null ? "true" : undefined}
                                            className={selectedStepId === null ? "border-accent rounded" : "border-b-subtle"} onClick={() => setSelectedStepId(null)}>
                                All steps
                            </ListItemButton>
                            {steps.map(step => {
                                const name = step.eventstep?.name;
                                return (
                                    <ListItemButton key={step.id} selected={selectedStepId === step.id}
                                                    aria-current={selectedStepId === step.id ? "true" : undefined}
                                                    aria-label={`${name}, ${getMythicStatusConfig(step.status).label}`}
                                                    className={`gap-3 ${selectedStepId === step.id ? "border-accent rounded" : "border-b-subtle"}`}
                                                    onClick={() => setSelectedStepId(step.id)}>
                                        <MythicStatusIcon status={step.status} fontSize="small" tooltip />
                                        <span className="flex-fill min-w-0 wrap-anywhere">{name}</span>
                                        <span className="flex-none whitespace-nowrap">
                                            {step.status === "skipped" || step.status === "cancelled" ? (
                                                <Typography variant="caption" color="textSecondary">Did not run</Typography>
                                            ) : <GetTimeDuration data={step} customStyle={{float: "none"}} />}
                                        </span>
                                    </ListItemButton>
                                );
                            })}
                        </nav>
                    </div>
                    <div className="flex flex-column gap-4 min-w-0 min-h-0 overflow-auto p-4">
                        {selectedStepId !== null && !selectedStep && (
                            <EventingSectionEmpty title="Step details unavailable" description="Select All steps to inspect the rest of the run." />
                        )}
                        {(selectedStepId === null || selectedStep) && view === "Overview" && (
                            selectedStep ? (
                                <>
                                    <div className="items-center flex flex-wrap gap-4">
                                        <MythicStatusChip status={selectedStep.status} />
                                        <Typography variant="h6">{selectedStep.eventstep?.name}</Typography>
                                    </div>
                                    {selectedStep.eventstep?.description && <Typography>{selectedStep.eventstep.description}</Typography>}
                                    <div className="flex flex-wrap gap-3">
                                        <EventingDetailSquareChipWrapper label="Action" value={selectedStep.eventstep?.action} />
                                        <EventingDetailSquareChipWrapper label="Depends on" value={selectedStep.eventstep?.depends_on?.join(", ") || "None"} />
                                    </div>
                                    {(Object.keys(selectedStep.user_interaction ?? {}).length > 0 ||
                                        Object.keys(selectedStep.user_interaction_response ?? {}).length > 0) && (
                                        <EventingDetailSection title="Approval and input">
                                            {selectedStep.user_interaction_resolved_at && (
                                                <Typography variant="body2">
                                                    Responded {selectedStep.user_interaction_resolver?.username && <>by {selectedStep.user_interaction_resolver.username} </>}
                                                    <MythicTimestamp>{selectedStep.user_interaction_resolved_at}</MythicTimestamp>
                                                </Typography>
                                            )}
                                            <EventingMetadataPair label="User interaction"
                                                original={JSON.stringify(selectedStep.user_interaction ?? {})}
                                                instance={JSON.stringify(selectedStep.user_interaction_response ?? {})}
                                                originalLabel="Request" instanceLabel="Response" />
                                        </EventingDetailSection>
                                    )}
                                </>
                            ) : (
                                <>
                                    <EventingMetadataPair label="Run metadata. Select a step for more details" original={run.environment} instance={run.trigger_metadata}
                                                         originalLabel="Environment" instanceLabel="Trigger metadata" />
                                </>
                            )
                        )}
                        {(selectedStepId === null || selectedStep) && view === "Output" && (
                            <>
                                <div className="items-center flex flex-wrap gap-4 justify-between">
                                    <div className="items-center flex flex-wrap gap-4">
                                        {selectedStep && <MythicStatusChip status={selectedStep.status} />}
                                        <Typography variant="h6">{selectedStep ? selectedStep.eventstep?.name : "All steps"}</Typography>
                                    </div>
                                    {outputTab !== "Logs" && visibleSteps.length > 0 && (
                                        <MythicActionButton compact variant="outlined" aria-pressed={rawJson} onClick={() => setRawJson(!rawJson)}>
                                            Raw JSON
                                        </MythicActionButton>
                                    )}
                                </div>
                                <MythicPageTabs value={outputTab} onChange={(_, value) => setOutputTab(value)} aria-label="Step output">
                                    {["Inputs", "Outputs", "Action Data", "Env", "Logs", "Interactions"].map(tab => (
                                        <Tab key={tab} label={tab} value={tab} id={`${outputPanelId}-${tab}`} aria-controls={outputPanelId} />
                                    ))}
                                </MythicPageTabs>
                                <div role="tabpanel" id={outputPanelId} aria-labelledby={`${outputPanelId}-${outputTab}`}
                                     className="flex flex-column gap-6 min-w-0">
                                    {visibleSteps.length === 0 && <EventingSectionEmpty title="No steps available" />}
                                    {visibleSteps.map(step => {
                                        const pending = waitingStepStatuses.includes(step.status) || step.status === "running";
                                        const skipped = step.status === "skipped";
                                        const hasLogs = !pending && !skipped && Boolean(step.stdout || step.stderr);
                                        return (
                                            <section key={step.id} className="flex flex-column gap-3 min-w-0">
                                                {selectedStepId === null && (
                                                    <div className="items-center flex flex-wrap gap-4">
                                                        <MythicStatusChip status={step.status} />
                                                        <Typography variant="subtitle1">{step.eventstep?.name}</Typography>
                                                    </div>
                                                )}
                                                {outputTab === "Inputs" ? (
                                                    <EventingStepValues step={step} rawJson={rawJson} label={"Inputs"} field={"inputs"} />
                                                ) : outputTab === "Outputs" ? (
                                                    <EventingStepValues step={step} rawJson={rawJson} label={"Outputs"} field={"outputs"} />
                                                ) : outputTab === "Action Data" ? (
                                                    <EventingStepValues step={step} rawJson={rawJson} label={"Action Data"} field={"action_data"} />
                                                ) : outputTab === "Env" ? (
                                                    <EventingStepValues step={step} rawJson={rawJson} label={"Env"} field={"environment"} />
                                                ) : outputTab === "Interactions" ? (
                                                    (Object.keys(step.user_interaction ?? {}).length > 0 ||
                                                        Object.keys(step.user_interaction_response ?? {}).length > 0) && (
                                                        <EventingDetailSection title="Approval and input">
                                                            {step.user_interaction_resolved_at && (
                                                                <Typography variant="body2">
                                                                    Responded {step.user_interaction_resolver?.username && <>by {step.user_interaction_resolver.username} </>}
                                                                    <MythicTimestamp>{step.user_interaction_resolved_at}</MythicTimestamp>
                                                                </Typography>
                                                            )}
                                                            <EventingMetadataPair label="User interaction"
                                                                                  original={JSON.stringify(step.user_interaction ?? {})}
                                                                                  instance={JSON.stringify(step.user_interaction_response ?? {})}
                                                                                  originalLabel="Request" instanceLabel="Response" />
                                                        </EventingDetailSection>
                                                    )
                                                ) : outputTab === "Logs" ? (
                                                    hasLogs ? (
                                                        <>
                                                            {(step.status === "error" || step.status === "cancelled") && (
                                                                <Typography variant="body2" color="textSecondary">Stored logs may include a previous attempt.</Typography>
                                                            )}
                                                            {["stdout", "stderr"].map(stream => step[stream] && (
                                                                <div key={stream} className="min-w-0">
                                                                    <Typography variant="subtitle2">{stream}</Typography>
                                                                    <pre className="p-4 font-mono whitespace-pre-wrap wrap-anywhere bg-surface-muted border-subtle rounded">
                                                                    {step[stream]}
                                                                </pre>
                                                                </div>
                                                            ))}
                                                        </>
                                                    ) : (
                                                        <Typography variant="body2" color="textSecondary">
                                                            {skipped ? "Did not run" : pending ? "Logs pending" : "No logs captured"}
                                                        </Typography>
                                                    )
                                                ) : null
                                                }
                                            </section>
                                        );
                                    })}
                                </div>
                            </>
                        )}
                        {(selectedStepId === null || selectedStep) && view === "Effects" && (
                            <EventingRunEffects steps={visibleSteps} scope={selectedStepId} onSelectStep={setSelectedStepId} refetch={refetch} />
                        )}
                    </div>
                </Split>
            </DialogContent>
            <DialogActions className="mythic-eventing-detail-dialog-actions gap-4 bg-surface border-t-subtle">
                <MythicActionButton compact onClick={onClose} variant="outlined">Close</MythicActionButton>
            </DialogActions>
        </>
    );
}
const usedTextClassName = "border-accent rounded"
function EventingStepValues({step, rawJson, field}) {
    const waiting = waitingStepStatuses.includes(step.status);
    const skipped = step.status === "skipped";
    const uncertain = step.status === "error" || step.status === "cancelled";
    const unavailable = field !== "environment" && (skipped || waiting || (field === "outputs" && step.status === "running"));
    const configured = step.eventstep?.[field];
    const section =  {
        key: field,
        configured,
        runtime: unavailable ? undefined : step[field],
        missing: unavailable ? (skipped ? "Did not run" : "Pending") : "",
    }
    const configuredFields = configured === undefined || configured === null ? {} : typeof configured === "object" ? configured : {Value: configured};
    const runtimeFields = section.runtime === undefined || section.runtime === null ? {} : typeof section.runtime === "object" ? section.runtime : {Value: section.runtime};
    const fields = new Set([...Object.keys(configuredFields), ...Object.keys(runtimeFields)]);
    return (
        <>
            {uncertain && (
                <Typography variant="body2" color="textSecondary">
                    Stored values may include configuration defaults or data from a previous attempt.
                </Typography>
            )}
            {rawJson ? (
                <>
                    <EventingMetadataPair label={""} originalLabel="Configured" instanceLabel={uncertain ? "Stored snapshot" : "This run"}
                        original={JSON.stringify(section.configured)}
                        instance={JSON.stringify(section.runtime)}
                    />
                </>
            ) : (
                <TableContainer className="flex-none border-subtle rounded overflow-auto">
                    <Table size="small" aria-label="Configured and runtime values">
                        <TableHead className="bg-surface-muted">
                            <TableRow>
                                <MythicStyledTableCell>Field</MythicStyledTableCell>
                                <MythicStyledTableCell width="35%">Configured</MythicStyledTableCell>
                                <MythicStyledTableCell width="35%">{uncertain ? "Stored snapshot" : "This run"}</MythicStyledTableCell>
                            </TableRow>
                        </TableHead>
                                <TableBody key={field}>
                                    {fields.size === 0 && (
                                        <TableRow>
                                            <MythicStyledTableCell colSpan={2} className="text-muted">
                                                {step.eventstep ? "No fields configured" : "Definition unavailable"}
                                            </MythicStyledTableCell>
                                            <MythicStyledTableCell className="text-muted">{section.missing}</MythicStyledTableCell>
                                        </TableRow>
                                    )}
                                    {[...fields].map(field => {
                                        const configuredValue = Object.prototype.hasOwnProperty.call(configuredFields, field)
                                            ? JSON.stringify(configuredFields[field]) : undefined;
                                        const runtimeValue = Object.prototype.hasOwnProperty.call(runtimeFields, field)
                                            ? JSON.stringify(runtimeFields[field]) : undefined;
                                        const changed = runtimeValue !== undefined && configuredValue !== runtimeValue;
                                        return (
                                            <TableRow key={field}>
                                                <MythicStyledTableCell component="th" scope="row" className="font-mono wrap-anywhere">{field}</MythicStyledTableCell>
                                                <MythicStyledTableCell className={`wrap-anywhere ${changed ? "" : usedTextClassName}`}>
                                                    {configuredValue === undefined
                                                        ? <span className="text-muted">{step.eventstep ? "" : "Definition unavailable"}</span>
                                                        : <code className={changed ? "text-muted" : ""}>{configuredValue}</code>}
                                                </MythicStyledTableCell>
                                                <MythicStyledTableCell className={`wrap-anywhere ${changed ? usedTextClassName : ""}`}>
                                                    {runtimeValue === undefined
                                                        ? <span className="text-muted">{section.missing}</span>
                                                        : <code className={changed ? "" : "text-muted"}>{runtimeValue}</code>}
                                                </MythicStyledTableCell>
                                            </TableRow>
                                        );
                                    })}
                                </TableBody>
                    </Table>
                </TableContainer>
            )}
        </>
    );
}

const effectTypes = [
    {key: "filemeta", label: "Files", Icon: DescriptionOutlinedIcon},
    {key: "payloads", label: "Payloads", Icon: LayersOutlinedIcon},
    {key: "callbacks", label: "Callbacks", Icon: LinkIcon},
    {key: "tasks", label: "Tasks", Icon: TaskAltIcon},
    {key: "apitokens", label: "API tokens", Icon: KeyOutlinedIcon},
];

function EventingRunEffects({steps, scope, onSelectStep, refetch}) {
    const [type, setType] = React.useState("all");
    const [search, setSearch] = React.useState("");
    const [payloadDetails, setPayloadDetails] = React.useState(null);
    const [payloadToDelete, setPayloadToDelete] = React.useState(null);
    const effectsPanelId = React.useId();
    const [deletePayload] = useMutation(payloadsDelete, {
        onCompleted: ({updatePayload}) => {
            if (updatePayload.status === "success") {
                snackActions.success("Successfully deleted");
                refetch().catch(() => snackActions.warning("Unable to refresh generated resources"));
            } else {
                snackActions.error(updatePayload.error);
            }
        },
        onError: () => snackActions.warning("Failed to delete payload"),
    });
    const [downloadBulk, {loading: downloading}] = useMutation(downloadBulkQuery, {
        onCompleted: ({downloadBulk}) => {
            snackActions.dismiss();
            if (downloadBulk.status === "success") {
                snackActions.success(<SnackMessage file_id={downloadBulk.file_id} />,
                    {toastId: downloadBulk.file_id, autoClose: false, closeOnClick: false});
            } else {
                snackActions.error(downloadBulk.error);
            }
        },
        onError: () => {
            snackActions.dismiss();
            snackActions.error("Failed to zip up files");
        },
    });

    const counts = Object.fromEntries(effectTypes.map(({key}) => [key, 0]));
    const effects = steps.flatMap(step => effectTypes.flatMap(({key, Icon}) =>
        (step[key] || []).map(resource => {
            counts[key] += 1;
            const stepName = step.eventstep?.name || `Step #${step.id}`;
            let name;
            let detail;
            let href;
            let fileId;
            switch (key) {
                case "filemeta":
                    name = b64DecodeUnicode(resource.full_remote_path_text || "") ||
                        b64DecodeUnicode(resource.filename_text || "") || `File #${resource.id}`;
                    detail = [getStringSize({cellData: {plaintext: resource.size ?? ""}}),
                        resource.deleted && "Deleted", resource.comment].filter(Boolean).join(" · ");
                    fileId = resource.deleted ? undefined : resource.agent_file_id;
                    break;
                case "payloads":
                    name = b64DecodeUnicode(resource.filemetum?.filename_text || "") || `Payload #${resource.id}`;
                    detail = [resource.payloadtype?.name, resource.deleted && "Deleted"].filter(Boolean).join(" · ");
                    fileId = resource.build_phase === "success" && !resource.deleted ? resource.filemetum?.agent_file_id : undefined;
                    break;
                case "callbacks":
                    name = `C-${resource.display_id}`;
                    detail = ["Callback", [resource.user, resource.host].filter(Boolean).join(" @ "),
                        resource.pid && `PID ${resource.pid}`, resource.process_name].filter(Boolean).join(" · ");
                    href = `/new/callbacks/${resource.display_id}`;
                    break;
                case "tasks":
                    name = `T-${resource.display_id}`;
                    detail = [[resource.command_name].filter(Boolean).join(" "),
                        resource.callback?.payload?.payloadtype?.name, resource.operator?.username].filter(Boolean).join(" · ");
                    href = `/new/task/${resource.display_id}`;
                    break;
                case "apitokens":
                    name = resource.name || `API token #${resource.id}`;
                    detail = [resource.deleted ? "Deleted" : resource.active ? "Active" : "Inactive",
                        resource.token_type, resource.created_by_operator?.username, resource.scopes?.join(", ")].filter(Boolean).join(" · ");
                    break;
                default:
                    return null;
            }
            return {key, Icon, name, detail, href, fileId, resource, stepName, stepId: step.id};
        })
    )).filter(Boolean);
    const searchTerm = search.trim().toLowerCase();
    const results = effects.filter(effect =>
        (type === "all" || effect.key === type) &&
        [effect.name, effect.detail, effect.stepName, effect.resource.callback?.display_id]
            .some(value => String(value ?? "").toLowerCase().includes(searchTerm))
    );
    const pagination = useMythicClientPagination({items: results, resetKey: `${scope}:${type}:${searchTerm}`});
    const downloadIds = type === "filemeta" || type === "payloads"
        ? [...new Set(results.map(effect => effect.fileId).filter(Boolean))]
        : [];

    return (
        <>
            <div>
                <Typography variant="h6">Effects</Typography>
                <Typography variant="body2" color="textSecondary">
                    {scope === null ? "All steps" : steps[0]?.eventstep?.name || `Step #${scope}`} · {effects.length} recorded {effects.length === 1 ? "effect" : "effects"}
                </Typography>
            </div>
            <MythicPageTabs value={type} onChange={(_, value) => setType(value)} aria-label="Effect type">
                <Tab value="all" label={`All ${effects.length}`} id={`${effectsPanelId}-all`} aria-controls={effectsPanelId} />
                {effectTypes.map(({key, label}) => (
                    <Tab key={key} value={key} label={`${label} ${counts[key]}`} id={`${effectsPanelId}-${key}`} aria-controls={effectsPanelId} />
                ))}
            </MythicPageTabs>
            <div role="tabpanel" id={effectsPanelId} aria-labelledby={`${effectsPanelId}-${type}`} className="flex flex-column gap-4 min-w-0">
                <MythicSearchField value={search} name="Search effects" placeholder="Search effects"
                    onChange={(_, value) => setSearch(value)} />
                {downloadIds.length > 0 && (
                    <div>
                        <MythicActionButton compact variant="outlined" tone="info" startIcon={<ArchiveIcon fontSize="small" />}
                            disabled={downloading}
                            onClick={() => {
                                snackActions.info("Zipping up files...");
                                downloadBulk({variables: {files: downloadIds}});
                            }}>
                            Zip and download
                        </MythicActionButton>
                    </div>
                )}
                {results.length === 0 ? (
                    <EventingSectionEmpty title={effects.length === 0 ? "No recorded effects" : "No matching effects"} />
                ) : (
                    <>
                        <TableContainer className="overflow-auto">
                            <Table size="small" aria-label="Recorded effects">
                                <TableHead>
                                    <TableRow>
                                        <MythicStyledTableCell>Item</MythicStyledTableCell>
                                        <MythicStyledTableCell>Produced by</MythicStyledTableCell>
                                    </TableRow>
                                </TableHead>
                                <TableBody>
                                    {pagination.pageData.map(({key, Icon, name, detail, href, fileId, resource, stepName, stepId}) => (
                                        <TableRow key={`${key}-${resource.id}`} hover>
                                            <MythicStyledTableCell>
                                                <div className="items-center flex gap-4 min-w-0">
                                                    <Icon fontSize="small" className="flex-none text-muted" />
                                                    <div className="flex-fill min-w-0 wrap-anywhere">
                                                        {key === "payloads" ? (
                                                            <Link component="button" type="button" color="textPrimary" underline="hover"
                                                                  className="text-left font-800" onClick={() => setPayloadDetails(resource)}>{name}</Link>
                                                        ) : href ? (
                                                            <Link color="textPrimary" underline="always" target="_blank" rel="noopener" href={href}>{name}</Link>
                                                        ) : key === "filemeta" && fileId ? (
                                                            <FileDownloadLinkWithAuth color="textPrimary" underline="always" href={`/direct/download/${fileId}`}>
                                                                {name}
                                                            </FileDownloadLinkWithAuth>
                                                        ) : (
                                                            <span className="font-800">{name}</span>
                                                        )}
                                                        <div className="text-muted text-xs">
                                                            {detail}
                                                            {key === "tasks" && resource.callback?.display_id != null && (
                                                                <> · <Link underline="always" target="_blank" rel="noopener" href={`/new/callbacks/${resource.callback.display_id}`}>
                                                                    Callback #{resource.callback.display_id}
                                                                </Link></>
                                                            )}
                                                        </div>
                                                    </div>
                                                    {key === "payloads" && (
                                                        <div className="items-center flex flex-wrap gap-3">
                                                            <PayloadsTableRowBuildStatus {...resource} />
                                                            {!resource.deleted && resource.uuid && (
                                                                <MythicActionButton iconOnly appearance="raised" tone="error" size="small"
                                                                    aria-label={`Delete ${name}`} onClick={() => setPayloadToDelete(resource)}>
                                                                    <DeleteIcon fontSize="small" />
                                                                </MythicActionButton>
                                                            )}
                                                        </div>
                                                    )}
                                                </div>
                                            </MythicStyledTableCell>
                                            <MythicStyledTableCell className="wrap-anywhere">
                                                <Link component="button" type="button" className="text-left" underline="hover"
                                                      onClick={() => onSelectStep(stepId)}>{stepName}</Link>
                                            </MythicStyledTableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </TableContainer>
                        <MythicClientSideTablePagination pagination={pagination} />
                    </>
                )}
            </div>
            {payloadDetails && (
                <MythicDialog fullWidth maxWidth="lg" open onClose={() => setPayloadDetails(null)}
                    innerDialog={<DetailedPayloadTable {...payloadDetails} payload_id={payloadDetails.id} onClose={() => setPayloadDetails(null)} />} />
            )}
            {payloadToDelete && (
                <MythicConfirmDialog open onClose={() => setPayloadToDelete(null)}
                    onSubmit={() => deletePayload({variables: {payload_uuid: payloadToDelete.uuid}})} />
            )}
        </>
    );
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
