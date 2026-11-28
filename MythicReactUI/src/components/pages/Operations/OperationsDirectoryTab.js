import React from 'react';
import {gql, useMutation, useQuery} from '@apollo/client';
import {Drawer, List, ListItemButton, Typography, useMediaQuery} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import PersonAddIcon from '@mui/icons-material/PersonAdd';
import Split from 'react-split';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicChip} from '../../MythicComponents/MythicChip';
import {MythicDialog, MythicModifyStringDialog} from '../../MythicComponents/MythicDialog';
import {MythicEmptyState, MythicErrorState, MythicLoadingState, MythicSearchEmptyState} from '../../MythicComponents/MythicStateDisplay';
import {MythicClientSideTablePagination, useMythicClientPagination} from '../../MythicComponents/MythicTablePagination';
import {MythicSearchField, MythicTableToolbar, MythicTableToolbarGroup, MythicToolbarMenuItem, MythicToolbarSelect} from '../../MythicComponents/MythicTableToolbar';
import {snackActions} from '../../utilities/Snackbar';
import {useStoredSplitSizes} from '../../utilities/useStoredSplitSizes';
import {SettingsOperatorDialog} from '../Settings/SettingsOperatorDialog';
import {useCreateOperator} from '../Settings/useCreateOperator';
import {CREATE_OPERATION, useSwitchOperation} from './OperationMutations';
import {OperationDetailsPanel, OperationStatus} from './OperationDetailsPanel';
import {useTheme} from "@mui/material/styles";

const GET_OPERATIONS = gql`
    query OperationsDirectory {
        operation(order_by: {name: asc}) {
            id
            name
            complete
            deleted
            banner_text
            banner_color
            admin {
                id
                username
                account_type
                deleted
                active
            }
            operatoroperations {
                id
                view_mode
                operator {
                    id
                    username
                    account_type
                    deleted
                    active
                }
            }
        }
    }
`;

const defaultSplitSizes = [40, 60];
const minimumSplitWidths = [280, 320];
const emptyOperations = [];
const statusOptions = [
    ['active', 'Active'],
    ['current', 'Not deleted'],
    ['completed', 'Completed'],
    ['deleted', 'Deleted'],
];

