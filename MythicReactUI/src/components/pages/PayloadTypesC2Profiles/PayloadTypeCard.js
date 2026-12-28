import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import React from 'react';
import { MythicDialog } from '../../MythicComponents/MythicDialog';
import {PayloadTypeBuildDialog} from './PayloadTypeBuildDialog';
import {MythicConfirmDialog} from '../../MythicComponents/MythicConfirmDialog';
import DeleteIcon from '@mui/icons-material/Delete';
import RestoreFromTrashOutlinedIcon from '@mui/icons-material/RestoreFromTrashOutlined';
import MenuBookIcon from '@mui/icons-material/MenuBook';
import TuneIcon from '@mui/icons-material/Tune';
import SaveIcon from '@mui/icons-material/Save';
import TableRow from '@mui/material/TableRow';
import MythicTableCell from "../../MythicComponents/MythicTableCell";
import {gql, useMutation} from '@apollo/client';
import { snackActions } from '../../utilities/Snackbar';
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import TerminalIcon from '@mui/icons-material/Terminal';
import {PayloadTypeCommandDialog} from "./PayloadTypeCommandsDialog";
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import {C2ProfileListFilesDialog} from "./C2ProfileListFilesDialog";
import AttachFileIcon from '@mui/icons-material/AttachFile';
import {InstalledServiceContainerStatus} from "./InstalledServiceStatus";
import {
    InstalledServiceIdentity,
    InstalledServiceMetadataSummary
} from "./InstalledServiceTableComponents";
import {PayloadTypeBuildParameterInstancesDialog} from "./SavedParameterInstancesDialog";

