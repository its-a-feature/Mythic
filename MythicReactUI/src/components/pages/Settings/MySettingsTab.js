import React from 'react';
import Avatar from '@mui/material/Avatar';
import Container from '@mui/material/Container';
import Switch from '@mui/material/Switch';
import Typography from '@mui/material/Typography';
import {gql, useMutation} from '@apollo/client';
import {meState} from '../../../cache';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicChip} from '../../MythicComponents/MythicChip';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {MythicDialogSection, MythicFormActionRow} from '../../MythicComponents/MythicDialogLayout';
import {snackActions} from '../../utilities/Snackbar';
import {SettingsOperatorEditDialog} from './SettingsOperatorDialog';
import {SettingsOperatorUIConfigDialog} from './SettingsOperatorUIConfigDialog';
import {SettingsOperatorExperimentalUIConfigDialog} from './SettingsOperatorExperimentalUIConfigDialog';
import {SettingsOperatorAliasesDialog} from './SettingsOperatorAliasesDialog';
import {SettingsOperatorSecretsConfigDialog} from './SettingsOperatorSecretsConfigDialog';
import {SettingsOperatorAPITokensDialog} from './SettingsOperatorAPITokensDialog';

const UPDATE_UTC = gql`
    mutation SettingsUpdateOperatorViewUTCTime($id: Int!, $view_utc_time: Boolean!) {
        update_operator_by_pk(pk_columns: {id: $id}, _set: {view_utc_time: $view_utc_time}) {
            id
            view_utc_time
        }
    }
`;

const preferenceRows = [
    {label: 'UI preferences', action: 'Configure', dialog: SettingsOperatorUIConfigDialog, width: 'md'},
    {label: 'Operator aliases', action: 'Manage', dialog: SettingsOperatorAliasesDialog, width: 'lg'},
    {label: 'Experimental UI settings', action: 'Configure', dialog: SettingsOperatorExperimentalUIConfigDialog, width: 'md'},
];

const credentialRows = [
    {label: 'API tokens', action: 'Manage', dialog: SettingsOperatorAPITokensDialog, width: 'xl'},
    {label: 'Secrets', action: 'Manage', dialog: SettingsOperatorSecretsConfigDialog, width: 'xl'},
];

export function MySettingsTab({me, account, refreshAccount}) {
    const [activeDialog, setActiveDialog] = React.useState(null);
    const [updateUTC, {loading: savingUTC}] = useMutation(UPDATE_UTC, {
        context: {suppressErrorSnackbar: true},
    });
    const closeDialog = () => setActiveDialog(null);
    const isBot = account.account_type === 'bot';
    const DialogContent = activeDialog?.dialog;

    const changeUTC = async (_, checked) => {
        try {
            const {data} = await updateUTC({variables: {id: account.id, view_utc_time: checked}});
            const updatedAccount = data?.update_operator_by_pk;
            if (!updatedAccount) {
                throw new Error('Unable to update your timestamp preference');
            }
            const session = meState();
            if (session.user?.user_id === account.id) {
                const user = {...session.user, view_utc_time: updatedAccount.view_utc_time};
                meState({...session, user});
                localStorage.setItem('user', JSON.stringify(user));
            }
            snackActions.success('Timestamp preference updated');
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    const renderAction = (row) => (
        <MythicFormActionRow key={row.label} label={row.label} control={
            <MythicActionButton aria-label={`${row.action} ${row.label}`} onClick={() => setActiveDialog(row)}>
                {row.action}
            </MythicActionButton>
        } />
    );

    return (
        <Container maxWidth="md" disableGutters className="flex flex-column gap-6 p-8">
            <div className="items-center flex gap-6 min-w-0">
                <Avatar aria-hidden="true">{account.username.slice(0, 2).toUpperCase()}</Avatar>
                <div className="min-w-0">
                    <div className="items-center flex flex-wrap gap-4">
                        <Typography component="h2" variant="h6" className="wrap-anywhere">{account.username}</Typography>
                        <MythicChip compact label="You" tone="info" />
                    </div>
                    {account.email && <Typography color="textSecondary" className="wrap-anywhere">{account.email}</Typography>}
                </div>
            </div>
            <MythicDialogSection title="Profile & preferences">
                <MythicFormActionRow label="Account details" control={
                    <MythicActionButton onClick={() => setActiveDialog({dialog: SettingsOperatorEditDialog, width: 'md'})}>
                        Edit account
                    </MythicActionButton>
                } />
                <MythicFormActionRow
                    label="Use UTC timestamps"
                    description="Show times in UTC across Mythic."
                    control={
                        <Switch checked={account.view_utc_time} disabled={savingUTC} onChange={changeUTC}
                                color="info" inputProps={{'aria-label': 'Use UTC timestamps'}} />
                    }
                />
                {!isBot && preferenceRows.map(renderAction)}
            </MythicDialogSection>
            <MythicDialogSection title="Credentials">
                {credentialRows.map(renderAction)}
            </MythicDialogSection>
            {DialogContent && (
                <MythicDialog open maxWidth={activeDialog.width} onClose={closeDialog} innerDialog={
                    <DialogContent id={account.id} operator={account} me={me} userIsAdmin={account.admin}
                                   onClose={closeDialog} onSaved={refreshAccount} />
                } />
            )}
        </Container>
    );
}
