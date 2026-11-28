import React from 'react';
import {useMutation} from '@apollo/client';
import {Table, TableBody, TableContainer, TableHead, TableRow, Typography} from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import {meState} from '../../../cache';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicChip} from '../../MythicComponents/MythicChip';
import {MythicConfirmDialog} from '../../MythicComponents/MythicConfirmDialog';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {MythicDialogSection} from '../../MythicComponents/MythicDialogLayout';
import {MythicStatusChip} from '../../MythicComponents/MythicStatusChip';
import MythicTableCell from '../../MythicComponents/MythicTableCell';
import {snackActions} from '../../utilities/Snackbar';
import {SET_OPERATION_DELETED, UPDATE_OPERATION, syncCurrentOperationSummary} from './OperationMutations';
import {OperationTableRowNotificationsDialog} from './OperationTableRowNotificationsDialog';
import {OperationTableRowUpdateOperatorsDialog} from './OperationTableRowUpdateOperatorsDialog';
import {useTheme} from "@mui/material/styles";
import SmartToyTwoToneIcon from "@mui/icons-material/SmartToyTwoTone";

export function OperationStatus({operation}) {
    return <MythicStatusChip compact className="flex-none"
                             status={operation.deleted ? 'deleted' : operation.complete ? 'completed' : 'active'} />;
}

const roleLabels = {lead: 'Lead', operator: 'Operator', spectator: 'Spectator'};

