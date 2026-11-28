import React from 'react';
import {gql, useMutation} from '@apollo/client';
import {Avatar, Box, Drawer, Switch, Typography} from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {MythicDialogSection, MythicFormActionRow} from '../../MythicComponents/MythicDialogLayout';
import {MythicChip} from '../../MythicComponents/MythicChip';
import {snackActions} from '../../utilities/Snackbar';
import {toLocalTime} from '../../utilities/Time';
import {SettingsOperatorEditDialog} from './SettingsOperatorDialog';
import {SettingsOperatorDeleteDialog} from './SettingsOperatorDeleteDialog';
import {SettingsOperatorAPITokensDialog} from './SettingsOperatorAPITokensDialog';
import {SettingsOperatorSecretsConfigDialog} from './SettingsOperatorSecretsConfigDialog';
import {MythicStatusChip} from '../../MythicComponents/MythicStatusChip';

const UPDATE_STATUS = gql`
    mutation SettingsUpdateOperatorStatus($id: Int!, $active: Boolean, $admin: Boolean, $deleted: Boolean) {
        updateOperatorStatus(operator_id: $id, active: $active, admin: $admin, deleted: $deleted) {
            status
            error
        }
    }
`;

export function SettingsOperatorDetails({operator, me, userIsAdmin, refreshOperators, onClose}) {
    const titleId = React.useId();
    const [dialog, setDialog] = React.useState(null);
    const [saving, setSaving] = React.useState(false);
    const [updateStatus] = useMutation(UPDATE_STATUS, {context: {suppressErrorSnackbar: true}});
    const isMe = operator.id === me.user.user_id;
    const isBot = operator.account_type === 'bot';
    const canManage = userIsAdmin && !isMe;
    const canManageBot = canManage && isBot;
    const closeDialog = () => setDialog(null);

    const changeStatus = async (changes, successMessage) => {
        setSaving(true);
        try {
            const {data} = await updateStatus({variables: {id: operator.id, ...changes}});
            const result = data?.updateOperatorStatus;
            if (result?.status !== 'success') {
                throw new Error(result?.error || 'Unable to update the account.');
            }
            closeDialog();
            snackActions.success(successMessage);
            await refreshOperators().catch(() => snackActions.warning('Unable to refresh the operator directory.'));
        } catch (error) {
            snackActions.error(error.message);
        } finally {
            setSaving(false);
        }
    };

    const details = [
        ['Account type', isBot ? 'Bot' : 'Human'],
        ['Server role', operator.admin ? 'Global admin' : 'Operator'],
        ['Last login', operator.last_login ? toLocalTime(operator.last_login, me.user.view_utc_time) : 'Never'],
        ['Created', toLocalTime(operator.creation_time, me.user.view_utc_time)],
        ['Current operation', operator.operation?.name ?? 'None'],
    ];

    return (
        <Drawer open anchor="right" onClose={onClose} ModalProps={{disableRestoreFocus: true}}
                slotProps={{paper: {
                    role: 'dialog',
                    'aria-modal': true,
                    'aria-labelledby': titleId,
                    sx: (theme) => ({width: '100%', maxWidth: theme.breakpoints.values.sm}),
                }}}>
            <div className="flex flex-column gap-6 p-8">
                <div className="items-start flex gap-6 justify-between">
                    <div className="items-start flex gap-6 min-w-0">
                        <Avatar aria-hidden="true">{operator.username.slice(0, 2).toUpperCase()}</Avatar>
                        <div className="flex flex-column gap-3 min-w-0">
                            <Typography id={titleId} component="h2" variant="h6" className="wrap-anywhere">{operator.username}</Typography>
                            {operator.email && <Typography color="textSecondary" className="wrap-anywhere">{operator.email}</Typography>}
                            <div className="items-center flex flex-wrap gap-3">
                                <SettingsOperatorStatus operator={operator} />
                                {isMe && <MythicChip compact tone="info" label="You" />}
                            </div>
                        </div>
                    </div>
                    <MythicActionButton iconOnly autoFocus aria-label="Close operator details" icon={<CloseIcon />} onClick={onClose} />
                </div>
                <Box component="dl" className="flex flex-column gap-4" sx={{m: 0}}>
                    {details.map(([label, value]) => (
                        <div key={label} className="flex flex-wrap gap-4 justify-between">
                            <Typography component="dt" color="textSecondary" variant="body2">{label}</Typography>
                            <Typography component="dd" variant="body2" className="wrap-anywhere" sx={{m: 0}}>{value}</Typography>
                        </div>
                    ))}
                </Box>
                {canManage && (
                    <MythicDialogSection title="Account actions">
                        <MythicFormActionRow label="Account details" control={
                            <MythicActionButton disabled={saving} onClick={() => setDialog('edit')}>Edit account</MythicActionButton>
                        } />
                        <MythicFormActionRow label="Active access" control={
                            <Switch checked={operator.active} disabled={saving} color="success"
                                    inputProps={{'aria-label': 'Active access'}}
                                    onChange={(_, checked) => changeStatus({active: checked}, 'Account access updated')} />
                        } />
                        {!isBot && (
                            <MythicFormActionRow label="Global admin" control={
                                <Switch checked={operator.admin} disabled={saving} color="success"
                                        inputProps={{'aria-label': 'Global admin'}}
                                        onChange={(_, checked) => changeStatus({admin: checked}, 'Server role updated')} />
                            } />
                        )}
                        <div className="flex justify-start py-4">
                            <MythicActionButton tone={operator.deleted ? 'success' : 'error'} colorMode="always" disabled={saving} onClick={() => setDialog('delete')}>
                                {operator.deleted ? 'Restore account' : 'Delete account'}
                            </MythicActionButton>
                        </div>
                    </MythicDialogSection>
                )}
                {canManageBot && (
                    <MythicDialogSection title="Credentials">
                        <MythicFormActionRow label="API tokens" control={
                            <MythicActionButton aria-label="Manage API tokens" onClick={() => setDialog('tokens')}>Manage</MythicActionButton>
                        } />
                        <MythicFormActionRow label="Secrets" control={
                            <MythicActionButton aria-label="Manage secrets" onClick={() => setDialog('secrets')}>Manage</MythicActionButton>
                        } />
                    </MythicDialogSection>
                )}
            </div>
            {canManage && dialog === 'edit' && (
                <MythicDialog open maxWidth="md" onClose={closeDialog} innerDialog={
                    <SettingsOperatorEditDialog operator={operator} userIsAdmin onClose={closeDialog} onSaved={refreshOperators} />
                } />
            )}
            {canManage && dialog === 'delete' && (
                <MythicDialog open maxWidth="sm" onClose={closeDialog} innerDialog={
                    <SettingsOperatorDeleteDialog {...operator} saving={saving} onClose={closeDialog}
                                                  onAccept={() => changeStatus({deleted: !operator.deleted}, operator.deleted ? 'Account restored' : 'Account deleted')} />
                } />
            )}
            {canManageBot && dialog === 'tokens' && (
                <MythicDialog open maxWidth="xl" onClose={closeDialog} innerDialog={
                    <SettingsOperatorAPITokensDialog id={operator.id} me={me} onClose={closeDialog} />
                } />
            )}
            {canManageBot && dialog === 'secrets' && (
                <MythicDialog open maxWidth="xl" onClose={closeDialog} innerDialog={
                    <SettingsOperatorSecretsConfigDialog id={operator.id} onClose={closeDialog} />
                } />
            )}
        </Drawer>
    );
}

export function SettingsOperatorStatus({operator}) {
    return <MythicStatusChip compact status={operator.deleted ? 'deleted' : operator.active ? 'active' : 'inactive'} />;
}
