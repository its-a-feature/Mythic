import React from 'react';
import {gql, useMutation, useQuery} from '@apollo/client';
import {DialogContent, DialogTitle, Table, TableBody, TableContainer, TableHead, TableRow, TextField} from '@mui/material';
import AddCircleOutlineIcon from '@mui/icons-material/AddCircleOutline';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {
    MythicDialogBody, MythicDialogButton, MythicDialogFooter, MythicDialogSection, MythicFormNote,
} from '../../MythicComponents/MythicDialogLayout';
import {MythicTableEmptyState, MythicTableErrorState, MythicTableLoadingState} from '../../MythicComponents/MythicStateDisplay';
import MythicStyledTableCell from '../../MythicComponents/MythicTableCell';
import {MythicClientSideTablePagination, useMythicClientPagination} from '../../MythicComponents/MythicTablePagination';
import {copyStringToClipboard} from '../../utilities/Clipboard';
import {snackActions} from '../../utilities/Snackbar';
import {APITokenRow} from './SettingsOperatorAPITokenRow';
import {SettingsAPITokenDialog} from './SettingsOperatorDialog';

const createAPITokenMutation = gql`
mutation createAPITokenMutation($operator_id: Int, $name: String, $scopes: [String!]!, $operation_id: Int!){
  createAPIToken(operator_id: $operator_id, name: $name, scopes: $scopes, operation_id: $operation_id){
    id
    token_value
    status
    error
  }
}
`;
const deleteAPITokenMutation = gql`
mutation deleteAPITokens($id: Int!){
  deleteAPIToken(apitokens_id: $id){
    status
    error
    id
    operator_id
  }
}
`;
const toggleAPITokenActiveMutation = gql`
mutation toggleAPITokenActiveMutation($id: Int!, $active: Boolean!){
  update_apitokens_by_pk(pk_columns: {id: $id}, _set: {active: $active}){
    id
    operator_id
    active
  }
}
`;
const GetAPITokens = gql`
    query getUserAPITokens($operator_id: Int!){
        apitokens(where: {operator_id: {_eq: $operator_id}}, order_by: {id: desc}) {
          scopes
          token_type
          creation_time
          active
          name
          deleted
          eventstepinstance {
            eventstep {
                id
                name
            }
            eventgroupinstance {
                id
                eventgroup {
                    id
                    name
                }
            }
          }
          created_by_operator {
            username
            id
          }
          id
        }
    }
`;

