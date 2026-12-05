import React from 'react';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import DialogActions from '@mui/material/DialogActions';
import DialogTitle from '@mui/material/DialogTitle';
import Grid from '@mui/material/Grid';
import {useQuery, gql } from '@apollo/client';
import {CallbacksTabsTaskingInput} from "./CallbacksTabsTaskingInput";
import {snackActions} from "../../utilities/Snackbar";
import {useCallbackTaskSubmission} from "./useCallbackTaskSubmission";
import {CallbackPicker, useCallbackPickerSelection} from "./CallbackPicker";


const callbacksAndFeaturesQuery = gql`
query callbacksAndFeatures($payloadtype_id: Int!) {
  callback(where: {active: {_eq: true}, payload: {payloadtype: { id: {_eq: $payloadtype_id}}}}, order_by: {id: asc}) {
    id
    host
    user
    process_name
    description
    integrity_level
    pid
    display_id
    operation_id
    last_checkin
    ip
    dead
    mythictree_groups_string
    payload {
        payloadtype {
            agent_type
        }
    }
  }
}`;

export function CallbacksTabsTaskMultipleDialog({onClose, callback}) {
    const mountedRef = React.useRef(true);
    const {data, loading, error, refetch} = useQuery(callbacksAndFeaturesQuery, {variables: {payloadtype_id: callback.payload.payloadtype.id},
      fetchPolicy: "no-cache",
      notifyOnNetworkStatusChange: true,
      context: {suppressErrorSnackbar: true},
    });
    const {selectedRows, selection} = useCallbackPickerSelection(data?.callback);
    const canSubmit = selectedRows.length > 0 && !loading && !error;
    const operationID = callback.operation_id || data?.callback?.[0]?.operation_id;
    const {taskingInputProps, taskingDialogs} = useCallbackTaskSubmission({
        callbackID: callback.id,
        displayID: callback.display_id,
        payloadtype: callback.payload.payloadtype.name,
        payloadtype_id: callback.payload.payloadtype.id,
        operation_id: operationID,
        callbackDisplayIDs: canSubmit ? selectedRows.map(row => row.display_id) : [],
        onTaskCreated: (_id, {command, callback_display_ids}) => {
            snackActions.success(`Issued "${command}" to ${callback_display_ids.length} callbacks. This might take a while to process.`);
        },
    });
  return (
      <React.Fragment>
          <DialogTitle id="form-dialog-title">Task Multiple {callback.payload.payloadtype.name} Callbacks at Once</DialogTitle>
          <CallbackPicker
              includeAgent={false}
              rows={data?.callback}
              loading={loading}
              error={error}
              refetch={refetch}
              selection={selection}
              label={`Task multiple ${callback.payload.payloadtype.name} callbacks`}
          />
          <Grid size={12} className="px-6">
              <CallbacksTabsTaskingInput filterTasks={false} submitDisabled={!canSubmit} onSubmitFilter={()=>{}} {...taskingInputProps}
                                         payloadtype_name={callback.payload.payloadtype.name}
                                         hide_context={true}
                                         filterOptions={{}} callback_id={callback.id} callback_display_id={callback.display_id}
                                         operation_id={operationID}
                                         callback_os={callback.payload.os} parentMountedRef={mountedRef} />
          </Grid>
          {taskingDialogs}
          <DialogActions>
            <MythicActionButton colorMode="always" onClick={onClose} tone="primary" variant="contained">
              Cancel
            </MythicActionButton>
          </DialogActions>
      </React.Fragment>
  );
}