const toggleDeleteStatus = gql`
mutation togglePayloadTypeDeleteStatus($payloadtype_id: Int!, $deleted: Boolean!){
  update_payloadtype_by_pk(pk_columns: {id: $payloadtype_id}, _set: {deleted: $deleted}) {
    id
  }
}
`;
const RenderC2Deviations = ({deviations}) => {
    return <InstalledServiceMetadataSummary
        items={Object.keys(deviations).map(c2 => {
            return {
                label: c2, value: [
                    ...Object.keys(deviations[c2]).map(w => {
                        if(!w.supported){
                            return `${w}: unused`
                        }
                        if(w.default_value){
                            return `${w}: new default`
                        }
                        if(w.choices.length > 0 || (w.dictionary_choices !== null && w.dictionary_choices.length > 0)){
                            return `${w}: new choices`
                        }
                    }),
                ]
            }
        })}
    />;
}
const RenderWrapperPayloadRequirements = ({requirements}) => {
    return <InstalledServiceMetadataSummary
        items={requirements.map(r => {
            return {
                label: "Requirement", value: [
                    ...Object.keys(r.when).map(w => `when: this.${w}=${r.when[w]}`),
                    ...Object.keys(r.requires).map(w => `needs: target.${w}=${r.requires[w]}`)
                ]
            }
        })}
    />;
}
export function PayloadTypeRow({service, showDeleted}){
    const [openBuildingDialog, setOpenBuildingDialog] = React.useState(false);
    const [openBuildParameterInstancesDialog, setOpenBuildParameterInstancesDialog] = React.useState(false);
    const [openDelete, setOpenDeleteDialog] = React.useState(false);
    const [updateDeleted] = useMutation(toggleDeleteStatus, {
        onCompleted: data => {
        },
        onError: error => {
            if(service.deleted){
                snackActions.error("Failed to restore payload type");
            } else {
                snackActions.error("Failed to mark payloadtype as deleted");
            }

        }
    });
    const [openCommandsDialog, setOpenCommandsDialog] = React.useState(false);
    const [openListFilesDialog, setOpenListFilesDialog] = React.useState(false);
    const typeLabel = service.wrapper ? "Wrapper" : service.agent_type === "agent" ? "Agent" : null;
    const supportedOS = React.useMemo(() => service.supported_os || [], [service.supported_os]);
    const onAcceptDelete = () => {
        updateDeleted({variables: {payloadtype_id: service.id, deleted: !service.deleted}})
        setOpenDeleteDialog(false);
    }
    if(service.deleted && !showDeleted){
        return null;
    }
    return (
        <>
            <TableRow hover>
                <MythicTableCell>
                    {service.deleted ? (
                        <MythicActionButton iconOnly appearance="raised" colorMode="always" tone="success" size="small" onClick={()=>{setOpenDeleteDialog(true);}} >
                            <RestoreFromTrashOutlinedIcon fontSize="small" />
                        </MythicActionButton>
                    ) : (
                        <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="error" size="small" onClick={()=>{setOpenDeleteDialog(true);}} >
                            <DeleteIcon fontSize="small" />
                        </MythicActionButton>
                    )}
                </MythicTableCell>
                <MythicTableCell>
                    <MythicAgentSVGIcon payload_type={service.name} style={{width: "80px", padding: "5px", objectFit: "unset"}} />
                </MythicTableCell>
                <MythicTableCell>
                    <InstalledServiceIdentity
                        name={service.name}
                        typeLabel={typeLabel}
                        deleted={service.deleted}
                        status={<InstalledServiceContainerStatus isOnline={service.container_running} />}
                    />
                </MythicTableCell>
                <MythicTableCell>
                    <InstalledServiceMetadataSummary
                        items={[
                            {label: "Author", value: service.author},
                            {label: "Version", value: service.semver, chip: true},
                            {label: "Supported OS", value: supportedOS},
                            {label: "Supported Agents", value: service.command_augment_supported_agents},
                            {label: "C2 Deviations", render: Object.keys(service?.c2_parameter_deviations || {}).length > 0 && <RenderC2Deviations deviations={service.c2_parameter_deviations} />},
                            {label: "Wrapper rules", render: service.wrapper_payload_requirements.length > 0 && <RenderWrapperPayloadRequirements requirements={service.wrapper_payload_requirements} />},
                        ]}
                        description={service.note}
                    />
                </MythicTableCell>
                <MythicTableCell>
                    <div className="items-center flex flex-wrap gap-3">
                    <MythicStyledTooltip title={"Documentation"}>
                        <MythicActionButton iconOnly
                            appearance="raised" colorMode="hover" tone="info"
                            href={"/docs/" + service.name.toLowerCase() + "/"}
                            target="_blank"
                            size="small">
                            <MenuBookIcon fontSize="small" />
                        </MythicActionButton>
                    </MythicStyledTooltip>
                    <MythicStyledTooltip title={"Build Parameters"}>
                        <MythicActionButton iconOnly
                            appearance="raised" colorMode="hover" tone="info"
                            onClick={()=>{setOpenBuildingDialog(true);}}
                            size="small">
                            <TuneIcon fontSize="small" />
                        </MythicActionButton>
                    </MythicStyledTooltip>
                    <MythicStyledTooltip title={"Save/Edit Build Parameter Instances"}>
                        <MythicActionButton iconOnly
                            appearance="raised" colorMode="hover" tone="info"
                            onClick={()=>{setOpenBuildParameterInstancesDialog(true);}}
                            size="small">
                            <SaveIcon fontSize="small" />
                        </MythicActionButton>
                    </MythicStyledTooltip>
                    <MythicStyledTooltip title={"Commands"}>
                        <MythicActionButton iconOnly
                            appearance="raised" colorMode="hover" tone="info"
                            onClick={()=>{setOpenCommandsDialog(true)}}
                            size="small">
                            <TerminalIcon fontSize="small" />
                        </MythicActionButton>
                    </MythicStyledTooltip>
                    <MythicStyledTooltip title={service.container_running ? "View Files" : "Unable to view files because container is offline"}>
                        <MythicActionButton iconOnly
                            appearance="raised" colorMode="hover" tone="info"
                            disabled={!service.container_running}
                            onClick={()=>{setOpenListFilesDialog(true);}}
                            size="small">
                            <AttachFileIcon fontSize="small" />
                        </MythicActionButton>
                    </MythicStyledTooltip>
                    </div>
                </MythicTableCell>
            </TableRow>
            {openDelete &&
                <MythicConfirmDialog onClose={() => {setOpenDeleteDialog(false);}} onSubmit={onAcceptDelete}
                                     open={openDelete}
                                     acceptText={service.deleted ? "Restore" : "Remove"}
                                     acceptColor={service.deleted ? "success": "error"} />
            }
            {openBuildingDialog &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={openBuildingDialog}
                              onClose={()=>{setOpenBuildingDialog(false);}}
                              innerDialog={<PayloadTypeBuildDialog {...service} onClose={()=>{setOpenBuildingDialog(false);}}
                                                                   payload_name={service.name} />}
                />}
            {openBuildParameterInstancesDialog &&
                <MythicDialog fullWidth={true} maxWidth="xl" open={openBuildParameterInstancesDialog}
                              onClose={()=>{setOpenBuildParameterInstancesDialog(false);}}
                              innerDialog={<PayloadTypeBuildParameterInstancesDialog {...service}
                                  onClose={()=>{setOpenBuildParameterInstancesDialog(false);}} />}
                />}
            {openCommandsDialog &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={openCommandsDialog}
                              onClose={()=>{setOpenCommandsDialog(false);}}
                              innerDialog={<PayloadTypeCommandDialog service={service} onClose={()=>{setOpenCommandsDialog(false);}}
                                                                   payload_name={service.name} />}
                />}
            {openListFilesDialog &&
                <MythicDialog fullWidth={true} maxWidth="md" open={openListFilesDialog}
                              onClose={()=>{setOpenListFilesDialog(false);}}
                              innerDialog={<C2ProfileListFilesDialog container_name={service.name} {...service} onClose={()=>{setOpenListFilesDialog(false);}} />}
                />
            }
        </>

    );
}
