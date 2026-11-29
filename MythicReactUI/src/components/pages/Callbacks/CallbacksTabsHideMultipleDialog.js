import React from 'react';
import {useMutation} from '@apollo/client';
import {DialogTitle} from '@mui/material';
import {MythicDialogButton, MythicDialogFooter} from '../../MythicComponents/MythicDialogLayout';
import {snackActions} from '../../utilities/Snackbar';
import {hideCallbacksMutation} from './CallbackMutations';
import {CallbackPicker, useActiveCallbackPickerRows, useCallbackPickerSelection} from './CallbackPicker';

export function CallbacksTabsHideMultipleDialog({onClose}) {
    const query = useActiveCallbackPickerRows();
    const {selectedRows, selection} = useCallbackPickerSelection(query.rows);
    const [hideCallbacks, {loading: hiding}] = useMutation(hideCallbacksMutation, {
        onCompleted: () => {
            snackActions.success('Successfully hid callbacks!');
            onClose();
        },
        onError: (error) => {
            snackActions.error(error.message);
            onClose();
        },
    });
    const hideSelected = () => {
        if (!selectedRows.length || hiding) return;
        snackActions.info('Hiding callbacks...');
        hideCallbacks({variables: {callback_display_ids: selectedRows.map(({display_id}) => display_id)}});
    };

    return (
        <>
            <DialogTitle id="form-dialog-title">Hide Multiple Callbacks at Once</DialogTitle>
            <CallbackPicker {...query} selection={selection} sortByCheckin label="Hide multiple callbacks" />
            <MythicDialogFooter>
                <MythicDialogButton onClick={onClose}>Close</MythicDialogButton>
                <MythicDialogButton intent="warning" disabled={!selectedRows.length || query.loading || Boolean(query.error) || hiding}
                                    onClick={hideSelected}>Hide</MythicDialogButton>
            </MythicDialogFooter>
        </>
    );
}

export function CallbacksTabsSelectMultipleDialog({onClose, onSubmit}) {
    const query = useActiveCallbackPickerRows();
    const {selectedRows, selection} = useCallbackPickerSelection(query.rows);
    const canSubmit = selectedRows.length > 0 && !query.loading && !query.error;

    return (
        <>
            <DialogTitle id="form-dialog-title">Select Multiple Callbacks</DialogTitle>
            <CallbackPicker {...query} selection={selection} label="Select multiple callbacks" />
            <MythicDialogFooter>
                <MythicDialogButton onClick={onClose}>Close</MythicDialogButton>
                <MythicDialogButton intent="warning" disabled={!canSubmit}
                                    onClick={() => onSubmit(selectedRows)}>Use Selection</MythicDialogButton>
            </MythicDialogFooter>
        </>
    );
}
