import React from 'react';
import {gql, useMutation, useQuery} from '@apollo/client';
import {Table, TableBody, TableContainer, TableHead, TableRow} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicConfirmDialog} from '../../MythicComponents/MythicConfirmDialog';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {
    MythicEmptyState, MythicTableEmptyState, MythicTableErrorState, MythicTableLoadingState,
} from '../../MythicComponents/MythicStateDisplay';
import MythicTableCell from '../../MythicComponents/MythicTableCell';
import {MythicTableToolbar} from '../../MythicComponents/MythicTableToolbar';
import {snackActions} from '../../utilities/Snackbar';
import {EditBlockListDialog} from './EditBlockListDialog';

const GET_BLOCK_LISTS = gql`
    query GetOperationBlockLists($operationId: Int!) {
        disabledcommandsprofile(where: {operation_id: {_eq: $operationId}}, order_by: {name: asc}) {
            id
            name
            command {
                id
                cmd
                payloadtype {
                    name
                }
            }
        }
    }
`;

const ADD_ENTRIES = gql`
    mutation newBlockListsEntries($entries: [disabledcommandsprofile_insert_input!]!) {
        insert_disabledcommandsprofile(objects: $entries) {
            returning { id }
        }
    }
`;

const REMOVE_LIST = gql`
    mutation deleteEntireBlockList($name: String!) {
        deleteBlockList(name: $name) { status error }
    }
`;

const REMOVE_ENTRIES = gql`
    mutation deleteBlockListEntries($name: String!, $entries: [Int!]!) {
        deleteBlockListEntry(name: $name, entries: $entries) { status error }
    }
`;
const emptyCommands = {};

