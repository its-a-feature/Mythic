import React from 'react';
import {Box, Typography} from '@mui/material';
import {gql, useMutation} from '@apollo/client';
import {meState} from '../../../cache';
import {snackActions} from '../../utilities/Snackbar';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import MythicTextField from '../../MythicComponents/MythicTextField';
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import {MythicDialog} from "../../MythicComponents/MythicDialog";
import {CreateInviteLinksDialog} from "./InviteLinksDialog";
import {APITokenScopeSelector, normalizeAPITokenScopeSelection} from "../../MythicComponents/APITokenScopeSelector";
import {
    MythicDialogBody,
    MythicDialogButton,
    MythicDialogFooter,
    MythicDialogSection,
    MythicFormField,
    MythicFormGrid,
    MythicFormNote
} from "../../MythicComponents/MythicDialogLayout";


const UPDATE_USERNAME = gql`
    mutation SettingsUsernameOperator($id: Int!, $username: String!) {
        update_operator_by_pk(pk_columns: {id: $id}, _set: {username: $username}) {
            id
            username
        }
    }
`;

const UPDATE_PASSWORD_AND_EMAIL = gql`
    mutation SettingsUpdatePasswordAndEmail($user_id: Int!, $new_password: String, $old_password: String, $email: String) {
        updatePasswordAndEmail(user_id: $user_id, new_password: $new_password, old_password: $old_password, email: $email) {
            status
            error
            email
            operator_id
        }
    }
`;

export function SettingsOperatorEditDialog({operator, userIsAdmin, onClose, onSaved}) {
    const [updateUsername] = useMutation(UPDATE_USERNAME, {context: {suppressErrorSnackbar: true}});
    const [updatePasswordAndEmail] = useMutation(UPDATE_PASSWORD_AND_EMAIL, {context: {suppressErrorSnackbar: true}});

    const save = async (id, username, oldPassword, newPassword, email) => {
        const changed = {};
        try {
            if (username !== operator.username) {
                const {data} = await updateUsername({variables: {id, username}});
                if (!data?.update_operator_by_pk) {
                    throw new Error('Unable to update the username.');
                }
                changed.username = data.update_operator_by_pk.username;
            }
            if (newPassword || email !== (operator.email ?? '')) {
                const {data} = await updatePasswordAndEmail({
                    variables: {user_id: id, old_password: oldPassword, new_password: newPassword, email},
                });
                const result = data?.updatePasswordAndEmail;
                if (result?.status !== 'success') {
                    throw new Error(result?.error || 'Unable to update the password or email.');
                }
                changed.email = result.email;
            }
        } finally {
            if (Object.keys(changed).length > 0) {
                const session = meState();
                if (session.user?.user_id === id) {
                    const user = {...session.user, ...changed};
                    meState({...session, user});
                    localStorage.setItem('user', JSON.stringify(user));
                }
                onSaved().catch(() => snackActions.warning('Unable to refresh the account details.'));
            }
        }
        snackActions.success('Account updated');
        onClose();
    };

    return (
        <SettingsOperatorDialog
            id={operator.id}
            username={operator.username}
            email={operator.email}
            title="Edit account"
            userIsAdmin={userIsAdmin}
            onAccept={save}
            handleClose={onClose}
        />
    );
}

