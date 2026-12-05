import React from 'react';
import {useLazyQuery} from '@apollo/client';
import {Box, DialogActions, DialogContent, DialogTitle, Typography} from '@mui/material';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {
    CredentialReferenceSelectFieldDialog,
    CredentialReferenceSelectCredentialDialog,
    CredentialReferenceTokenDisplay,
    credentialReferenceByIdsQuery,
    formatCredentialReference,
    getCredentialTaskReferenceInOtherParameterText,
    getCredentialTaskReferenceReviewLabel,
    getCredentialTaskReferenceReviewValue,
    getUnavailableCredentialReferences,
    isCredentialReference,
    parseCredentialReferences,
    parseExactCredentialReference,
    uniqueCredentialReferenceIDs, credentialReferenceKeyword,
} from './taskingReferencesCredential';
import {
    buildGenericAliasReferencesByName, genericAliasReferenceKeyword,
    genericAliasReferenceProvider,
    genericAliasReferenceQuery,
    GenericAliasReferenceTokenDisplay, getGenericAliasTaskReferenceReviewValue, parseGenericAliasReferences,
    uniqueGenericAliasNames,
} from './taskingReferencesGeneric';
import {
    LinkReferencePickerDialog,
    LinkReferenceTokenDisplay,
    getLinkTaskReferenceReviewLabel,
    getLinkTaskReferenceReviewValue,
    isLinkReference,
    parseLinkReferences, linkReferenceKeyword,
} from './taskingReferencesLink';

export {
    CredentialReferenceSelectFieldDialog,
    CredentialReferenceSelectCredentialDialog,
    LinkReferencePickerDialog,
    formatCredentialReference,
    parseExactCredentialReference,
};

const taskReferenceProviders = [
    {
        keyword: credentialReferenceKeyword,
        parseReferences: parseCredentialReferences,
        isReference: isCredentialReference,
        getReviewLabel: getCredentialTaskReferenceReviewLabel,
        getReviewValue: (reference, context) => getCredentialTaskReferenceReviewValue(reference, context.credentialsByID[Number(reference.selector)]),
        renderToken: (reference, context) => <CredentialReferenceTokenDisplay reference={reference} credential={context.credentialsByID[Number(reference.selector)]} />,
    },
    {
        keyword: linkReferenceKeyword,
        parseReferences: parseLinkReferences,
        isReference: isLinkReference,
        getReviewLabel: getLinkTaskReferenceReviewLabel,
        getReviewValue: getLinkTaskReferenceReviewValue,
        renderToken: (reference) => <LinkReferenceTokenDisplay reference={reference} />,
    },
    {
        keyword: genericAliasReferenceKeyword,
        parseReferences: parseGenericAliasReferences,
        isReference: (reference) => reference?.keyword?.toLowerCase() === genericAliasReferenceKeyword,
        getReviewLabel: () => "Generic alias",
        getReviewValue: getGenericAliasTaskReferenceReviewValue,
        renderToken: (reference) => <GenericAliasReferenceTokenDisplay reference={reference} />,
    }
];

const taskReferenceProviderForReference = (reference) => {
    return taskReferenceProviders.find((provider) => provider.isReference(reference));
}

export const parseTaskReferences = (value) => {
    const text = String(value || "");
    const links = parseLinkReferences(text);
    return taskReferenceProviders
        .flatMap(provider => provider.keyword === linkReferenceKeyword ? links : provider.parseReferences(text)
            .filter(reference => !links.some(({quotedFilename}) => quotedFilename &&
                reference.index >= quotedFilename.start && reference.index < quotedFilename.end)))
        .sort((a, b) => a.index - b.index || b.raw.length - a.raw.length);
}

const jsonStringOffset = (source, offset) => {
    let index = 1;
    for(let decoded = 0; decoded < offset; decoded++){
        index += source[index] === "\\" ? (source[index + 1] === "u" ? 6 : 2) : 1;
    }
    return index;
}

