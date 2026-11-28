import React from 'react';
import {gql, useMutation, useQuery} from '@apollo/client';
import {Table, TableBody, TableContainer, TableHead, TableRow, Typography} from '@mui/material';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import PersonAddIcon from '@mui/icons-material/PersonAdd';
import SmartToyTwoToneIcon from '@mui/icons-material/SmartToyTwoTone';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicChip} from '../../MythicComponents/MythicChip';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {
    MythicTableEmptyState, MythicTableErrorState, MythicTableLoadingState, MythicTableSearchEmptyState,
} from '../../MythicComponents/MythicStateDisplay';
import MythicStyledTableCell from '../../MythicComponents/MythicTableCell';
import {MythicClientSideTablePagination, useMythicClientPagination} from '../../MythicComponents/MythicTablePagination';
import {
    MythicSearchField, MythicTableToolbar, MythicTableToolbarGroup, MythicToolbarMenuItem, MythicToolbarSelect,
} from '../../MythicComponents/MythicTableToolbar';
import {snackActions} from '../../utilities/Snackbar';
import {toLocalTime} from '../../utilities/Time';
import {SettingsBotDialog, SettingsOperatorDialog} from './SettingsOperatorDialog';
import {SettingsOperatorDetails, SettingsOperatorStatus} from './SettingsOperatorDetails';

const GET_OPERATORS = gql`
    query SettingsOperators {
        operator(order_by: {username: asc, id: asc}) {
            id
            username
            email
            account_type
            admin
            active
            deleted
            creation_time
            last_login
            operation {
                id
                name
            }
        }
    }
`;

const CREATE_OPERATOR = gql`
    mutation SettingsCreateOperator($username: String!, $password: String!, $bot: Boolean!, $email: String) {
        createOperator(input: {username: $username, password: $password, bot: $bot, email: $email}) {
            id
            status
            error
        }
    }
`;

const columns = ['Operator', 'Status', 'Server role', 'Last login', ''];
const emptyOperators = [];

