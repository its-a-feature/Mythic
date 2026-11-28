import React from 'react';
import {gql, useMutation, useQuery, useReactiveVar} from '@apollo/client';
import {Alert, DialogContent, DialogTitle, Popover, Typography, useMediaQuery} from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import {meState} from '../../../cache';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicConfirmDialog} from '../../MythicComponents/MythicConfirmDialog';
import {MythicDialog} from '../../MythicComponents/MythicDialogBase';
import {MythicDialogBody, MythicDialogButton, MythicDialogFooter} from '../../MythicComponents/MythicDialogLayout';
import {MythicErrorState, MythicLoadingState} from '../../MythicComponents/MythicStateDisplay';
import {snackActions} from '../../utilities/Snackbar';
import {SWITCH_OPERATION} from './OperationMutations';
import {getPendingAssignments, getPendingLead, getSavedAssignments, saveAssignmentDraft} from './OperatorAssignmentDraft';
import {OperatorAssignmentPicker} from './OperatorAssignmentPicker';
import {OperatorAssignmentReview} from './OperatorAssignmentReview';
import {OperatorAssignmentRoster} from './OperatorAssignmentRoster';

const GET_ASSIGNMENTS = gql`
query GetOperation($operation_id: Int!) {
    operation_by_pk(id: $operation_id) {
        id
        name
        admin { id username }
        operatoroperations {
            operator_id
            view_mode
            operator { id username account_type active deleted current_operation_id }
            disabledcommandsprofile { id name }
        }
    }
    operator(where: {active: {_eq: true}, deleted: {_eq: false}}, order_by: {username: asc}) {
        id
        username
        account_type
        active
        deleted
        current_operation_id
    }
    disabledcommandsprofile(where: {operation_id: {_eq: $operation_id}}, distinct_on: name, order_by: [{name: asc}, {id: asc}]) {
        id
        name
    }
}
`;

const UPDATE_LEAD = gql`
mutation updateLeadMutation($operation_id: Int!, $admin_id: Int!) {
    updateOperation(operation_id: $operation_id, admin_id: $admin_id) { status error }
}
`;

const UPDATE_ASSIGNMENTS = gql`
mutation updateOperatorViewMode($operation_id: Int!, $spectators: [Int], $operators: [Int], $add_users: [Int], $remove_users: [Int], $disabledCommands: [disabledCommand]) {
    updateOperatorOperation(operation_id: $operation_id, add_users: $add_users, remove_users: $remove_users, view_mode_operators: $operators, view_mode_spectators: $spectators, disabled_command_map: $disabledCommands) { status error }
}
`;

const mutationOptions = {context: {suppressErrorSnackbar: true}};
const activeAccount = ({active, deleted}) => active && !deleted;

