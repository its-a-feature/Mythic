import React from 'react';
import {gql, useQuery} from '@apollo/client';
import {Box, DialogContent, DialogContentText, Menu, MenuItem, Typography} from '@mui/material';
import FilterAltOutlinedIcon from '@mui/icons-material/FilterAltOutlined';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialog} from '../../MythicComponents/MythicDialogBase';
import {MythicDialogBody} from '../../MythicComponents/MythicDialogLayout';
import MythicResizableGrid from '../../MythicComponents/MythicResizableGrid';
import {
    GridColumnFilterDialog, getUpdatedGridFilterOptions, gridValuePassesFilter,
} from '../../MythicComponents/MythicResizableGrid/GridColumnFilterDialog';
import {MythicEmptyState, MythicErrorState, MythicLoadingState, MythicSearchEmptyState} from '../../MythicComponents/MythicStateDisplay';
import {MythicTableToolbar, MythicToolbarToggle} from '../../MythicComponents/MythicTableToolbar';
import {CallbacksTableIPCell, CallbacksTableLastCheckinCell, CallbacksTablePayloadTypeCell} from './CallbacksTableRow';
import {GetComputedFontSize, GetMythicSetting} from "../../MythicComponents/MythicSavedUserSetting";
import {operatorSettingDefaults} from "../../../cache";
import {ipCompare} from "./CallbacksTable";

const emptyRows = [];
const emptyIds = new Set();
const activeCallbacks = gql`
query callbacksAndFeatures {
    callback(where: {active: {_eq: true}}, order_by: {id: asc}) {
        id
        display_id
        host
        ip
        user
        process_name
        pid
        description
        last_checkin
        dead
        payload {
            payloadtype {
                name
                id
                agent_type
            }
        }
        mythictree_groups_string
    }
}
`;

export function useActiveCallbackPickerRows() {
    const {data, loading, error, refetch} = useQuery(activeCallbacks, {
        fetchPolicy: 'no-cache', notifyOnNetworkStatusChange: true, context: {suppressErrorSnackbar: true},
    });
    return {rows: data?.callback ?? emptyRows, loading, error, refetch};
}

export function useCallbackPickerSelection(rows = emptyRows) {
    const [ids, setIds] = React.useState(() => new Set());
    const eligibleIds = React.useMemo(() => new Set(rows.map(({id}) => id)), [rows]);
    React.useEffect(() => {
        setIds((previous) => {
            const next = new Set([...previous].filter((id) => eligibleIds.has(id)));
            return next.size === previous.size ? previous : next;
        });
    }, [eligibleIds]);

    const selectedRows = React.useMemo(() =>
        rows.filter(({id}) => ids.has(id)),
        [ids, rows]);
    const selectedIds = React.useMemo(() =>
        new Set(selectedRows.map(({id}) => id)),
        [selectedRows]);
    return {selectedRows, selection: {selectedIds, onChange: setIds}};
}


const columns = [
    {key: 'display_id', name: 'ID', width: 80},
    {key: 'host', name: 'Host', width: 130, fillWidth: true},
    {key: 'user', name: 'User', width: 120, fillWidth: true},
    {key: 'pid', name: 'PID', width: 80},
    {key: 'description', name: 'Description', width: 180, fillWidth: true},
    {key: 'ip', name: 'IP', width: 160, filterValue: ({ip}) => ip,
        render: (row) => <CallbacksTableIPCell rowData={row} cellData={row.ip} />},
    {key: 'last_checkin', name: 'Checkin', width: 120, getValue: (row) => Date.parse(row.last_checkin),
        filterValue: (row) => row.last_checkin,
        render: (row) => <CallbacksTableLastCheckinCell rowData={row} />},
    {key: 'agent', name: 'Agent', width: 110, getValue: (row) => row.payload?.payloadtype?.name,
        render: (row) => <CallbacksTablePayloadTypeCell rowData={row} />},
    {key: 'mythictree_groups_string', name: 'Groups', width: 120, fillWidth: true},
];
const columnsWithoutAgent = columns.filter(({key}) => key !== 'agent');
const getColumnValue = (column, row) => column.getValue ? column.getValue(row) : row[column.key];
const compareValues = (a, b, sortKey) =>
    typeof a === 'number' && typeof b === 'number' ? a - b : sortKey === "ip" ? ipCompare(a, b) :
        String(a ?? '').localeCompare(String(b ?? ''), undefined, {numeric: true, sensitivity: 'base'});