export function OperatorsTab({me, userIsAdmin}) {
    const [search, setSearch] = React.useState('');
    const [type, setType] = React.useState('all');
    const [status, setStatus] = React.useState('current');
    const [selectedId, setSelectedId] = React.useState(null);
    const [newAccountType, setNewAccountType] = React.useState(null);
    const detailsTrigger = React.useRef(null);
    const directoryHeading = React.useRef(null);
    const {data, loading, error, refetch} = useQuery(GET_OPERATORS, {
        fetchPolicy: 'network-only',
        context: {suppressErrorSnackbar: true},
    });
    const [createOperator] = useMutation(CREATE_OPERATOR, {context: {suppressErrorSnackbar: true}});
    const operators = data?.operator ?? emptyOperators;
    const selectedOperator = operators.find((operator) => operator.id === selectedId);
    const searchText = search.trim().toLowerCase();
    const visibleOperators = React.useMemo(() => operators.filter((operator) => {
        if (type !== 'all' && operator.account_type !== type) {
            return false;
        }
        const operatorStatus = operator.deleted ? 'deleted' : operator.active ? 'active' : 'inactive';
        if (status === 'current' ? operator.deleted : status !== 'all' && status !== operatorStatus) {
            return false;
        }
        return operator.username.toLowerCase().includes(searchText) || operator.email?.toLowerCase().includes(searchText);
    }), [operators, type, status, searchText]);
    const pagination = useMythicClientPagination({
        items: visibleOperators,
        resetKey: JSON.stringify([type, status, searchText]),
    });

    React.useEffect(() => {
        if (!selectedOperator && detailsTrigger.current) {
            const trigger = detailsTrigger.current;
            (trigger.isConnected ? trigger : directoryHeading.current)?.focus();
            detailsTrigger.current = null;
        }
    }, [selectedOperator]);

    const closeCreateDialog = () => setNewAccountType(null);
    const createAccount = async (username, password, email, bot) => {
        const {data} = await createOperator({variables: {username, password, email, bot}});
        const result = data?.createOperator;
        if (result?.status !== 'success') {
            throw new Error(result?.error || 'Unable to create the account.');
        }
        snackActions.success(bot ? 'Bot created' : 'Operator created');
        closeCreateDialog();
        refetch().catch(() => snackActions.warning('Unable to refresh the operator directory.'));
    };

    return (
        <div className="flex flex-column flex-fill gap-6 p-8 min-w-0 min-h-0">
            <MythicTableToolbar>
                <MythicTableToolbarGroup grow>
                    <MythicSearchField showLabel name="Search username or email" placeholder="Search username or email"
                                       value={search} onChange={(_, value) => setSearch(value)} />
                </MythicTableToolbarGroup>
                <MythicTableToolbarGroup>
                    <MythicToolbarSelect
                        value={type}
                        size={"full"}
                        onChange={(event) => setType(event.target.value)}
                        inputProps={{'aria-label': 'Account type'}}>
                        <MythicToolbarMenuItem value="all">All types</MythicToolbarMenuItem>
                        <MythicToolbarMenuItem value="user">Human</MythicToolbarMenuItem>
                        <MythicToolbarMenuItem value="bot">Bot</MythicToolbarMenuItem>
                    </MythicToolbarSelect>
                </MythicTableToolbarGroup>
                <MythicTableToolbarGroup>
                    <MythicToolbarSelect
                        value={status}
                        size={"full"}
                        onChange={(event) => setStatus(event.target.value)}
                        inputProps={{'aria-label': 'Account status'}}>
                        <MythicToolbarMenuItem value="current">Current accounts</MythicToolbarMenuItem>
                        <MythicToolbarMenuItem value="active">Active</MythicToolbarMenuItem>
                        <MythicToolbarMenuItem value="inactive">Inactive</MythicToolbarMenuItem>
                        <MythicToolbarMenuItem value="deleted">Deleted</MythicToolbarMenuItem>
                        <MythicToolbarMenuItem value="all">All accounts</MythicToolbarMenuItem>
                    </MythicToolbarSelect>
                </MythicTableToolbarGroup>
                {userIsAdmin && (
                    <div className="items-center flex flex-wrap gap-4">
                        <MythicActionButton
                            tone="success"
                            colorMode={"hover"}
                            icon={<SmartToyTwoToneIcon />}
                            onClick={() => setNewAccountType('bot')}>
                            Add bot
                        </MythicActionButton>
                        <MythicActionButton
                            tone="success"
                            colorMode="hover"
                            variant="contained"
                            icon={<PersonAddIcon />}
                            onClick={() => setNewAccountType('user')}>
                            Add operator
                        </MythicActionButton>
                    </div>
                )}
            </MythicTableToolbar>
            <TableContainer className="flex-fill min-h-0 overflow-auto rounded bg-surface border-subtle">
                <Table stickyHeader size="small" aria-label="Operator directory">
                    <TableHead>
                        <TableRow>
                            {columns.map((label) => <MythicStyledTableCell key={label} scope="col">{label}</MythicStyledTableCell>)}
                        </TableRow>
                    </TableHead>
                    <TableBody>
                        {loading && !data ? (
                            <MythicTableLoadingState colSpan={columns.length} columns={columns.length} compact title="Loading operators" />
                        ) : error ? (
                            <MythicTableErrorState colSpan={columns.length} compact title="Unable to load operators"
                                                  actionLabel="Retry" onAction={() => refetch()} />
                        ) : operators.length === 0 ? (
                            <MythicTableEmptyState colSpan={columns.length} compact title="No operators available" />
                        ) : visibleOperators.length === 0 ? (
                            <MythicTableSearchEmptyState colSpan={columns.length} compact title="No matching accounts"
                                                         description="Try a different search or filter." />
                        ) : pagination.pageData.map((operator) => (
                            <TableRow key={operator.id} hover selected={selectedId === operator.id}>
                                <MythicStyledTableCell scope="row" component="th">
                                    <div className="items-center flex flex-wrap gap-3">
                                        {operator.account_type === 'bot' &&
                                            <SmartToyTwoToneIcon />
                                        }
                                        <Typography className="text-sm font-700 wrap-anywhere">
                                            {operator.username}
                                        </Typography>
                                        {operator.id === me.user.user_id && <MythicChip compact tone="info" label="You" />}
                                    </div>
                                </MythicStyledTableCell>
                                <MythicStyledTableCell><SettingsOperatorStatus operator={operator} /></MythicStyledTableCell>
                                <MythicStyledTableCell>{operator.admin ? 'Global admin' : 'Operator'}</MythicStyledTableCell>
                                <MythicStyledTableCell>{operator.last_login ? toLocalTime(operator.last_login, me.user.view_utc_time) : 'Never'}</MythicStyledTableCell>
                                <MythicStyledTableCell align="right">
                                    <MythicActionButton iconOnly aria-label={`View details for ${operator.username}`}
                                                        icon={<ChevronRightIcon />} onClick={(event) => {
                                        detailsTrigger.current = event.currentTarget;
                                        setSelectedId(operator.id);
                                    }} />
                                </MythicStyledTableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </TableContainer>
            {!loading && !error && pagination.showPagination &&
                <MythicClientSideTablePagination className="flex-none" pagination={pagination} />
            }
            {selectedOperator && (
                <SettingsOperatorDetails key={selectedOperator.id} operator={selectedOperator} me={me} userIsAdmin={userIsAdmin}
                                         onClose={() => setSelectedId(null)} refreshOperators={refetch} />
            )}
            {userIsAdmin && newAccountType && (
                <MythicDialog open maxWidth="md" onClose={closeCreateDialog} innerDialog={
                    newAccountType === 'bot'
                        ? <SettingsBotDialog title="New Bot Account" handleClose={closeCreateDialog}
                                             onAccept={(username) => createAccount(username, '', undefined, true)} />
                        : <SettingsOperatorDialog title="New Operator" handleClose={closeCreateDialog}
                                                  onAccept={(_, username, _password, password, email) => createAccount(username, password, email, false)} />
                } />
            )}
        </div>
    );
}