export const parseTaskParameterReferences = (value) => {
    const text = String(value || "");
    try{
        const params = JSON.parse(text);
        if(!params || typeof params !== "object"){
            return parseTaskReferences(text);
        }
    }catch{
        return parseTaskReferences(text);
    }

    const references = [];
    for(const match of text.matchAll(/"(?:[^"\\]|\\.)*"/g)){
        const encoded = match[0];
        if(/^\s*:/.test(text.slice(match.index + encoded.length))){
            continue;
        }
        const decoded = JSON.parse(encoded);
        if(!decoded.includes("@")){
            continue;
        }
        for(const reference of parseTaskReferences(decoded)){
            if(isLinkReference(reference) && reference.raw !== decoded){
                continue;
            }
            // Keep the raw reference for review and use source offsets for rendering JSON.
            const start = jsonStringOffset(encoded, reference.index);
            const end = jsonStringOffset(encoded, reference.index + reference.raw.length);
            references.push({...reference, index: match.index + start, sourceLength: end - start});
        }
    }
    return references;
}

export const getTaskReferenceInOtherParameterText = (text, cursorPosition) => {
    const credentialContext = getCredentialTaskReferenceInOtherParameterText(text, cursorPosition);
    if(credentialContext){
        return credentialContext;
    }

}

export const replaceTextRange = (text, start, end, replacement) => {
    return `${String(text || "").slice(0, start)}${replacement}${String(text || "").slice(end)}`;
}

const taskReferenceVariablesKey = "selected_task_references";

const splitTaskReferenceVariables = (variables) => {
    const {[taskReferenceVariablesKey]: selectedTaskReferences, ...taskVariables} = variables || {};
    return {
        taskVariables,
        selectedTaskReferences: Array.isArray(selectedTaskReferences) ? selectedTaskReferences : [],
    };
}

const selectedTaskReferencesCoverAll = (references, selectedTaskReferences) => {
    if(references.length === 0){
        return false;
    }
    const selectedCounts = selectedTaskReferences.reduce((previous, reference) => {
        previous[reference] = (previous[reference] || 0) + 1;
        return previous;
    }, {});
    for(const reference of references){
        const count = selectedCounts[reference.raw] || 0;
        if(count <= 0){
            return false;
        }
        selectedCounts[reference.raw] = count - 1;
    }
    return true;
}

const emptyTaskReferenceContext = () => ({
    credentialsByID: {},
    aliasesByName: {},
});

const useTaskReferenceLookupContext = (references, options={}) => {
    const credentialFetchPolicy = options.credentialFetchPolicy || "cache-first";
    const credentialIDs = React.useMemo(() => uniqueCredentialReferenceIDs(references), [references]);
    const credentialIDKey = credentialIDs.join(",");
    const [getCredentials, credentialQuery] = useLazyQuery(credentialReferenceByIdsQuery, {fetchPolicy: credentialFetchPolicy});
    const aliasNames = React.useMemo(() => uniqueGenericAliasNames(references), [references]);
    const aliasNameKey = aliasNames.join(",");
    const [getAliases, aliasQuery] = useLazyQuery(genericAliasReferenceQuery, {fetchPolicy: "cache-first"});

    // Provider-specific lookups stay batched here so token rendering can remain generic and Apollo can cache by variables.
    React.useEffect(() => {
        if(credentialIDs.length > 0){
            getCredentials({variables: {ids: credentialIDs}});
        }
    }, [credentialIDKey, credentialIDs, getCredentials]);

    React.useEffect(() => {
        if(aliasNames.length > 0){
            getAliases({variables: {names: aliasNames}});
        }
    }, [aliasNameKey, aliasNames, getAliases]);

    const credentialsByID = React.useMemo(() => {
        return (credentialQuery.data?.credential || []).reduce((previous, credential) => {
            previous[credential.id] = credential;
            return previous;
        }, {});
    }, [credentialQuery.data]);

    const aliasesByName = React.useMemo(() => {
        return buildGenericAliasReferencesByName(aliasQuery.data);
    }, [aliasQuery.data]);

    return {
        context: {credentialsByID, aliasesByName},
        credentialsLoading: credentialQuery.loading || (credentialIDs.length > 0 && !credentialQuery.called),
    };
}

