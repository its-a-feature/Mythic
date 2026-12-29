import React from 'react';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import {useMutation, useQuery, useSubscription, gql} from '@apollo/client';
import 'ace-builds/src-noconflict/mode-json';
import 'ace-builds/src-noconflict/theme-monokai';
import 'ace-builds/src-noconflict/theme-xcode';
import {ResponseDisplayPlaintext} from "../Callbacks/ResponseDisplayPlaintext";
import {b64DecodeUnicode} from "../Callbacks/ResponseDisplay";
import {textExtensionTypesToSyntax} from "../Callbacks/ResponseDisplayMedia";
import {MythicDialogButton, MythicDialogFooter} from "../../MythicComponents/MythicDialogLayout";
import {MythicErrorState, MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";
import {MythicDialog} from "../../MythicComponents/MythicDialogBase";
import {snackActions} from "../../utilities/Snackbar";
import {C2ProfileStatusSummary} from "./InstalledServiceStatus";

const getProfileConfigQuery = gql`
query getProfileConfigOutput($container_name: String!, $filename: String!) {
  containerDownloadFile(container_name: $container_name, filename: $filename) {
    status
    error
    filename
    data
  }
}
`;
export const containerWriteFileMutation = gql`
mutation setProfileConfiguration($container_name: String!, $file_path: String!, $data: String!) {
  containerWriteFile(container_name: $container_name, file_path: $file_path, data: $data) {
    status
    error
    filename
  }
}
`;
const profileStatusSubscription = gql`
subscription c2ProfileConfigStatus($id: Int!) {
  c2profile_by_pk(id: $id) {
    id
    is_p2p
    container_running
    running
  }
}
`;

export function C2ProfileServiceConfigDialog({profileId, profileName, onClose}) {
    const filename = "config.json";
    const {data, loading} = useSubscription(profileStatusSubscription, {variables: {id: profileId}});
    const profile = data?.c2profile_by_pk;
    const status = profile ? <C2ProfileStatusSummary service={profile} /> : (
        <span className="text-xs text-muted">{loading ? "Loading status…" : "Status unavailable"}</span>
    );
    const [writeConfig] = useMutation(containerWriteFileMutation, {
        onError: error => snackActions.error("Error updating: " + error.message),
        onCompleted: ({containerWriteFile}) => {
            if(containerWriteFile.status === "success"){
                snackActions.success("Updated file");
            }else{
                snackActions.error("Error updating: " + containerWriteFile.error);
            }
        }
    });
    const onConfigSubmit = (content) => {
        writeConfig({variables: {container_name: profileName, file_path: filename, data: content}});
    };
    return (
        <MythicDialog open maxWidth="lg" onClose={onClose} aria-labelledby="form-dialog-title"
                      innerDialog={<C2ProfileConfigDialog container_name={profileName} filename={filename}
                                                          status={status} onConfigSubmit={onConfigSubmit} onClose={onClose} />} />
    );
}

const getInitialMode = (filename) => {
    let extension = filename.split(".");
    if(extension.length > 0){
        extension = extension[extension.length - 1];
        if(textExtensionTypesToSyntax[extension]){
            return textExtensionTypesToSyntax[extension];
        }
    } else {
        if(textExtensionTypesToSyntax[filename]){
            return textExtensionTypesToSyntax[filename];
        }
    }
    return "html";
}
const normalizeBase64 = (data) => {
    const value = data || "";
    const paddingLength = (4 - (value.length % 4)) % 4;
    return `${value}${"=".repeat(paddingLength)}`;
}
const encodeBase64Unicode = (data) => {
    const bytes = new TextEncoder().encode(data);
    let binary = "";
    bytes.forEach((byte) => {
        binary += String.fromCharCode(byte);
    });
    return btoa(binary);
}
export function C2ProfileConfigDialog(props) {
    const config = React.useRef("");
    const [configText, setConfigText] = React.useState("");
    const { loading, error, data } = useQuery(getProfileConfigQuery, {
        variables: {container_name: props.container_name, filename: props.filename},
        onCompleted: ({containerDownloadFile}) => {
            if(containerDownloadFile.status === "success"){
                const newConfig = b64DecodeUnicode(normalizeBase64(containerDownloadFile.data));
                config.current = newConfig;
                setConfigText(newConfig);
            }
        },
        fetchPolicy: "network-only"
    });
    const initialMode = React.useRef(getInitialMode(props.filename));
    const title = (
        <DialogTitle id="form-dialog-title" className="items-center flex flex-wrap gap-4 justify-between">
            <span>{props.container_name}'s {props.filename}</span>
            {props.status}
        </DialogTitle>
    );

    if (loading) {
     return (
       <>
         {title}
         <DialogContent dividers={true}>
           <MythicLoadingState title="Loading file" description="Fetching file contents from the service container." minHeight={180} />
         </DialogContent>
       </>
     );
    }
    if (error || data?.containerDownloadFile?.status !== "success") {
     return (
       <>
         {title}
         <DialogContent dividers={true}>
           <MythicErrorState title="Unable to load file" description={error?.message || data?.containerDownloadFile?.error} minHeight={180} />
         </DialogContent>
       </>
     );
    }
    const onConfigSubmit = () => {
        props.onConfigSubmit(encodeBase64Unicode(config.current));
        props.onClose();
    }
    const onEditorChange = (newData) => {
        config.current = newData;
    }

  return (
    <>
        {title}
        <DialogContent dividers={true} style={{padding: 0}}>
        <div style={{height: "calc(80vh)"}}>
            <ResponseDisplayPlaintext
                onChangeContent={onEditorChange}
                initial_mode={initialMode.current}
                plaintext={configText}
                expand={true} />
        </div>
        </DialogContent>
        <MythicDialogFooter>
          <MythicDialogButton onClick={props.onClose}>
            Close
          </MythicDialogButton>
          <MythicDialogButton intent="warning" onClick={onConfigSubmit}>
            Submit
          </MythicDialogButton>
        </MythicDialogFooter>
  </>
  );
}
