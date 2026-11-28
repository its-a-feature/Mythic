import React from 'react';
import {Menu, MenuItem, Select, Table, TableBody, TableContainer, TableHead, TableRow, Typography} from '@mui/material';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicChip} from '../../MythicComponents/MythicChip';
import {MythicOperatorName} from '../../MythicComponents/MythicOperatorName';
import {
    MythicTableEmptyState, MythicTableSearchEmptyState,
} from '../../MythicComponents/MythicStateDisplay';
import {MythicStatusChip} from '../../MythicComponents/MythicStatusChip';
import MythicTableCell from '../../MythicComponents/MythicTableCell';
import {MythicClientSideTablePagination, useMythicClientPagination} from '../../MythicComponents/MythicTablePagination';
import {MythicSearchField, MythicTableToolbar, MythicTableToolbarGroup} from '../../MythicComponents/MythicTableToolbar';
import {assignmentRoleLabels} from './OperatorAssignmentDraft';

export function OperatorAssignmentRoster({
    assignments, blockLists, canEdit, busy, addButtonRef, onOpenPicker, onEdit, onRemove, onTransfer, onSetCurrent,
}) {
    const [search, setSearch] = React.useState('');
    const query = search.trim().toLowerCase();
    const filtered = assignments.filter(({operator}) => operator.username.toLowerCase().includes(query));
    const pagination = useMythicClientPagination({items: filtered, resetKey: query, resetOnCountChange: false});

    return (
        <>
            <MythicTableToolbar>
                <MythicTableToolbarGroup grow>
                    <MythicSearchField showLabel name="Search assigned operators"
                                       value={search} onChange={(_, value) => setSearch(value)} />
                </MythicTableToolbarGroup>
                {canEdit && (
                    <MythicTableToolbarGroup>
                        <MythicActionButton ref={addButtonRef} tone="primary" disabled={busy} aria-haspopup="dialog"
                                            onClick={onOpenPicker}>Add operators</MythicActionButton>
                    </MythicTableToolbarGroup>
                )}
            </MythicTableToolbar>
            <TableContainer className="mythic-dialog-table-wrap rounded bg-surface border-subtle">
                <Table stickyHeader size="small" role="table" aria-label="Assigned operators"
                       sx={{display: {xs: 'block', sm: 'table'}}}>
                    <TableHead sx={{display: {xs: 'none', sm: 'table-header-group'}}}>
                        <TableRow>
                            <MythicTableCell scope="col">Operator</MythicTableCell>
                            <MythicTableCell scope="col">Role</MythicTableCell>
                            <MythicTableCell scope="col">Command block list</MythicTableCell>
                            <MythicTableCell scope="col" align="right">Actions</MythicTableCell>
                        </TableRow>
                    </TableHead>
                    <TableBody role="rowgroup" sx={{display: {xs: 'block', sm: 'table-row-group'}}}>
                        {assignments.length === 0 ? (
                            <MythicTableEmptyState colSpan={4} compact title="No visible assignments" />
                        ) : pagination.pageData.length === 0 ? (
                            <MythicTableSearchEmptyState colSpan={4} compact title="No matching operators" />
                        ) : pagination.pageData.map((assignment) => (
                            <AssignmentRow key={assignment.operator.id} assignment={assignment} blockLists={blockLists}
                                           busy={busy} onEdit={onEdit} onRemove={onRemove} onTransfer={onTransfer}
                                           onSetCurrent={onSetCurrent} />
                        ))}
                    </TableBody>
                </Table>
            </TableContainer>
            <MythicClientSideTablePagination pagination={pagination} aria-label="Assigned operator pages" />
        </>
    );
}