export function useTaskReferenceSubmitter(createTask) {
    const [pendingVariables, setPendingVariables] = React.useState(null);
    const [pendingReferences, setPendingReferences] = React.useState([]);
    const pendingReviewCancel = React.useRef(null);
    const pendingSelectedTaskReferences = React.useRef([]);
    const {
        context: taskReferenceContext,
        credentialsLoading,
    } = useTaskReferenceLookupContext(pendingReferences, {credentialFetchPolicy: "no-cache"});
    const submitTask = React.useCallback((options) => {
        const {onTaskReferenceReviewCancel, ...taskOptions} = options || {};
        const variables = options?.variables || {};
        const {taskVariables, selectedTaskReferences} = splitTaskReferenceVariables(variables);
        const references = parseTaskParameterReferences(taskVariables.params);
        if(taskVariables.resolve_task_references === false || references.length === 0){
            createTask({...taskOptions, variables: taskVariables});
            return;
        }
        if(taskVariables.resolve_task_references === true || selectedTaskReferencesCoverAll(references, selectedTaskReferences)){
            createTask({...taskOptions, variables: {...taskVariables, resolve_task_references: true}});
            return;
        }
        pendingReviewCancel.current = onTaskReferenceReviewCancel || null;
        pendingSelectedTaskReferences.current = selectedTaskReferences;
        setPendingVariables(taskVariables);
        setPendingReferences(references);
    }, [createTask]);
    const closeDialog = React.useCallback(() => {
        setPendingVariables(null);
        setPendingReferences([]);
        pendingReviewCancel.current = null;
        pendingSelectedTaskReferences.current = [];
    }, []);
    const cancelSubmit = React.useCallback(() => {
        const pendingCancel = pendingReviewCancel.current;
        const variables = pendingSelectedTaskReferences.current.length > 0 ?
            {...(pendingVariables || {}), [taskReferenceVariablesKey]: pendingSelectedTaskReferences.current} :
            pendingVariables;
        closeDialog();
        if(pendingCancel && variables){
            pendingCancel(variables);
        }
    }, [closeDialog, pendingVariables]);
    const confirmSubmit = React.useCallback((resolveReferences) => {
        if(!pendingVariables){
            return;
        }
        createTask({variables: {...pendingVariables, resolve_task_references: resolveReferences}});
        closeDialog();
    }, [closeDialog, createTask, pendingVariables]);
    const dialog = pendingVariables ? (
        <MythicDialog fullWidth={true} maxWidth="md" open={true}
                      onClose={cancelSubmit}
                      innerDialog={<TaskReferenceConfirmationDialog
                          variables={pendingVariables}
                          references={pendingReferences}
                          taskReferenceContext={taskReferenceContext}
                          loadingCredentials={credentialsLoading}
                          onClose={cancelSubmit}
                          onSubmit={confirmSubmit}
                      />}
        />
    ) : null;
    return {submitTask, dialog};
}

export function TaskReferenceDisplay({text}) {
    const references = React.useMemo(() =>
        parseTaskParameterReferences(text),
    [text]);
    const {context: taskReferenceContext} = useTaskReferenceLookupContext(references);

    if(references.length === 0){
        return <>{text}</>;
    }

    return <span className="mythic-reference-display">{renderTaskReferenceText(text, references, taskReferenceContext)}</span>;
}

function TaskReferenceInlinePreview({text, taskReferenceContext}) {
    const previewReferences = parseTaskParameterReferences(text);
    if(previewReferences.length === 0){
        return <>{text}</>;
    }
    return <>{renderTaskReferenceText(text, previewReferences, taskReferenceContext || emptyTaskReferenceContext())}</>;
}

const renderTaskReferenceText = (text, references, context) => {
    const parts = [];
    let lastIndex = 0;
    references.forEach((reference, index) => {
        if(reference.index > lastIndex){
            parts.push(<span key={`text-${index}`}>{String(text || "").slice(lastIndex, reference.index)}</span>);
        }
        parts.push(<TaskReferenceToken key={`reference-${index}`} reference={reference} context={context} />);
        lastIndex = reference.index + (reference.sourceLength ?? reference.raw.length);
    });
    if(lastIndex < String(text || "").length){
        parts.push(<span key="text-tail">{String(text || "").slice(lastIndex)}</span>);
    }
    return parts;
}

const formatTaskReferencePreviewParams = (params) => {
    try{
        return JSON.stringify(JSON.parse(params), null, 2);
    }catch(error){
        return params || "";
    }
}

const getTaskReferenceReviewLabel = (reference) => {
    const provider = taskReferenceProviderForReference(reference);
    return provider ? provider.getReviewLabel(reference) : reference.keyword;
}

