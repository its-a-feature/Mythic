import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import {Typography} from '@mui/material';
import SendIcon from '@mui/icons-material/Send';
import React from 'react';
import {TextField} from '@mui/material';
import TuneIcon from '@mui/icons-material/Tune';
import TerminalIcon from '@mui/icons-material/Terminal';
import { MythicDialog } from '../../MythicComponents/MythicDialog';
import {CallbacksTabsTaskingFilterDialog} from './CallbacksTabsTaskingFilterDialog';
import {CallbacksTabsTaskingInputTokenSelect} from './CallbacksTabsTaskingInputTokenSelect';
import { gql, useSubscription, useMutation, useQuery } from '@apollo/client';
import { snackActions } from '../../utilities/Snackbar';
import {meState, operatorSettingDefaults} from '../../../cache';
import {useReactiveVar} from '@apollo/client';
import { validate as uuidValidate } from 'uuid';
import {MythicSelectFromListDialog} from "../../MythicComponents/MythicSelectFromListDialog";
import {Backdrop} from '@mui/material';
import {CircularProgress} from '@mui/material';
import {getDynamicQueryParams} from "./TaskParametersDialogRow";
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import {GetMythicSetting} from "../../MythicComponents/MythicSavedUserSetting";
import { useTheme } from '@mui/material/styles';
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import {getReadableTextColor, isValidHexColor} from "../../MythicComponents/MythicColorInput";
import {copyStringToClipboard} from "../../utilities/Clipboard";
import {MythicChip, SquareChip} from "../../MythicComponents/MythicChip";
import {
    CredentialReferenceSelectFieldDialog,
    CredentialReferenceSelectCredentialDialog,
    formatCredentialReference,
    getTaskReferenceInOtherParameterText,
    LinkReferencePickerDialog,
    parseTaskReferences,
    replaceTextRange
} from "./taskingReferences";
import {getLinkCompletionContext, getLinkCompletionOptions, scanLinkReference, useLinkReferenceOptions} from "./taskingReferencesLink";
import {SettingsOperatorAliasesDialog} from "../Settings/SettingsOperatorAliasesDialog";

