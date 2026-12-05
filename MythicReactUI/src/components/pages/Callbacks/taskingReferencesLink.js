import React from 'react';
import {gql, useQuery} from '@apollo/client';
import {Autocomplete, Box, CircularProgress, DialogActions, DialogContent, DialogTitle, Tab, Tabs, TextField, Typography} from '@mui/material';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import LinkIcon from '@mui/icons-material/Link';
import DeviceHubIcon from '@mui/icons-material/DeviceHub';
import MemoryIcon from '@mui/icons-material/Memory';
import RouteIcon from '@mui/icons-material/AltRoute';
import {b64DecodeUnicode} from './ResponseDisplay';
import {MythicStyledTooltip} from '../../MythicComponents/MythicStyledTooltip';
import {snackActions} from '../../utilities/Snackbar';
import {getLinkPeer, getPreferredLinkEdges} from './linkInfoUtils';
import {MythicChip} from '../../MythicComponents/MythicChip';

export const linkReferenceKeyword = "link";
export const linkReferenceKinds = {
    callback: "callback",
    payload: "payload",
    edge: "edge",
};

const linkReferencePrefix = "@link:";
const linkReferenceRegex = /@link:/gi;

export function scanLinkReference(text, index) {
    const bodyStart = index + linkReferencePrefix.length;
    if(text.slice(index, bodyStart).toLowerCase() !== linkReferencePrefix){
        return undefined;
    }
    const argumentRanges = [];
    let start = bodyStart;
    let end = start;
    let quoted = false;
    for(; end < text.length; end++){
        const char = text[end];
        if(quoted){
            if(char === "\\" && end + 1 < text.length){
                end++;
            }else if(char === '"'){
                quoted = false;
            }
        }else if(char === '"' && text.slice(start, end).toLowerCase() === "filename="){
            quoted = true;
        }else if(/[\s"']/.test(char)){
            break;
        }else if(char === ","){
            argumentRanges.push({start, end});
            start = end + 1;
        }
    }
    argumentRanges.push({start, end});
    return {index, bodyStart, end, argumentRanges};
}

const safeDecode = (value) => {
    try{
        return value ? b64DecodeUnicode(value) : "";
    }catch(error){
        return value || "";
    }
}

const compactUUID = (value) => {
    const text = String(value || "");
    if(text.length <= 12){
        return text;
    }
    return `${text.slice(0, 8)}...${text.slice(-4)}`;
}

const parseLinkReferenceArguments = (parts) => {
    const args = Object.create(null);
    for(const part of parts){
        const [rawKey, ...valueParts] = part.split("=");
        if(valueParts.length === 0){
            return undefined;
        }
        const key = String(rawKey || "").trim().toLowerCase();
        const value = valueParts.join("=").trim();
        if(key === "" || value === "" || args[key] !== undefined){
            return undefined;
        }
        args[key] = value;
    }
    return args;
}

const canonicalLinkSelector = (args) => {
    return Object.keys(args).sort().map((key) => `${key}=${args[key]}`).join(",");
}

const parseScannedLinkReference = (text, {index, end, argumentRanges}) => {
    const parts = argumentRanges.map(range => text.slice(range.start, range.end));
    const args = parseLinkReferenceArguments(parts);
    if(!args){
        return undefined;
    }
    const keys = Object.keys(args);
    const displayID = Number(args.callback);
    const isCallback = /^\+?\d+$/.test(args.callback || "") && Number.isSafeInteger(displayID) &&
        displayID > 0 && keys.every(key => key === "callback" || key === "c2");
    const filename = args.filename && decodeLinkFilename(args.filename);
    const isPayload = filename && args.host && keys.every(key => ["filename", "host", "c2"].includes(key));
    if(!isCallback && !isPayload){
        return undefined;
    }
    const quotedFilename = argumentRanges.find((_, i) => /^filename="/i.test(parts[i]));
    return {
        raw: text.slice(index, end),
        keyword: linkReferenceKeyword,
        selector: canonicalLinkSelector(args),
        field: "",
        index,
        quotedFilename,
        args,
        filename,
        linkType: isCallback ? linkReferenceKinds.callback : linkReferenceKinds.payload,
    };
}

export const parseLinkReferences = (value) => {
    const text = String(value || "");
    const references = [];
    let nextIndex = 0;
    for(const match of text.matchAll(linkReferenceRegex)){
        if(match.index < nextIndex){
            continue;
        }
        const scanned = scanLinkReference(text, match.index);
        nextIndex = scanned.end;
        const reference = parseScannedLinkReference(text, scanned);
        if(reference){
            references.push(reference);
        }
    }
    return references;
}

export const isLinkReference = (reference) => reference?.keyword?.toLowerCase() === linkReferenceKeyword;

const formatLinkFilename = (filename) => /[\s,"'\\@]/.test(filename) ? JSON.stringify(filename) : filename;

const decodeLinkFilename = (filename) => {
    try{
        const decoded = filename.startsWith('"') ? JSON.parse(filename) : filename;
        return !decoded || decoded.includes("\0") ? undefined : decoded;
    }catch(error){
        return undefined;
    }
}

const formatLinkProfile = (profile) => profile ? `,c2=${profile}` : "";

export const formatLinkCallbackReference = (callbackDisplayID, c2ProfileName) =>
    `@link:callback=${callbackDisplayID}${formatLinkProfile(c2ProfileName)}`;

export const formatLinkPayloadReference = (filename, host, c2ProfileName) =>
    `@link:filename=${formatLinkFilename(filename)},host=${host.trim().toUpperCase()}${formatLinkProfile(c2ProfileName)}`;

export const getLinkTaskReferenceReviewLabel = (reference) =>
    reference.linkType === linkReferenceKinds.callback ? "Link callback" : "Link payload";

export const getLinkTaskReferenceReviewValue = (reference) => {
    /*
    const profile = reference.args.c2 ? ` via ${reference.args.c2}` : "";
    if(reference.linkType === linkReferenceKinds.callback){
        return `Callback ${reference.args.callback}${profile}`;
    }
    return `${reference.filename} on ${reference.args.host}${profile}`;

     */
    return reference.raw;
}

export function LinkReferenceTokenDisplay({reference}) {
    return (
        <MythicStyledTooltip title={reference.raw}>
            <span className="mythic-reference-token text-xs font-700 leading-140 items-center inline-flex max-w-full min-w-0 wrap-anywhere rounded cursor-pointer mythic-tone-secondary bg-tone-1 border border-tone-2 font-mono">
                {getLinkTaskReferenceReviewValue(reference)}
            </span>
        </MythicStyledTooltip>
    )
}

const linkReferencePickerQuery = gql`
query LinkReferencePicker($operation_id: Int!, $callback_id: Int!) {
    callback(
        where: {active: {_eq: true}, operation_id: {_eq: $operation_id}, callbackc2profiles: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}},
        order_by: {display_id: desc}
    ) {
        id
        display_id
        host
        description
        agent_callback_id
        payload {
            uuid
            description
            auto_generated
            payloadtype {
                name
            }
            filemetum {
                filename_text
            }
            task {
                id
                display_id
                command_name
            }
        }
        callbackc2profiles(where: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}) {
            c2profile {
                id
                name
            }
        }
    }
    payload(
        where: {deleted: {_eq: false}, build_phase: {_eq: "success"}, operation_id: {_eq: $operation_id}, payloadc2profiles: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}},
        order_by: {id: desc}
    ) {
        id
        uuid
        description
        auto_generated
        payloadtype {
            name
        }
        filemetum {
            filename_text
            timestamp
        }
        task {
            id
            display_id
            command_name
        }
        payloadc2profiles(where: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}) {
            c2profile {
                id
                name
            }
        }
    }
    payloadonhost(
        where: {deleted: {_eq: false}, operation_id: {_eq: $operation_id}, payload: {payloadc2profiles: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}}},
        order_by: {host: asc}
    ) {
        host
    }
    callbackgraphedge(
        where: {operation_id: {_eq: $operation_id}, c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}, _or: [{source_id: {_eq: $callback_id}}, {destination_id: {_eq: $callback_id}}]},
        order_by: {id: desc}
    ) {
        id
        end_timestamp
        c2profile {
            id
            name
            is_p2p
        }
        source {
            id
            display_id
            host
            user
            pid
            description
            callbackc2profiles(where: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}) {
                c2profile {
                    id
                    name
                }
            }
            payload {
                uuid
                description
                payloadtype {
                    name
                }
                filemetum {
                    filename_text
                }
            }
        }
        destination {
            id
            display_id
            host
            user
            pid
            description
            callbackc2profiles(where: {c2profile: {is_p2p: {_eq: true}, deleted: {_eq: false}}}) {
                c2profile {
                    id
                    name
                }
            }
            payload {
                uuid
                description
                payloadtype {
                    name
                }
                filemetum {
                    filename_text
                }
            }
        }
    }
}
`;

export const getLinkProfileChoices = (associations) => {
    const profiles = new Map();
    for(const {c2profile} of associations || []){
        if(c2profile?.name){
            profiles.set(c2profile.id, c2profile);
        }
    }
    return [...profiles.values()].sort((a, b) => a.name.localeCompare(b.name));
}

const optionMatchesSearch = (option, search) => {
    const normalizedSearch = String(search || "").trim().toLowerCase();
    if(normalizedSearch === ""){
        return true;
    }
    return option.searchText.includes(normalizedSearch);
}

const taskLabel = (task) => {
    if(!task?.display_id){
        return "";
    }
    return `Task ${task.display_id}${task.command_name ? ` ${task.command_name}` : ""}`;
}

const payloadFilename = (payload) => safeDecode(payload?.filemetum?.filename_text) || compactUUID(payload?.uuid);

const callbackUserPidLabel = (callback) => {
    const user = callback?.user || "unknown user";
    const pid = callback?.pid === undefined || callback?.pid === null || callback?.pid === "" ? "" : `PID ${callback.pid}`;
    return [user, pid].filter(Boolean).join(" · ");
}

const buildCallbackOptions = (callbacks) => {
    return (callbacks || []).map((callback) => {
        const profiles = getLinkProfileChoices(callback.callbackc2profiles);
        const filename = payloadFilename(callback.payload);
        const sourceTask = taskLabel(callback.payload?.task);
        return {
            type: linkReferenceKinds.callback,
            id: `callback-${callback.id}`,
            title: `Callback ${callback.display_id}`,
            subtitle: `${callback.host || ""}${callback.description ? ` · ${callback.description}` : ""}`,
            detail: `${filename} · ${callback.payload?.payloadtype?.name || "payload"}${callback.payload?.auto_generated ? " · generated" : ""}${sourceTask ? ` · ${sourceTask}` : ""}`,
            profiles,
            callback,
            searchText: [
                callback.display_id,
                callback.host,
                callback.description,
                filename,
                callback.payload?.description,
                callback.payload?.payloadtype?.name,
                sourceTask,
                profiles.map((profile) => profile.name).join(" "),
            ].join(" ").toLowerCase(),
        };
    });
}

const buildPayloadOptions = (payloads) => {
    return (payloads || []).filter(payload => payload.filemetum?.filename_text).map((payload) => {
        const profiles = getLinkProfileChoices(payload.payloadc2profiles);
        const filename = payloadFilename(payload);
        const sourceTask = taskLabel(payload.task);
        return {
            type: linkReferenceKinds.payload,
            id: `payload-${payload.id}`,
            title: filename,
            subtitle: payload.description || compactUUID(payload.uuid),
            detail: `${payload.payloadtype?.name || "payload"}${payload.auto_generated ? " · generated" : ""}${sourceTask ? ` · ${sourceTask}` : ""}`,
            profiles,
            payload,
            searchText: [
                payload.uuid,
                filename,
                payload.description,
                payload.payloadtype?.name,
                payload.auto_generated ? "generated" : "",
                sourceTask,
                profiles.map((profile) => profile.name).join(" "),
            ].join(" ").toLowerCase(),
        };
    });
}

const buildEdgeOptions = (edges, callbackID) => {
    return getPreferredLinkEdges(edges, callbackID).map((edge) => {
        const peer = getLinkPeer(edge, callbackID);
        const filename = payloadFilename(peer?.payload);
        const connectionActive = !edge.end_timestamp;
        const edgeSummary = {
            endedAt: edge.end_timestamp,
            host: peer?.host || "Unknown host",
            callbackLabel: peer?.display_id ? `Callback ${peer.display_id}` : "Callback unknown",
            userPidLabel: callbackUserPidLabel(peer),
            payloadType: peer?.payload?.payloadtype?.name || "payload",
            connectionLabel: connectionActive ? "Active" : "Inactive",
            connectionActive,
            c2ProfileName: edge.c2profile?.name || "c2",
            filename,
            description: peer?.description || "",
        };
        return {
            type: linkReferenceKinds.edge,
            id: `edge-${edge.id}`,
            title: edgeSummary.host,
            subtitle: `${edgeSummary.callbackLabel} · ${edgeSummary.userPidLabel}`,
            detail: `${edgeSummary.payloadType} · ${edgeSummary.connectionLabel} · ${edgeSummary.c2ProfileName} · ${filename}`,
            profiles: [edge.c2profile],
            callback: peer,
            edgeSummary,
            searchText: [
                edge.c2profile?.name,
                peer?.display_id,
                peer?.host,
                peer?.user,
                peer?.pid,
                peer?.description,
                filename,
                peer?.payload?.payloadtype?.name,
                edge.end_timestamp ? "inactive" : "active",
            ].join(" ").toLowerCase(),
        };
    });
}

const getHostOptions = (data) => {
    const hosts = new Set();
    (data?.callback || []).forEach((callback) => {
        if(callback.host){
            hosts.add(callback.host.toUpperCase());
        }
    });
    (data?.payloadonhost || []).forEach((payloadOnHost) => {
        if(payloadOnHost.host){
            hosts.add(payloadOnHost.host.toUpperCase());
        }
    });
    return Array.from(hosts).sort((a, b) => a.localeCompare(b));
}

export function useLinkReferenceOptions(operationID, callbackID, skip = false) {
    const {data, loading, error} = useQuery(linkReferencePickerQuery, {
        fetchPolicy: "cache-and-network",
        skip: skip || !operationID || !callbackID,
        variables: {operation_id: operationID, callback_id: callbackID},
    });
    const callbackOptions = React.useMemo(() => buildCallbackOptions(data?.callback), [data]);
    const payloadOptions = React.useMemo(() => buildPayloadOptions(data?.payload), [data]);
    const edgeOptions = React.useMemo(() => buildEdgeOptions(data?.callbackgraphedge, callbackID), [callbackID, data]);
    const hostOptions = React.useMemo(() => getHostOptions(data), [data]);
    return {loading, error, callbackOptions, payloadOptions, edgeOptions, hostOptions};
}

export function getLinkCompletionContext(text, cursor) {
    let nextIndex = 0;
    for(const match of text.matchAll(linkReferenceRegex)){
        if(match.index >= cursor){
            break;
        }
        if(match.index < nextIndex || (match.index > 0 && !/[\s"']/.test(text[match.index - 1]))){
            continue;
        }
        const link = scanLinkReference(text, match.index);
        nextIndex = link.end;
        if(cursor < link.bodyStart || cursor > link.end){
            continue;
        }
        const {argumentRanges} = link;
        const range = argumentRanges.find(({start, end}) => start <= cursor && cursor <= end);
        const equals = text.indexOf("=", range.start);
        const completingValue = equals !== -1 && equals < cursor;
        const start = completingValue ? equals + 1 : range.start;
        const otherArgs = argumentRanges.filter(argument => argument !== range)
            .map(argument => text.slice(argument.start, argument.end));
        return {
            start,
            end: range.end,
            key: completingValue ? text.slice(range.start, equals).toLowerCase() : "",
            prefix: text.slice(start, cursor),
            args: parseLinkReferenceArguments(otherArgs) || {},
        };
    }
    return undefined;
}

export function getLinkCompletionOptions(context, parameterType, data) {
    const {key, prefix, args} = context;
    const isLinkInfo = parameterType === "LinkInfo";
    const callbacks = isLinkInfo ? data.edgeOptions : data.callbackOptions;
    let choices;
    switch(key){
        case "":
            if(args.callback || (args.host && args.filename)){
                choices = args.c2 ? [] : ["c2="];
            }else if(isLinkInfo){
                choices = ["callback="];
            }else if(args.host){
                choices = ["filename="];
            }else if(args.filename){
                choices = ["host="];
            }else{
                choices = prefix.toLowerCase().startsWith("f") ? ["filename="] : ["host=", "callback="];
            }
            break;
        case "host":
            choices = isLinkInfo ? [] : data.hostOptions;
            break;
        case "filename":
            choices = isLinkInfo ? [] : data.payloadOptions
                .filter(option => !args.c2 || option.profiles.some(profile => profile.name.toLowerCase() === args.c2.toLowerCase()))
                .map(option => option.title);
            break;
        case "callback":
            choices = callbacks.map(option => String(option.callback.display_id));
            break;
        case "c2": {
            const options = args.callback
                ? callbacks.filter(option => Number(args.callback) === option.callback.display_id)
                : data.payloadOptions.filter(option => args.filename && option.title === decodeLinkFilename(args.filename));
            choices = options.flatMap(option => option.profiles.map(profile => profile.name));
            break;
        }
        default:
            choices = [];
    }
    const filenamePrefix = prefix.startsWith('"')
        ? decodeLinkFilename(prefix) ?? decodeLinkFilename(prefix + '"') ?? prefix.slice(1)
        : prefix;
    const search = (key === "filename" ? filenamePrefix : prefix).toLowerCase();
    const matches = [...new Set(choices)].filter(choice => choice.toLowerCase().startsWith(search));
    return key === "filename" ? matches.map(formatLinkFilename) : matches;
}

function LinkInfoEdgeOptionSummary({option, icon}) {
    const edgeSummary = option.edgeSummary;
    const secondaryDetails = [
        edgeSummary.endedAt,
        edgeSummary.c2ProfileName,
        edgeSummary.filename,
        edgeSummary.description,
    ].filter(Boolean).join(" · ");
    return (
        <Box className="mythic-link-reference-edge-summary flex flex-column gap-3 min-w-0">
            <Box className="mythic-link-reference-edge-primary items-center flex flex-wrap gap-3 min-w-0">
                <span className="mythic-link-reference-icon inline-flex flex-none text-muted">{icon}</span>
                <Typography component="span" className="mythic-link-reference-edge-host text-sm font-800 min-w-0 wrap-anywhere text-primary">
                    {edgeSummary.host}
                </Typography>
                <MythicChip size="small" variant="outlined" label={edgeSummary.callbackLabel} />
                <MythicChip size="small" variant="outlined" label={edgeSummary.userPidLabel} />
                <MythicChip size="small" variant="outlined" label={edgeSummary.payloadType} />
                <MythicChip
                    size="small"
                    variant="outlined"
                    label={edgeSummary.connectionLabel}
                    tone={edgeSummary.connectionActive ? "success" : "warning"}
                />
            </Box>
            <Typography component="span" className="mythic-link-reference-edge-secondary text-xs leading-125 min-w-0 wrap-anywhere text-muted">
                {secondaryDetails}
            </Typography>
        </Box>
    )
}

function LinkReferenceOption({option, host, onSelect}) {
    const icon = option.type === linkReferenceKinds.callback ? <DeviceHubIcon fontSize="small" /> :
        option.type === linkReferenceKinds.payload ? <MemoryIcon fontSize="small" /> :
        <RouteIcon fontSize="small" />;
    const requiresHost = option.type === linkReferenceKinds.payload;
    const hostReady = !requiresHost || String(host || "").trim() !== "";
    const onSelectWithProfile = (profile) => {
        if(option.type === linkReferenceKinds.payload){
            onSelect(formatLinkPayloadReference(option.title, host, profile.name));
        }else{
            onSelect(formatLinkCallbackReference(option.callback.display_id, profile.name));
        }
    }
    const onSelectFromRow = () => {
        if(requiresHost && !hostReady){
            snackActions.warning("Select or enter the host for this payload link");
            return;
        }
        if(option.profiles.length === 1){
            onSelectWithProfile(option.profiles[0]);
            return;
        }
        if(option.profiles.length > 1){
            snackActions.warning("Select which C2 profile to use for this link");
        }
    }
    return (
        <Box className={`mythic-link-reference-row flex flex-column gap-3 min-w-0 rounded border-subtle${option.profiles.length > 0 ? " mythic-link-reference-row-selectable cursor-pointer" : ""}`}
             onClick={onSelectFromRow}
             onKeyDown={(event) => {
                 if(event.key === "Enter" || event.key === " "){
                     event.preventDefault();
                     onSelectFromRow();
                 }
             }}
             role="button"
             tabIndex={option.profiles.length > 0 ? 0 : -1}>
            {option.type === linkReferenceKinds.edge ? (
                <LinkInfoEdgeOptionSummary option={option} icon={icon} />
            ) : (
                <>
                    <Box className="mythic-link-reference-row-header items-start flex gap-5 justify-between min-w-0">
                        <Typography component="span" className="mythic-link-reference-title text-sm font-700 items-center inline-flex flex-fill gap-3 min-w-0 text-primary">
                            <span className="mythic-link-reference-icon inline-flex flex-none text-muted">{icon}</span>
                            {option.title}
                        </Typography>
                        <Typography component="span" className="mythic-link-reference-subtitle text-xs min-w-0 wrap-anywhere text-muted text-right">
                            {option.subtitle}
                        </Typography>
                    </Box>
                    <Typography component="span" className="mythic-link-reference-detail text-xs leading-125 min-w-0 wrap-anywhere text-muted" title={option.detail}>
                        {option.detail}
                    </Typography>
                </>
            )}
            <Box className="mythic-link-reference-actions items-center flex flex-wrap gap-3">
                {option.profiles.map((profile) => (
                    <MythicActionButton
                        key={profile.name}
                        size="small"
                        variant="outlined"
                        disabled={!hostReady}
                        className="mythic-link-reference-action-button"
                        startIcon={<LinkIcon fontSize="small" />}
                        onClick={(event) => {
                            event.preventDefault();
                            event.stopPropagation();
                            onSelectWithProfile(profile);
                        }}
                    >
                        {`Use ${profile.name}`}
                    </MythicActionButton>
                ))}
                {!hostReady &&
                    <Typography component="span" className="mythic-link-reference-requirement">
                        Payload host required
                    </Typography>
                }
            </Box>
        </Box>
    )
}

export function LinkReferencePickerDialog({operation_id, callback_id, parameterType, defaultHost="", onClose, onSelect}) {
    const [search, setSearch] = React.useState("");
    const [host, setHost] = React.useState(String(defaultHost || "").toUpperCase());
    const [agentConnectTab, setAgentConnectTab] = React.useState(linkReferenceKinds.callback);
    const {loading, error, callbackOptions, payloadOptions, edgeOptions, hostOptions} =
        useLinkReferenceOptions(operation_id, callback_id);
    const options = React.useMemo(() => {
        if(parameterType === "LinkInfo"){
            return edgeOptions;
        }
        if(agentConnectTab === linkReferenceKinds.payload){
            return payloadOptions;
        }
        return callbackOptions;
    }, [agentConnectTab, callbackOptions, edgeOptions, parameterType, payloadOptions]);
    const visibleOptions = React.useMemo(() => {
        return options.filter((option) => optionMatchesSearch(option, search));
    }, [options, search]);
    const isAgentConnect = parameterType === "AgentConnect";
    const searchPlaceholder = !isAgentConnect ? "Edges, callbacks, C2 profiles" :
        agentConnectTab === linkReferenceKinds.payload ? "Payloads, C2 profiles" : "Callbacks, C2 profiles";
    return (
        <>
            <DialogTitle>{isAgentConnect ? "Select Payload / Callback for Linking" : "Select Existing Edge"}</DialogTitle>
            <DialogContent dividers className="mythic-reference-picker-dialog mythic-link-reference-picker-dialog flex flex-column overflow-hidden">
                <Box className="mythic-link-reference-picker-header flex-none border-b-subtle">
                    {isAgentConnect &&
                        <Tabs
                            value={agentConnectTab}
                            onChange={(event, newValue) => setAgentConnectTab(newValue)}
                            className="mythic-link-reference-tabs border-b-subtle"
                        >
                            <Tab value={linkReferenceKinds.callback} label={`Callbacks (${callbackOptions.length})`} />
                            <Tab value={linkReferenceKinds.payload} label={`Payloads (${payloadOptions.length})`} />
                        </Tabs>
                    }
                    <Box className="mythic-link-reference-search-row items-start flex flex-wrap gap-4 min-w-0">
                        <TextField
                            size="small"
                            fullWidth
                            autoFocus
                            color="secondary"
                            value={search}
                            onChange={(event) => setSearch(event.target.value)}
                            label="Search"
                            placeholder={searchPlaceholder}
                            className="mythic-link-reference-search-field"
                        />
                        <MythicChip size="small" variant="outlined" label={loading ? "Loading" : `${visibleOptions.length} shown`} />
                    </Box>
                    {isAgentConnect && agentConnectTab === linkReferenceKinds.payload &&
                        <Box className="mythic-link-reference-host-row items-center flex flex-wrap gap-5 min-w-0">
                            <Typography component="span" className="mythic-link-reference-host-label text-sm font-700 flex-fill text-primary">
                                Connect to the following payload on this host
                            </Typography>
                            <Autocomplete
                                freeSolo
                                size="small"
                                options={hostOptions}
                                inputValue={host}
                                onInputChange={(event, newValue) => setHost(String(newValue || "").toUpperCase())}
                                renderInput={(params) => (
                                    <TextField
                                        {...params}
                                        color="secondary"
                                        label="Host"
                                        placeholder="HOSTNAME"
                                    />
                                )}
                                className="mythic-link-reference-host-field"
                            />
                        </Box>
                    }
                </Box>
                {loading ? (
                    <Box display="flex" justifyContent="center" padding={2}>
                        <CircularProgress size={24} />
                    </Box>
                ) : error ? (
                    <Typography component="div" color="error">Failed to load link options.</Typography>
                ) : (
                    <Box className="mythic-link-reference-results flex flex-fill flex-column gap-4 min-h-0 overflow-auto">
                        {visibleOptions.map((option) => (
                            <LinkReferenceOption key={option.id} option={option} host={host} onSelect={onSelect} />
                        ))}
                        {visibleOptions.length === 0 &&
                            <Typography component="div">No matching link references.</Typography>
                        }
                    </Box>
                )}
            </DialogContent>
            <DialogActions>
                <MythicActionButton onClick={onClose}>Cancel</MythicActionButton>
            </DialogActions>
        </>
    )
}