const getTaskReferenceReviewValue = (reference, context) => {
    const provider = taskReferenceProviderForReference(reference);
    return provider ? provider.getReviewValue(reference, context) : "Unsupported reference";
}

function TaskReferenceConfirmationDialog({variables, references, taskReferenceContext, loadingCredentials, onClose, onSubmit}) {
    const referenceContext = taskReferenceContext || emptyTaskReferenceContext();
    const previewParams = formatTaskReferencePreviewParams(variables?.params || "");
    const unavailableReferences = getUnavailableCredentialReferences(references, referenceContext.credentialsByID);
    const resolveDisabled = loadingCredentials || unavailableReferences.length > 0;
    const showUnavailableMessage = !loadingCredentials && unavailableReferences.length > 0;
    return (
        <>
            <DialogTitle>Review Task References</DialogTitle>
            <DialogContent dividers>
                <Box className="mythic-tasking-reference-review-context flex flex-column gap-3 min-w-0">
                    <Typography component="div" className="mythic-tasking-reference-review-command text-muted text-xs font-800">
                        {variables?.command || "Task"} parameters
                    </Typography>
                    <Box component="pre" className="mythic-tasking-reference-review-preview text-xs leading-145 overflow-auto rounded bg-surface-hover border font-mono whitespace-pre-wrap">
                        <TaskReferenceInlinePreview text={previewParams} taskReferenceContext={referenceContext} />
                    </Box>
                </Box>
                <Box className="mythic-tasking-reference-review-list flex flex-column gap-4">
                    {references.map((reference, index) => {
                        const resolvedValue = loadingCredentials && isCredentialReference(reference) && !referenceContext.credentialsByID[Number(reference.selector)] ?
                            "Loading" :
                            getTaskReferenceReviewValue(reference, referenceContext);
                        return (
                            <Box key={`${reference.raw}-${index}`} className="mythic-tasking-reference-review-row p-4 items-stretch flex flex-column gap-3 min-w-0 rounded border">
                                <Box className="mythic-tasking-reference-review-row-header items-center flex gap-4 justify-between min-w-0">
                                    <TaskReferenceToken reference={reference} context={referenceContext} />
                                    <Box className="mythic-tasking-reference-review-row-meta flex flex-column gap-1 min-w-0">
                                        <Typography component="span" className="mythic-tasking-reference-review-label text-muted text-xs font-800">
                                            {getTaskReferenceReviewLabel(reference)}
                                        </Typography>
                                        <Typography component="span" className="mythic-tasking-reference-review-raw text-xs min-w-0 wrap-anywhere text-muted font-mono text-right">
                                            {reference.raw}
                                        </Typography>
                                    </Box>
                                </Box>
                                <Typography component="span" className="mythic-tasking-reference-review-value text-xs leading-135 min-w-0 overflow-hidden wrap-anywhere text-muted font-mono whitespace-pre-wrap" title={resolvedValue}>
                                    {resolvedValue}
                                </Typography>
                            </Box>
                        )
                    })}
                </Box>
                {showUnavailableMessage &&
                    <Typography component="div" color="error" className="mythic-tasking-reference-review-raw text-xs min-w-0 wrap-anywhere text-muted font-mono text-right">
                        One or more credential references are unavailable or deleted.
                    </Typography>
                }
            </DialogContent>
            <DialogActions>
                <MythicActionButton onClick={onClose}>Cancel</MythicActionButton>
                <MythicActionButton variant="outlined" onClick={() => onSubmit(false)}>Send Literal</MythicActionButton>
                <MythicActionButton colorMode="always" tone="success" variant="contained" disabled={resolveDisabled} onClick={() => onSubmit(true)}>Resolve References</MythicActionButton>
            </DialogActions>
        </>
    )
}

export function TaskReferenceToken({reference, context}) {
    const provider = taskReferenceProviderForReference(reference);
    if(provider){
        return provider.renderToken(reference, context || {credentialsByID: {}});
    }
    return <span className="mythic-reference-token text-xs font-700 leading-140 items-center inline-flex mythic-reference-token-warning max-w-full min-w-0 wrap-anywhere rounded cursor-pointer mythic-tone-secondary bg-tone-1 border border-tone-2 mythic-tone-warning border-tone-3 font-mono">{reference.raw}</span>;
}