const GetLoadedCommandsSubscription = gql`
subscription GetLoadedCommandsSubscription($callback_id: Int!){
    loadedcommands(where: {callback_id: {_eq: $callback_id}}){
        id
        command {
            cmd
            id
            attributes
            description
            payloadtype {
                name
                id
            }
            commandparameters {
                id
                parameter_type: type 
                choices
                description
                dynamic_query_function
                required
                name
                ui_position
                parameter_group_name
                cli_name
                display_name
                limit_credentials_by_type
            }
        }
    }
}
`;
const GetOperatorPayloadAliases = gql`
query GetOperatorPayloadAliases {
    operator_alias(where: {active: {_eq: true}, consuming_container_id: {_is_null: true}}, order_by: {name: asc}) {
        id
        name
        alias
        alias_type
        payloadtype_id
        payloadtype {
            id
            name
        }
    }
}
`;
export const subscriptionCallbackTokens = gql`
subscription subscriptionCallbackTokens ($callback_id: Int!){
  callbacktoken(where: {deleted: {_eq: false}, callback_id: {_eq: $callback_id}}) {
    token {
      token_id
      id
      user
      description
    }
    id
  }
}
`;
const subscriptionTask = gql`
subscription tasksSubscription($callback_id: Int!){
    task_stream(batch_size: 100, cursor: {initial_value: {timestamp: "1970-01-01"}}, where: {callback_id: {_eq: $callback_id}, parent_task_id: {_is_null: true}}){
        id
        original_params
        display_params
        command_name
        comment
        tasking_location
        parameter_group_name
        status
        operator{
            username
        }
        command {
            cmd
            commandparameters {
                id
                type
                name
            }
            payloadtype {
                name
                use_display_params_for_cli_history
            }
        }
    }
}
`;
const contextSubscription = gql`
subscription CallbackMetadataForTasking($callback_id: Int!){
    callback_stream(batch_size: 1, cursor: {initial_value: {timestamp: "1970-01-01"}}, where: {id: {_eq: $callback_id} }){
        cwd
        impersonation_context
        extra_info
        host
        pid
        process_short_name
        user
        ip
        color
        integrity_level
        architecture
    }
}
`;
const GetUpDownArrowName = (task, useDisplayParamsForCLIHistoryUserSetting) => {
    if(task.command){
        if(task?.command?.payloadtype?.use_display_params_for_cli_history){
            if(useDisplayParamsForCLIHistoryUserSetting){
                return task.command.cmd + " " + task.display_params;
            }
            return task.command.cmd + " " + task.original_params;
        }
        return task.command.cmd + " " + task.original_params;
    } else {
        return task.command_name + " " + task.original_params;
    }
}
const GetCommandName = (task) => {
    if(task.command){
        return task.command.cmd;
    } else {
        return task.command_name;
    }
}
const GetTaskHistoryDuplicateKey = (task) => {
    const commandName = task?.command_name || task?.command?.cmd || "";
    return `${commandName}\u0000${task?.original_params || ""}`;
}
const CollapseAdjacentDuplicateTaskHistory = (tasks) => {
    const collapsedTasks = [];
    tasks.forEach((task) => {
        const previousTask = collapsedTasks[collapsedTasks.length - 1];
        if(previousTask === undefined || GetTaskHistoryDuplicateKey(previousTask) !== GetTaskHistoryDuplicateKey(task)){
            collapsedTasks.push(task);
        }
    });
    return collapsedTasks;
}
const GetDefaultValueForType = (parameter_type) => {
    switch(parameter_type){
        case "string":
            return "";
        case "typedArray":
        case "array":
            return [];
        case "number":
            return 0;
        case "AgentConnect":
        case "LinkInfo":
        case "CredentialJson":
            return "";
        case "boolean":
            return true;
        default:
            return undefined;
    }
}
const IsCLIPossibleParameterType = (parameter_type) => {
    switch(parameter_type){
        case "ChooseOne":
        case "ChooseOneCustom":
        case "Number":
        case "Boolean":
        case "Array":
        case "TypedArray":
        case "ChooseMultiple":
        case "String":
        case "CredentialJson":
        case "AgentConnect":
        case "LinkInfo":
            return true;
        default:
            return false;
    }
}
const IsRepeatableCLIParameterType = (parameter_type) => {
    switch(parameter_type){
        case "Array":
        case "TypedArray":
        case "FileMultiple":
        case "ChooseMultiple":
            return true;
        default:
            return false;
    }
}
const TaskingContextChip = ({title, label, value, color, callbackColor}) => {
    const safeColor = isValidHexColor(color) ? color : "#000000";
    const borderColor = isValidHexColor(callbackColor) ? callbackColor : undefined;
    const copyValue = String(value);
    const copyLabel = `Copy ${title}`;
    const onCopyValue = (event) => {
        event.preventDefault();
        event.stopPropagation();
        if(copyStringToClipboard(copyValue)){
            snackActions.success("Copied tasking context");
        }else{
            snackActions.error("Failed to copy tasking context");
        }
    }
    return (
        <SquareChip
            aria-label={copyLabel}
            label={label !== "" ? `${label}: ${copyValue}` : copyValue}
            onClick={onCopyValue}
            style={{
                backgroundColor: safeColor,
                borderColor: borderColor,
                color: getReadableTextColor(safeColor),
            }}
        />
    )
}
const getTaskingParameterLabel = (parameter) => {
    if(parameter.cli_name){
        return `-${parameter.cli_name}`;
    }
    return parameter.name || parameter.display_name;
}
const getTaskingParameterTooltip = (parameter) => {
    const label = getTaskingParameterLabel(parameter);
    const displayName = parameter.display_name && parameter.display_name !== label ? `\nDisplay: ${parameter.display_name}` : "";
    const internalName = parameter.name && parameter.name !== label ? `\nName: ${parameter.name}` : "";
    const requiredText = parameter.required ? "\nRequired" : "\nOptional";
    const description = parameter.description ? `\n${parameter.description}` : "";
    return `${label} · ${parameter.parameter_type}${requiredText}${displayName}${internalName}${description}`;
}
const TaskingParameterPreviewChip = ({parameter, required=false, active=false, onClick}) => (
    <MythicStyledTooltip title={getTaskingParameterTooltip(parameter)}>
        <MythicChip
            aria-label={onClick ? `Insert ${getTaskingParameterLabel(parameter)}` : getTaskingParameterLabel(parameter)}
            clickable={Boolean(onClick)}
            label={`${active ? "Current: " : ""}${getTaskingParameterLabel(parameter)} (${parameter.parameter_type})`}
            onClick={onClick ? (event) => {
                event.preventDefault();
                event.stopPropagation();
                onClick(parameter);
            } : undefined}
            onMouseDown={onClick ? (event) => {
                event.preventDefault();
            } : undefined}
            size="small"
            tone={required ? "warning" : active ? "info" : "neutral"}
        />
    </MythicStyledTooltip>
)
const parseCommandLineForParameterPreview = (commandLine, command) => {
    if(commandLine.length > 0 && commandLine[0] === "{"){
        try{
            const parsedJson = JSON.parse(commandLine);
            if(['string', 'number', 'boolean', null].includes(typeof parsedJson)){
                return {"_": []};
            }
            return {...parsedJson, "_": []};
        }catch(error){
            return {"_": []};
        }
    }
    try{
        const argv = [];
        let sQuoted = false;
        let dQuoted = false;
        let backslash = false;
        let buffer = '';
        commandLine.split('').forEach((value) => {
            if((sQuoted || dQuoted) && value === "\\"){
                if(!backslash){
                    backslash = true;
                    return;
                }
                backslash = false;
                buffer += "\\";
                return;
            }
            if(!sQuoted && !dQuoted){
                if(value === `'`){
                    if(backslash){
                        backslash = false;
                        buffer += "'";
                        return;
                    }
                    sQuoted = true;
                    buffer += value;
                    return;
                }
                if(value === '"'){
                    if(backslash){
                        backslash = false;
                        buffer += '"';
                        return;
                    }
                    dQuoted = true;
                    buffer += value;
                    return;
                }
                if([" ", "\t", "\r", "\n"].includes(value)){
                    if(backslash){
                        backslash = false;
                        buffer += "\\";
                    }
                    if(buffer.length > 0){
                        argv.push(buffer[buffer.length-1] === buffer[0] && [`'`, `"`].includes(buffer[0]) ? buffer.slice(1, -1) : buffer);
                        buffer = '';
                    }
                    return;
                }
            }else if((sQuoted && value === `'`) || (dQuoted && value === '"')){
                if(backslash){
                    backslash = false;
                    buffer += value;
                }else{
                    if(sQuoted){
                        sQuoted = false;
                    }
                    if(dQuoted){
                        dQuoted = false;
                    }
                    buffer += value;
                }
                return;
            }
            if(backslash){
                buffer += `\\${value}`;
                backslash = false;
            }else{
                buffer += value;
            }
        });
        if(backslash){
            buffer += "\\";
        }
        if(buffer.length > 0){
            argv.push(buffer[buffer.length-1] === buffer[0] && [`'`, `"`].includes(buffer[0]) ? buffer.slice(1, -1) : buffer);
        }
        if(dQuoted || sQuoted){
            return {"_": []};
        }
        const validCliNames = command.commandparameters.reduce((previous, parameter) => {
            if(parameter.cli_name){
                return {...previous, [`-${parameter.cli_name}`]: parameter.cli_name};
            }
            return previous;
        }, {});
        return argv.reduce((previous, value) => {
            if(validCliNames[value]){
                return {...previous, [validCliNames[value]]: true};
            }
            return previous;
        }, {"_": []});
    }catch(error){
        return {"_": []};
    }
}
const determineCommandGroupNamesForParameterPreview = (command, parsed) => {
    if(command.commandparameters.length === 0 || !parsed){
        return [];
    }
    let commandGroupOptions = command.commandparameters.reduce((previous, parameter) => {
        const groupName = parameter.parameter_group_name || "Default";
        if(previous.includes(groupName)){
            return previous;
        }
        return [...previous, groupName];
    }, []);
    for(const key of Object.keys(parsed)){
        if(key === "_"){
            continue;
        }
        let parameterGroups = [];
        let foundParameterGroup = false;
        for(let i = 0; i < command.commandparameters.length; i++){
            if(command.commandparameters[i].cli_name === key || command.commandparameters[i].display_name === key || command.commandparameters[i].name === key){
                foundParameterGroup = true;
                parameterGroups.push(command.commandparameters[i].parameter_group_name || "Default");
            }
        }
        const intersection = commandGroupOptions.reduce((previous, groupName) => {
            if(parameterGroups.includes(groupName)){
                return [...previous, groupName];
            }
            return previous;
        }, []);
        if(intersection.length === 0){
            if(foundParameterGroup){
                return undefined;
            }
        }else{
            commandGroupOptions = [...intersection];
        }
    }
    return commandGroupOptions;
}
const parseToArgv = (str) => {
    const res = [];

    if(!str || typeof str !== 'string') return res;

    let sQuoted = false;
    let dQuoted = false;
    let backslash = false;
    let buffer = '';
    let linkEnd = 0;

    str.split('').forEach((value, i, s) => {
        if(i < linkEnd){
            return;
        }
        if(value === "@" && buffer === "" && !sQuoted && !dQuoted){
            const link = scanLinkReference(str, i);
            if(link){
                linkEnd = link.end;
                buffer = str.slice(i, linkEnd);
                return;
            }
        }
        //loop over every value in the string
        //console.log(value);
        if( (sQuoted || dQuoted) && value === "\\"){
            if(!backslash){
                backslash = true;
                return;
            } else {
                backslash = false;
                buffer += "\\"
                return;
            }

        }
        if(!sQuoted && !dQuoted){
            //console.log("not sQuoted and not dQuoted");
            if(value === `'`){
                if(backslash){
                    backslash = false;
                    buffer += "'";
                    return;
                }
                sQuoted = true;
                buffer += value;
                return;
            }
            else if(value === '"'){
                if(backslash){
                    backslash = false;
                    buffer += '"';
                    return;
                }
                dQuoted = true;
                //console.log("double quoted now, skipping char: ", value);
                buffer += value;
                return;
            }
            else if([" ", "\t", "\r", "\n"].includes(value)){
                if(backslash){
                    backslash = false;
                    //buffer += " ";
                    buffer += "\\";
                    //return;
                }
                if(buffer.length > 0){
                    if(buffer[buffer.length-1] === buffer[0] && [`'`, `"`].includes(buffer[0])){
                        //console.log("stripping off surrounding ' or \" for ", buffer)
                        res.push(buffer.slice(1, -1))
                    }else{
                        //console.log("not stripping off for", buffer);
                        res.push(buffer);
                    }
                    //console.log("pushed to buffer:", buffer);
                }
                buffer = '';
                return;
            }
        }
        if(sQuoted && value === `'`){
            // if we're already inside of an explicit single quote and see another single quote, then we're not quoted anymore
            if(backslash){
                buffer += "'";
                backslash = false;
                return;
            }
            sQuoted = false;
            if(buffer.length > 0 ){
                buffer += value;
            }else{
                buffer += value + value;
            }
            return;
        }
        if(dQuoted && value === `"`){
            if(backslash){
                buffer += '"';
                backslash = false;
                return;
            }
            dQuoted = false;
            if(buffer.length > 0){
                buffer += value;
            }else{
                buffer += value + value;
            }
            return;
        }
        //console.log("adding to buffer: ", value);
        if(backslash){
            buffer += `\\${value}`;
            backslash = false;
        }else{
            buffer += value;
        }

    });
    if(backslash){
        buffer += "\\"; // try to account for a trailing \
    }
    if(buffer.length > 0){
        //console.log("pushed end buffer: ", buffer);
        if(buffer[buffer.length-1] === buffer[0] && [`'`, `"`].includes(buffer[0])){
            //console.log("stripping off surrounding ' or \" for ", buffer)
            res.push(buffer.slice(1, -1))
        }else{
            //console.log("not stripping off for", buffer);
            res.push(buffer);
        }
    }
    if(dQuoted) throw new SyntaxError('unexpected end of string while looking for matching double quote');
    if(sQuoted) throw new SyntaxError('unexpected end of string while looking for matching single quote');
    return res;
}
export function CallbacksTabsTaskingInputPreMemo(props){
    const toastId = "tasking-toast-message";
    const theme = useTheme();
    const inputRef = React.useRef(null);
    const pendingCursorPosition = React.useRef(null);
    const snackMessageStyles = {position:"bottom-left", autoClose: 1000, toastId: toastId, style: {marginBottom: "100px"}};
    const snackReverseSearchMessageStyles = {position:"bottom-left", autoClose: 1000,  toastId: toastId, style: {marginBottom: "120px"}};
    const [commandPayloadType, setCommandPayloadType] = React.useState("");
    const [callbackContext, setCallbackContext] = React.useState({
        cwd: "",
        impersonation_context: "",
        extra_info: "",
        ip: "",
        host: "",
        user: "",
        pid: "",
        process_short_name: "",
        color: "",
        integrity_level: 2,
        architecture: "",
    });
    const [message, setMessage] = React.useState("");
    const loadedOptions = React.useRef([]);
    const taskOptions = React.useRef([]);
    const taskOptionsIndex = React.useRef(-1);
    const [filteredTaskOptions, setFilteredTaskOptions] = React.useState([]);
    const [backdropOpen, setBackdropOpen] = React.useState(false);
    const tabOptions = React.useRef([]);
    const tabOptionsIndex = React.useRef(-1);
    const tabOptionsType = React.useRef("param_name");
    const lastValueTypedBeforeDynamicParamsRef = React.useRef("");
    const [getDynamicParams] = useMutation(getDynamicQueryParams, {
        onCompleted: (data) => {
            if(data.dynamicQueryFunction.status === "success"){
                try{
                    if(data.dynamicQueryFunction.choices && data.dynamicQueryFunction.choices.length > 0){
                        const choices = data.dynamicQueryFunction.choices.filter( c => {
                            if(c.toLowerCase().includes(lastValueTypedBeforeDynamicParamsRef.current.toLowerCase())){
                                return c;
                            }
                        })
                        if ( choices.length === 0){
                            tabOptions.current = [];
                            tabOptionsType.current = "param_name";
                            if (lastValueTypedBeforeDynamicParamsRef.current === ""){
                                snackActions.info("no available options", snackMessageStyles);
                            } else {
                                snackActions.info("no available options match the supplied data", snackMessageStyles);
                            }
                            setBackdropOpen(false);
                            return;
                        }
                        tabOptions.current = choices;
                        tabOptionsIndex.current = 0;
                        let newChoice = choices[0].includes(" ") ? "\"" + choices[0] + "\"" : choices[0];
                        let newMsg = message.substring(0, message.length - lastValueTypedBeforeDynamicParamsRef.current.length) + newChoice;
                        setMessage(newMsg);
                        tabOptionsType.current = "param_value";
                    } else {
                        snackActions.warning("no available options", snackMessageStyles);
                    }
                }catch(error){
                    console.log(error);
                    setBackdropOpen(false);
                    snackActions.warning("Failed to parse dynamic parameter results", snackMessageStyles);
                    tabOptions.current = [];
                    tabOptionsType.current = "param_name";
                }

            }else{
                snackActions.warning(data.dynamicQueryFunction.error, snackMessageStyles);
            }
            setBackdropOpen(false);
        },
        onError: (data) => {
            snackActions.warning("Failed to query payload type container for options", snackMessageStyles);
            console.log(data);
            setBackdropOpen(false);
        }
    });
    const [openFilterOptionsDialog, setOpenFilterOptionsDialog] = React.useState(false);
    const tokenOptions = React.useRef([]);
    const [activeFiltering, setActiveFiltering] = React.useState(false);
    const [unmodifiedHistoryValue, setUnmodifiedHistoryValue] = React.useState("parsed_cli");
    const [reverseSearching, setReverseSearching] = React.useState(false);
    const [reverseSearchString, setReverseSearchString] = React.useState('');
    const reverseSearchOptions = React.useRef([]);
    const reverseSearchIndex = React.useRef(-1);
    const mountedRef = React.useRef(true);
    const commandOptions = React.useRef([]);
    const commandOptionsForcePopup = React.useRef(false);
    const commandOptionsCommandLine = React.useRef("");
    const commandOptionsTaskingLocation = React.useRef("parsed_cli");
    const genericAliasCompletionKey = React.useRef("");
    const linkCompletion = React.useRef(null);
    const selectedTaskReferences = React.useRef([]);
    const [credentialPickerContext, setCredentialPickerContext] = React.useState(null);
    const [credentialFieldContext, setCredentialFieldContext] = React.useState(null);
    const [linkPickerContext, setLinkPickerContext] = React.useState(null);
    const linkOptions = useLinkReferenceOptions(props.operation_id, props.callback_id, !/@link:/i.test(message));
    const [openAliasesDialog, setOpenAliasesDialog] = React.useState(false);
    const [openSelectCommandDialog, setOpenSelectCommandDialog] = React.useState(false);
    const me = useReactiveVar(meState);
    const {data: payloadAliasData} = useQuery(GetOperatorPayloadAliases, {fetchPolicy: "no-cache"});
    const payloadAliasOptions = React.useMemo(() => {
        const aliases = payloadAliasData?.operator_alias || [];
        return aliases.filter((alias) => alias.alias_type === "command" && (alias.payloadtype_id === null || alias.payloadtype?.name === props.payloadtype_name));
    }, [payloadAliasData, props.payloadtype_name]);
    const genericAliasOptions = React.useMemo(() => {
        const aliases = payloadAliasData?.operator_alias || [];
        const matchingAliases = aliases.filter((alias) => (
            alias.alias_type === "generic" &&
            (alias.payloadtype_id === null || alias.payloadtype?.name === props.payloadtype_name)
        ));
        return [...matchingAliases].sort((a, b) => {
            return  a.name.localeCompare(b.name);
        });
    }, [payloadAliasData, props.payloadtype_name]);
    const useDisplayParamsForCLIHistoryUserSetting = React.useRef(GetMythicSetting({setting_name: "useDisplayParamsForCLIHistory", default_value: operatorSettingDefaults.useDisplayParamsForCLIHistory}));
    const hideTaskingContext = React.useRef(GetMythicSetting({setting_name: "hideTaskingContext", default_value: operatorSettingDefaults.hideTaskingContext}));
    hideTaskingContext.current = props.hide_context | hideTaskingContext.current;
    const taskingContextFields = React.useRef(GetMythicSetting({setting_name: "taskingContextFields", default_value: operatorSettingDefaults.taskingContextFields}));
    const forwardOrBackwardTabIndex = (event, currentIndex, options) => {
        if(event.shiftKey){
            let newIndex = currentIndex - 1;
            if (newIndex < 0 ){
                newIndex = options.length - 1;
            }
            return newIndex;
        } else {
            return (currentIndex + 1) % options.length;
        }
    }
    const parseMessageIntoCommandAndArgument = (value) => {
        const trimmed = value.trim();
        if(trimmed === ""){
            return {name: "", argument: ""};
        }
        const [first = ""] = trimmed.split(/\s+/, 1);
        const name = first.toLowerCase();
        const argument = trimmed.length > first.length ? trimmed.slice(first.length).trim() : "";
        return {name, argument};
    };
    const getMatchingPayloadAliases = (value) => {
        const parsedAlias = parseMessageIntoCommandAndArgument(value);
        if(parsedAlias.name === ""){
            return payloadAliasOptions;
        }
        const startsWith = payloadAliasOptions.filter((alias) => alias.name.startsWith(parsedAlias.name));
        const includes = payloadAliasOptions.filter((alias) => !alias.name.startsWith(parsedAlias.name) && alias.name.includes(parsedAlias.name));
        return [...startsWith, ...includes];
    };
    const getGenericAliasCompletionContext = () => {
        const input = inputRef.current;
        const cursorPosition = typeof input?.selectionStart === "number" ? input.selectionStart : message.length;
        const selectionEnd = typeof input?.selectionEnd === "number" ? input.selectionEnd : cursorPosition;
        const link = getLinkCompletionContext(message, cursorPosition);
        if(link?.key === "filename" && link.prefix.startsWith('"')){
            return undefined;
        }
        const beforeCursor = message.slice(0, cursorPosition);
        const atIndex = beforeCursor.lastIndexOf("@");
        if(atIndex < 0){
            return undefined;
        }
        const partial = beforeCursor.slice(atIndex + 1);
        if(!/^[A-Za-z0-9_-]*$/.test(partial)){
            return undefined;
        }
        const beforeAt = atIndex > 0 ? message[atIndex - 1] : "";
        if(beforeAt !== "" && /[A-Za-z0-9_-]/.test(beforeAt)){
            return undefined;
        }
        const suffixMatch = message.slice(selectionEnd).match(/^[A-Za-z0-9_-]*/);
        const end = selectionEnd + (suffixMatch ? suffixMatch[0].length : 0);
        const namePrefix = partial.toLowerCase();
        const startsWith = genericAliasOptions.filter((alias) => alias.name.startsWith(namePrefix));
        const includes = genericAliasOptions.filter((alias) => !alias.name.startsWith(namePrefix) && alias.name.includes(namePrefix));
        const matches = [...startsWith, ...includes];
        if(matches.length === 0){
            return undefined;
        }
        return {
            start: atIndex,
            end,
            partial: namePrefix,
            matches,
            key: `${atIndex}:${end}:${namePrefix}:${matches.map((alias) => alias.id).join(",")}`,
        };
    }
    const completeGenericAliasReference = (event) => {
        // Generic aliases can appear inside @link/@cred bodies, so complete the
        // nearest @ token before opening any task-reference picker dialogs.
        const completionContext = getGenericAliasCompletionContext();
        if(!completionContext){
            return false;
        }
        if(tabOptionsType.current !== "generic_alias" || genericAliasCompletionKey.current !== completionContext.key){
            tabOptions.current = completionContext.matches;
            tabOptionsIndex.current = 0;
            tabOptionsType.current = "generic_alias";
            genericAliasCompletionKey.current = completionContext.key;
        }else{
            tabOptionsIndex.current = forwardOrBackwardTabIndex(event, tabOptionsIndex.current, tabOptions.current);
        }
        const selectedAlias = tabOptions.current[tabOptionsIndex.current];
        if(!selectedAlias){
            return false;
        }
        const replacement = `@${selectedAlias.name}`;
        const newMessage = replaceTextRange(message, completionContext.start, completionContext.end, replacement);
        updateMessageWithCursor(newMessage, completionContext.start + replacement.length);
        return true;
    }
    useSubscription(subscriptionCallbackTokens, {
        variables: {callback_id: props.callback_id}, fetchPolicy: "network-only",
        skip: props.active === false,
        ignoreResults: true,
        shouldResubscribe: true,
        onData: ({data}) => {
            if(!mountedRef.current || !props.parentMountedRef.current){
                return;
            }
            tokenOptions.current = data.data.callbacktoken;
            if(tokenOptions.current.length === 0) {
                props.changeSelectedToken("Default Token");
            }
        }
      });
    useSubscription(contextSubscription, {
        variables: {callback_id: props.callback_id}, fetchPolicy: "network-only",
        skip: props.active === false,
        ignoreResults: true,
        shouldResubscribe: true,
        onData: ({data}) => {
            if(!mountedRef.current || !props.parentMountedRef.current){
                return;
            }
            let newContext = data.data.callback_stream[0];
            try{
                let ips = JSON.parse(newContext.ip);
                newContext.ip = ips[0];
            }catch(error){
                newContext.ip = "";
            }
            setCallbackContext(newContext);
        }
    });
    useSubscription(subscriptionTask, {
        variables: {callback_id: props.callback_id}, fetchPolicy: "network-only",
        skip: props.active === false,
        ignoreResults: true,
        shouldResubscribe: true,
        onData: ({data}) => {
            if(!mountedRef.current || !props.parentMountedRef.current){
                return;
            }
            const newTasks = data.data.task_stream.reduce( (prev, cur) => {
                let prevIndex = prev.findIndex(t => t.id === cur.id);
                if(prevIndex >= 0){
                    prev[prevIndex] = {...cur};
                    return [...prev];
                } else {
                    return [...prev, {...cur}];
                }
            }, [...taskOptions.current]);
            newTasks.sort((a,b) => a.id > b.id ? -1 : 1);
            taskOptions.current= newTasks;
            const filteredOptions = CollapseAdjacentDuplicateTaskHistory(newTasks.filter( c => applyFilteringToTasks(c)));
            setFilteredTaskOptions(filteredOptions);
        }
    });
    useSubscription(GetLoadedCommandsSubscription, {
        variables: {callback_id: props.callback_id}, fetchPolicy: "network-only",
        skip: props.active === false,
        ignoreResults: true,
        shouldResubscribe: true,
        onData: ({data}) => {
            if(!mountedRef.current || !props.parentMountedRef.current){
                return;
            }
            const cmds = data.data.loadedcommands.map( c => {
                let cmdData = {...c.command};
                cmdData.commandparameters.sort( (a,b) => a.ui_position > b.ui_position ? 1 : -1);
                return cmdData;
            })
            cmds.push({cmd: "help", description: "Get help for a command or info about loaded commands", commandparameters: [], attributes: {supported_os: []}});
            cmds.push({cmd: "clear", description: "Clear 'submitted' jobs from being pulled down by an agent", commandparameters: [], attributes: {supported_os: []}});
            cmds.sort((a,b) => a.cmd > b.cmd ? 1 : -1);
            loadedOptions.current = cmds;
        }
    });
    React.useEffect( () => {
        //console.log("filter updated")
        const filteredOptions = CollapseAdjacentDuplicateTaskHistory(taskOptions.current.filter( c => applyFilteringToTasks(c)));
        setFilteredTaskOptions(filteredOptions);
        let active = false;
        if(props.filterOptions?.commandsList?.length > 0){
            active = true;
        } else if(props.filterOptions?.commentsFlag){
            active = true;
        } else if(props.filterOptions?.everythingButList?.length > 0){
            active = true;
        } else if(props.filterOptions?.hideErrors){
            active = true;
        } else if(props.filterOptions?.operatorsList?.length > 0){
            active = true;
        } else if(props.filterOptions?.parameterString !== ""){
            active = true;
        }
        setActiveFiltering(active);
    }, [props.filterOptions])
    React.useEffect( () => {
        return() => {
            mountedRef.current = false;
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])
    const applyFilteringToTasks = (task) => {
        if(!props.filterTasks){return false}
        if(task.display_params.includes("help") && task.operator.username !== me.user.username){
            return false;
          }
          if(props.filterOptions === undefined){
            return true;
          }
          if(props.filterOptions["operatorsList"]?.length > 0){
            if(!props.filterOptions["operatorsList"]?.includes(task.operator.username)){
              return false;
            }
          }
          if(props.filterOptions["commentsFlag"]){
            if(task.comment === ""){
              return false;
            }
          }
          if(props.filterOptions["commandsList"]?.length > 0){
            // only show these commands
            if(!props.filterOptions["commandsList"]?.includes(GetCommandName(task))){
              return false;
            }
          }
          if(props.filterOptions["everythingButList"]?.length > 0){
            if(task.command !== null){
              if(props.filterOptions["everythingButList"]?.includes(GetCommandName(task))){
                return false;
              }
            }
          }
          if(props.filterOptions["parameterString"] !== ""){
            let regex = new RegExp(props.filterOptions["parameterString"]);
            if(!regex.test(task.display_params)){
              return false;
            }
          }
          return true;
    }
    const handleInputChange = (event) => {
        tabOptions.current = [];
        tabOptionsType.current = "param_name";
        tabOptionsIndex.current = 0;
        linkCompletion.current = null;
        setMessage(event.target.value);
        if(event.target.value.length <= 1){
            setUnmodifiedHistoryValue("parsed_cli");
        }
    }
    React.useEffect( () => {
        if(pendingCursorPosition.current === null){
            return;
        }
        const cursorPosition = pendingCursorPosition.current;
        pendingCursorPosition.current = null;
        window.requestAnimationFrame(() => {
            if(inputRef.current){
                inputRef.current.focus();
                if(inputRef.current.setSelectionRange){
                    const adjustedCursorPosition = Math.min(cursorPosition, inputRef.current.value.length);
                    inputRef.current.setSelectionRange(adjustedCursorPosition, adjustedCursorPosition);
                }
            }
        });
    }, [message])
    const insertParameterIntoCommandLine = (parameter) => {
        if(!parameter?.cli_name){
            return;
        }
        const input = inputRef.current;
        let selectionStart = typeof input?.selectionStart === "number" ? input.selectionStart : message.length;
        let selectionEnd = typeof input?.selectionEnd === "number" ? input.selectionEnd : selectionStart;
        if(selectionStart === selectionEnd){
            const beforeCursor = message.slice(0, selectionStart);
            const partialParameterMatch = beforeCursor.match(/(^|\s)(-\S*)$/);
            if(partialParameterMatch){
                selectionStart -= partialParameterMatch[2].length;
            }
        }
        const before = message.slice(0, selectionStart);
        let after = message.slice(selectionEnd);
        const parameterText = `-${parameter.cli_name}`;
        const insertText = `${before.length > 0 && !/\s$/.test(before) ? " " : ""}${parameterText} `;
        if(after.length > 0 && !/^\s/.test(after)){
            after = ` ${after}`;
        }
        tabOptions.current = [];
        tabOptionsType.current = "param_name";
        tabOptionsIndex.current = 0;
        setUnmodifiedHistoryValue("parsed_cli");
        pendingCursorPosition.current = before.length + insertText.length;
        setMessage(`${before}${insertText}${after}`);
    }
    const updateMessageWithCursor = (newMessage, cursorPosition) => {
        pendingCursorPosition.current = cursorPosition;
        setMessage(newMessage);
    }
    const addSelectedTaskReference = (referenceText) => {
        selectedTaskReferences.current = [...selectedTaskReferences.current, referenceText];
    }
    const getTaskReferenceSubmitOptions = (commandLine) => {
        const references = parseTaskReferences(commandLine || "").map((reference) => reference.raw);
        const selectedCounts = selectedTaskReferences.current.reduce((previous, reference) => {
            previous[reference] = (previous[reference] || 0) + 1;
            return previous;
        }, {});
        const selectedReferences = references.reduce((previous, reference) => {
            const count = selectedCounts[reference] || 0;
            if(count <= 0){
                return previous;
            }
            selectedCounts[reference] = count - 1;
            return [...previous, reference];
        }, []);
        return {selected_task_references: selectedReferences};
    }
    const clearSelectedTaskReferences = () => {
        selectedTaskReferences.current = [];
    }
    const getCurrentCommandForReferenceCompletion = () => {
        if(!message.includes(" ")){
            return undefined;
        }
        const commandName = message.split(" ")[0];
        const matchingCommands = loadedOptions.current.filter((option) => option.cmd === commandName);
        if(matchingCommands.length === 0){
            return undefined;
        }
        if(commandPayloadType !== ""){
            return matchingCommands.find((option) => option?.payloadtype?.name === commandPayloadType);
        }
        return matchingCommands.find((option) => option?.payloadtype?.name === props.payloadtype_name) || matchingCommands[0];
    }
    const getReferenceCompletionContext = () => {
        const input = inputRef.current;
        const cursorPosition = typeof input?.selectionStart === "number" ? input.selectionStart : message.length;
        const command = getCurrentCommandForReferenceCompletion();
        if(!command){
            return undefined;
        }
        const parsed = parseCommandLine(message, command, false);
        if(parsed === undefined){
            return undefined;
        }
        const [lastSuppliedParameter, lastSuppliedParameterHasValue] = getLastSuppliedArgument(command, message, parsed);
        if(lastSuppliedParameter?.parameter_type === "CredentialJson"){
            const lastValue = String(lastSuppliedParameterHasValue || "");
            if(lastValue !== "" && !lastValue.startsWith("@cred:")){
                return undefined;
            }
            const credentialContext = {
                mode: "credential-json",
                start: lastValue.startsWith("@cred:") ? cursorPosition - lastValue.length : cursorPosition,
                end: cursorPosition,
                credentialTypes: lastSuppliedParameter.limit_credentials_by_type || [],
            };
            setCredentialPickerContext(credentialContext);
            return credentialContext;
        }
        if(["AgentConnect", "LinkInfo"].includes(lastSuppliedParameter?.parameter_type)){
            const lastValue = String(lastSuppliedParameterHasValue || "");
            if(lastValue !== "" && !lastValue.startsWith("@link:")){
                return undefined;
            }
            const linkContext = {
                parameterType: lastSuppliedParameter.parameter_type,
                start: lastValue.startsWith("@link:") ? cursorPosition - lastValue.length : cursorPosition,
                end: cursorPosition,
                defaultHost: callbackContext.host || "",
            };
            setLinkPickerContext(linkContext);
            return linkContext;
        }
        return undefined;
    }
    const openTaskReferenceHelper = () => {
        const input = inputRef.current;
        const cursorPosition = typeof input?.selectionStart === "number" ? input.selectionStart : message.length;
        const referenceContext = getReferenceCompletionContext();
        if(referenceContext){
            return true;
        }
        const currentCursorContext = getTaskReferenceInOtherParameterText(message, cursorPosition);
        if(currentCursorContext?.type === "credential-field"){
            setCredentialFieldContext(currentCursorContext);
            return true;
        }
        if(currentCursorContext?.type === "credential-selector"){
            setCredentialPickerContext({...currentCursorContext, mode: "fielded"});
            return true;
        }
        return false;
    }
    const completeLinkReference = (event) => {
        const input = inputRef.current;
        const cursor = input?.selectionStart ?? message.length;
        const context = getLinkCompletionContext(message, cursor);
        if(!context){
            return false;
        }
        const command = getCurrentCommandForReferenceCompletion();
        if(!command){
            return false;
        }
        const parsed = parseCommandLine(message.slice(command.cmd.length, cursor).trimStart(), command, false);
        const metadata = getCLIParseMetadata(parsed);
        if(!metadata){
            return false;
        }
        let parameter = metadata.lastProcessedParameter;
        const positional = metadata.positionals.at(-1);
        if(positional && positional.index > metadata.lastProcessedValueIndex){
            const groups = determineCommandGroupName(command, parsed);
            if(!groups?.length){
                return false;
            }
            parsed._.unshift(command);
            const mapped = getCLIParseMetadata(fillOutPositionalArguments(command, parsed, groups.sort()));
            parameter = mapped?.lastProcessedValueIndex === positional.index ? mapped.lastProcessedParameter : undefined;
        }
        if(!["AgentConnect", "LinkInfo"].includes(parameter?.parameter_type)){
            return false;
        }
        const selectionEnd = input?.selectionEnd ?? cursor;
        if(selectionEnd > context.end){
            return true;
        }
        const previous = linkCompletion.current;
        const continuing = previous?.message === message && previous.cursor === cursor &&
            cursor === selectionEnd && previous.callbackID === props.callback_id &&
            previous.operationID === props.operation_id;
        const options = continuing ? previous.options : getLinkCompletionOptions(context, parameter.parameter_type, linkOptions);
        if(options.length === 0){
            return true;
        }
        const index = continuing
            ? forwardOrBackwardTabIndex(event, previous.index, options)
            : event.shiftKey ? options.length - 1 : 0;
        const start = continuing ? previous.start : context.start;
        const end = continuing ? cursor : context.end;
        const replacement = options[index];
        const nextMessage = replaceTextRange(message, start, end, replacement);
        const nextCursor = start + replacement.length;
        linkCompletion.current = {
            message: nextMessage, cursor: nextCursor, start, options, index,
            callbackID: props.callback_id, operationID: props.operation_id,
        };
        if(nextMessage === message){
            input?.setSelectionRange(nextCursor, nextCursor);
        }else{
            updateMessageWithCursor(nextMessage, nextCursor);
        }
        return true;
    }
    const onSelectLinkReference = (referenceText) => {
        if(!linkPickerContext){
            return;
        }
        const newMessage = replaceTextRange(message, linkPickerContext.start, linkPickerContext.end, referenceText);
        addSelectedTaskReference(referenceText);
        updateMessageWithCursor(newMessage, linkPickerContext.start + referenceText.length);
        setLinkPickerContext(null);
    }
    const onSelectCredentialReference = (credential) => {
        if(!credentialPickerContext){
            return;
        }
        if(credentialPickerContext.mode === "credential-json"){
            const referenceText = formatCredentialReference(credential.id);
            const newMessage = replaceTextRange(message, credentialPickerContext.start, credentialPickerContext.end, referenceText);
            addSelectedTaskReference(referenceText);
            updateMessageWithCursor(newMessage, credentialPickerContext.start + referenceText.length);
            setCredentialPickerContext(null);
            return;
        }
        const referenceText = `${formatCredentialReference(credential.id)}.`;
        const newMessage = replaceTextRange(message, credentialPickerContext.start, credentialPickerContext.end, referenceText);
        updateMessageWithCursor(newMessage, credentialPickerContext.start + referenceText.length);
        setCredentialPickerContext(null);
        setCredentialFieldContext({
            type: "credential-field",
            credentialID: credential.id,
            partialField: "",
            start: credentialPickerContext.start,
            end: credentialPickerContext.start + referenceText.length,
        });
    }
    const onSelectCredentialReferenceField = (field) => {
        if(!credentialFieldContext){
            return;
        }
        const referenceText = formatCredentialReference(credentialFieldContext.credentialID, field);
        const newMessage = replaceTextRange(message, credentialFieldContext.start, credentialFieldContext.end, referenceText);
        addSelectedTaskReference(referenceText);
        updateMessageWithCursor(newMessage, credentialFieldContext.start + referenceText.length);
        setCredentialFieldContext(null);
    }
    const onKeyDown = (event) => {
        if(event.key === "Enter" && (event.ctrlKey || event.metaKey)){
            setMessage(message + "\n");
            return;
        }
        if(event.key === "r" && event.ctrlKey){
            //this means they typed ctrl+r, so they're wanting to do a reverse search for a command
            setReverseSearching(true);
            setMessage("");
            setReverseSearchString("");
            setUnmodifiedHistoryValue("parsed_cli");
            setCommandPayloadType("");
            event.stopPropagation();
            event.preventDefault();
            return;
        }
        if(event.key === "Tab" || (event.key === " " && event.shiftKey )){
            // if we're still typing the command, we want this to cycle through possible matching commands
            // if we have a command, this should cycle through parameter names that are required
            event.stopPropagation();
            event.preventDefault();
            setUnmodifiedHistoryValue("parsed_cli");
            if(completeGenericAliasReference(event)){
                return;
            }
            if(event.key === "Tab" && completeLinkReference(event)){
                return;
            }
            if(openTaskReferenceHelper()){
                return;
            }
            if(message.includes(" ")){
                // this means we're not trying to help with the initial command since there's already a space in what the user typed
                // first find the command in question
                let cmd = loadedOptions.current.filter( l => l.cmd === message.split(" ")[0]);
                if(!cmd || cmd.length === 0){
                    setCommandPayloadType("");
                    snackActions.warning("unknown command", snackMessageStyles);
                    return
                }
                if(commandPayloadType === ""){
                    // default to the same payload type name as the callback if possible
                    let cmdOpts = cmd.find(c => c?.payloadtype?.name === props.payloadtype_name)
                    if(cmdOpts){
                        setCommandPayloadType(props.payloadtype_name);
                        cmd = cmdOpts;
                    } else {
                        setCommandPayloadType(cmd[0]?.payloadtype?.name || "");
                        cmd = cmd[0];
                    }

                } else {
                    cmd = cmd.find(c => c?.payloadtype?.name === commandPayloadType);
                    if(!cmd){
                        setCommandPayloadType("");
                        snackActions.warning("unknown command", snackMessageStyles);
                        return
                    }
                }
                //commandPayloadTypeRef.current = cmd.payloadtype.name;
                if(cmd.cmd === "help"){
                    // somebody hit tab with either a blank message or a partial word
                    let helpCmd = message.split(" ");
                    if (helpCmd.length > 1) {
                        helpCmd = helpCmd[1];
                    } else {
                        helpCmd = "";
                    }
                    if(tabOptions.current.length === 0){
                        let opts = loadedOptions.current.filter( l => l.cmd.toLowerCase().startsWith(helpCmd.toLocaleLowerCase()) && (l.attributes.supported_os.length === 0 || l.attributes.supported_os.includes(props.callback_os)));
                        tabOptions.current = opts;
                        tabOptionsType.current = "param_name";
                        tabOptionsIndex.current = 0;
                        if(opts.length > 0){
                            setMessage("help " + opts[0].cmd);
                        }
                    }else{
                        let newIndex = forwardOrBackwardTabIndex(event, tabOptionsIndex.current, tabOptions.current);
                        tabOptionsIndex.current = newIndex;
                        setMessage("help " + tabOptions.current[newIndex].cmd);
                    }
                    return;
                }
                if(cmd.commandparameters.length > 0){
                    if(message[message.length -1] === " "){
                        // somebody hit tab after a parameter name or after a parameter value
                        const parsed = parseCommandLine(message, cmd, true);
                        if(parsed === undefined){
                            return;
                        }
                        const cmdGroupNames = determineCommandGroupName(cmd, parsed);
                        if(cmdGroupNames === undefined){
                            snackActions.warning("Two or more of the specified parameters can't be used together", snackMessageStyles);
                            return;
                        }
                        const [lastSuppliedParameter, lastSuppliedParameterHasValue] = getLastSuppliedArgument(cmd, message, parsed);
                        lastValueTypedBeforeDynamicParamsRef.current = lastSuppliedParameterHasValue;
                        if (lastSuppliedParameter !== undefined && parsed[lastSuppliedParameter.cli_name] !== undefined && lastSuppliedParameterHasValue === ""){
                            if (lastSuppliedParameter.choices.length > 0){
                                const choices = lastSuppliedParameter.choices.filter( c => {
                                    if(c.toLowerCase().includes(lastValueTypedBeforeDynamicParamsRef.current.toLowerCase())){
                                        return c;
                                    }
                                })
                                tabOptions.current = choices;
                                tabOptionsIndex.current = 0;
                                tabOptionsType.current = "param_value";
                                let newChoice = choices[0].includes(" ") ? "\"" + choices[0] + "\"" : choices[0];
                                let newMsg = message.substring(0, message.length - lastValueTypedBeforeDynamicParamsRef.current.length) + newChoice;
                                setMessage(newMsg);
                                return;
                            } else if(lastSuppliedParameter.dynamic_query_function !== ""){
                                setBackdropOpen(true);
                                //snackActions.info("Querying payload type container for options...",   snackMessageStyles);
                                getDynamicParams({variables:{
                                        callback_display_id: props.callback_display_id,
                                        parameter_name: lastSuppliedParameter.name,
                                        command: cmd.cmd,
                                        payload_type: cmd.payloadtype.name
                                    }});
                                return;
                            }
                        }
                        for(let i = 0; i < cmd.commandparameters.length; i++){
                            if(cmd.commandparameters[i]["required"] &&
                                (!(cmd.commandparameters[i]["cli_name"] in parsed) || (IsRepeatableCLIParameterType(cmd.commandparameters[i]["parameter_type"])) ) &&
                                IsCLIPossibleParameterType(cmd.commandparameters[i]["parameter_type"]) &&
                                (cmdGroupNames.includes(cmd.commandparameters[i]["parameter_group_name"]) || cmdGroupNames.length === 0)){
                                const newMsg = message.trim() + " -" + cmd.commandparameters[i]["cli_name"];
                                setMessage(newMsg);
                                return;
                            }
                        }
                        for(let i = 0; i < cmd.commandparameters.length; i++){
                            if(!cmd.commandparameters[i]["required"] &&
                                (!(cmd.commandparameters[i]["cli_name"] in parsed) || (IsRepeatableCLIParameterType(cmd.commandparameters[i]["parameter_type"])) ) &&
                                IsCLIPossibleParameterType(cmd.commandparameters[i]["parameter_type"]) &&
                                (cmdGroupNames.includes(cmd.commandparameters[i]["parameter_group_name"]) || cmdGroupNames.length === 0)){
                                const newMsg = message.trim() + " -" + cmd.commandparameters[i]["cli_name"];
                                setMessage(newMsg);
                                return;
                            }
                        }
                    }else{
                        // somebody hit tab when looking at something like `shell dj` or `shell -command`
                        // so, we should check if the last word is a -CommandParameterName and if so, determine other parameters to replace it
                        // if we're looking at the first option, do nothing until they hit space
                        if(tabOptions.current.length > 0){
                            let newIndex = forwardOrBackwardTabIndex(event, tabOptionsIndex.current, tabOptions.current);
                            if(tabOptionsType.current === "param_name"){
                                tabOptionsIndex.current = newIndex;
                                let newMessage = message.split(" ").slice(0, -1).join(" ") + " -" + tabOptions.current[newIndex];
                                setMessage(newMessage);
                            }else if(tabOptionsType.current === "param_value"){
                                let oldChoice = tabOptions.current[tabOptionsIndex.current].includes(" ") ? "\"" + tabOptions.current[tabOptionsIndex.current] + "\"" : tabOptions.current[tabOptionsIndex.current];
                                let newChoice =tabOptions.current[newIndex].includes(" ") ? "\"" + tabOptions.current[newIndex] + "\"" : tabOptions.current[newIndex];
                                let newMessage = message.substring(0, message.length - oldChoice.length);
                                tabOptionsIndex.current = newIndex;
                                newMessage += newChoice;
                                setMessage(newMessage);
                            }
                            return;
                        }
                        const pieces = message.split(" ");
                        const lastFlag = pieces.slice(-1)[0];
                        // determine if this last thing we see is a flag or not
                        if(lastFlag.startsWith("-")){
                            // the last thing we see starts with - and doesn't have a space at the end, so treat this like a tab-completable command parameter
                            // so we need to remove it and see what group we're dealing with so far
                            const parsed = parseCommandLine(pieces.slice(0, -1).join(" "), cmd);
                            const cmdGroupNames = determineCommandGroupName(cmd, parsed);
                            if(cmdGroupNames === undefined){
                                snackActions.warning("Two or more of the specified parameters can't be used together", snackMessageStyles);
                                return;
                            }
                            // determine if we're looking at a valid flag name in lastFlag or if it's simply the start of a flag
                            //console.log("swapping parameter name, group options: ", cmdGroupNames);
                            let exactMatch = cmd.commandparameters.find(cur => 
                                cmdGroupNames.includes(cur.parameter_group_name) && 
                                cur.cli_name === lastFlag.slice(1) &&
                                IsCLIPossibleParameterType(cur.parameter_type) &&
                                (!(cur.cli_name in parsed) || (IsRepeatableCLIParameterType(cur.parameter_type)) )
                            );
                            let paramOptions = [];
                            if(exactMatch){
                                // what the user typed or what we filled out is an exact match to a parameter name
                                // the options should be all parameters in that group except for the ones already supplied in parsed
                                paramOptions = cmd.commandparameters.reduce( (prev, cur) => {
                                    if(cmdGroupNames.includes(cur.parameter_group_name) && 
                                        cur.cli_name !== lastFlag.slice(1) &&
                                        IsCLIPossibleParameterType(cur.parameter_type) &&
                                        (!(cur.cli_name in parsed) || (IsRepeatableCLIParameterType(cur.parameter_type)) ) ){
                                        return [...prev, cur.cli_name];
                                    }else{
                                        return [...prev];
                                    }
                                }, []);
                                paramOptions.push(lastFlag.slice(1));
                            }else{
                                // what the user typed isn't an exact match, so find things that start with what they're trying to type
                                paramOptions = cmd.commandparameters.reduce( (prev, cur) => {
                                    if(cmdGroupNames.includes(cur.parameter_group_name) && 
                                        cur.cli_name.toLowerCase().includes(lastFlag.slice(1).toLocaleLowerCase()) &&
                                        IsCLIPossibleParameterType(cur.parameter_type) &&
                                        (!(cur.cli_name in parsed) || (IsRepeatableCLIParameterType(cur.parameter_type)) ) ){
                                        return [...prev, cur.cli_name];
                                    }else{
                                        return [...prev];
                                    }
                                }, []);
                            }
                            paramOptions = paramOptions.reduce( (prev, cur) => {
                                if(prev.includes(cur)){
                                    return [...prev];
                                }else{
                                    return [...prev, cur];
                                }
                            }, [])
                            if(paramOptions.length > 0){
                                if(paramOptions.length === 1){
                                    tabOptions.current = [];
                                    tabOptionsType.current = "param_name";
                                    tabOptionsIndex.current = 0;
                                    let newMsg = pieces.slice(0,-1).join(" ") + " -" + paramOptions[0];
                                    setMessage(newMsg);
                                }else{
                                    tabOptions.current = paramOptions;
                                    tabOptionsType.current = "param_name";
                                    tabOptionsIndex.current = 0;
                                    let newMsg = pieces.slice(0,-1).join(" ") + " -" + paramOptions[0];
                                    setMessage(newMsg);
                                }
                                return;
                            }else{
                                snackActions.warning("Unknown Parameter Name", snackMessageStyles);
                                return;
                            }
                        }else{
                            // the last thing doesn't start with -, so we're just looking at text, do nothing for now
                            const parsed = parseCommandLine(message, cmd);
                            if(parsed === undefined){
                                return;
                            }
                            const cmdGroupNames = determineCommandGroupName(cmd, parsed);
                            if(cmdGroupNames === undefined){
                                snackActions.warning("Two or more of the specified parameters can't be used together", snackMessageStyles);
                                return;
                            }
                            const [lastSuppliedParameter, lastSuppliedParameterHasValue] = getLastSuppliedArgument(cmd, message, parsed);
                            lastValueTypedBeforeDynamicParamsRef.current = lastSuppliedParameterHasValue;
                            if (lastSuppliedParameter !== undefined && parsed[lastSuppliedParameter.cli_name] !== undefined){
                                if (lastSuppliedParameter.choices.length > 0){
                                    const choices = lastSuppliedParameter.choices.filter( c => {
                                        if(c.toLowerCase().includes(lastValueTypedBeforeDynamicParamsRef.current.toLowerCase())){
                                            return c;
                                        }
                                    })
                                    tabOptions.current = choices;
                                    tabOptionsIndex.current = 0;
                                    tabOptionsType.current = "param_value";
                                    let newChoice = choices[0].includes(" ") ? "\"" + choices[0] + "\"" : choices[0];
                                    let newMsg = message.substring(0, message.length - lastValueTypedBeforeDynamicParamsRef.current.length) + newChoice;
                                    setMessage(newMsg);
                                    return;
                                } else if(lastSuppliedParameter.dynamic_query_function !== ""){
                                    setBackdropOpen(true);
                                    //snackActions.info("Querying payload type container for options...",   snackMessageStyles);
                                    getDynamicParams({variables:{
                                            callback_display_id: props.callback_display_id,
                                            parameter_name: lastSuppliedParameter.name,
                                            command: cmd.cmd,
                                            payload_type: cmd.payloadtype.name
                                        }});
                                    return;
                                }
                            }
                            return;
                        }
                        
                    }
                    
                    snackActions.info("No more arguments for command", snackMessageStyles);
                }else{
                    snackActions.info("No arguments for command", snackMessageStyles);
                }
                
            }else{
                // somebody hit tab with either a blank message or a partial word
                if(tabOptions.current.length === 0){
                    let opts = loadedOptions.current.filter( l => l.cmd.toLowerCase().includes(message.toLocaleLowerCase()) && (l.attributes.supported_os.length === 0 || l.attributes.supported_os.includes(props.callback_os)));
                    const aliasOpts = getMatchingPayloadAliases(message).map((alias) => ({
                        ...alias,
                        attributes: {supported_os: []},
                        cmd: alias.name,
                        isOperatorAlias: true,
                        payloadtype: alias.payloadtype || {name: props.payloadtype_name},
                    }));
                    opts = [...opts, ...aliasOpts];
                    tabOptionsType.current = "param_name";
                    tabOptionsIndex.current = 0;
                    let startsWithOpts = opts.filter(s => s.cmd.startsWith(message.toLocaleLowerCase()));
                    let includesOpts = opts.filter(s => {
                        for(let i = 0; i < startsWithOpts.length; i++){
                            if(startsWithOpts[i].cmd === s.cmd){
                                return false;
                            }
                        }
                        return true;
                    })
                    opts = [...startsWithOpts, ...includesOpts];
                    tabOptions.current = opts;
                    if(opts.length > 0){
                        setMessage(opts[0].cmd);
                        setCommandPayloadType(opts[0]?.payloadtype?.name || "");
                    }
                }else{
                    let newIndex = forwardOrBackwardTabIndex(event, tabOptionsIndex.current, tabOptions.current);
                    tabOptionsIndex.current = newIndex;
                    setMessage(tabOptions.current[newIndex].cmd);
                    setCommandPayloadType(tabOptions.current[newIndex]?.payloadtype?.name || "");
                }
            }
        }else if(event.key === "Enter"){
            if(event.shiftKey){
                onSubmitCommandLine(event, true);
            }else{
                onSubmitCommandLine(event, false);
            }
            
        }else if(event.key === "ArrowUp"){
            event.preventDefault();
            event.stopPropagation();
            if(filteredTaskOptions.length === 0){
                snackActions.warning("No previous tasks", snackMessageStyles);
                return;
            }else{
                
                let newIndex = (taskOptionsIndex.current + 1);
                if(newIndex > filteredTaskOptions.length -1){
                    newIndex = filteredTaskOptions.length -1;
                }
                taskOptionsIndex.current = newIndex;
                setMessage(GetUpDownArrowName(filteredTaskOptions[newIndex], useDisplayParamsForCLIHistoryUserSetting.current));
                setUnmodifiedHistoryValue(filteredTaskOptions[newIndex].tasking_location);
                setCommandPayloadType(filteredTaskOptions[newIndex]?.command?.payloadtype?.name || "");
            }
        }else if(event.key === "ArrowDown"){
            if(filteredTaskOptions.length === 0){
                snackActions.warning("No previous tasks", snackMessageStyles);
                return;
            }else{
                let newIndex = (taskOptionsIndex.current - 1);
                if(newIndex < 0){
                    newIndex = 0;
                }
                taskOptionsIndex.current = newIndex;
                setMessage(GetUpDownArrowName(filteredTaskOptions[newIndex], useDisplayParamsForCLIHistoryUserSetting.current));
                setUnmodifiedHistoryValue(filteredTaskOptions[newIndex].tasking_location);
                setCommandPayloadType(filteredTaskOptions[newIndex]?.command?.payloadtype?.name || "");
            }
        }else if(!event.shiftKey){
            tabOptions.current = [];
            tabOptionsType.current = "param_name";
            tabOptionsIndex.current = 0;
            if(taskOptionsIndex.current !== -1){
                taskOptionsIndex.current = -1;
            }
        }
        if(message === "" && tabOptions.current.length === 0){
            setCommandPayloadType("");
        }
    }
    const cliParseMetadataKey = "__mythic_cli_parse_metadata";
    const setCLIParseMetadata = (parsed, metadata) => {
        Object.defineProperty(parsed, cliParseMetadataKey, {
            configurable: true,
            enumerable: false,
            writable: true,
            value: metadata,
        });
        return parsed;
    }
    const getCLIParseMetadata = (parsed) => parsed?.[cliParseMetadataKey];
    const cloneCLIParseMetadata = (metadata) => {
        if(!metadata){
            return undefined;
        }
        return {
            ...metadata,
            positionals: [...(metadata.positionals || [])],
        };
    }
    const cloneParsedCLIResult = (parsed) => {
        const cloned = {...parsed, "_": Array.isArray(parsed?.["_"]) ? [...parsed["_"]] : []};
        const metadata = cloneCLIParseMetadata(getCLIParseMetadata(parsed));
        if(metadata){
            setCLIParseMetadata(cloned, metadata);
        }
        return cloned;
    }
    const parseArgvToDict = (argv, cmd) => {
        let stringArgs = [];
        let booleanArgs = [];
        let arrayArgs = [];
        let typedArrayArgs = [];
        let numberArgs = [];
        let fileArgs = [];
        let complexArgs = [];
        let allCLINames = [];
        let parameterByFlag = {};
        for(let i = 0; i < cmd.commandparameters.length; i++){
            allCLINames.push("-" + cmd.commandparameters[i].cli_name);
            parameterByFlag["-" + cmd.commandparameters[i].cli_name] = cmd.commandparameters[i];
            switch(cmd.commandparameters[i].parameter_type){
                case "ChooseOne":
                case "ChooseOneCustom":
                case "String":
                case "CredentialJson":
                case "AgentConnect":
                case "LinkInfo":
                    stringArgs.push("-" + cmd.commandparameters[i].cli_name);
                    break;
                case "Number":
                    numberArgs.push("-" + cmd.commandparameters[i].cli_name);
                    break;
                case "Boolean":
                    booleanArgs.push("-" + cmd.commandparameters[i].cli_name);
                    break;
                case "Array":
                case "ChooseMultiple":
                    arrayArgs.push("-" + cmd.commandparameters[i].cli_name);
                    break;
                case "TypedArray":
                    typedArrayArgs.push("-" + cmd.commandparameters[i].cli_name);
                    break;
                case "File":
                    fileArgs.push("-" + cmd.commandparameters[i].cli_name);
                    break;
                default:
                    complexArgs.push("-" + cmd.commandparameters[i].cli_name);
            }
        }
        let result = {"_": []};
        const metadata = {
            lastProcessedParameter: undefined,
            lastProcessedValueIndex: -1,
            positionals: [],
        };
        const recordProcessedParameter = (flag, valueIndex) => {
            const parameter = parameterByFlag[flag];
            if(parameter === undefined){
                return;
            }
            metadata.lastProcessedParameter = parameter;
            metadata.lastProcessedValueIndex = valueIndex;
        };
        let current_argument = "";
        let current_argument_type = "";
        for(let i = 0; i < argv.length; i++){
            let value = argv[i];
            if(current_argument === ""){
                // not currently processing the value for an argument
                // check to see if this is the start of a new argument
                // or a positional argument
                if(stringArgs.includes(value)){
                    current_argument_type = "string";
                    current_argument = value;
                    if(i === argv.length-1){
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] = GetDefaultValueForType(current_argument_type);
                    }
                }else if(booleanArgs.includes(value)){
                    current_argument_type = "boolean";
                    if(i === argv.length-1){
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] =  GetDefaultValueForType(current_argument_type);
                    }
                    current_argument = value;
                }else if(arrayArgs.includes(value)) {
                    current_argument_type = "array";
                    current_argument = value;
                    if(i === argv.length-1){
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] =  GetDefaultValueForType(current_argument_type);
                    }
                } else if(typedArrayArgs.includes(value)){
                    current_argument_type = "typedArray";
                    current_argument = value;
                    if(i === argv.length-1){
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] =  GetDefaultValueForType(current_argument_type);
                    }
                }else if(numberArgs.includes(value)) {
                    current_argument_type = "number";
                    current_argument = value;
                    if (i === argv.length - 1) {
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] =  GetDefaultValueForType(current_argument_type);
                    }
                }else if(fileArgs.includes(value)) {
                    current_argument_type = "file";
                    current_argument = value;
                    if (i === argv.length - 1) {
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] =  GetDefaultValueForType(current_argument_type);
                    }
                }else if(complexArgs.includes(value)){
                    current_argument_type = "complex";
                    current_argument = value;
                    if (i === argv.length - 1) {
                        // special case where somebody did -flag at the end of the command
                        result[value.slice(1)] =  GetDefaultValueForType(current_argument_type);
                    }
                } else {
                    // we don't have this as a named argument, so we'll process it as a positional one
                    result["_"].push(value);
                    metadata.positionals.push({value, index: i});
                    current_argument = "";
                    current_argument_type = "";
                }
            } else {
                // we have a named argument that we just saw, so interpret this as that argument's value
                if(allCLINames.includes(value)){
                    if(result[current_argument.slice(1)] === undefined) {
                        result[current_argument.slice(1)] = GetDefaultValueForType(current_argument_type);
                    }
                    current_argument = "";
                    current_argument_type = "";
                    i -= 1;
                    continue;
                }
                switch(current_argument_type){
                    case "string":
                        result[current_argument.slice(1)] = value;
                        recordProcessedParameter(current_argument, i);
                        current_argument = "";
                        current_argument_type = "";
                        break;
                    case "file":
                        if(uuidValidate(value)){
                            result[current_argument.slice(1)] = value;
                            recordProcessedParameter(current_argument, i);
                            current_argument = "";
                            current_argument_type = "";
                            break;
                        }
                        snackActions.warning("File type value must be UUID of uploaded file: " + value, snackMessageStyles);
                        return undefined;
                    case "boolean":
                        if(["false", "true"].includes(value.toLowerCase())){
                            if(value.toLowerCase() === "false"){
                                result[current_argument.slice(1)] = false;
                            } else {
                                result[current_argument.slice(1)] = true;
                            }
                        }else{
                            // we see something like `-flag bob`, so interpret this as `-flag true bob`
                            result[current_argument.slice(1)] = true;
                        }
                        recordProcessedParameter(current_argument, i);
                        current_argument = "";
                        current_argument_type = "";
                        break;
                    case "number":
                        try{
                            let num = Number(value);
                            if(isNaN(num)){
                                snackActions.warning("Failed to parse number: " + value, snackMessageStyles);
                            return undefined;
                        }
                        result[current_argument.slice(1)] = num;
                        recordProcessedParameter(current_argument, i);
                        }catch(error){
                            snackActions.warning("Failed to parse number: " + error, snackMessageStyles);
                            return undefined;
                        }
                        current_argument = "";
                        current_argument_type = "";
                        break;
                    case "typedArray":
                        // in this case, it's not as easy as just parsing a single value
                        // this will be a greedy match until the value matches another named argument
                        if(stringArgs.includes(value)){
                            current_argument_type = "string";
                            current_argument = value;
                        }else if(booleanArgs.includes(value)){
                            current_argument_type = "boolean";
                            current_argument = value;
                        }else if(arrayArgs.includes(value)){
                            current_argument_type = "typedArray";
                            current_argument = value;
                        }else if(numberArgs.includes(value)){
                            current_argument_type = "number";
                            current_argument = value;
                        } else {
                            if(result[current_argument.slice(1)] === undefined){
                                result[current_argument.slice(1)] = [["",value]];
                            } else {
                                result[current_argument.slice(1)].push( ["", value]);
                            }
                            recordProcessedParameter(current_argument, i);
                        }
                        break;
                    case "array":
                        // in this case, it's not as easy as just parsing a single value
                        // this will be a greedy match until the value matches another named argument
                        if(stringArgs.includes(value)){
                            current_argument_type = "string";
                            current_argument = value;
                        }else if(booleanArgs.includes(value)){
                            current_argument_type = "boolean";
                            current_argument = value;
                        }else if(arrayArgs.includes(value)){
                            current_argument_type = "array";
                            current_argument = value;
                        }else if(numberArgs.includes(value)){
                            current_argument_type = "number";
                            current_argument = value;
                        } else {
                            if(result[current_argument.slice(1)] === undefined){
                                result[current_argument.slice(1)] = [value]
                            } else {
                                result[current_argument.slice(1)].push(value);
                            }
                            recordProcessedParameter(current_argument, i);
                        }
                        break;
                    case "complex":
                        try{
                            result[current_argument.slice(1)] = JSON.parse(value);
                        }catch(error){
                            result[current_argument.slice(1)] = value;
                        }
                        recordProcessedParameter(current_argument, i);
                        current_argument = "";
                        current_argument_type = "";
                        break;
                    default:
                        break;
                }
            }
        };
        return setCLIParseMetadata(result, metadata);
    }
    const getLastSuppliedArgument = (cmd, command_line, yargs) => {
        let new_command_line = command_line;
        let last_command_parameter = undefined;
        const argv = parseToArgv(new_command_line);
        let has_value = false;
        for(let i = argv.length-1; i >= 0; i --){
            for(let j = 0; j < cmd.commandparameters.length; j++){
                if(`-${cmd.commandparameters[j].cli_name}` === argv[i]){
                    last_command_parameter = cmd.commandparameters[j];
                    has_value = i !== argv.length -1;
                    return [last_command_parameter, has_value ? argv[argv.length-1] : ""];
                }
            }
        }
        return [last_command_parameter, has_value ? argv[argv.length-1] : ""];
    }
    const parseCommandLine = (command_line, cmd, showAlert) => {
        // given a command line and the associated command
        
        if(command_line.length > 0 && command_line[0] === "{"){
            try{
                let json_arguments = JSON.parse(command_line);
                json_arguments["_"] = [];
                return json_arguments;
            }catch(error){
                //looks like JSON, but doesn't parse like JSON
                snackActions.warning("Failed to parse custom JSON command line: " + error, snackMessageStyles);
                return undefined;
            }
        }
        
        try{
            const argv = parseToArgv(command_line);
            return parseArgvToDict(argv, cmd);
        }catch(error){
            if(showAlert){
                snackActions.warning("Failed to parse command line: " + error, snackMessageStyles);
            }
            return undefined;
        }
    }
    const simplifyGroupNameChoices = (groupNames, cmd, parsed) => {
        // for each option in groupNames, see if we have all the required parameters
        // if there's 2+ options that meet all requirements, then we don't know which to do
        // if there's 1 option that meets all requirements and 1+ that still needs more, pick the first
        let finalGroupNames = [];
        for(let i = 0; i < groupNames.length; i++){
            let currentGroupName = groupNames[i];
            let foundAllRequired = true;
            for(let j = 0; j < cmd.commandparameters.length; j++){
                if(cmd.commandparameters[j]["parameter_group_name"] === currentGroupName){
                    if(cmd.commandparameters[j].required && (parsed[cmd.commandparameters[j].cli_name] === undefined &&
                    parsed[cmd.commandparameters[j].name] === undefined)){
                        foundAllRequired = false;
                    }
                }
            }
            if(foundAllRequired){
                finalGroupNames.push(currentGroupName);
            }
        }
        if(finalGroupNames.length === 0){
            return "";
        } else if(finalGroupNames.length === 1){
            return finalGroupNames[0];
        } else {
            return "";
        }
    }
    const determineCommandGroupName = (cmd, parsed) => {
        if(cmd.commandparameters.length === 0){
            return [];
        }
        if(!parsed){
            return [];
        }
        let cmdGroupOptions = cmd.commandparameters.reduce( (prev, cur) => {
            if(prev.includes(cur.parameter_group_name)){
                return [...prev];
            }
            return [...prev, cur.parameter_group_name];
        }, []);
        for(const key of Object.keys(parsed)){
            // for all the things we've parsed out so far, determine their parameter groups
            if( key !== "_"){
                // we don't care about positional arguments at the moment
                let paramGroups = [];
                let foundParamGroup = false;
                for(let i = 0; i < cmd.commandparameters.length; i++){
                    //console.log(cmd.commandparameters[i], key)
                    if(cmd.commandparameters[i]["cli_name"] === key || cmd.commandparameters[i]["display_name"] === key || cmd.commandparameters[i]["name"] === key){
                        foundParamGroup = true;
                        paramGroups.push(cmd.commandparameters[i]["parameter_group_name"])
                    }
                }
                // now paramGroups has all the group names associated with `key`
                // we have some set of possible options, so we need to find the intersection with paramGroups and cmdGroupOptions
                //console.log(cmdGroupOptions, paramGroups)
                let intersection = cmdGroupOptions.reduce( (prev, cur) => {
                    if(paramGroups.includes(cur)){
                        return [...prev, cur];
                    }
                    return [...prev];
                }, [])
                if(intersection.length === 0){
                    // this is a bad thing, we did an intersection and there's no similar parameter groups, but parameters have been supplied
                    // account for the scenario where we essentially have "extra" parameters supplied - extra ones don't count against you
                    if(foundParamGroup){
                        return undefined;
                    }
                } else {
                    cmdGroupOptions = [...intersection];
                }

            }
        }
        // now cmdGroupOptions is a list of all the matching parameter_group_names for the commandline arguments we've specified
        return cmdGroupOptions;
    }
    const fillOutPositionalArguments = (cmd, parsed, groupNames) => {
        let parsedCopy = cloneParsedCLIResult(parsed);
        const metadata = getCLIParseMetadata(parsedCopy);
        const shiftPositionalMetadata = () => {
            if(metadata?.positionals?.length > 0){
                return metadata.positionals.shift();
            }
            return undefined;
        };
        const recordPositionalParameter = (parameter, positionalMetadata) => {
            if(metadata === undefined || positionalMetadata === undefined){
                return;
            }
            metadata.lastProcessedParameter = parameter;
            metadata.lastProcessedValueIndex = positionalMetadata.index;
        };
        const coalesceTrailingPositionals = () => {
            if(parsedCopy["_"].length === 0){
                return true;
            }
            if(metadata?.lastProcessedParameter === undefined || metadata.lastProcessedValueIndex < 0){
                return false;
            }
            if(!Array.isArray(metadata.positionals) || metadata.positionals.length !== parsedCopy["_"].length){
                return false;
            }
            if(metadata.positionals.some((positional) => positional.index <= metadata.lastProcessedValueIndex)){
                return false;
            }
            const parameter = groupParameters.find((candidate) => candidate.cli_name === metadata.lastProcessedParameter.cli_name) || metadata.lastProcessedParameter;
            switch(parameter.parameter_type){
                case "String":
                    parsedCopy[parameter.cli_name] = [parsedCopy[parameter.cli_name] || "", ...parsedCopy["_"]]
                        .filter((value) => value !== "")
                        .join(" ");
                    break;
                case "Array":
                case "ChooseMultiple":
                case "FileMultiple":
                    parsedCopy[parameter.cli_name] = [
                        ...(Array.isArray(parsedCopy[parameter.cli_name]) ? parsedCopy[parameter.cli_name] : []),
                        ...parsedCopy["_"],
                    ];
                    break;
                case "TypedArray":
                    parsedCopy[parameter.cli_name] = [
                        ...(Array.isArray(parsedCopy[parameter.cli_name]) ? parsedCopy[parameter.cli_name] : []),
                        ...parsedCopy["_"].map((value) => ["", value]),
                    ];
                    break;
                default:
                    return false;
            }
            parsedCopy["_"] = [];
            metadata.positionals = [];
            return true;
        };
        parsedCopy["_"].shift(); // get rid of the command name from this list of arguments.
        if(cmd.commandparameters.length === 0){
            return parsedCopy;
        }
        if(groupNames.length === 0){
            return parsedCopy;
        }
        let usedGroupName = groupNames[0];
        if(groupNames.includes("Default")){
            usedGroupName = "Default";
        }
        // figure out how to deal with positional parameters
        const groupParameters = cmd.commandparameters.filter(c => c.parameter_group_name === usedGroupName);
        groupParameters.sort((a,b) => a.ui_position < b.ui_position ? -1 : 1);
        // now we have all of the parameters and they're sorted by `ui_position`
        let unSatisfiedArguments = [];
        for(let i = 0; i < groupParameters.length; i++){
            if( !(groupParameters[i]["cli_name"] in parsedCopy)){
                // this parameter hasn't been supplied yet, track it
                unSatisfiedArguments.push(groupParameters[i]); 
            }
        }
        // now iterate over the unsatisfied arguments and add in the positional parameters
        //console.log("unsatisfiedParameters", unSatisfiedArguments)
        for(let i = 0; i < unSatisfiedArguments.length; i++){
            // we cut this short by one so that the last unSatisifedArgument can do a greedy matching for the rest of what was supplied
            // this parameter hasn't been supplied yet, check if we have any positional parameters in parsedCopy["_"]
            if(parsedCopy["_"].length > 0){
                let temp = parsedCopy["_"].shift();
                const positionalMetadata = shiftPositionalMetadata();
                    switch(unSatisfiedArguments[i]["parameter_type"]){
                        case "ChooseOne":
                        case "ChooseOneCustom":
                        case "String":
                        case "CredentialJson":
                            parsedCopy[unSatisfiedArguments[i]["cli_name"]] = temp;
                            recordPositionalParameter(unSatisfiedArguments[i], positionalMetadata);
                            break;
                    case "Number":
                        try{
                            temp = Number(temp);
                            if(isNaN(temp)){
                                snackActions.warning("Failed to parse number: " + temp, snackMessageStyles);
                                return undefined;
                            }
                            parsedCopy[unSatisfiedArguments[i]["cli_name"]] = temp;
                            recordPositionalParameter(unSatisfiedArguments[i], positionalMetadata);
                        }catch(error){
                            snackActions.warning("Failed to parse number: " + error, snackMessageStyles);
                            return undefined;
                        }
                        break;
                    case "Boolean":
                        if(temp.toLowerCase() === "false"){
                            parsedCopy[unSatisfiedArguments[i]["cli_name"]] = false;
                            recordPositionalParameter(unSatisfiedArguments[i], positionalMetadata);
                        } else if(temp.toLowerCase() === "true"){
                            parsedCopy[unSatisfiedArguments[i]["cli_name"]] = true;
                            recordPositionalParameter(unSatisfiedArguments[i], positionalMetadata);
                        } else {
                            snackActions.warning("Failed to parse boolean: " + temp, snackMessageStyles);
                            return undefined;
                        }
                        break;
                    case "Array":
                    case "TypedArray":
                    case "FileMultiple":
                    case "ChooseMultiple":
                        if(parsedCopy[unSatisfiedArguments[i]["cli_name"]]){
                            parsedCopy[unSatisfiedArguments[i]["cli_name"]].push(temp);
                        } else {
                            parsedCopy[unSatisfiedArguments[i]["cli_name"]] = [temp];
                        }
                        recordPositionalParameter(unSatisfiedArguments[i], positionalMetadata);
                        i -= 1;
                        break;
                    default:
                        parsedCopy[unSatisfiedArguments[i]["cli_name"]] = temp;
                        recordPositionalParameter(unSatisfiedArguments[i], positionalMetadata);
                        break;
                }
            } else {
                break;
            }
        }
        coalesceTrailingPositionals();
        
        return parsedCopy;

    }
    const processCommandAndCommandLine = (cmd, commandLine=message, taskingLocation=unmodifiedHistoryValue) => {
        if(commandOptionsForcePopup.current && cmd.commandparameters.length === 0){
            snackActions.info("No defined parameters for " +
                cmd?.cmd + "( " + cmd?.payloadtype?.name + "), so no modal available", snackMessageStyles);
            return;
        }
        let splitMessage = commandLine.trim().split(" ");
        let cmdGroupName = ["Default"];
        let parsedWithPositionalParameters = {};
        let params = splitMessage.slice(1).join(" ");
        let failed_json_parse = true;
        try{
            parsedWithPositionalParameters = JSON.parse(params);
            if(['string', 'number', 'boolean', null].includes(typeof parsedWithPositionalParameters)){
                throw("failed to parse json");
            }
            cmdGroupName = determineCommandGroupName(cmd, parsedWithPositionalParameters);
            if(cmdGroupName !== undefined){
                cmdGroupName.sort()
            } else {
                snackActions.warning("Two or more of the specified parameters can't be used together", snackMessageStyles);
                return;
            }
            failed_json_parse = false;

        }catch(error){
            failed_json_parse = true;
        }
        if(failed_json_parse){
            let parsed = parseCommandLine(params, cmd);
            //console.log("result of parseCommandLine", parsed, !parsed)
            if(parsed === undefined){
                return;
            }
            parsed = cloneParsedCLIResult(parsed);
            //console.log(message, parsed);
            cmdGroupName = determineCommandGroupName(cmd, parsed);
            if(cmdGroupName !== undefined){
                cmdGroupName.sort();
            } else {
                snackActions.warning("Two or more of the specified parameters can't be used together", snackMessageStyles);
                return;
            }

            if(cmd.commandparameters.length > 0){
                parsed["_"].unshift(cmd);
                parsedWithPositionalParameters = fillOutPositionalArguments(cmd, parsed, cmdGroupName);
                if(parsedWithPositionalParameters === undefined){
                    return;
                }
                if(parsedWithPositionalParameters["_"].length > 0){
                    snackActions.warning("Too many positional arguments given. Did you mean to quote some of them?", snackMessageStyles);
                    return;
                }
            }else{
                parsedWithPositionalParameters = parsed;
            }
        }
        if(cmdGroupName === undefined){
            snackActions.warning("Two or more of the specified parameters can't be used together", snackMessageStyles);
            return;
        }
        if(cmdGroupName.length > 1){
            if(Boolean(commandOptionsForcePopup.current)){
                props.onSubmitCommandLine(commandLine, cmd, parsedWithPositionalParameters, Boolean(commandOptionsForcePopup.current), cmdGroupName, taskingLocation, getTaskReferenceSubmitOptions(commandLine));
            }else{
                if(cmdGroupName.includes("Default")){
                    props.onSubmitCommandLine(commandLine, cmd, parsedWithPositionalParameters, Boolean(commandOptionsForcePopup.current), ["Default"], taskingLocation, getTaskReferenceSubmitOptions(commandLine));
                }else{
                    let simplifiedGroupName = simplifyGroupNameChoices(cmdGroupName, cmd, parsedWithPositionalParameters)
                    if(simplifiedGroupName === "" ){
                        props.onSubmitCommandLine(commandLine, cmd, parsedWithPositionalParameters, true, cmdGroupName, taskingLocation, getTaskReferenceSubmitOptions(commandLine))
                    } else {
                        props.onSubmitCommandLine(commandLine, cmd, parsedWithPositionalParameters, Boolean(commandOptionsForcePopup.current), [simplifiedGroupName], taskingLocation, getTaskReferenceSubmitOptions(commandLine));
                    }
                }
            }
            clearSelectedTaskReferences();
            setMessage("");
            setCommandPayloadType("");
            taskOptionsIndex.current = -1;
            reverseSearchIndex.current = -1;
            setReverseSearching(false);
            setUnmodifiedHistoryValue("parsed_cli");
            return;
        }
        props.onSubmitCommandLine(commandLine, cmd, parsedWithPositionalParameters, Boolean(commandOptionsForcePopup.current), cmdGroupName, taskingLocation, getTaskReferenceSubmitOptions(commandLine));
        clearSelectedTaskReferences();
        setMessage("");
        setCommandPayloadType("");
        taskOptionsIndex.current = -1;
        reverseSearchIndex.current = -1;
        setReverseSearching(false);
        setUnmodifiedHistoryValue("parsed_cli");
    }
    const onSubmitCommandLine = (evt, force_parsed_popup=false, commandLine=message, taskingLocation=unmodifiedHistoryValue) => {
        evt.preventDefault();
        evt.stopPropagation();
        if (props.submitDisabled) return;
        //console.log("onSubmitCommandLine", evt, message);
        let splitMessage = parseMessageIntoCommandAndArgument(commandLine);
        let cmd = loadedOptions.current.filter( l => l.cmd === splitMessage.name);
        if(cmd === undefined || cmd.length === 0){
            const matchingAlias = payloadAliasOptions.find((alias) => alias.name === splitMessage.name?.toLowerCase());
            if(matchingAlias){
                if(props.onSubmitAliasCommandLine){
                    props.onSubmitAliasCommandLine(commandLine.trim(), matchingAlias);
                    setMessage("");
                    setCommandPayloadType("");
                    taskOptionsIndex.current = -1;
                    reverseSearchIndex.current = -1;
                    setReverseSearching(false);
                    setUnmodifiedHistoryValue("parsed_cli");
                }
                return;
            }
            snackActions.warning("Unknown (or not loaded) command", snackMessageStyles);
            return;
        }
        commandOptionsForcePopup.current = force_parsed_popup;
        if(cmd.length === 1){
            processCommandAndCommandLine(cmd[0], commandLine, taskingLocation)
            return;
        }
        if(commandPayloadType !== ""){
            cmd = cmd.find(c => c.payloadtype.name === commandPayloadType);
            if(cmd === undefined){
                snackActions.warning("Unknown (or not loaded) command", snackMessageStyles);
                return;
            }
            processCommandAndCommandLine(cmd, commandLine, taskingLocation)
            return;
        }
        // two or more commands share the same name, we need to disambiguate between them
        cmd = cmd.map( c => {return {...c, display: `${c.cmd} (${c.payloadtype.name})`}});
        commandOptions.current = cmd;
        commandOptionsCommandLine.current = commandLine;
        commandOptionsTaskingLocation.current = taskingLocation;
        setMessage(commandLine);
        setOpenSelectCommandDialog(true);
    }
    const onClickFilter = () => {
        setOpenFilterOptionsDialog(true);
    }
    const handleReverseSearchInputChange = (event) => {
        setReverseSearchString(event.target.value);
        if(event.target.value.length === 0){
            setMessage("");
            setCommandPayloadType("");
            reverseSearchOptions.current = [];
            reverseSearchIndex.current = 0;
            return;
        }
        // need to do a reverse i search through taskOptions
        const lowerCaseTextSearch = event.target.value.toLowerCase();
        const matchingOptions = taskOptions.current.filter( x => (GetCommandName(x) + x.original_params).toLowerCase().includes(lowerCaseTextSearch));
        const filteredMatches = matchingOptions.filter( x => applyFilteringToTasks(x))
        reverseSearchOptions.current = filteredMatches;
        if(filteredMatches.length > 0){
            setMessage(GetCommandName(filteredMatches[0]) + " " + filteredMatches[0].original_params);
            setCommandPayloadType(filteredMatches[0]?.command?.payloadtype?.name || "");
        }
    }
    const onReverseSearchKeyDown = (event) => {
        if(event.key === "Escape"){
            setReverseSearching(false);
            reverseSearchIndex.current = 0;
            reverseSearchOptions.current=[];
        }else if(event.key === "Tab"){
            setReverseSearching(false);
            reverseSearchIndex.current = 0;
            reverseSearchOptions.current=[];
        }else if(event.key === "Enter"){
            setReverseSearching(false);
            reverseSearchIndex.current = 0;
            reverseSearchOptions.current=[];
            onSubmitCommandLine(event);
        }else if(event.key === "ArrowUp"){
            // go up through the reverseSearchOptions by incrementing reverseSearchIndex
            // setMessage to teh value
            if(reverseSearchOptions.current.length === 0){
                snackActions.warning("No matching options", snackReverseSearchMessageStyles);
                return;
            }else{
                let newIndex = (reverseSearchIndex.current + 1);
                if(newIndex > reverseSearchOptions.current.length -1){
                    newIndex = reverseSearchOptions.current.length -1;
                }
                reverseSearchIndex.current = newIndex;
                setMessage(GetUpDownArrowName(reverseSearchOptions.current[newIndex], useDisplayParamsForCLIHistoryUserSetting.current));
                setUnmodifiedHistoryValue(reverseSearchOptions.current[newIndex].tasking_location);
                setCommandPayloadType(reverseSearchOptions.current[newIndex]?.command?.payloadtype?.name || "");
            }
        }else if(event.key === "ArrowDown"){
            // go down through the reverseSearchOptions by decrementing reverseSearchIndex
            // setMessage to the value
            if(reverseSearchOptions.current.length === 0){
                snackActions.warning("No matching options", snackReverseSearchMessageStyles);
                return;
            }else{
                let newIndex = (reverseSearchIndex.current - 1);
                if(newIndex < 0){
                    newIndex = 0;
                }
                reverseSearchIndex.current = newIndex;
                setMessage(GetUpDownArrowName(reverseSearchOptions.current[newIndex], useDisplayParamsForCLIHistoryUserSetting.current));
                setUnmodifiedHistoryValue(reverseSearchOptions.current[newIndex].tasking_location);
                setCommandPayloadType(reverseSearchOptions.current[newIndex]?.command?.payloadtype?.name || "");
            }
        }else if(event.key === "r" && event.ctrlKey){
            //this means they typed ctrl+r, so they're wanting to do a reverse search for a command
            setReverseSearching(false);
            event.stopPropagation();
            event.preventDefault();
        }
    }
    React.useEffect( () => {
        if(inputRef.current){
            inputRef.current.focus();
        }
    }, [props.focus])
    const getCommandParameterPreview = () => {
        if(reverseSearching){
            return {state: "empty", message: "Reverse search active"};
        }
        const trimmedMessage = message.trim();
        if(trimmedMessage === ""){
            return {state: "empty", message: "Type a loaded command to preview CLI parameters"};
        }
        const commandName = trimmedMessage.split(/\s+/)[0];
        const matchingCommands = loadedOptions.current.filter((command) => {
            const supportedOS = command.attributes?.supported_os || [];
            return command.cmd === commandName && (supportedOS.length === 0 || supportedOS.includes(props.callback_os));
        });
        if(matchingCommands.length === 0){
            const matchingAlias = payloadAliasOptions.find((alias) => alias.name === commandName);
            if(matchingAlias){
                return {state: "empty", message: `${matchingAlias.name} -> ${matchingAlias.alias}`};
            }
            return {state: "empty", message: "No loaded command selected"};
        }
        let command = undefined;
        if(commandPayloadType !== ""){
            command = matchingCommands.find((option) => option.payloadtype?.name === commandPayloadType);
        }
        if(!command){
            command = matchingCommands.find((option) => option.payloadtype?.name === props.payloadtype_name);
        }
        if(!command){
            command = matchingCommands[0];
        }
        const parameters = command.commandparameters || [];
        if(parameters.length === 0){
            return {state: "empty", command, message: "No CLI parameters for this command"};
        }
        const commandParametersText = trimmedMessage.split(/\s+/).slice(1).join(" ");
        const parsed = parseCommandLineForParameterPreview(commandParametersText, command);
        const commandGroupNames = determineCommandGroupNamesForParameterPreview(command, parsed);
        if(commandGroupNames === undefined){
            return {state: "empty", command, message: "Parameters conflict across groups"};
        }
        const previewGroupNames = commandGroupNames.length > 0 ? commandGroupNames : parameters.reduce((previous, parameter) => {
            const groupName = parameter.parameter_group_name || "Default";
            if(previous.includes(groupName)){
                return previous;
            }
            return [...previous, groupName];
        }, []);
        let activeParameter = undefined;
        try{
            const [lastSuppliedParameter] = getLastSuppliedArgument(command, trimmedMessage, parsed);
            if(lastSuppliedParameter?.cli_name && IsCLIPossibleParameterType(lastSuppliedParameter.parameter_type)){
                const activeParameterOptions = parameters.filter((parameter) =>
                    parameter.cli_name === lastSuppliedParameter.cli_name &&
                    previewGroupNames.includes(parameter.parameter_group_name || "Default") &&
                    IsCLIPossibleParameterType(parameter.parameter_type)
                );
                activeParameter = activeParameterOptions.find((parameter) => parameter.required) || activeParameterOptions[0] || lastSuppliedParameter;
            }
        }catch(error){
            activeParameter = undefined;
        }
        const availableParameters = parameters.reduce((previous, parameter) => {
            const groupName = parameter.parameter_group_name || "Default";
            if(!previewGroupNames.includes(groupName)){
                return previous;
            }
            if(!IsCLIPossibleParameterType(parameter.parameter_type)){
                return previous;
            }
            if(!parameter.cli_name){
                return previous;
            }
            if(activeParameter?.cli_name === parameter.cli_name){
                return previous;
            }
            if(parsed[parameter.cli_name] !== undefined && !IsRepeatableCLIParameterType(parameter.parameter_type)){
                return previous;
            }
            const previousIndex = previous.findIndex((existingParameter) => existingParameter.cli_name === parameter.cli_name);
            if(previousIndex >= 0){
                if(parameter.required && !previous[previousIndex].required){
                    const updatedParameters = [...previous];
                    updatedParameters[previousIndex] = parameter;
                    return updatedParameters;
                }
                return previous;
            }
            return [...previous, parameter];
        }, []);
        if(availableParameters.length === 0 && !activeParameter){
            return {state: "empty", command, message: "All CLI parameters for the current group are supplied"};
        }
        const requiredParameters = availableParameters.filter((parameter) => parameter.required);
        const optionalParameters = availableParameters.filter((parameter) => !parameter.required);
        return {
            activeParameter,
            command,
            optionalParameters,
            requiredParameters,
            state: "parameters",
        };
    }
    const commandParameterPreview = getCommandParameterPreview();
    const showTaskingContext = !hideTaskingContext.current;
    const taskingContextChips = [
        {
            key: "impersonation_context",
            title: "Impersonation Context",
            label: "User",
            value: callbackContext?.impersonation_context,
            color: theme.taskContextImpersonationColor,
            emphasized: true,
        },
        {
            key: "user",
            title: "User Context" + (callbackContext.integrity_level > 2 ? " (high integrity)" : ""),
            label: "User",
            value: callbackContext?.user ? `${callbackContext.user}${callbackContext.integrity_level > 2 ? "*" : ""}` : "",
            color: theme.taskContextColor,
            emphasized: callbackContext.integrity_level > 2,
        },
        {
            key: "cwd",
            title: "Current Working Directory",
            label: "Dir",
            value: callbackContext?.cwd,
            color: theme.taskContextColor,
        },
        {
            key: "host",
            title: "Hostname",
            label: "Host",
            value: callbackContext?.host,
            color: theme.taskContextColor,
        },
        {
            key: "ip",
            title: "First IP Address",
            label: "IP",
            value: callbackContext?.ip,
            color: theme.taskContextColor,
        },
        {
            key: "pid",
            title: "Process ID",
            label: "PID",
            value: callbackContext?.pid,
            color: theme.taskContextColor,
        },
        {
            key: "architecture",
            title: "Process Architecture",
            label: "Arch",
            value: callbackContext?.architecture,
            color: theme.taskContextColor,
        },
        {
            key: "process_short_name",
            title: "Process Name",
            label: "Process",
            value: callbackContext?.process_short_name,
            color: theme.taskContextColor,
        },
        {
            key: "extra_info",
            title: "Extra Callback Context",
            label: "",
            value: callbackContext?.extra_info,
            color: theme.taskContextExtraColor,
            emphasized: true,
        },
    ].filter((chip) => showTaskingContext && taskingContextFields.current.includes(chip.key) && chip.value !== undefined && chip.value !== "");
    return (
        <div className="mythic-tasking-composer flex-none min-w-0 w-full relative bg-surface border-t-subtle shadow-2">
            {backdropOpen && <Backdrop open={backdropOpen} style={{zIndex: 2, position: "absolute"}} invisible={false}>
                <CircularProgress color="inherit" size={30}/>
            </Backdrop>
            }
            {reverseSearching &&
                <div className="mythic-tasking-reverse-search items-center flex gap-4 min-w-0 rounded bg-neutral-1 border-subtle">
                    <Typography component="span" className="mythic-tasking-reverse-search-label text-xs font-800 flex-none text-muted">
                        reverse-i-search
                    </Typography>
                    <TextField
                        placeholder={"Search previous commands"}
                        onKeyDown={onReverseSearchKeyDown}
                        onChange={handleReverseSearchInputChange}
                        size="small"
                        color={"secondary"}
                        autoFocus={true}
                        variant="outlined"
                        value={reverseSearchString}
                        fullWidth={true}
                        className="mythic-tasking-reverse-search-input"
                        InputProps={{
                            type: 'search',
                        }}
                    />
                </div>
            }
            {taskingContextChips.length > 0 &&
                <div className="mythic-tasking-context-row items-start flex flex-wrap gap-2 min-w-0">
                    {taskingContextChips.map((chip) => (
                        <TaskingContextChip
                            key={chip.key}
                            title={chip.title}
                            label={chip.label}
                            value={chip.value}
                            color={chip.color}
                            callbackColor={callbackContext.color}
                        />
                    ))}
                </div>
            }
            <div className="mythic-tasking-command-row flex gap-4 min-w-0 w-full">
                {tokenOptions.current.length > 0 ? (
                    <CallbacksTabsTaskingInputTokenSelect
                        options={tokenOptions.current}
                        changeSelectedToken={props.changeSelectedToken}
                        width={"13rem"}
                        modern={true}
                        className="mythic-tasking-token-select"
                    />
                ) : null}
                <TextField
                    placeholder={"Task an agent..."}
                    onKeyDown={onKeyDown}
                    onChange={handleInputChange}
                    size="small"
                    color={"secondary"}
                    variant="outlined"
                    multiline={true}
                    maxRows={15}
                    disabled={reverseSearching}
                    value={message}
                    autoFocus={true}
                    fullWidth={true}
                    inputRef={inputRef}
                    className="mythic-tasking-command-input flex-fill"
                    InputProps={{
                        type: 'search',
                        spellCheck: false,
                        autoFocus: true,
                        startAdornment:
                            <span className="mythic-tasking-command-prefix text-muted">
                                <TerminalIcon fontSize="small" />
                            </span>,
                        endAdornment:
                            <div className="mythic-tasking-action-row items-center inline-flex flex-none gap-1">
                                {commandPayloadType !== "" &&
                                    <MythicStyledTooltip title={commandPayloadType}>
                                        <SquareChip
                                            icon={<MythicAgentSVGIcon
                                                display={"inline-flex"}
                                                payload_type={commandPayloadType}
                                                style={{width: "20px", height: "20px"}}/>
                                        }
                                            iconOnly
                                            label={commandPayloadType}
                                        />
                                    </MythicStyledTooltip>
                                }
                                {props.filterTasks &&
                                    <MythicStyledTooltip title={activeFiltering ? "Adjust active task filters" : "Filter task history"}>
                                        <MythicActionButton iconOnly
                                            appearance="raised" colorMode="hover" tone={activeFiltering ? "warning" : "info"}
                                            onClick={onClickFilter}
                                            disableRipple={true}
                                            disableFocusRipple={true}
                                            size="small"
                                            aria-label="Filter task history"><TuneIcon fontSize="small"/></MythicActionButton>
                                    </MythicStyledTooltip>
                                }
                                <MythicStyledTooltip title={"Manage aliases"}>
                                    <MythicActionButton iconOnly
                                        appearance="raised" colorMode="hover" tone="info"
                                        onClick={() => setOpenAliasesDialog(true)}
                                        disableRipple={true}
                                        icon={<TerminalIcon fontSize="small"/>}
                                        disableFocusRipple={true}
                                        size="small"
                                        aria-label="Manage aliases"></MythicActionButton>
                                </MythicStyledTooltip>
                                <MythicStyledTooltip title={"Submit task"}>
                                    <MythicActionButton iconOnly
                                        appearance="raised" colorMode="hover" tone="success"
                                        disableRipple={true}
                                        disableFocusRipple={true}
                                        icon={<SendIcon fontSize="small"/>}
                                        onClick={onSubmitCommandLine}
                                        disabled={props.submitDisabled}
                                        size="small"
                                        aria-label="Submit task">
                                    </MythicActionButton>
                                </MythicStyledTooltip>
                            </div>
                    }}
                />
            </div>
            <div className={`mythic-tasking-parameter-preview items-center gap-4 rounded grid bg-neutral-1 border-subtle${commandParameterPreview.state === "parameters" ? "" : " mythic-tasking-parameter-preview-empty-state"} min-w-0`}>
                <div className="mythic-tasking-parameter-preview-heading text-xs font-850 leading-120 items-center flex gap-3 min-w-0 text-muted">
                    <TerminalIcon fontSize="small" />
                    <span>CLI parameters</span>
                </div>
                {commandParameterPreview.state === "parameters" ? (
                    <div className="mythic-tasking-parameter-preview-chip-row items-center flex flex-nowrap gap-2 min-w-0">
                    {commandParameterPreview.activeParameter &&
                        <TaskingParameterPreviewChip key={"active" + commandParameterPreview.activeParameter.id} parameter={commandParameterPreview.activeParameter} active={true} />
                    }
                    {commandParameterPreview.requiredParameters.slice(0, commandParameterPreview.activeParameter ? 5 : 6).map((parameter) => (
                        <TaskingParameterPreviewChip key={"required" + parameter.id} parameter={parameter} required={true} onClick={insertParameterIntoCommandLine} />
                    ))}
                    {commandParameterPreview.requiredParameters.length > (commandParameterPreview.activeParameter ? 5 : 6) &&
                        <span className="mythic-tasking-parameter-preview-more text-2xs font-750 items-center inline-flex flex-none rounded bg-neutral-1 border-subtle text-muted">
                            +{commandParameterPreview.requiredParameters.length - (commandParameterPreview.activeParameter ? 5 : 6)} required
                        </span>
                    }
                    {commandParameterPreview.optionalParameters.slice(0, commandParameterPreview.requiredParameters.length > 0 ? 4 : (commandParameterPreview.activeParameter ? 5 : 6)).map((parameter) => (
                        <TaskingParameterPreviewChip key={"optional" + parameter.id} parameter={parameter} onClick={insertParameterIntoCommandLine} />
                    ))}
                    {commandParameterPreview.optionalParameters.length > (commandParameterPreview.requiredParameters.length > 0 ? 4 : (commandParameterPreview.activeParameter ? 5 : 6)) &&
                        <span className="mythic-tasking-parameter-preview-more text-2xs font-750 items-center inline-flex flex-none rounded bg-neutral-1 border-subtle text-muted">
                            +{commandParameterPreview.optionalParameters.length - (commandParameterPreview.requiredParameters.length > 0 ? 4 : (commandParameterPreview.activeParameter ? 5 : 6))} optional
                        </span>
                    }
                    </div>
                ) : (
                    <div className="mythic-tasking-parameter-preview-empty text-xs font-650 items-center flex gap-3 min-w-0 text-disabled">
                        <TerminalIcon fontSize="small" />
                        <span>{commandParameterPreview.message}</span>
                    </div>
                )}
            </div>
            {openFilterOptionsDialog &&
                <MythicDialog fullWidth={true} maxWidth="md" open={openFilterOptionsDialog}
                              onClose={() => {
                                  setOpenFilterOptionsDialog(false);
                              }}
                              innerDialog={<CallbacksTabsTaskingFilterDialog
                                  filterCommandOptions={loadedOptions.current} onSubmit={props.onSubmitFilter}
                                  filterOptions={props.filterOptions} onClose={() => {
                                  setOpenFilterOptionsDialog(false);
                              }}/>}
                />
            }
            {openAliasesDialog &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={openAliasesDialog}
                              onClose={() => setOpenAliasesDialog(false)}
                              innerDialog={<SettingsOperatorAliasesDialog
                                  me={me}
                                  initialScopeType="callback"
                                  initialPayloadTypeName={props.payloadtype_name}
                                  onClose={() => setOpenAliasesDialog(false)}
                              />}
                />
            }
            {credentialPickerContext &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={credentialPickerContext}
                              onClose={() => setCredentialPickerContext(null)}
                              innerDialog={<CredentialReferenceSelectCredentialDialog
                                  operation_id={props.operation_id}
                                  credentialTypes={credentialPickerContext.credentialTypes || []}
                                  onClose={() => setCredentialPickerContext(null)}
                                  onSelect={onSelectCredentialReference}
                              />}
                />
            }
            {credentialFieldContext &&
                <MythicDialog fullWidth={true} maxWidth="sm" open={credentialFieldContext}
                              onClose={() => setCredentialFieldContext(null)}
                              innerDialog={<CredentialReferenceSelectFieldDialog
                                  credentialID={credentialFieldContext.credentialID}
                                  partialField={credentialFieldContext.partialField}
                                  onClose={() => setCredentialFieldContext(null)}
                                  onSelect={onSelectCredentialReferenceField}
                              />}
                />
            }
            {linkPickerContext &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={linkPickerContext}
                              onClose={() => setLinkPickerContext(null)}
                              innerDialog={<LinkReferencePickerDialog
                                  operation_id={props.operation_id}
                                  callback_id={props.callback_id}
                                  parameterType={linkPickerContext.parameterType}
                                  defaultHost={linkPickerContext.defaultHost}
                                  onClose={() => setLinkPickerContext(null)}
                                  onSelect={onSelectLinkReference}
                              />}
                />
            }
            {openSelectCommandDialog &&
                <MythicDialog fullWidth={true} maxWidth="md" open={openSelectCommandDialog}
                              onClose={() => {
                                  setOpenSelectCommandDialog(false)
                              }}
                              innerDialog={<MythicSelectFromListDialog onClose={() => {
                                  setOpenSelectCommandDialog(false);
                              }}
                           onSubmit={(cmd) => processCommandAndCommandLine(
                               cmd,
                               commandOptionsCommandLine.current || message,
                               commandOptionsTaskingLocation.current || unmodifiedHistoryValue
                           )}
                           options={commandOptions.current}
                           title={"Select Command"}
                           action={"select"} identifier={"id"}
                           display={"display"}/>}
                />
            }
        </div>
    );
}

export const CallbacksTabsTaskingInput = React.memo(CallbacksTabsTaskingInputPreMemo);
