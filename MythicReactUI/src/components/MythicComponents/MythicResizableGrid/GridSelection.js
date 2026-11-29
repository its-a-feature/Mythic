import React from 'react';
import Checkbox from '@mui/material/Checkbox';

export function getGridSelectionState(rowIds, selectedIds) {
    const selectedCount = rowIds.reduce((count, id) => count + Number(selectedIds.has(id)), 0);
    return {
        checked: selectedCount > 0 && selectedCount === rowIds.length,
        indeterminate: selectedCount > 0 && selectedCount < rowIds.length,
    };
}

export function setGridRowsSelected(selectedIds, rowIds, checked) {
    const next = new Set(selectedIds);
    for (const id of rowIds) {
        if (checked) next.add(id);
        else next.delete(id);
    }
    return next;
}

export function GridSelectionCheckbox({label, checked, indeterminate = false, onChange}) {
    return (
        <Checkbox className="p-0" size="small" color="primary" checked={checked} indeterminate={indeterminate}
                  slotProps={{input: {'aria-label': label, 'aria-checked': indeterminate ? 'mixed' : checked}}}
                  onClick={(event) => event.stopPropagation()} onChange={(_, next) => onChange(next)} />
    );
}
