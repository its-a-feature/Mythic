import React from 'react';
import {gql, useQuery} from '@apollo/client';
import {Table, TableBody, TableContainer, TableHead, TableRow, Typography} from '@mui/material';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import EditIcon from '@mui/icons-material/Edit';
import {Link} from 'react-router-dom';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {MythicDialogSection} from '../../MythicComponents/MythicDialogLayout';
import {MythicEmptyState, MythicTableEmptyState, MythicTableErrorState, MythicTableLoadingState} from '../../MythicComponents/MythicStateDisplay';
import MythicStyledTableCell from '../../MythicComponents/MythicTableCell';
import {copyStringToClipboard} from '../../utilities/Clipboard';
import {snackActions} from '../../utilities/Snackbar';
import {CreateInviteLinksDialog, GET_INVITE_OPERATIONS} from './InviteLinksDialog';

const GET_INVITE_LINKS = gql`
    query getOutstandingInviteLinks {
        getInviteLinks {
            status
            error
            links
        }
    }
`;

const columns = ['Code', 'Name', 'Creator', 'Assigned to', 'Usage', 'Actions'];

export function InviteLinksTab({enabled}) {
    const [editor, setEditor] = React.useState(null);
    const {data, loading, error, refetch} = useQuery(GET_INVITE_LINKS, {
        skip: !enabled,
        fetchPolicy: 'no-cache',
        context: {suppressErrorSnackbar: true},
    });
    const operations = useQuery(GET_INVITE_OPERATIONS, {skip: !enabled});
    const inviteResult = data?.getInviteLinks;
    const links = [...(inviteResult?.links ?? [])].sort((left, right) => (
        Number(right.valid) - Number(left.valid) || Date.parse(right.created_at) - Date.parse(left.created_at)
    ));
    const closeEditor = () => setEditor(null);

    if (!enabled) {
        return (
            <MythicEmptyState
                title="Invite links are disabled"
                description="Enable invite links in Server Settings."
                action={<MythicActionButton component={Link} to="?section=server-settings">Open Server Settings</MythicActionButton>}
            />
        );
    }

    return (
        <div className="flex flex-column p-8 min-w-0">
            <MythicDialogSection
                title="Outstanding invite links"
                description="Invite links are temporary and are deleted if Mythic restarts."
                actions={<MythicActionButton tone="primary" colorMode="always" variant="contained" onClick={() => setEditor({create: true})}>
                    Generate invite link
                </MythicActionButton>}
            >
                <TableContainer className="rounded bg-surface border-subtle">
                    <Table size="small" aria-label="Outstanding invite links">
                        <TableHead>
                            <TableRow>
                                {columns.map((label) => <MythicStyledTableCell key={label} scope="col">{label}</MythicStyledTableCell>)}
                            </TableRow>
                        </TableHead>
                        <TableBody>
                            {loading && !data ? (
                                <MythicTableLoadingState colSpan={columns.length} columns={columns.length} compact title="Loading invite links" />
                            ) : error || inviteResult?.status === 'error' ? (
                                <MythicTableErrorState colSpan={columns.length} compact title="Unable to load invite links"
                                                      description={inviteResult?.error} actionLabel="Retry" onAction={() => refetch()} />
                            ) : links.length === 0 ? (
                                <MythicTableEmptyState colSpan={columns.length} compact title="No invite links" />
                            ) : links.map((invite) => {
                                const operation = operations.data?.operation.find(({id}) => id === invite.operation_id);
                                return (
                                    <TableRow hover key={invite.code}>
                                        <MythicStyledTableCell>
                                            {invite.valid ? invite.code : <s>{invite.code}</s>}
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>{invite.name}</MythicStyledTableCell>
                                        <MythicStyledTableCell>{invite.operator}</MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            {invite.operation_id > 0 && `${operation?.name ?? 'Operation unavailable'} as ${invite.operation_role}`}
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            <Typography component="span" variant="body2" color={invite.valid ? 'success' : 'error'}>
                                                {invite.used} / {invite.total}
                                            </Typography>
                                        </MythicStyledTableCell>
                                        <MythicStyledTableCell>
                                            <div className="items-center flex gap-3">
                                                <MythicActionButton iconOnly icon={<EditIcon />} aria-label={`Edit invite ${invite.code}`}
                                                                    onClick={() => setEditor({create: false, invite})} />
                                                {invite.valid && (
                                                    <MythicActionButton iconOnly icon={<ContentCopyIcon />} aria-label={`Copy invite ${invite.code}`}
                                                                        onClick={() => copyStringToClipboard(invite.link)} />
                                                )}
                                            </div>
                                        </MythicStyledTableCell>
                                    </TableRow>
                                );
                            })}
                        </TableBody>
                    </Table>
                </TableContainer>
            </MythicDialogSection>
            {editor && (
                <MythicDialog open maxWidth="md" onClose={closeEditor} innerDialog={
                    <CreateInviteLinksDialog create={editor.create} existing_invite={editor.invite} onClose={closeEditor}
                                             onSaved={() => refetch().catch(() => snackActions.warning('Unable to refresh invite links.'))} />
                } />
            )}
        </div>
    );
}
