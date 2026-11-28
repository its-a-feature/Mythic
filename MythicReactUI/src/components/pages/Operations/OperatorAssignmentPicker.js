import React from 'react';
import {Checkbox, DialogContent, FormControlLabel, List, ListItem} from '@mui/material';
import {MythicDialogBody, MythicDialogButton, MythicDialogFooter} from '../../MythicComponents/MythicDialogLayout';
import {MythicOperatorName} from '../../MythicComponents/MythicOperatorName';
import {MythicEmptyState, MythicSearchEmptyState} from '../../MythicComponents/MythicStateDisplay';
import {MythicSearchField} from '../../MythicComponents/MythicTableToolbar';

export function OperatorAssignmentPicker({operators, onAdd, onClose}) {
    const [search, setSearch] = React.useState('');
    const [selected, setSelected] = React.useState(() => new Set());
    const query = search.trim().toLowerCase();
    const eligibleSelection = operators.filter(({id}) => selected.has(id));
    const matches = operators.filter(({username}) => username.toLowerCase().includes(query));

    const toggle = (id, checked) => {
        setSelected((previous) => {
            const next = new Set(previous);
            if (checked) next.add(id);
            else next.delete(id);
            return next;
        });
    };

    return (
        <>
            <DialogContent dividers>
                <MythicDialogBody compact>
                    <MythicSearchField autoFocus showLabel name="Search available operators"
                                       value={search} onChange={(_, value) => setSearch(value)} />
                    {operators.length === 0 ? (
                        <MythicEmptyState compact title="No operators available to add" />
                    ) : matches.length === 0 ? (
                        <MythicSearchEmptyState compact title="No matching operators" />
                    ) : (
                        <List disablePadding className="mythic-dialog-table-wrap overflow-auto" aria-label="Available operators">
                            {matches.map((operator) => (
                                <ListItem key={operator.id} disablePadding>
                                    <FormControlLabel className="w-full"
                                                      control={<Checkbox size="small" checked={selected.has(operator.id)}
                                                                         onChange={(_, checked) => toggle(operator.id, checked)} />}
                                                      label={<MythicOperatorName operator={operator} />} />
                                </ListItem>
                            ))}
                        </List>
                    )}
                </MythicDialogBody>
            </DialogContent>
            <MythicDialogFooter>
                <MythicDialogButton onClick={onClose}>Back to roster</MythicDialogButton>
                <MythicDialogButton intent="primary" disabled={eligibleSelection.length === 0}
                                    onClick={() => onAdd(eligibleSelection)}>
                    {eligibleSelection.length ? `Add ${eligibleSelection.length} to draft` : 'Add to draft'}
                </MythicDialogButton>
            </MythicDialogFooter>
        </>
    );
}
