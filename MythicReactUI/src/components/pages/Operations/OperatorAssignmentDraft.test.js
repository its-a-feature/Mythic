import {saveAssignmentDraft} from './OperatorAssignmentDraft';

const member = (operator_id, view_mode, blockListId = 0) => ({
    operator_id, view_mode, disabledcommandsprofile: blockListId ? {id: blockListId} : null,
});
const operation = (leadId, ...operatoroperations) => ({admin: {id: leadId}, operatoroperations});

test('a global admin transfers first and retries only edits that are still pending', async () => {
    let server = operation(1, member(1, 'lead'), member(2, 'operator'));
    const saveLead = jest.fn(async () => {
        server = operation(4, member(1, 'operator'), member(2, 'operator'), member(4, 'lead'));
    });
    const saveMembers = jest.fn(async () => {
        server = operation(4, member(2, 'operator'), member(4, 'lead'));
        throw new Error('Membership update interrupted');
    });
    const options = {operationId: 7, globalAdmin: true, userId: 1, reload: async () => server, saveLead, saveMembers};
    const draft = {leadId: 4, edits: new Map([
        [1, {remove: true}],
        [2, {role: 'spectator', blockListId: 12}],
        [4, {add: true}],
    ])};
    const first = await saveAssignmentDraft({...options, draft});
    expect(saveMembers).toHaveBeenCalledWith({
        operation_id: 7, add_users: [], remove_users: [1], operators: [], spectators: [2],
        disabledCommands: [{user_id: 2, disabled_command_profile_id: 12}],
    });
    expect(first.error).toBe('Membership update interrupted');
    expect(first.remaining).toEqual({leadId: null, edits: new Map([[2, {role: 'spectator', blockListId: 12}]])});

    saveMembers.mockImplementationOnce(async () => {
        server = operation(4, member(2, 'spectator', 12), member(4, 'lead'));
    });
    const second = await saveAssignmentDraft({...options, draft: first.remaining});
    expect(saveLead).toHaveBeenCalledTimes(1);
    expect(saveMembers.mock.calls[1][0].remove_users).toEqual([]);
    expect(second.remaining).toEqual({leadId: null, edits: new Map()});
});

test('an operation lead finishes all membership changes before transferring the lead', async () => {
    let server = operation(1, member(1, 'lead'), member(2, 'operator', 12));
    const saveMembers = jest.fn(async () => {
        server = operation(1, member(1, 'lead'), member(2, 'spectator', 12));
    });
    const saveLead = jest.fn(async () => {
        server = operation(4, member(1, 'operator'), member(2, 'spectator'), member(4, 'lead'));
    });
    const options = {operationId: 7, globalAdmin: false, userId: 1, reload: async () => server, saveLead, saveMembers};
    const draft = {leadId: 4, edits: new Map([[2, {role: 'spectator', blockListId: 0}]])};
    const first = await saveAssignmentDraft({...options, draft});
    expect(saveLead).not.toHaveBeenCalled();
    expect(first.remaining).toEqual({leadId: 4, edits: new Map([[2, {blockListId: 0}]])});
    expect(saveMembers.mock.calls[0][0].disabledCommands).toEqual([{user_id: 2, disabled_command_profile_id: 0}]);

    saveMembers.mockImplementationOnce(async () => {
        server = operation(1, member(1, 'lead'), member(2, 'spectator'));
    });
    const second = await saveAssignmentDraft({...options, draft: first.remaining});
    expect(saveLead).toHaveBeenCalledWith(4);
    expect(second.remaining).toEqual({leadId: null, edits: new Map()});
});

test('a retry reloads the server before repeating an unverified write', async () => {
    let server = operation(1, member(1, 'lead'), member(2, 'operator'));
    const reload = jest.fn(async () => server).mockImplementationOnce(async () => server)
        .mockRejectedValueOnce(new Error('Network timeout'));
    const saveMembers = jest.fn(async () => {
        server = operation(1, member(1, 'lead'), member(2, 'spectator'));
    });
    const options = {
        operationId: 7, globalAdmin: true, userId: 1, reload, saveLead: jest.fn(), saveMembers,
        draft: {leadId: null, edits: new Map([[2, {role: 'spectator'}]])},
    };
    const first = await saveAssignmentDraft(options);
    expect(first.remaining).toBeUndefined();
    expect(first.error).toMatch(/Unable to verify/);
    const second = await saveAssignmentDraft(options);
    expect(saveMembers).toHaveBeenCalledTimes(1);
    expect(second.remaining).toEqual({leadId: null, edits: new Map()});
});