function AssignmentRow({assignment, blockLists, busy, onEdit, onRemove, onTransfer, onSetCurrent}) {
    const {operator, role, blockListId, blockListName, editable, roleEditable, removable, transferable, canSetCurrent, change} = assignment;
    const [menuAnchor, setMenuAnchor] = React.useState(null);
    const menuId = React.useId();
    const blockList = blockLists.find(({name}) => name === blockListName);
    const selectBlockListId = blockList?.id ?? blockListId;
    const closeMenu = () => setMenuAnchor(null);
    const run = (action) => {
        closeMenu();
        action(operator);
    };
    return (
        <TableRow hover role="row" sx={{
            display: {xs: 'grid', sm: 'table-row'},
            gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr) auto',
            borderBottom: {xs: 1, sm: 0},
            borderColor: 'divider',
            '& > .MuiTableCell-root': {borderBottomWidth: {xs: 0, sm: 1}},
        }}>
            <MythicTableCell role="rowheader" scope="row" component="th" sx={{gridColumn: '1 / 3', alignSelf: 'center'}}>
                <div className="flex flex-wrap items-center gap-3">
                    <MythicOperatorName operator={operator} />
                    {(operator.deleted || !operator.active) &&
                        <MythicStatusChip compact status={operator.deleted ? 'deleted' : 'inactive'} />}
                    {change && <MythicChip compact label={change} tone={change === 'Added' ? 'success' : 'info'} />}
                </div>
            </MythicTableCell>
            <MythicTableCell role="cell" sx={{gridArea: '2 / 1', minWidth: 0}}>
                <MobileLabel>Role</MobileLabel>
                {role === 'lead' ? <MythicStatusChip compact status="active" label="Lead" /> : roleEditable ? (
                    <Select fullWidth size="small" value={role} disabled={busy}
                            inputProps={{'aria-label': `Role for ${operator.username}`}}
                            onChange={(event) => onEdit(operator.id, {role: event.target.value})}>
                        <MenuItem value="operator">Operator</MenuItem>
                        <MenuItem value="spectator">Spectator</MenuItem>
                    </Select>
                ) : assignmentRoleLabels[role] ?? role}
            </MythicTableCell>
            <MythicTableCell role="cell" sx={{gridArea: '2 / 2 / 3 / -1', minWidth: 0}}>
                <MobileLabel>Command block list</MobileLabel>
                {editable ? (
                    <Select fullWidth size="small" value={selectBlockListId} disabled={busy}
                            inputProps={{'aria-label': `Command block list for ${operator.username}`}}
                            onChange={(event) => onEdit(operator.id, {blockListId: event.target.value})}>
                        <MenuItem value={0}>None</MenuItem>
                        {blockListId !== 0 && !blockList && <MenuItem value={blockListId}>{blockListName}</MenuItem>}
                        {blockLists.map(({id, name}) => <MenuItem key={id} value={id}>{name}</MenuItem>)}
                    </Select>
                ) : blockListName ?? 'None'}
            </MythicTableCell>
            <MythicTableCell role="cell" align="right" sx={{gridArea: '1 / 3'}}>
                {(removable || transferable || canSetCurrent) && (
                    <MythicActionButton iconOnly icon={<MoreVertIcon />} disabled={busy}
                                        aria-label={`Actions for ${operator.username}`} aria-haspopup="menu"
                                        aria-expanded={Boolean(menuAnchor)} aria-controls={menuAnchor ? menuId : undefined}
                                        onClick={(event) => setMenuAnchor(event.currentTarget)} />
                )}
                {menuAnchor && (
                    <Menu anchorEl={menuAnchor} open onClose={closeMenu} slotProps={{list: {id: menuId}}}>
                        {removable && <MenuItem onClick={() => run(onRemove)}>Remove assignment</MenuItem>}
                        {transferable && <MenuItem onClick={() => run(onTransfer)}>Transfer lead</MenuItem>}
                        {canSetCurrent && <MenuItem onClick={() => run(onSetCurrent)}>Set as current operation</MenuItem>}
                    </Menu>
                )}
            </MythicTableCell>
        </TableRow>
    );
}

function MobileLabel({children}) {
    return (
        <Typography component="span" className="text-xs font-650 text-muted"
                    sx={{display: {xs: 'block', sm: 'none'}}}>{children}</Typography>
    );
}
