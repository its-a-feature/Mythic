import React from 'react';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import { snackActions } from '../../utilities/Snackbar';
import {DragAndDropFileUpload} from "../Callbacks/TaskParametersDialogRow";
import {
  MythicDialogBody,
  MythicDialogButton,
  MythicDialogFooter,
  MythicDialogSection
} from '../../MythicComponents/MythicDialogLayout';
import {UploadEventFile} from "../../MythicComponents/MythicFileUpload";

export function ImportEventingWorkflowDialog(props) {
    const [fileValues, setFileValues] = React.useState(null);
    const onCommitSubmit = async () => {
        for(let i = 0; i < fileValues.length; i++){
            let uploadStatus = await UploadEventFile(fileValues[i], "New Eventing Workflow");
            if(!uploadStatus){
                snackActions.error("Failed to upload file");
                continue
            }
            if(uploadStatus.status === "error"){
                snackActions.error(uploadStatus.error);
            }
        }
      props.onClose();
    }
    const onFileChange = (evt) => {
        setFileValues(evt);
    }
  return (
    <React.Fragment>
        <DialogTitle id="form-dialog-title">Import Eventing Workflows</DialogTitle>
        <DialogContent dividers={true}>
          <MythicDialogBody>
            <MythicDialogSection title="Workflow File(s)" description="Upload workflow json file(s).">
            <DragAndDropFileUpload value={fileValues} multiple={true} onChange={onFileChange} />
            </MythicDialogSection>
          </MythicDialogBody>
        </DialogContent>
        <MythicDialogFooter>
          <MythicDialogButton onClick={props.onClose}>
            Close
          </MythicDialogButton>
          <MythicDialogButton intent="primary" onClick={onCommitSubmit}>
            Submit
          </MythicDialogButton>
        </MythicDialogFooter>
  </React.Fragment>
  );
}