export function OperationsDirectoryTab({me}) {
    const theme = useTheme();
    const wide = useMediaQuery((theme) => theme.breakpoints.up('md'));
    const [sizes, saveSizes] = useStoredSplitSizes('operationsSplitSizes', defaultSplitSizes);
    const [search, setSearch] = React.useState('');
    const [status, setStatus] = React.useState('active');
    const [selectedId, setSelectedId] = React.useState(null);
    const [drawerOpen, setDrawerOpen] = React.useState(false);
    const [creating, setCreating] = React.useState(null);
    const opener = React.useRef(null);
    const directoryPanel = React.useRef(null);
    const drawerTitle = React.useId();
    const {data, loading, error, refetch} = useQuery(GET_OPERATIONS, {
        fetchPolicy: 'network-only',
        context: {suppressErrorSnackbar: true},
    });
    const [createOperation, {loading: creatingOperation}] = useMutation(CREATE_OPERATION, {context: {suppressErrorSnackbar: true}});
    const createOperator = useCreateOperator();
    const refresh = () => refetch().catch(() => snackActions.warning('Unable to refresh operations.'));
    const [makeCurrent, switching] = useSwitchOperation(me, refresh);
    const currentOperationId = me.user.current_operation_id;
    const operations = data?.operation ?? emptyOperations;
    const searchText = search.trim().toLowerCase();
    const filtered = operations.filter((operation) => {
        const matchesStatus = status === 'deleted' ? operation.deleted :
            !operation.deleted && (status === 'current' || operation.complete === (status === 'completed'));
        return matchesStatus && (operation.name.toLowerCase().includes(searchText) ||
            operation.admin?.username.toLowerCase().includes(searchText));
    });
    const pagination = useMythicClientPagination({items: filtered, resetKey: JSON.stringify([searchText, status])});
    const selectedOnPage = pagination.pageData.find(({id}) => id === selectedId);
    const selected = wide ? selectedOnPage ??
        pagination.pageData.find(({id}) => id === currentOperationId) ?? pagination.pageData[0] : selectedOnPage;

    React.useEffect(() => {
        if (wide) {
            setDrawerOpen(false);
            setSelectedId(selected?.id ?? null);
        } else if (!selected) {
            setDrawerOpen(false);
        }
    }, [wide, selected]);

    React.useEffect(() => {
        if (!drawerOpen && opener.current) {
            const trigger = opener.current;
            (trigger.isConnected ? trigger : directoryPanel.current)?.focus();
            opener.current = null;
        }
    }, [drawerOpen]);

    const closeCreate = () => setCreating(null);
    const onCreateOperation = async (name) => {
        if (creatingOperation) return;
        if (!name?.trim()) {
            snackActions.error('Enter an operation name.');
            return;
        }
        try {
            const {data} = await createOperation({variables: {name: name.trim()}});
            const result = data?.createOperation;
            if (result?.status !== 'success') throw new Error(result?.error || 'Unable to create the operation.');
            closeCreate();
            snackActions.success('Operation created');
            await refresh();
        } catch (error) {
            snackActions.error(error.message);
        }
    };

    const list = (
        <div className="flex flex-column min-h-0 min-w-0 overflow-hidden rounded bg-surface-muted border-subtle"
             style={wide ? {minWidth: minimumSplitWidths[0]} : undefined}
             ref={directoryPanel} tabIndex={-1} aria-label="Operation directory">
            <div className="flex-fill min-h-0 overflow-auto">
                {loading && !data ? <MythicLoadingState compact title="Loading operations" /> :
                    error ? <MythicErrorState compact title="Unable to load operations" actionLabel="Retry" onAction={refresh} /> :
                    !operations.length ? <MythicEmptyState compact title="No operations available" /> :
                    !filtered.length ? <MythicSearchEmptyState compact title="No matching operations" /> :
                    <List component="div" disablePadding className="bg-surface">
                        {pagination.pageData.map((operation) => (
                            <ListItemButton component="button" type="button" key={operation.id}
                                            selected={selected?.id === operation.id && (wide || drawerOpen)}
                                            className="flex-column w-full"
                                            aria-pressed={selected?.id === operation.id && (wide || drawerOpen)}
                                            onClick={(event) => {
                                                setSelectedId(operation.id);
                                                if (!wide) {
                                                    opener.current = event.currentTarget;
                                                    setDrawerOpen(true);
                                                }
                                            }}>
                                <div className={"items-start flex flex-row gap-4 justify-between w-full border-b-subtle"}>
                                    <div className="min-w-0">
                                        <div className="items-center flex flex-wrap gap-3">
                                            <Typography className="font-700 wrap-anywhere">
                                                {operation.name}
                                            </Typography>
                                            {operation.id === currentOperationId && <MythicChip label="Current" tone="info" compact />}
                                        </div>
                                        <Typography variant="body2" color="textSecondary" className="wrap-anywhere">
                                            Lead: {operation.admin?.username ?? 'No visible lead'}
                                        </Typography>
                                    </div>
                                    <OperationStatus operation={operation} />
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
                            </ListItemButton>
                        ))}
                    </List>}
            </div>
            <MythicClientSideTablePagination className="flex-none" pagination={pagination} />
        </div>
    );

    const details = selected && !error ? (
        <OperationDetailsPanel key={selected.id} operation={selected} me={me} onSaved={refresh}
                               makeCurrent={makeCurrent} switching={switching}
                               titleId={!wide ? drawerTitle : undefined}
                               onClose={!wide ? () => setDrawerOpen(false) : undefined} />
    ) : <MythicEmptyState compact title="Select an operation" />;

    return (
        <div className="flex flex-column flex-fill gap-6 p-4 min-w-0 min-h-0">
            <MythicTableToolbar>
                <MythicTableToolbarGroup grow>
                    <MythicSearchField showLabel name="Search operations" placeholder="Search operations"
                                       value={search} onChange={(_, value) => setSearch(value)} />
                </MythicTableToolbarGroup>
                <MythicTableToolbarGroup>
                    <MythicToolbarSelect value={status} size="full" onChange={(event) => setStatus(event.target.value)}
                                         inputProps={{'aria-label': 'Operation status'}}>
                        {statusOptions.map(([value, label]) => <MythicToolbarMenuItem key={value} value={value}>{label}</MythicToolbarMenuItem>)}
                    </MythicToolbarSelect>
                </MythicTableToolbarGroup>
                {me?.user?.admin && (
                    <div className="items-center flex flex-wrap gap-4">
                        <MythicActionButton
                            tone={"success"}
                            colorMode={"hover"}
                            icon={<PersonAddIcon />}
                            onClick={() => setCreating('operator')}>
                            Add operator
                        </MythicActionButton>
                        <MythicActionButton
                            tone="success"
                            variant="contained"
                            colorMode="hover"
                            icon={<AddIcon />}
                            onClick={() => setCreating('operation')}>
                            New operation
                        </MythicActionButton>
                    </div>
                )}
            </MythicTableToolbar>
            {wide ? (
                <Split direction="horizontal" sizes={sizes} minSize={minimumSplitWidths} gutterSize={8} snapOffset={0}
                       onDragEnd={saveSizes} className="mythic-horizontal-split flex flex-fill min-h-0 min-w-0 overflow-hidden">
                    {list}
                    <div className="min-h-0 min-w-0 overflow-auto rounded bg-surface-muted border-subtle"
                         style={{minWidth: minimumSplitWidths[1]}} aria-label="Operation details">
                        {details}
                    </div>
                </Split>
            ) : (
                <>
                    <div className="flex flex-column flex-fill min-h-0">{list}</div>
                    <Drawer anchor="right" open={drawerOpen && Boolean(selected)} onClose={() => setDrawerOpen(false)}
                            ModalProps={{disableRestoreFocus: true}} slotProps={{paper: {
                                className: 'w-full',
                                role: 'dialog',
                                'aria-modal': true,
                                'aria-labelledby': drawerTitle,
                            }}}>
                        {details}
                    </Drawer>
                </>
            )}
            {me.user.admin && creating && (
                <MythicDialog open maxWidth="md" onClose={closeCreate} innerDialog={
                    creating === 'operation'
                        ? <MythicModifyStringDialog title="New operation name" value="" onSubmit={onCreateOperation}
                                                    onSubmitText="Create" onClose={closeCreate} dontCloseOnSubmit />
                        : <SettingsOperatorDialog title="New Operator" allowInviteLink handleClose={closeCreate}
                                                   onAccept={async (_, username, __, password, email) => {
                                                       await createOperator(username, password, email);
                                                       closeCreate();
                                                   }} />
                } />
            )}
        </div>
    );
}
