import React from 'react';
import {DialogTitle} from '@mui/material';
import {MythicDialogButton, MythicDialogFooter} from '../../MythicComponents/MythicDialogLayout';
import {CallbackPicker, useActiveCallbackPickerRows} from './CallbackPicker';

export function CallbacksTabsOpenMultipleDialog({onClose, tabType, onOpenTabs}) {
    const query = useActiveCallbackPickerRows();

    return (
        <>
            <DialogTitle id="form-dialog-title">Select Callback to open {tabType} tab</DialogTitle>
            <CallbackPicker {...query} label={`Open ${tabType} callback`} onActivate={(row) => onOpenTabs([row])} />
            <MythicDialogFooter>
                <MythicDialogButton onClick={onClose}>Close</MythicDialogButton>
            </MythicDialogFooter>
        </>
    );
}