export function OperationTableRowUpdateOperatorsDialog({id, onClose, onSaved}) {
    const {user} = useReactiveVar(meState);
    const narrow = useMediaQuery((theme) => theme.breakpoints.down('sm'));
    const titleId = React.useId();
    const pickerTitleId = React.useId();
    const addButton = React.useRef(null);
    const reviewButton = React.useRef(null);
    const reviewTitle = React.useRef(null);
    const restoreFocus = React.useRef(null);
    const writing = React.useRef(false);
    const [view, setView] = React.useState('roster');
    const [draft, setDraft] = React.useState(() => ({edits: new Map(), leadId: null}));
    const [busy, setBusy] = React.useState(false);
    const [saveError, setSaveError] = React.useState('');
    const [currentTarget, setCurrentTarget] = React.useState(null);
    const {data, previousData, loading, error, refetch} = useQuery(GET_ASSIGNMENTS, {
        variables: {operation_id: id}, fetchPolicy: 'no-cache', notifyOnNetworkStatusChange: true,
        ...mutationOptions,
    });
    const [updateLead] = useMutation(UPDATE_LEAD, mutationOptions);
    const [updateAssignments] = useMutation(UPDATE_ASSIGNMENTS, mutationOptions);
    const [setCurrentOperation] = useMutation(SWITCH_OPERATION, mutationOptions);

    const result = data ?? previousData;
    const operation = result?.operation_by_pk;
    const globalAdmin = Boolean(user?.admin);
    const leadId = operation?.admin?.id;
    const canEdit = Boolean(operation && user?.current_operation_id === id && (globalAdmin || leadId === user?.user_id));
    const saved = getSavedAssignments(operation);
    const pending = getPendingAssignments(draft.edits, saved);
    const pendingLead = getPendingLead(draft.leadId, operation, saved);
    const pendingCount = pending.size + Number(pendingLead !== null);
    const effectiveLead = pendingLead ?? leadId;
    const blockLists = result?.disabledcommandsprofile ?? [];
    const blockListNames = new Map(blockLists.map(({id, name}) => [id, name]));
    const accounts = new Map((result?.operator ?? []).map((operator) => [operator.id, operator]));
    for (const {operator, disabledcommandsprofile} of operation?.operatoroperations ?? []) {
        if (operator) accounts.set(operator.id, operator);
        if (disabledcommandsprofile) blockListNames.set(disabledcommandsprofile.id, disabledcommandsprofile.name);
    }
    const available = (result?.operator ?? []).filter((operator) => activeAccount(operator)
        && ['user', 'bot'].includes(operator.account_type) && !saved.has(operator.id) && !pending.has(operator.id));
    const assignments = Array.from(accounts.values()).flatMap((operator) => {
        const original = saved.get(operator.id);
        const edit = pending.get(operator.id);
        if (edit?.remove || (!original && !edit?.add)) return [];
        const editable = canEdit && activeAccount(operator);
        const isLead = operator.id === effectiveLead;
        const outgoingLead = operator.id === leadId && !isLead;
        const savedRole = original?.role === 'lead' ? 'operator' : original?.role;
        const blockListId = edit?.blockListId ?? original?.blockListId ?? 0;
        return [{
            operator, editable, blockListId, blockListName: blockListNames.get(blockListId),
            role: isLead ? 'lead' : edit?.role ?? savedRole ?? 'operator',
            roleEditable: editable && !isLead && (!outgoingLead || globalAdmin),
            removable: editable && !isLead && (!outgoingLead || globalAdmin),
            transferable: editable && !isLead && operator.account_type === 'user',
            canSetCurrent: editable && globalAdmin && original && operator.id !== user.user_id
                && operator.account_type === 'user' && operator.current_operation_id !== id,
            change: edit?.add ? 'Added' : (edit || (pendingLead !== null && (isLead || outgoingLead))) ? 'Changed' : null,
        }];
    }).sort((a, b) => a.operator.username.localeCompare(b.operator.username));

    React.useLayoutEffect(() => {
        if (view === 'review') reviewTitle.current?.focus();
        if (view === 'roster' && restoreFocus.current) {
            restoreFocus.current.current?.focus();
            restoreFocus.current = null;
        }
    }, [view]);

    const openView = (nextView, trigger) => {
        restoreFocus.current = trigger;
        setView(nextView);
    };
    const closeView = () => setView('roster');
    const closeDialog = () => {
        if (writing.current) return;
        if (view !== 'roster') closeView();
        else onClose();
    };

    const editMember = (operatorId, edit) => {
        setDraft((previous) => {
            const edits = new Map(previous.edits);
            edits.set(operatorId, {...edits.get(operatorId), ...edit});
            return {...previous, edits: getPendingAssignments(edits, saved)};
        });
    };
    const addMembers = (operators) => {
        setDraft((previous) => {
            const edits = new Map(previous.edits);
            for (const {id} of operators) edits.set(id, {add: true, role: 'operator', blockListId: 0});
            return {...previous, edits};
        });
        closeView();
    };
    const undoMember = (operatorId) => {
        setDraft((previous) => {
            const edits = new Map(previous.edits);
            edits.delete(operatorId);
            if (previous.leadId === operatorId && !saved.has(operatorId)) {
                edits.delete(leadId);
                return {edits, leadId: null};
            }
            return {...previous, edits};
        });
    };
    const transferLead = (operator) => {
        setDraft((previous) => {
            const edits = new Map(previous.edits);
            const targetEdit = edits.get(operator.id);
            if (targetEdit) {
                const {role, ...otherEdits} = targetEdit;
                edits.set(operator.id, otherEdits);
            }
            if (operator.id === leadId) {
                const outgoingEdit = edits.get(leadId);
                if (outgoingEdit) edits.set(leadId, {blockListId: outgoingEdit.blockListId});
            }
            return {edits: getPendingAssignments(edits, saved), leadId: operator.id === leadId ? null : operator.id};
        });
    };
    const undoLead = () => transferLead({id: leadId});

    const refreshAssignments = async () => {
        const response = await refetch();
        if (!response.data?.operation_by_pk) throw new Error('Unable to reload the operation assignments.');
        return response.data.operation_by_pk;
    };
    const refreshParent = async () => {
        try {
            await onSaved?.();
        } catch {
            snackActions.warning('Unable to refresh the operation summary.');
        }
    };
    const save = async () => {
        if (writing.current || !canEdit || !pendingCount) return;
        writing.current = true;
        setBusy(true);
        setSaveError('');
        const {attemptedWrite, error, remaining} = await saveAssignmentDraft({
            draft, operationId: id, globalAdmin, userId: user.user_id, reload: refreshAssignments,
            saveLead: async (admin_id) => {
                const {data} = await updateLead({variables: {operation_id: id, admin_id}});
                if (data?.updateOperation?.status !== 'success') {
                    throw new Error(data?.updateOperation?.error || 'Unable to transfer the operation lead.');
                }
            },
            saveMembers: async (variables) => {
                const {data} = await updateAssignments({variables});
                if (data?.updateOperatorOperation?.status !== 'success') {
                    throw new Error(data?.updateOperatorOperation?.error || 'Unable to update operator assignments.');
                }
            },
        });
        if (remaining) setDraft(remaining);
        if (remaining && !remaining.edits.size && remaining.leadId === null) {
            snackActions.success('Operator assignments updated');
            onClose();
        } else {
            setSaveError(error || 'Some changes are still pending. Review them and save again.');
        }
        if (attemptedWrite) await refreshParent();
        writing.current = false;
        setBusy(false);
    };

    const changeCurrent = async () => {
        if (!currentTarget || writing.current) return;
        writing.current = true;
        setBusy(true);
        try {
            const {data} = await setCurrentOperation({variables: {operator_id: currentTarget.id, operation_id: id}});
            if (data?.updateCurrentOperation?.status !== 'success') {
                throw new Error(data?.updateCurrentOperation?.error || 'Unable to set the current operation.');
            }
            setCurrentTarget(null);
            snackActions.success(`Current operation updated for ${currentTarget.username}`);
            await refreshAssignments();
            await refreshParent();
        } catch (cause) {
            snackActions.error(cause.message);
        } finally {
            writing.current = false;
            setBusy(false);
        }
    };

    const inPicker = narrow && view === 'picker';
    const inReview = view === 'review';
    const picker = <OperatorAssignmentPicker operators={available} onAdd={addMembers} onClose={closeView} />;
    return (
        <>
            <MythicDialog open fullScreen={narrow} maxWidth="lg" aria-labelledby={titleId} onClose={closeDialog} innerDialog={
                <>
                    <DialogTitle id={titleId} ref={reviewTitle} tabIndex={inReview ? -1 : undefined}
                                 className="flex gap-4 justify-between items-start">
                        <span className="flex flex-column min-w-0">
                            {inPicker ? 'Add operators' : inReview ? 'Review changes' : 'Modify operator assignments'}
                            {operation && <Typography component="span" className="text-sm text-muted">{operation.name}</Typography>}
                        </span>
                        <MythicActionButton iconOnly icon={<CloseIcon />} aria-label={view === 'roster' ? 'Close assignment dialog' : 'Back to roster'}
                                            disabled={busy} onClick={closeDialog} />
                    </DialogTitle>
                    <DialogContent dividers sx={{display: inPicker ? 'none' : undefined}}>
                        <MythicDialogBody compact>
                            {saveError && <Alert severity="error">{saveError}</Alert>}
                            {!operation ? (
                                loading ? <MythicLoadingState title="Loading operator assignments" /> : (
                                    <MythicErrorState title={error ? 'Unable to load operator assignments' : 'Operation unavailable'}
                                                      actionLabel="Retry" onAction={() => refetch().catch(() => {})} />
                                )
                            ) : (
                                <>
                                    <div hidden={inReview}>
                                        <div className="flex flex-column gap-4">
                                            <OperatorAssignmentRoster assignments={assignments} blockLists={blockLists}
                                                canEdit={canEdit} busy={busy} addButtonRef={addButton}
                                                onOpenPicker={() => openView('picker', addButton)} onEdit={editMember}
                                                onRemove={({id}) => saved.has(id) ? editMember(id, {remove: true}) : undoMember(id)}
                                                onTransfer={transferLead} onSetCurrent={setCurrentTarget} />
                                        </div>
                                    </div>
                                    {inReview && (
                                        <OperatorAssignmentReview edits={pending} leadId={pendingLead} currentLead={operation.admin}
                                            accounts={accounts} saved={saved} blockListNames={blockListNames} busy={busy}
                                            undoMember={undoMember} undoLead={undoLead} />
                                    )}
                                </>
                            )}
                        </MythicDialogBody>
                    </DialogContent>
                    {inPicker ? picker : (
                        <MythicDialogFooter disableSpacing className="flex-wrap gap-4 justify-between">
                            {operation && (
                                <div className="flex items-center flex-wrap gap-4">
                                    <Typography className="text-sm text-muted" aria-live="polite">
                                        {pendingCount} pending {pendingCount === 1 ? 'change' : 'changes'}
                                    </Typography>
                                    {inReview ? (
                                        <MythicActionButton disabled={busy} variant="text" onClick={closeView}>Back to roster</MythicActionButton>
                                    ) : (
                                        <MythicActionButton ref={reviewButton} disabled={busy} variant="text" tone="primary"
                                                            onClick={() => openView('review', reviewButton)}>Review changes</MythicActionButton>
                                    )}
                                </div>
                            )}
                            <div className="flex items-center flex-wrap gap-4">
                                <MythicDialogButton disabled={busy} onClick={onClose}>Cancel</MythicDialogButton>
                                <MythicDialogButton intent="primary" disabled={busy || !canEdit || !pendingCount} onClick={save}>
                                    {busy && !currentTarget ? 'Saving…' : 'Save changes'}
                                </MythicDialogButton>
                            </div>
                        </MythicDialogFooter>
                    )}
                    {!narrow && view === 'picker' && (
                        <Popover open anchorEl={addButton.current} onClose={closeView} disableRestoreFocus
                                 anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                                 transformOrigin={{vertical: 'top', horizontal: 'right'}}
                                 slotProps={{paper: {role: 'dialog', 'aria-labelledby': pickerTitleId, className: 'border-subtle'}}}>
                            <DialogTitle id={pickerTitleId}>Add operators</DialogTitle>
                            {picker}
                        </Popover>
                    )}
                </>
            } />
            {currentTarget && (
                <MythicConfirmDialog open title="Set as current operation?"
                    dialogText={`Set ${operation.name} as the current operation for ${currentTarget.username}?`}
                    acceptText="Set as current" acceptColor="info" acceptDisabled={busy} dontCloseOnSubmit
                    onClose={() => { if (!writing.current) setCurrentTarget(null); }} onSubmit={changeCurrent} />
            )}
        </>
    );
}
