import React from 'react';
import {List, ListItem, Typography} from '@mui/material';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicOperatorName} from '../../MythicComponents/MythicOperatorName';
import {MythicEmptyState} from '../../MythicComponents/MythicStateDisplay';
import {assignmentRoleLabels as roles} from './OperatorAssignmentDraft';

export function OperatorAssignmentReview({
    edits, leadId, currentLead, accounts, saved, blockListNames, busy, undoMember, undoLead,
}) {
    if (!edits.size && leadId === null) {
        return <MythicEmptyState compact title="No pending changes" />;
    }
    const blockListLabel = (id) => id ? blockListNames.get(id) ?? 'Unavailable list' : 'None';
    const nextLead = accounts.get(leadId);

    return (
        <List disablePadding className="flex flex-column gap-4" aria-label="Pending assignment changes">
            {leadId !== null && (
                <ChangeRow title="Transfer lead" busy={busy} onUndo={undoLead} undoLabel="Undo lead transfer">
                    {currentLead?.id === leadId || !currentLead ? 'Lead: ' : `${currentLead.username} → `}
                    {nextLead?.username ?? `Operator ${leadId}`}
                </ChangeRow>
            )}
            {Array.from(edits, ([id, edit]) => {
                const operator = accounts.get(id);
                const original = saved.get(id);
                const details = [];
                if (edit.remove) details.push('Remove assignment');
                if (edit.add) details.push(id === leadId ? 'Add assignment' : `Add as ${roles[edit.role ?? 'operator']}`);
                if (!edit.add && edit.role) {
                    const before = roles[original?.role] ?? 'Unassigned';
                    details.push(`Role: ${before} → ${roles[edit.role]}`);
                }
                if (edit.blockListId !== undefined) {
                    details.push(`Command block list: ${blockListLabel(original?.blockListId)} → ${blockListLabel(edit.blockListId)}`);
                }
                return (
                    <ChangeRow key={id} title={operator ? <MythicOperatorName operator={operator} /> : `Operator ${id}`}
                               busy={busy} onUndo={() => undoMember(id)}
                               undoLabel={`Undo changes for ${operator?.username ?? `operator ${id}`}`}>
                        {details.map((detail) => <div key={detail}>{detail}</div>)}
                    </ChangeRow>
                );
            })}
        </List>
    );
}

function ChangeRow({title, children, busy, onUndo, undoLabel}) {
    return (
        <ListItem disableGutters className="bg-surface-muted border-subtle rounded">
            <div className="flex items-center justify-between gap-4 w-full px-6">
                <div className="min-w-0 wrap-anywhere">
                    <Typography className="text-sm font-700">{title}</Typography>
                    <Typography component="div" className="text-sm text-muted">{children}</Typography>
                </div>
                <MythicActionButton disabled={busy} variant="text" tone="primary" aria-label={undoLabel}
                                    onClick={onUndo}>Undo</MythicActionButton>
            </div>
        </ListItem>
    );
}