export function SettingsOperatorDialog(props) {
    const [username, setUsername] = React.useState(props.username ?? '');
    const [passwordOld, setPasswordOld] = React.useState('');
    const [passwordNew, setPasswordNew] = React.useState('');
    const [email, setEmail] = React.useState(props.email ?? '');
    const [openInviteLinkDialog, setOpenInviteLinkDialog] = React.useState(false);
    const [saving, setSaving] = React.useState(false);
    const [error, setError] = React.useState('');
    const creating = props.title === 'New Operator';

    const onAccept = async () => {
        if (saving) {
            return;
        }
        setError('');
        if (!username.trim()) {
            setError('Enter a username.');
            return;
        }
        if (creating && passwordOld !== passwordNew) {
            setError('Passwords do not match.');
            return;
        }
        if ((creating || passwordNew) && passwordNew.length < 12) {
            setError('Passwords must be at least 12 characters long.');
            return;
        }
        if (!creating && !props.userIsAdmin && Boolean(passwordOld) !== Boolean(passwordNew)) {
            setError('Enter both the current password and the new password to change your password.');
            return;
        }
        setSaving(true);
        try {
            await props.onAccept(props.id, username.trim(), passwordOld, passwordNew, email);
        } catch (saveError) {
            setError(saveError.message);
        } finally {
            setSaving(false);
        }
    };
    const createInviteLink = () => {
        setOpenInviteLinkDialog(true);
    }
  return (
    <React.Fragment>
        <DialogTitle id="form-dialog-title">
            <Box className="mythic-dialog-title-row items-center flex flex-wrap gap-5 justify-between min-w-0">
                <Box component="span">{props.title}</Box>
                {props.allowInviteLink && <MythicStyledTooltip tooltipStyle={{display: "inline-flex"}}
                                     title={"Generate invite link for somebody to create their own username/password"}>
                    <MythicActionButton className="mythic-dialog-title-action bg-neutral-2 border-subtle text-primary text-xs font-750 rounded" onClick={createInviteLink} size="small" variant="outlined">
                        Generate Invite Link
                    </MythicActionButton>
                </MythicStyledTooltip>}
            </Box>
            {openInviteLinkDialog &&
                <MythicDialog open={openInviteLinkDialog}
                              fullWidth={true}
                              onClose={()=>{setOpenInviteLinkDialog(false);}}
                              innerDialog={<CreateInviteLinksDialog onClose={()=>{setOpenInviteLinkDialog(false);}} create={true}  {...props}/>}
                />
            }
        </DialogTitle>

        <DialogContent dividers={true}>
            <MythicDialogBody>
                {error && <Typography color="error" role="alert">{error}</Typography>}
                <MythicDialogSection title="Account Details">
                    <MythicFormGrid minWidth="18rem" component="form" autoComplete="off">
                        <MythicFormField label="Username" required>
                            <MythicTextField
                                autoComplete={false}
                                autoFocus
                                placeholder={props.username}
                                value={username}
                                onChange={(_, value) => setUsername(value)}
                                id="username"
                                name="username"
                                showLabel={false}
                                marginTop="0px"
                                marginBottom="0px"
                            />
                        </MythicFormField>
                        {(creating || !props.userIsAdmin) &&
                            <MythicFormField label={creating ? "Password" : "Old Password"}>
                                <MythicTextField
                                    id="passwordOld"
                                    value={passwordOld}
                                    onChange={(_, value) => setPasswordOld(value)}
                                    name={creating ? "password" : "old password"}
                                    showLabel={false}
                                    type="password"
                                    marginTop="0px"
                                    marginBottom="0px"
                                />
                            </MythicFormField>
                        }
                        <MythicFormField label={creating ? "Confirm Password" : "New Password"}>
                            <MythicTextField
                                id="passwordNew"
                                value={passwordNew}
                                onChange={(_, value) => setPasswordNew(value)}
                                name={creating ? "password again" : "new password"}
                                showLabel={false}
                                type="password"
                                marginTop="0px"
                                marginBottom="0px"
                            />
                        </MythicFormField>
                        <MythicFormField label="Email">
                            <MythicTextField
                                id="email"
                                value={email}
                                onChange={(_, value) => setEmail(value)}
                                name={"email"}
                                showLabel={false}
                                type="text"
                                marginTop="0px"
                                marginBottom="0px"
                            />
                        </MythicFormField>
                    </MythicFormGrid>
                </MythicDialogSection>
            </MythicDialogBody>
        </DialogContent>
        <MythicDialogFooter>
          <MythicDialogButton onClick={props.handleClose}>
            Cancel
          </MythicDialogButton>
          <MythicDialogButton intent="primary" disabled={saving} onClick={onAccept}>
            {creating ? "Create" : "Update"}
          </MythicDialogButton>
        </MythicDialogFooter>
  </React.Fragment>
  );
}
export function SettingsBotDialog(props) {
    const [username, setUsername] = React.useState('');
    const [saving, setSaving] = React.useState(false);
    const [error, setError] = React.useState('');

    const onAccept = async () => {
        setError('');
        if (!username.trim()) {
            setError('Enter a username.');
            return;
        }
        setSaving(true);
        try {
            await props.onAccept(username.trim());
        } catch (saveError) {
            setError(saveError.message);
        } finally {
            setSaving(false);
        }
    };

    return (
        <React.Fragment>
            <DialogTitle id="form-dialog-title">{props.title}</DialogTitle>
            <DialogContent dividers={true}>
                <MythicDialogBody>
                    {error && <Typography color="error" role="alert">{error}</Typography>}
                    <MythicFormNote>
                        Bot accounts cannot log in. They can be assigned to operations and perform actions as part of workflows once approved.
                    </MythicFormNote>
                    <MythicDialogSection title="Bot Account">
                        <MythicFormGrid minWidth="18rem">
                            <MythicFormField label="Username" required>
                                <MythicTextField
                                    autoFocus
                                    value={username}
                                    onChange={(_, value) => setUsername(value)}
                                    id="username"
                                    name="username"
                                    showLabel={false}
                                    marginTop="0px"
                                    marginBottom="0px"
                                />
                            </MythicFormField>
                        </MythicFormGrid>
                    </MythicDialogSection>
                </MythicDialogBody>
            </DialogContent>
            <MythicDialogFooter>
                <MythicDialogButton onClick={props.handleClose}>
                    Cancel
                </MythicDialogButton>
                <MythicDialogButton intent="primary" disabled={saving} onClick={onAccept}>
                    Create
                </MythicDialogButton>
            </MythicDialogFooter>
        </React.Fragment>
    );
}
export function SettingsAPITokenDialog(props) {
    const [name, setName] = React.useState(props.name ? props.name : "");
    const requiredScopes = React.useMemo(() => props.requiredScopes || [], [props.requiredScopes]);
    const requiredScopeDescriptions = props.requiredScopeDescriptions || {};
    const initialScopes = React.useMemo(() => props.initialScopes || [], [props.initialScopes]);
    const initialSelectedScopes = React.useMemo(() => (
        normalizeAPITokenScopeSelection([...initialScopes, ...requiredScopes])
    ), [initialScopes, requiredScopes]);
    const [selectedScopes, setSelectedScopes] = React.useState(initialSelectedScopes);
    React.useEffect(() => {
        if(initialSelectedScopes.length > 0){
            setSelectedScopes((prev) => normalizeAPITokenScopeSelection([...initialSelectedScopes, ...prev]));
        }
    }, [initialSelectedScopes]);

    const onUsernameChange = (name, value, error) => {
        setName(value);
    }

    const onAccept = () =>{
        props.onAccept(name.trim(), normalizeAPITokenScopeSelection(selectedScopes));
    }

    return (
        <React.Fragment>
            <DialogTitle id="form-dialog-title">
                {props.title}
            </DialogTitle>
            <DialogContent dividers={true} >
                <MythicDialogBody>
                <MythicDialogSection title="Token Details">
                    <MythicFormGrid minWidth="18rem">
                        <MythicFormField
                            label="Token Name"
                            description="Use a short name that describes where this token will be used."
                            required
                        >
                            <MythicTextField
                                autoFocus
                                placeholder={props.name}
                                value={name}
                                onChange={onUsernameChange}
                                id="name"
                                name="name"
                                showLabel={false}
                                marginTop="0px"
                                marginBottom="0px"
                            />
                        </MythicFormField>
                    </MythicFormGrid>
                </MythicDialogSection>
                <MythicDialogSection
                    title="Scopes"
                    description="Tokens with no scopes are created with no API access. Write scopes include read access for the same resource."
                >
                    <APITokenScopeSelector
                        selectedScopes={selectedScopes}
                        onChange={setSelectedScopes}
                        requiredScopes={requiredScopes}
                        requiredScopeDescriptions={requiredScopeDescriptions}
                        fetchPolicy="no-cache"
                    />
                </MythicDialogSection>
                </MythicDialogBody>
            </DialogContent>
            <MythicDialogFooter>
                <MythicDialogButton onClick={props.handleClose}>
                    Cancel
                </MythicDialogButton>
                <MythicDialogButton disabled={props.saving || name.trim() === ""} intent="primary" onClick={onAccept}>
                    {"Create New"}
                </MythicDialogButton>
            </MythicDialogFooter>
        </React.Fragment>
    );
}
