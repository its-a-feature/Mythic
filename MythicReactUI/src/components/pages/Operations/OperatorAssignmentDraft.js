export const assignmentRoleLabels = {lead: 'Lead', operator: 'Operator', spectator: 'Spectator'};

export function getSavedAssignments(operation) {
    return new Map(operation?.operatoroperations.map(({operator_id, view_mode, disabledcommandsprofile}) => [
        operator_id,
        {role: view_mode, blockListId: disabledcommandsprofile?.id ?? 0},
    ]));
}

export function getPendingAssignments(edits, saved) {
    const pending = new Map();
    for (const [id, edit] of edits) {
        const original = saved.get(id);
        if (edit.remove) {
            if (original) pending.set(id, {remove: true});
            continue;
        }
        const difference = {};
        if (edit.add && !original) difference.add = true;
        if (edit.role !== undefined && edit.role !== original?.role) difference.role = edit.role;
        if (edit.blockListId !== undefined && edit.blockListId !== (original?.blockListId ?? 0)) {
            difference.blockListId = edit.blockListId;
        }
        if (Object.keys(difference).length) pending.set(id, difference);
    }
    return pending;
}

export function getPendingLead(draftLeadId, operation, saved) {
    if (draftLeadId === operation?.admin?.id && saved.get(draftLeadId)?.role === 'lead') return null;
    return draftLeadId;
}

export function getAssignmentVariables(operationId, pending, saved, leadId) {
    const variables = {
        operation_id: operationId, add_users: [], remove_users: [], operators: [], spectators: [], disabledCommands: [],
    };
    for (const [id, edit] of pending) {
        if (edit.remove) {
            variables.remove_users.push(id);
            continue;
        }
        if (edit.add) variables.add_users.push(id);
        if (!edit.add && !saved.has(id)) throw new Error('An edited operator is no longer assigned. Review the remaining changes.');
        if (id !== leadId) {
            if (edit.role === 'operator') variables.operators.push(id);
            if (edit.role === 'spectator') variables.spectators.push(id);
        }
        if (edit.blockListId !== undefined) {
            variables.disabledCommands.push({user_id: id, disabled_command_profile_id: edit.blockListId});
        }
    }
    return variables;
}

export async function saveAssignmentDraft({draft, operationId, globalAdmin, userId, reload, saveLead, saveMembers}) {
    let operation;
    let attemptedWrite = false;
    let error;
    try {
        operation = await reload();
        let saved = getSavedAssignments(operation);
        const lead = getPendingLead(draft.leadId, operation, saved);
        if (!globalAdmin && operation.admin?.id !== userId) {
            throw new Error('Only the operation lead or a global admin can save assignments.');
        }

        // Global admins retain access after a transfer. Operation leads must finish their member edits first.
        if (lead !== null && globalAdmin) {
            attemptedWrite = true;
            await saveLead(lead);
            operation = await reload();
            saved = getSavedAssignments(operation);
            if (getPendingLead(lead, operation, saved) !== null) {
                throw new Error('The lead transfer has not been applied.');
            }
        }

        const edits = getPendingAssignments(draft.edits, saved);
        const variables = getAssignmentVariables(operationId, edits, saved, operation.admin?.id);
        if (Object.values(variables).some((value) => Array.isArray(value) && value.length)) {
            attemptedWrite = true;
            await saveMembers(variables);
            if (lead !== null && !globalAdmin) {
                operation = await reload();
                if (getPendingAssignments(draft.edits, getSavedAssignments(operation)).size) {
                    throw new Error('Some assignment changes must be saved before transferring the lead.');
                }
            }
        }
        if (lead !== null && !globalAdmin) {
            attemptedWrite = true;
            await saveLead(lead);
        }
    } catch (cause) {
        error = cause.message;
    }

    if (attemptedWrite) {
        try {
            operation = await reload();
        } catch {
            return {attemptedWrite, error: 'Unable to verify the saved assignments. Save changes to check again.'};
        }
    }
    if (!operation) return {attemptedWrite, error};
    const saved = getSavedAssignments(operation);
    return {
        attemptedWrite,
        error,
        remaining: {edits: getPendingAssignments(draft.edits, saved), leadId: getPendingLead(draft.leadId, operation, saved)},
    };
}