export function SettingsOperatorAPITokensDialog({id, me, onClose}) {
    const [showDeleted, setShowDeleted] = React.useState(false);
    const [creating, setCreating] = React.useState(false);
    const [tokenValue, setTokenValue] = React.useState('');
    const {data, error, loading, refetch} = useQuery(GetAPITokens, {
        variables: {operator_id: id},
        fetchPolicy: 'no-cache',
        context: {suppressErrorSnackbar: true},
    });
    const [createToken, {loading: savingToken}] = useMutation(createAPITokenMutation, {
        fetchPolicy: 'no-cache',
        context: {suppressErrorSnackbar: true},
    });
    const [deleteToken] = useMutation(deleteAPITokenMutation, {context: {suppressErrorSnackbar: true}});
    const [toggleToken] = useMutation(toggleAPITokenActiveMutation, {context: {suppressErrorSnackbar: true}});
    const refreshTokens = () => refetch().catch(() => snackActions.warning('Unable to refresh API tokens.'));

    const create = async (name, scopes) => {
        try {
            const {data} = await createToken({
                variables: {operator_id: id, name, scopes, operation_id: me.user.current_operation_id},
            });
            const result = data?.createAPIToken;
            if (result?.status !== 'success') {
                throw new Error(result?.error || 'Unable to create the API token.');
            }
            setCreating(false);
            setTokenValue(result.token_value);
            snackActions.success('API token created');
            refreshTokens();
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    const remove = async (id) => {
        try {
            const {data} = await deleteToken({variables: {id}});
            const result = data?.deleteAPIToken;
            if (result?.status !== 'success') {
                throw new Error(result?.error || 'Unable to delete the API token.');
            }
            snackActions.success('API token deleted');
            refreshTokens();
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    const toggleActive = async (id, active) => {
        try {
            const {data} = await toggleToken({variables: {id, active}});
            if (!data?.update_apitokens_by_pk) {
                throw new Error('Unable to update the API token.');
            }
            refreshTokens();
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    return (
        <>
            <DialogTitle id="scroll-dialog-title">API tokens</DialogTitle>
            <DialogContent dividers>
                <MythicDialogBody>
                    <div className="items-center flex flex-wrap gap-4 justify-end">
                        <MythicActionButton onClick={() => setShowDeleted(!showDeleted)} aria-pressed={showDeleted}>
                            {showDeleted ? 'Hide deleted' : 'Show deleted'}
                        </MythicActionButton>
                        <MythicActionButton tone="primary" variant="contained" icon={<AddCircleOutlineIcon />}
                                            onClick={() => setCreating(true)}>Add API token</MythicActionButton>
                    </div>
                    <APITokens apiTokens={data?.apitokens ?? []} loading={loading && !data} error={error?.message}
                               onDeleteAPIToken={remove} onToggleActive={toggleActive} showDeleted={showDeleted} me={me} />
                </MythicDialogBody>
            </DialogContent>
            <MythicDialogFooter>
                <MythicDialogButton onClick={onClose}>Close</MythicDialogButton>
            </MythicDialogFooter>
            {creating && (
                <MythicDialog open maxWidth="md" onClose={() => setCreating(false)} innerDialog={
                    <SettingsAPITokenDialog title="New API Token" onAccept={create} saving={savingToken}
                                            handleClose={() => setCreating(false)} />
                } />
            )}
            {tokenValue && (
                <MythicDialog open maxWidth="md" onClose={() => setTokenValue('')} innerDialog={
                    <APITokenValueDialog tokenValue={tokenValue} onClose={() => setTokenValue('')} />
                } />
            )}
        </>
    );
}

const APITokenValueDialog = ({tokenValue, onClose}) => {
    const onCopyTokenValue = () => {
        let success = copyStringToClipboard(tokenValue);
        if(success){
            snackActions.success("copied token to clipboard");
        } else {
            snackActions.error("failed to copy token to clipboard");
        }
    }
    return (
        <>
            <DialogTitle id="form-dialog-title">Copy API Token</DialogTitle>
            <DialogContent dividers={true}>
                <MythicDialogBody>
                    <MythicFormNote className="mythic-api-token-copy-warning mythic-tone-warning bg-tone-1 border-tone-2 text-primary">
                        This token value is only shown once. Copy it now before closing this dialog.
                    </MythicFormNote>
                    <MythicDialogSection
                        title="Token Value"
                        description="Store this somewhere safe before you close the dialog."
                    >
                        <TextField
                            className="mythic-api-token-value-field"
                            fullWidth
                            multiline
                            minRows={4}
                            value={tokenValue}
                            InputProps={{readOnly: true}}
                        />
                    </MythicDialogSection>
                </MythicDialogBody>
            </DialogContent>
            <MythicDialogFooter>
                <MythicDialogButton intent="info" onClick={onCopyTokenValue} startIcon={<ContentCopyIcon />}>
                    Copy
                </MythicDialogButton>
                <MythicDialogButton intent="warning" onClick={onClose}>
                    I Copied It
                </MythicDialogButton>
            </MythicDialogFooter>
        </>
    );
}
const APITokens = ({apiTokens, error, loading, onDeleteAPIToken, onToggleActive, showDeleted, me}) => {
    const data = React.useMemo(() => {
        return apiTokens
            .filter((token) => showDeleted || !token.deleted);
    }, [apiTokens, showDeleted]);
    const pagination = useMythicClientPagination({
        items: data,
        resetKey: showDeleted ? "show-deleted" : "hide-deleted",
    });

    return (
        <>
            <TableContainer className="mythic-dialog-table-wrap mythic-fixed-row-table-wrap" style={{height: "calc(30vh)", minHeight: "12rem", overflowY: "auto"}}>
                <Table stickyHeader size="small" style={{height: "auto"}}>
                    <TableHead>
                        <TableRow>
                            <MythicStyledTableCell style={{width: "3rem"}} />
                            <MythicStyledTableCell style={{width: "9rem"}}>Active</MythicStyledTableCell>
                            <MythicStyledTableCell>Created By</MythicStyledTableCell>
                            <MythicStyledTableCell>Scopes</MythicStyledTableCell>
                            <MythicStyledTableCell style={{width: "9rem"}}>Type</MythicStyledTableCell>
                            <MythicStyledTableCell>Name</MythicStyledTableCell>
                            <MythicStyledTableCell>Eventing Usage</MythicStyledTableCell>
                        </TableRow>
                    </TableHead>
                    <TableBody>
                        {loading ? (
                            <MythicTableLoadingState
                                colSpan={7}
                                columns={7}
                                compact
                                minHeight={86}
                                rows={3}
                                title="Loading API tokens"
                                description="Fetching tokens for this operator."
                            />
                        ) : error ? (
                            <MythicTableErrorState
                                colSpan={7}
                                compact
                                minHeight={150}
                                title="Unable to load API tokens"
                                description={error}
                            />
                        ) : data.length === 0 ? (
                            <MythicTableEmptyState
                                colSpan={7}
                                compact
                                minHeight={160}
                                title="No API tokens"
                                description={showDeleted ? "This operator does not have any API tokens yet." : "This operator does not have any active API tokens."}
                            />
                        ) : (
                            pagination.pageData.map((token) => (
                                <APITokenRow
                                    key={"api-token" + token.id}
                                    {...token}
                                    me={me}
                                    onDeleteAPIToken={onDeleteAPIToken}
                                    onToggleActive={onToggleActive}
                                />
                            ))
                        )}
                    </TableBody>
                </Table>
            </TableContainer>
            {!loading && !error &&
                <MythicClientSideTablePagination pagination={pagination} />
            }
        </>
    )
}