export function OperationDetailsPanel({operation, me, onSaved, makeCurrent, switching, titleId, onClose}) {
    const theme = useTheme();
    const [dialog, setDialog] = React.useState(null);
    const [updateOperation] = useMutation(UPDATE_OPERATION, {context: {suppressErrorSnackbar: true}});
    const [setDeleted, {loading: savingStatus}] = useMutation(SET_OPERATION_DELETED, {context: {suppressErrorSnackbar: true}});
    const isCurrent = operation.id === me.user.current_operation_id;
    const canManage = me.user.admin || operation.admin?.id === me.user.user_id;
    const canEdit = canManage && isCurrent;
    const members = (operation.operatoroperations ?? [])
        .filter(({operator}) => operator)
        .sort((a, b) => a.operator.username.localeCompare(b.operator.username));
    const dismissDialog = () => setDialog(null);

    const saveSettings = async (variables) => {
        try {
            const {data} = await updateOperation({variables});
            const result = data?.updateOperation;
            if (result?.status !== 'success') throw new Error(result?.error || 'Unable to update the operation.');
            const session = meState().user;
            if (session?.user_id === me.user.user_id && session.current_operation_id === operation.id) {
                syncCurrentOperationSummary(result);
            }
            snackActions.success('Operation updated');
            await onSaved();
            return true;
        } catch (error) {
            snackActions.error(error.message);
            return false;
        }
    };

    const toggleDeleted = async () => {
        if (savingStatus) return;
        try {
            const {data} = await setDeleted({variables: {operation_id: operation.id, deleted: !operation.deleted}});
            if (data?.updateOperation?.status !== 'success') {
                throw new Error(data?.updateOperation?.error || 'Unable to update the operation status.');
            }
            dismissDialog();
            snackActions.success(operation.deleted ? 'Operation restored' : 'Operation deleted');
            await onSaved();
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    return (
        <div className="flex flex-column gap-6 p-8 min-w-0">
            <div className="items-center flex flex-wrap gap-4 justify-between">
                <div className="items-center flex flex-wrap gap-3 min-w-0">
                    <Typography id={titleId} component="h2" variant="h6" className="wrap-anywhere">{operation.name}</Typography>
                    <OperationStatus operation={operation} />
                    {isCurrent && <MythicChip label="Current" tone="info" compact />}
                </div>
                <div className="items-center flex flex-wrap gap-4">
                    {!isCurrent && (
                        <MythicActionButton tone="primary" disabled={switching} onClick={() => makeCurrent(operation.id)}>
                            Make current
                        </MythicActionButton>
                    )}
                    {onClose && <MythicActionButton iconOnly autoFocus aria-label="Close operation details" icon={<CloseIcon />} onClick={onClose} />}
                </div>
            </div>
            {canManage && !isCurrent && (
                <Typography color="textSecondary" variant="body2">Make this operation current to edit it.</Typography>
            )}
            <MythicDialogSection title="Overview" actions={canEdit && (
                <MythicActionButton disabled={switching} onClick={() => setDialog('settings')}>Edit operation settings</MythicActionButton>
            )}>
                <div className="flex flex-wrap gap-4 justify-between">
                    <Typography variant="body2" color="textSecondary">Operation lead</Typography>
                    <Typography variant="body2" className="wrap-anywhere">{operation.admin?.username ?? 'No visible lead'}</Typography>
                </div>
                {operation.banner_text !== "" && (
                    <Typography style={{
                        backgroundColor: operation.banner_color,
                        width: "100%",
                        textAlign: "center",
                        fontWeight: "600",
                        color: "white",
                        borderBottom: `1px solid ${theme.borderColor}`,
                        lineHeight: "24px",
                    }}>
                        {operation.banner_text}
                    </Typography>
                )}
            </MythicDialogSection>
            <MythicDialogSection title="Assigned operators" actions={canEdit && (
                <MythicActionButton disabled={switching} onClick={() => setDialog('assignments')}>Edit assignments</MythicActionButton>
            )}>
                {members.length ? (
                    <TableContainer className="rounded bg-surface border-subtle">
                        <Table size="small" aria-label="Assigned operators">
                            <TableHead>
                                <TableRow>
                                    <MythicTableCell scope="col">Operator</MythicTableCell>
                                    <MythicTableCell scope="col">Role</MythicTableCell>
                                </TableRow>
                            </TableHead>
                            <TableBody>
                                {members.map(({id, operator, view_mode}) => (
                                    <TableRow key={id}>
                                        <MythicTableCell className="wrap-anywhere">
                                            <div className={"flex align-items gap-3"}>
                                                {operator.account_type === 'bot' && <SmartToyTwoToneIcon />}
                                                {operator.username}
                                                {operator.deleted && <MythicChip color={"error"} label={"deleted"}/>}
                                                {!operator.active && <MythicChip color={"warning"} label={"deactivated"}/>}
                                            </div>

                                        </MythicTableCell>
                                        <MythicTableCell>{roleLabels[view_mode] ?? view_mode}</MythicTableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </TableContainer>
                ) : <Typography color="textSecondary" variant="body2">No visible assignments</Typography>}
            </MythicDialogSection>
            {canEdit && (
                <div className="flex justify-start">
                    <MythicActionButton tone={operation.deleted ? 'success' : 'error'} colorMode="always" disabled={switching}
                                        onClick={() => setDialog('status')}>
                        {operation.deleted ? 'Restore operation' : 'Delete operation'}
                    </MythicActionButton>
                </div>
            )}
            {canEdit && dialog === 'status' && (
                <MythicConfirmDialog open title={operation.deleted ? 'Restore operation?' : 'Delete operation?'}
                                     dialogText={operation.name} acceptText={operation.deleted ? 'Restore' : 'Delete'}
                                     acceptColor={operation.deleted ? 'success' : 'error'} acceptDisabled={savingStatus}
                                     dontCloseOnSubmit onSubmit={toggleDeleted} onClose={dismissDialog} />
            )}
            {canEdit && dialog === 'settings' && (
                <MythicDialog open maxWidth="lg" onClose={dismissDialog} innerDialog={
                    <OperationTableRowNotificationsDialog id={operation.id} onClose={dismissDialog} onUpdateOperation={saveSettings} />
                } />
            )}
            {canEdit && dialog === 'assignments' && (
                <MythicDialog open maxWidth="lg" onClose={dismissDialog} innerDialog={
                    <OperationTableRowUpdateOperatorsDialog id={operation.id} onClose={dismissDialog} onSaved={onSaved} />
                } />
            )}
        </div>
    );
}