export function CommandBlockListsTab({operationId, canEdit, onChooseOperation}) {
    const [editor, setEditor] = React.useState(null);
    const [deleting, setDeleting] = React.useState(null);
    const {data, loading, error, refetch} = useQuery(GET_BLOCK_LISTS, {
        skip: !operationId,
        variables: {operationId},
        fetchPolicy: 'network-only',
        context: {suppressErrorSnackbar: true},
    });
    const [addEntries] = useMutation(ADD_ENTRIES, {context: {suppressErrorSnackbar: true}});
    const [removeEntries] = useMutation(REMOVE_ENTRIES, {context: {suppressErrorSnackbar: true}});
    const [removeList, {loading: removing}] = useMutation(REMOVE_LIST, {context: {suppressErrorSnackbar: true}});
    const lists = new Map();
    for (const row of data?.disabledcommandsprofile ?? []) {
        if (!lists.has(row.name)) lists.set(row.name, Object.create(null));
        if (!row.command) continue;
        const commands = lists.get(row.name);
        const payload = row.command.payloadtype?.name ?? 'Unknown';
        (commands[payload] ??= []).push(row.command);
    }

    const refresh = () => refetch().catch(() => snackActions.warning('Unable to refresh command block lists.'));
    const submit = async ({toAdd, toRemove}) => {
        if (editor.create && toAdd.length === 0) {
            snackActions.warning('Select at least one command for the block list.');
            return false;
        }
        const name = editor.name ?? toAdd[0]?.name;
        const currentIds = new Set(Object.values(lists.get(name) ?? emptyCommands).flat().map(({id}) => id));
        const additions = toAdd.filter(({command_id}) => !currentIds.has(command_id));
        const removals = toRemove.map(({command_id}) => command_id).filter((id) => currentIds.has(id));
        if (!additions.length && !removals.length) return true;
        const writes = [];
        if (additions.length) {
            writes.push(addEntries({variables: {entries: additions}}).then(({data}) => {
                if (!data?.insert_disabledcommandsprofile?.returning?.length) {
                    throw new Error('No block list entries were added.');
                }
            }));
        }
        if (removals.length) {
            writes.push(removeEntries({variables: {name, entries: removals}}).then(({data}) => {
                if (data?.deleteBlockListEntry?.status !== 'success') {
                    throw new Error(data?.deleteBlockListEntry?.error || 'Unable to remove block list entries.');
                }
            }));
        }

        const results = await Promise.allSettled(writes);
        const failed = results.find((result) => result.status === 'rejected');
        await refresh();
        if (failed) {
            snackActions.error(failed.reason.message);
            return false;
        }
        snackActions.success(editor.create ? 'Command block list created' : 'Command block list updated');
        return true;
    };

    const deleteList = async () => {
        if (removing) return;
        try {
            const {data} = await removeList({variables: {name: deleting}});
            if (data?.deleteBlockList?.status !== 'success') {
                throw new Error(data?.deleteBlockList?.error || 'Unable to delete the command block list.');
            }
            setDeleting(null);
            snackActions.success('Command block list deleted');
            await refresh();
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    if (!operationId) {
        return <MythicEmptyState title="Choose an operation" description="Command block lists belong to the current operation."
                                 actionLabel="View operations" onAction={onChooseOperation} />;
    }

    return (
        <div className="flex flex-column flex-fill gap-6 p-4 min-h-0 min-w-0">
            {canEdit && (
                <MythicTableToolbar>
                    <MythicActionButton
                        tone="success"
                        colorMode="hover"
                        variant="contained"
                        icon={<AddIcon />}
                        onClick={() => setEditor({create: true})}>
                        New block list
                    </MythicActionButton>
                </MythicTableToolbar>
            )}
            <TableContainer className="flex-fill min-h-0 overflow-auto rounded bg-surface border-subtle">
                <Table stickyHeader size="small" aria-label="Command block lists">
                    <TableHead>
                        <TableRow>
                            <MythicTableCell scope="col">Name</MythicTableCell>
                            <MythicTableCell scope="col">Blocked commands</MythicTableCell>
                            {canEdit && <MythicTableCell scope="col" align="right">Actions</MythicTableCell>}
                        </TableRow>
                    </TableHead>
                    <TableBody>
                        {loading && !data ? (
                            <MythicTableLoadingState compact colSpan={canEdit ? 3 : 2} title="Loading command block lists" />
                        ) : error ? (
                            <MythicTableErrorState compact colSpan={canEdit ? 3 : 2} title="Unable to load command block lists"
                                                   actionLabel="Retry" onAction={refresh} />
                        ) : !lists.size ? (
                            <MythicTableEmptyState compact colSpan={canEdit ? 3 : 2} title="No command block lists" />
                        ) : [...lists].map(([name, commands]) => (
                            <TableRow key={name} hover>
                                <MythicTableCell component="th" scope="row" className="wrap-anywhere">{name}</MythicTableCell>
                                <MythicTableCell className="wrap-anywhere">
                                    {Object.entries(commands).map(([payload, entries]) => (
                                        <div key={payload}>{payload} · {entries.map(({cmd}) => cmd).sort().join(', ')}</div>
                                    ))}
                                </MythicTableCell>
                                {canEdit && (
                                    <MythicTableCell align="right">
                                        <div className="items-center flex flex-wrap gap-3 justify-end">
                                            <MythicActionButton aria-label={`Edit ${name}`} onClick={() => setEditor({name, commands})}>Edit</MythicActionButton>
                                            <MythicActionButton tone="error" aria-label={`Delete ${name}`} onClick={() => setDeleting(name)}>Delete</MythicActionButton>
                                        </div>
                                    </MythicTableCell>
                                )}
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </TableContainer>
            {canEdit && editor && (
                <MythicDialog open maxWidth="lg" onClose={() => setEditor(null)} innerDialog={
                    <EditBlockListDialog editable={Boolean(editor.create)} blockListName={editor.name}
                                         currentSelected={editor.commands ?? emptyCommands} onSubmit={submit}
                                         dialogTitle={editor.create ? 'New block list' : 'Edit block list'} onClose={() => setEditor(null)} />
                } />
            )}
            {canEdit && deleting && (
                <MythicConfirmDialog open title="Delete command block list?" dialogText={deleting} acceptText="Delete"
                                     acceptDisabled={removing} dontCloseOnSubmit onSubmit={deleteList} onClose={() => setDeleting(null)} />
            )}
        </div>
    );
}
