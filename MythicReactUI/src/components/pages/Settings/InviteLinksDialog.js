import React from 'react';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import {useMutation, useQuery, gql} from '@apollo/client';
import {snackActions} from "../../utilities/Snackbar";
import MythicTextField from "../../MythicComponents/MythicTextField";
import {copyStringToClipboard} from "../../utilities/Clipboard";
import MenuItem from '@mui/material/MenuItem';
import Select from '@mui/material/Select';
import FormControl from '@mui/material/FormControl';
import InputLabel from '@mui/material/InputLabel';
import {
    MythicDialogBody,
    MythicDialogButton,
    MythicDialogFooter,
    MythicDialogSection,
    MythicFormField,
    MythicFormGrid,
    MythicFormNote
} from "../../MythicComponents/MythicDialogLayout";

const UpdateInviteLink = gql`
mutation UpdateInviteLink($code: String!, $total: Int!) {
    updateInviteLink(code: $code, total: $total){
        status
        error
    }
}
`;
const CreateInviteLink = gql`
mutation CreateInviteLink($operation_id: Int, $operation_role: String, $name: String, $short_code: String, $total: Int) {
    createInviteLink(total: $total, operation_role: $operation_role, operation_id: $operation_id, name: $name, short_code: $short_code){
        status
        error
        link
    }
}
`;
export const GET_INVITE_OPERATIONS = gql`
query getOperations {
    operation{
        name
        deleted
        complete
        id
    }
}
`;
export function CreateInviteLinksDialog(props) {
    const [linkData, setLinkData] = React.useState({
        operation_id: props?.existing_invite?.operation_id || 0,
        operation_role: props?.existing_invite?.operation_role || "spectator",
        name: props?.existing_invite?.name || "",
        short_code: props?.existing_invite?.code || "",
        total: props?.existing_invite?.total || 1
    });

    const operatorRoleOptions = ["spectator", "operator"];
    const {data, error: operationError, loading: loadingOperations} = useQuery(GET_INVITE_OPERATIONS);
    const operationOptions = (data?.operation ?? [])
        .filter((operation) => operation.id === linkData.operation_id || (!operation.deleted && !operation.complete))
        .sort((left, right) => left.name.localeCompare(right.name));
    const [createInviteLinkMutation, {loading: creating}] = useMutation(CreateInviteLink, {
        onCompleted: (result) => {
            if(result.createInviteLink.status === "success"){
                copyStringToClipboard(result.createInviteLink.link);
                snackActions.success("Successfully Created and link copied to clipboard!");
                props.onSaved?.();
                props.onClose();
            } else {
                snackActions.error(result.createInviteLink.error);
            }
        },
        onError: (err) => {
            console.log(err);
            snackActions.error("Unable to create the invite link.");
        }
    });
    const [updateInviteLinkMutation, {loading: updating}] = useMutation(UpdateInviteLink, {
        onCompleted: (result) => {
            if(result.updateInviteLink.status === "success"){
                snackActions.success("Successfully Updated!");
                props.onSaved?.();
                props.onClose();
            } else {
                snackActions.error(result.updateInviteLink.error);
            }
        },
        onError: (err) => {
            console.log(err);
            snackActions.error("Unable to update the invite link.");
        }
    })
    const onChangeText = (name, value) => {
        const nextValue = name === 'total' && value !== '' ? Number(value) : value;
        setLinkData((current) => ({...current, [name]: nextValue}));
    };
    const onChangeOperationID = (event) => {
        setLinkData({...linkData, operation_id: event.target.value});
    }
    const onChangeOperationRole = (event) => {
        setLinkData({...linkData, operation_role: event.target.value});
    }
    const submit = () => {
        if (!Number.isSafeInteger(linkData.total) || linkData.total < 1) {
            snackActions.error('Enter a positive number of uses.');
            return;
        }
        if(props.create) {
            createInviteLinkMutation({variables: {...linkData}});
        } else {
            updateInviteLinkMutation({variables: {code: linkData.short_code, total: linkData.total}});
        }
    }
    return (
        <React.Fragment>
            <DialogTitle id="form-dialog-title">{props.create ? "Create" : "Update"} Invite Link</DialogTitle>
            <DialogContent dividers={true}>
                <MythicDialogBody>
                    <MythicFormNote>
                        Invite links are temporary and are deleted if Mythic restarts.
                    </MythicFormNote>
                    {operationError && <MythicFormNote role="alert">Unable to load operations.</MythicFormNote>}
                    <MythicDialogSection title="Invite Details">
                        <MythicFormGrid minWidth="18rem">
                            <MythicFormField label="Invite Code Name">
                                <MythicTextField
                                    onChange={onChangeText}
                                    name={"name"}
                                    value={linkData.name}
                                    showLabel={false}
                                    placeholder={"Descriptive name for link..."}
                                    disabled={!props.create}
                                    marginTop="0px"
                                    marginBottom="0px"
                                />
                            </MythicFormField>
                            <MythicFormField label="Custom Invite Code">
                                <MythicTextField
                                    onChange={onChangeText}
                                    name={"short_code"}
                                    value={linkData.short_code}
                                    showLabel={false}
                                    placeholder={"Custom Invite Code..."}
                                    disabled={!props.create}
                                    marginTop="0px"
                                    marginBottom="0px"
                                />
                            </MythicFormField>
                            <MythicFormField label="Total Uses" required>
                                <MythicTextField
                                    onChange={onChangeText}
                                    name={"total"}
                                    value={linkData.total}
                                    showLabel={false}
                                    type={"Number"}
                                    marginTop="0px"
                                    marginBottom="0px"
                                />
                            </MythicFormField>
                        </MythicFormGrid>
                    </MythicDialogSection>
                    <MythicDialogSection title="Operation Assignment">
                        <MythicFormGrid minWidth="18rem">
                            <MythicFormField label="Assign to Operation" description="Optionally add the invited user to an operation after signup.">
                                <FormControl fullWidth size="small">
                                    <InputLabel id="invite-operation-label">Operation</InputLabel>
                                    <Select
                                        labelId="invite-operation-label"
                                        value={linkData.operation_id}
                                        label="Operation"
                                        disabled={!props.create || loadingOperations || Boolean(operationError)}
                                        onChange={onChangeOperationID}
                                    >
                                        <MenuItem value={0}>Optionally Assign to Operation</MenuItem>
                                        {operationOptions.map( (opt) => (
                                            <MenuItem value={opt.id} key={opt.id}>{opt.name}</MenuItem>
                                        ) )}
                                    </Select>
                                </FormControl>
                            </MythicFormField>
                            {linkData.operation_id > 0 &&
                                <MythicFormField label="Desired Role in Operation" description="Choose the role they should receive for that operation.">
                                    <FormControl fullWidth size="small">
                                        <InputLabel id="invite-role-label">Role</InputLabel>
                                        <Select
                                            labelId="invite-role-label"
                                            value={linkData.operation_role}
                                            label="Role"
                                            disabled={!props.create}
                                            onChange={onChangeOperationRole}
                                        >
                                            {operatorRoleOptions.map( (opt) => (
                                                <MenuItem value={opt} key={opt}>{opt}</MenuItem>
                                            ) )}
                                        </Select>
                                    </FormControl>
                                </MythicFormField>
                            }
                        </MythicFormGrid>
                    </MythicDialogSection>
                </MythicDialogBody>
            </DialogContent>
            <MythicDialogFooter>
                <MythicDialogButton onClick={props.onClose}>
                    Cancel
                </MythicDialogButton>
                <MythicDialogButton intent="primary" disabled={creating || updating} onClick={submit}>
                    {props.create ? "Create" : "Update"}
                </MythicDialogButton>
            </MythicDialogFooter>
        </React.Fragment>
    );
}