export function CallbackPicker({
    rows = emptyRows, loading, error, refetch, selection, onActivate, includeAgent = true,
    sortByCheckin = false, label,
}) {
    const [sort, setSort] = React.useState(() => sortByCheckin ?
        {key: 'last_checkin', direction: 'ASC'} : {key: 'display_id', direction: 'DESC'});
    const [filters, setFilters] = React.useState({});
    const [virtualizedTablePadding, setVirtualizedTablePadding] = React.useState(8);
    const [selectedOnly, setSelectedOnly] = React.useState(false);
    const [filterAnchor, setFilterAnchor] = React.useState(null);
    const [filterColumn, setFilterColumn] = React.useState(null);
    const gridRef = React.useRef(null);
    const filterButton = React.useRef(null);
    const restoreFilterFocus = React.useRef(false);
    const availableColumns = includeAgent ? columns : columnsWithoutAgent;
    const selectedIds = selection?.selectedIds ?? emptyIds;

    const sortedRows = React.useMemo(() => {
        const column = availableColumns.find(({key}) => key === sort.key);
        const direction = sort.direction === 'ASC' ? 1 : -1;
        return [...rows].sort((a, b) => direction * compareValues(getColumnValue(column, a), getColumnValue(column, b), sort.key));
    }, [availableColumns, rows, sort]);
    const filteredRows = React.useMemo(() => {
        const activeFilters = availableColumns.filter(({key}) => filters[key]);
        return sortedRows.filter((row) => activeFilters.every((column) =>
            gridValuePassesFilter(column.filterValue ? column.filterValue(row) : getColumnValue(column, row), filters[column.key])
        ));
    }, [availableColumns, filters, sortedRows]);
    const visibleRows = React.useMemo(() => selectedOnly ? sortedRows.filter(({id}) => selectedIds.has(id)) :
        filteredRows, [filteredRows, selectedIds, selectedOnly, sortedRows]);
    const hiddenSelectedCount = selectedOnly ? 0 :
        selectedIds.size - filteredRows.reduce((count, {id}) => count + Number(selectedIds.has(id)), 0);
    const rowsById = React.useMemo(() => new Map(rows.map((row) => [row.id, row])), [rows]);
    const rowIds = React.useMemo(() => visibleRows.map(({id}) => id), [visibleRows]);
    const filteredColumnKeys = selectedOnly ? [] : Object.keys(filters);
    const items = React.useMemo(() => visibleRows.map((row) => availableColumns.map((column) => {
        if (onActivate && column.key === 'display_id') {
            return (
                <MythicActionButton key={column.key} compact variant="text" type="button"
                                    aria-label={`Open callback ${row.display_id} ${row.user ?? ''}@${row.host ?? ''}`}
                                    onClick={(event) => {
                                        event.stopPropagation();
                                        onActivate(row);
                                    }}>{row.display_id}</MythicActionButton>
            );
        }
        return column.render ? column.render(row) :
            <span key={column.key} className="min-w-0 truncate">{getColumnValue(column, row)}</span>;
    })), [availableColumns, onActivate, visibleRows]);

    React.useEffect(() => {
        gridRef.current?.scrollTo({scrollTop: 0});
    }, [filters, selectedOnly, sort]);
    React.useLayoutEffect(() => {
        if (!filterColumn && restoreFilterFocus.current) {
            restoreFilterFocus.current = false;
            filterButton.current?.focus();
        }
    }, [filterColumn]);
    React.useEffect( () => {
        try {
            const storageItem = GetMythicSetting({setting_name: "virtualizedTablePadding", default_value: operatorSettingDefaults.virtualizedTablePadding});
            if(storageItem !== null){
                setVirtualizedTablePadding(parseInt(storageItem));
            }
        }catch(error){
            console.log("Failed to load virtualizedTablePadding", error);
        }
    }, [])
    const changeSort = (_, index) => {
        const key = availableColumns[index].key;
        setSort((previous) => ({key, direction: previous.key === key && previous.direction === 'ASC' ? 'DESC' : 'ASC'}));
    };
    const openFilter = (column) => {
        restoreFilterFocus.current = true;
        setFilterAnchor(null);
        setFilterColumn(column);
    };
    const closeFilter = () => setFilterColumn(null);
    const clearSelection = () => {
        selection.onChange(new Set());
        setSelectedOnly(false);
    };

    return (
        <DialogContent dividers className="flex flex-column min-h-0">
            <MythicDialogBody compact className="flex-fill min-h-0">
                <DialogContentText className="flex-none">Last check-in data reflects when this dialog opened.</DialogContentText>
                <MythicTableToolbar>
                    {filteredColumnKeys.length > 0 && (
                        <MythicActionButton onClick={() => setFilters({})}>Clear filters</MythicActionButton>
                    )}
                    {selection && (
                        <>
                            <MythicToolbarToggle label="Selected only" checked={selectedOnly}
                                onClick={() => setSelectedOnly((value) => !value)} />
                            <MythicActionButton disabled={!selectedIds.size} onClick={clearSelection}>Clear selection</MythicActionButton>
                        </>
                    )}
                </MythicTableToolbar>
                <Box className="min-w-0" sx={{flex: '1 1 min(60vh, 42rem)', minHeight: '8rem'}}>
                    {loading ? <MythicLoadingState title="Loading callbacks" /> : error ? (
                        <MythicErrorState title="Unable to load callbacks" actionLabel="Retry"
                                          onAction={() => refetch().catch(() => {})} />
                    ) : !rows.length ? <MythicEmptyState title="No active callbacks available" /> : !visibleRows.length ? (
                        <MythicSearchEmptyState title={selectedOnly ? 'No callbacks selected' : 'No callbacks match the filters'} />
                    ) : (
                        <MythicResizableGrid
                            ariaLabel={label}
                            callbackTableGridRef={gridRef}
                            columns={availableColumns}
                            items={items}
                            rowIds={rowIds}
                            rowHeight={GetComputedFontSize() + virtualizedTablePadding}
                            headerRowHeight={32}
                            filteredColumnKeys={filteredColumnKeys}
                            sortIndicatorIndex={availableColumns.findIndex(({key}) => key === sort.key)}
                            sortDirection={sort.direction}
                            onClickHeader={changeSort}
                            contextMenuOptions={selectedOnly ? undefined : [{name: 'Filter Column', type: 'item',
                                click: ({columnIndex}) => openFilter(availableColumns[columnIndex])}]}
                            onRowClick={onActivate ? ({rowId}) => onActivate(rowsById.get(rowId)) : undefined}
                            selection={selection ? {
                                ...selection, allLabel: 'Select all matching callbacks',
                                getRowLabel: (id) => `Select callback ${rowsById.get(id).display_id}`,
                            } : undefined} />
                    )}
                </Box>
                {selection && (
                    <Typography className="flex-none text-sm text-muted" role="status">
                        {selectedIds.size} selected{hiddenSelectedCount > 0 && ` · ${hiddenSelectedCount} hidden by filters`}
                    </Typography>
                )}
            </MythicDialogBody>
            {Boolean(filterAnchor) &&
                <Menu anchorEl={filterAnchor} open={Boolean(filterAnchor)} onClose={() => setFilterAnchor(null)}>
                    {availableColumns.map((column) => (
                        <MenuItem key={column.key} onClick={() => openFilter(column)}>{column.name}</MenuItem>
                    ))}
                </Menu>
            }
            {filterColumn && (
                <MythicDialog open maxWidth="sm" onClose={closeFilter} innerDialog={
                    <GridColumnFilterDialog selectedColumn={filterColumn} filterValue={filters[filterColumn.key]}
                        onClose={closeFilter} onSubmit={(value) => {
                            setFilters((current) => getUpdatedGridFilterOptions(current, filterColumn.key, value));
                        }} />
                } />
            )}
        </DialogContent>
    );
}
