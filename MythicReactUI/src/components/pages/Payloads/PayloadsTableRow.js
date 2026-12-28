import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import React, {useRef} from 'react';
import {Divider, ListItemIcon, ListItemText} from '@mui/material';
import TableRow from '@mui/material/TableRow';
import DeleteIcon from '@mui/icons-material/Delete';
import { MythicDialog } from '../../MythicComponents/MythicDialog';
import {DetailedPayloadComparisonTable, DetailedPayloadTable} from './DetailedPayloadTable';
import ClickAwayListener from '@mui/material/ClickAwayListener';
import {MythicConfirmDialog} from '../../MythicComponents/MythicConfirmDialog';
import {PayloadDescriptionDialog} from './PayloadDescriptionDialog';
import {PayloadFilenameDialog} from './PayloadFilenameDialog';
import {PayloadBuildMessageDialog} from './PayloadBuildMessageDialog';
import {PayloadsTableRowC2Status} from './PayloadsTableRowC2Status';
import {PayloadsTableRowBuildStatus} from './PayloadsTableRowBuildStatus';
import {PayloadConfigCheckDialog} from './PayloadConfigCheckDialog';
import {PayloadRedirectRulesDialog} from './PayloadRedirectRulesDialog';
import InfoIconOutline from '@mui/icons-material/InfoOutlined';
import {useMutation, gql, useLazyQuery} from '@apollo/client';
import { snackActions } from '../../utilities/Snackbar';
import RestoreFromTrashIcon from '@mui/icons-material/RestoreFromTrash';
import { MythicStyledTooltip } from '../../MythicComponents/MythicStyledTooltip';
import MythicStyledTableCell from '../../MythicComponents/MythicTableCell';
import {PayloadsTableRowBuildProgress} from './PayloadsTableRowBuildProgress';
import {b64DecodeUnicode} from '../Callbacks/ResponseDisplay';
import {CreateNewCallbackDialog} from './CreateNewCallbackDialog';
import DriveFileRenameOutlineIcon from '@mui/icons-material/DriveFileRenameOutline';
import DescriptionIcon from '@mui/icons-material/Description';
import VisibilityOffIcon from '@mui/icons-material/VisibilityOff';
import VisibilityIcon from '@mui/icons-material/Visibility';
import MessageIcon from '@mui/icons-material/Message';
import ErrorIcon from '@mui/icons-material/Error';
import CachedIcon from '@mui/icons-material/Cached';
import VerifiedIcon from '@mui/icons-material/Verified';
import AddIcCallIcon from '@mui/icons-material/AddIcCall';
import PhoneMissedIcon from '@mui/icons-material/PhoneMissed';
import FingerprintIcon from '@mui/icons-material/Fingerprint';
import BiotechIcon from '@mui/icons-material/Biotech';
import {PayloadGetIOCDialog} from "./PayloadGetIOCDialog";
import {PayloadGetSampleMessageDialog} from "./PayloadGetSampleMessageDialog";
import IosShareIcon from '@mui/icons-material/IosShare';
import {TagsDisplay, ViewEditTags} from "../../MythicComponents/MythicTag";
import {MythicAgentSVGIconNoTooltip} from "../../MythicComponents/MythicAgentSVGIcon";
import SmartToyTwoToneIcon from '@mui/icons-material/SmartToyTwoTone';
import ArrowDropDownIcon from '@mui/icons-material/ArrowDropDown';
import BlockIcon from '@mui/icons-material/Block';
import {downloadFileFromMemory} from '../../utilities/Clipboard';
import NotificationsOffOutlinedIcon from '@mui/icons-material/NotificationsOffOutlined';
import {EditPayloadConfigDialog} from "./EditPayloadConfigDialog";
import DifferenceIcon from '@mui/icons-material/Difference';
import {Dropdown, DropdownMenuItem, DropdownNestedMenuItem} from "../../MythicComponents/MythicNestedMenus";
import {MythicStatusChip} from "../../MythicComponents/MythicStatusChip";
import {SquareChip} from "../../MythicComponents/MythicChip";
import PublicIcon from "@mui/icons-material/Public";
import {HostFileDialog} from "./HostFileDialog";

const payloadMenuItemClass = (tone = "info") => {
    return `mythic-response-action-menu-item mythic-action-tone-hover mythic-tone-${tone === "danger" ? "error" : tone}`;
};

export const PayloadBuildMetadataChips = ({buildMetadata}) => {
    const values = [
        buildMetadata?.os,
        buildMetadata?.architecture,
        buildMetadata?.format,
    ].filter((value) => typeof value === "string" && value.length > 0);

    if(values.length === 0){
        return null;
    }

    return (
        <div style={{display: "flex", flexWrap: "wrap", gap: "0.25rem"}}>
            {values.map((value, index) => (
                <SquareChip
                    key={`${value}-${index}`}
                    label={value}
                    size="small"
                    variant="outlined"
                    sx={{
                        height: "1.125rem",
                        color: "text.secondary",
                        borderColor: "divider",
                        backgroundColor: "action.hover",
                        "& .MuiChip-label": {
                            px: 0.75,
                            fontSize: "0.68rem",
                            lineHeight: 1,
                        },
                    }}
                />
            ))}
        </div>
    );
};

const rebuildPayloadMutation = gql`
mutation triggerRebuildMutation($uuid: String!) {
  rebuildPayload(uuid: $uuid) {
      status
      error
      uuid
  }
}
`;

export const exportPayloadConfigQuery = gql`
query exportPayloadConfigQuery($uuid: String!) {
  exportPayloadConfig(uuid: $uuid) {
      status
      error 
      config 
  }
}
`;

export function PayloadsTableRow(props){
    const [viewError, setViewError] = React.useState(true);
    const [openUpdate, setOpenUpdateDialog] = React.useState(false);
    const [openDelete, setOpenDeleteDialog] = React.useState(false);
    const [openDescription, setOpenDescriptionDialog] = React.useState(false);
    const [openFilename, setOpenFilenameDialog] = React.useState(false);
    const [openBuildMessage, setOpenBuildMessageDialog] = React.useState(false);
    const [openDetailedView, setOpenDetailedView] = React.useState(false);
    const [openConfigCheckDialog, setOpenConfigCheckDialog] = React.useState(false);
    const [openRedirectRulesDialog, setOpenRedirectRulesDialog] = React.useState(false);
    const [openCreateNewCallbackDialog, setOpenCreateNewCallbackDialog] = React.useState(false);
    const [openGenerateIOCDialog, setOpenGenerateIOCDialog] = React.useState(false);
    const [openGenerateSampleMessageDialog, setOpenGenerateSampleMessageDialog] = React.useState(false);
    const [openEditPayloadConfigDialog, setOpenEditPayloadConfigDialog] = React.useState(false);
    const [openComparePayloadsDialog, setOpenComparePayloadsDialog] = React.useState(false);
    const [openHostDialog, setOpenHostDialog] = React.useState(false);
    const dropdownAnchorRef = useRef(null);
    const [triggerRebuild] = useMutation(rebuildPayloadMutation, {
      onCompleted: (data) => {
        if(data.rebuildPayload.status === "success"){
          snackActions.success("Successfully triggered rebuild");
        } else {
          snackActions.error("Failed to build:\n" + data.rebuildPayload.error);
        }
        
      },
      onError: (data) => {
        snackActions.error("Failed to trigger rebuild: " + data);
      }
    });
    const [exportConfig] = useLazyQuery(exportPayloadConfigQuery, {
      fetchPolicy: "no-cache",
      onCompleted: (data) => {
        //console.log(data)
        if(data.exportPayloadConfig.status === "success"){
          downloadFileFromMemory(data.exportPayloadConfig.config,
              b64DecodeUnicode(props.filemetum.filename_text) + ".json", "text/plain");
        }else{
          snackActions.error("Failed to export configuration: " + data.exportPayloadConfig.error);
        }
      },
      onError: (data) => {
        console.log(data);
        snackActions.error("Failed to export configuration: " + data.message)
      }
    })
    const onAlertChanged = () => {
        const {uuid: payload_uuid, callback_alert} = props;
        props.onAlertChanged(payload_uuid, !callback_alert);
    }
    const onAcceptDelete = () => {
        if(props.deleted){
            props.onRestorePayload(props.uuid);
            setOpenDeleteDialog(false);
        }else{
            props.onDeletePayload(props.uuid);
            setOpenDeleteDialog(false);
        }
    }
    const onCallbacksAllowedChanged = () =>[
        props.onCallbacksAllowedChanged(props.uuid, !props.callback_allowed)
    ]
    const handleMenuItemClick = (event, clickOption) => {
        clickOption({event});
        setOpenUpdateDialog(false);
    };
    const options = [
        {
            name: "Rename File", type: "item", tone: "info",
            icon: <DriveFileRenameOutlineIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenFilenameDialog(true);
            }
         },
         {
             name: "Edit Description", type: "item", tone: "info",
             icon: <DescriptionIcon fontSize="small" />,
             click: ({event}) => {
                 event.preventDefault();
                 event.stopPropagation();
                setOpenDescriptionDialog(true);
            }
         },
        {
            name: "View Payload Configuration", type: "item", tone: "info",
            icon: <InfoIconOutline fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenDetailedView(true);
            }
        },
        {
            name: "Compare Payload Configuration", type: "item", tone: "info",
            icon: <DifferenceIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenComparePayloadsDialog(true);
            }
        },
        {
            name: "Host Through C2", type: "item", tone: "info",
            icon: <PublicIcon />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenHostDialog(true);
            }
        },
        {type: "divider", name: "payload-status-divider"},
         {
             name: props.callback_alert ? "Alerting to New Callbacks" : "Not Alerting to New Callbacks",
             type: "item",
             tone: props.callback_alert ? "success" : "danger",
             icon: props.callback_alert ?
                 <VisibilityIcon fontSize="small" />:
                 <VisibilityOffIcon fontSize="small" />,
             click: ({event}) => {
                 event.preventDefault();
                 event.stopPropagation();
                 onAlertChanged();
             }
        },
        {
            name: props.callback_allowed ? "Allowing New Callbacks from this Payload" : "Preventing New Callbacks from this Payload",
            type: "item",
            tone: props.callback_allowed ? "success" : "danger",
            icon: props.callback_allowed ?
                <VisibilityIcon fontSize="small" /> :
                <VisibilityOffIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                onCallbacksAllowedChanged();
            }
        },
        {type: "divider", name: "payload-build-divider"},
        {
            name: "View Build Message/Stdout",
            type: "item",
            tone: "info",
            icon: <MessageIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setViewError(false);
                setOpenBuildMessageDialog(true);
            }
        },
        {
            name: "View Build Errors",
            type: "item",
            tone: "danger",
            icon: <ErrorIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setViewError(true);
                setOpenBuildMessageDialog(true);
            }
        },
        {
            name: "Trigger New Build",
            type: "item",
            tone: "success",
            icon: <CachedIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                triggerRebuild({variables: {uuid: props.uuid}});
            }
        },
        {
            name: "Trigger New Build With Edits",
            type: "item",
            tone: "success",
            icon: <CachedIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenEditPayloadConfigDialog(true);
            }
        },
        {
            name: "Export Payload Config",
            type: "item",
            tone: "info",
            icon: <IosShareIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                exportConfig({variables: {uuid: props.uuid}});
            }
        },
        {type: "divider", name: "payload-tools-divider"},
        {
            name: "Generate Redirect Rules",
            type: "item",
            tone: "warning",
            icon: <PhoneMissedIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenRedirectRulesDialog(true);
            }
        },
        {
            name: "Check Agent C2 Configuration",
            type: "item",
            tone: "info",
            icon: <VerifiedIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenConfigCheckDialog(true);
            }
        },
        {
            name: "Generate IOCs",
            type: "item",
            tone: "info",
            icon: <FingerprintIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenGenerateIOCDialog(true);
            }
        },
        {
            name: "Generate Sample Message",
            type: "item",
            tone: "info",
            icon: <BiotechIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenGenerateSampleMessageDialog(true);
            }
        },
        {
            name: "Generate Fake Callback",
            type: "item",
            tone: "success",
            icon: <AddIcCallIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenCreateNewCallbackDialog(true);
            }
        },
        {type: "divider", name: "payload-danger-divider"},
        {
            name: props.deleted ? "Restore Payload" : "Delete the Payload from Disk",
            type: "item",
            tone: props.deleted ? "success" : "danger",
            danger: !props.deleted,
            icon: props.deleted ? <RestoreFromTrashIcon fontSize="small" /> :
                    <DeleteIcon fontSize="small" />,
            click: ({event}) => {
                event.preventDefault();
                event.stopPropagation();
                setOpenDeleteDialog(true);
            }
        }
    ];
    const handleClose = (event) => {
        if (dropdownAnchorRef.current && dropdownAnchorRef.current.contains(event.target)) {
          return;
        }
        setOpenUpdateDialog(false);
    };
    const openMenu = (event) => {
        dropdownAnchorRef.current = event?.currentTarget || event.target;
        setOpenUpdateDialog(true);
    }
    const onCloseFilenameDisplay = () => {
        setOpenFilenameDialog(false);
        if(props.onChangeFilename){
            props.onChangeFilename();
        }
    }
    const shouldDisplay = React.useMemo(() => {
      if(!props.deleted){
        return true;
      }else if(props.deleted && props.showDeleted){
        return true
      }else {
        return false; // we're either deleted or auto generated and we aren't showing those
      }
    }, [props.deleted, props.showDeleted]);
    return (
      shouldDisplay ? (
        <React.Fragment>
            <TableRow key={"payload" + props.uuid} hover>
                <MythicStyledTableCell>
                    <MythicActionButton compact tone="info"
                        aria-expanded={openUpdate ? "true" : undefined}
                        aria-haspopup="menu"
                        endIcon={<ArrowDropDownIcon fontSize="small" />}
                        size="small"
                        onClick={openMenu}
                        variant="outlined"
                    >
                        Actions
                    </MythicActionButton>
                {openUpdate &&
                    <ClickAwayListener onClickAway={handleClose} mouseEvent={"onMouseDown"}>
                        <Dropdown
                            isOpen={dropdownAnchorRef.current}
                            onOpen={setOpenUpdateDialog}
                            externallyOpen={openUpdate}
                            minWidth="17rem"
                            anchorOrigin={{vertical: "bottom", horizontal: "left"}}
                            transformOrigin={{vertical: "top", horizontal: "left"}}
                            MenuListProps={{className: "mythic-response-action-menu p-2"}}
                            menu={
                                options.map((option, index) => (
                                    option.type === 'item' ? (
                                        <DropdownMenuItem
                                            key={option.name}
                                            disabled={option.disabled}
                                            className={payloadMenuItemClass(option.tone || (option.danger ? "danger" : "info"))}
                                            onClick={(event) => handleMenuItemClick(event, option.click)}
                                        >
                                            <ListItemIcon>{option.icon}</ListItemIcon>
                                            <ListItemText>{option.name}</ListItemText>
                                        </DropdownMenuItem>
                                    ) : option.type === 'divider' ? (
                                        <Divider key={option.name || `divider-${index}`} />
                                    ) : option.type === 'menu' ? (
                                        <DropdownNestedMenuItem
                                            label={option.name}
                                            disabled={option.disabled}
                                            menu={
                                                option.menuItems.map((menuOption, indx) => (
                                                    <DropdownMenuItem
                                                        key={menuOption.name}
                                                        disabled={menuOption.disabled}
                                                        className={payloadMenuItemClass(menuOption.tone || (menuOption.danger ? "danger" : "info"))}
                                                        onClick={(event) => handleMenuItemClick(event, menuOption.click)}
                                                    >
                                                        <ListItemIcon>{menuOption.icon}</ListItemIcon>
                                                        <ListItemText>{menuOption.name}</ListItemText>
                                                    </DropdownMenuItem>
                                                ))
                                            }
                                        />
                                    ) : null
                                ))
                            }
                        />
                    </ClickAwayListener>
                }
                {openDescription &&
                    <MythicDialog fullWidth={true} maxWidth="md" open={openDescription} 
                        onClose={()=>{setOpenDescriptionDialog(false);}} 
                        innerDialog={<PayloadDescriptionDialog payload_uuid={props.uuid} payload_id={props.id} onClose={()=>{setOpenDescriptionDialog(false);}} />}
                    />
                }
                {openFilename &&
                    <MythicDialog fullWidth={true} maxWidth="md" open={openFilename} 
                        onClose={()=>{setOpenFilenameDialog(false);}} 
                        innerDialog={<PayloadFilenameDialog payload_id={props.id} onClose={onCloseFilenameDisplay} />}
                    />
                }
                {openBuildMessage &&
                    <MythicDialog fullWidth={true} maxWidth="lg" open={openBuildMessage} 
                        onClose={()=>{setOpenBuildMessageDialog(false);}} 
                        innerDialog={<PayloadBuildMessageDialog payload_id={props.id} viewError={viewError} onClose={()=>{setOpenBuildMessageDialog(false);}} />}
                    />
                }
                {openConfigCheckDialog &&
                    <MythicDialog fullWidth={true} maxWidth="lg" open={openConfigCheckDialog} 
                        onClose={()=>{setOpenConfigCheckDialog(false);}} 
                        innerDialog={<PayloadConfigCheckDialog uuid={props.uuid} onClose={()=>{setOpenConfigCheckDialog(false);}} />}
                    />
                }
                {openRedirectRulesDialog &&
                    <MythicDialog fullWidth={true} maxWidth="lg" open={openRedirectRulesDialog} 
                        onClose={()=>{setOpenRedirectRulesDialog(false);}} 
                        innerDialog={<PayloadRedirectRulesDialog uuid={props.uuid} onClose={()=>{setOpenRedirectRulesDialog(false);}} />}
                    />
                }
                {openGenerateIOCDialog &&
                    <MythicDialog fullWidth={true} maxWidth="lg" open={openGenerateIOCDialog}
                                  onClose={()=>{setOpenGenerateIOCDialog(false);}}
                                  innerDialog={<PayloadGetIOCDialog uuid={props.uuid} onClose={()=>{setOpenGenerateIOCDialog(false);}} />}
                    />
                }
                {openGenerateSampleMessageDialog &&
                    <MythicDialog fullWidth={true} maxWidth="lg" open={openGenerateSampleMessageDialog}
                                  onClose={()=>{setOpenGenerateSampleMessageDialog(false);}}
                                  innerDialog={<PayloadGetSampleMessageDialog uuid={props.uuid} onClose={()=>{setOpenGenerateSampleMessageDialog(false);}} />}
                    />
                }
                
                {openCreateNewCallbackDialog &&
                  <MythicDialog fullWidth={true} maxWidth="lg" open={openCreateNewCallbackDialog} 
                      onClose={()=>{setOpenCreateNewCallbackDialog(false);}} 
                      innerDialog={<CreateNewCallbackDialog uuid={props.uuid} filename={b64DecodeUnicode(props.filemetum.filename_text)} onClose={()=>{setOpenCreateNewCallbackDialog(false);}} />}
                  />
                }
                {openComparePayloadsDialog &&
                    <MythicDialog fullWidth={true} maxWidth="xl" open={openComparePayloadsDialog}
                                  onClose={()=>{setOpenComparePayloadsDialog(false);}}
                                  innerDialog={<DetailedPayloadComparisonTable {...props} payload_id={props.id} onClose={()=>{setOpenComparePayloadsDialog(false);}} />}
                    />
                }
                {openDelete &&
                    <MythicConfirmDialog onClose={() => {setOpenDeleteDialog(false);}}
                                         onSubmit={onAcceptDelete} open={openDelete}
                    dialogText={!props.deleted? "Delete the payload from disk and mark as deleted. No new callbacks can be generated from this payload" :
                    "Mark payload as not deleted so you can get callbacks, but does not recreate the payload on disk"}
                    acceptText={props.deleted? "Restore" : "Remove"}
                    acceptColor={props.deleted? "success": "error"}/>
                }
                {openHostDialog &&
                    <MythicDialog fullWidth={true} maxWidth="md" open={openHostDialog}
                                  onClose={()=>{setOpenHostDialog(false);}}
                                  innerDialog={<HostFileDialog file_uuid={props.filemetum.agent_file_id}
                                                               file_name={b64DecodeUnicode(props.filemetum.filename_text)}
                                                               onClose={()=>{setOpenHostDialog(false);}} />}
                    />
                }
                </MythicStyledTableCell>
                <MythicStyledTableCell>
                    <MythicStyledTooltip title={props.payloadtype.name +
                        (props.payload_type_semver === "" ? "" : `\nBuilt w/ Version: v${props.payload_type_semver}`) +
                        (props.payloadtype.semver === "" ? "" :  `\nCurrent Version: v${props.payloadtype.semver}`)
                    }
                                         tooltipStyle={{display: "inline-block", whiteSpace: "pre-wrap"}}>
                        <MythicAgentSVGIconNoTooltip payload_type={props.payloadtype.name} style={{width: "35px", height: "35px"}} />
                    </MythicStyledTooltip>
                    {!props.callback_allowed &&
                        <MythicStyledTooltip title={"No new Callbacks allowed from this payload"}
                                             tooltipStyle={{display: 'inline-block', position: "relative",
                                                 top: "3px", left: "-10px", height: 0, width: 0
                        }}>
                            <BlockIcon fontSize={"small"} color={"error"} style={{backgroundColor: "white", borderRadius: "10px"}} />
                        </MythicStyledTooltip>
                    }
                    {!props.callback_alert &&
                        <MythicStyledTooltip title={"No Callback Alerts"}
                                             tooltipStyle={{display: 'inline-block', position: "relative",
                                                 top: "3px", left: "-45px", height: 0, width: 0
                                             }}>
                            <NotificationsOffOutlinedIcon fontSize={"small"} color={"error"} style={{backgroundColor: "white", borderRadius: "10px"}} />
                        </MythicStyledTooltip>
                    }
                </MythicStyledTableCell>
                <MythicStyledTableCell style={{wordBreak: "break-all"}}>
                    <div style={{display: "flex", flexDirection: "column", alignItems: "flex-start", gap: "0.25rem"}}>
                        <div className="mythic-status-stack items-center flex flex-wrap gap-3 min-w-0">
                            {props.auto_generated && props.task &&
                                <MythicStyledTooltip title={"This payload was auto generated by a task"} >
                                    <MythicActionButton iconOnly
                                        appearance="raised" colorMode="always" tone="info"
                                        href={"/new/task/" + props?.task?.display_id}
                                        size="small"
                                        target={"_blank"}
                                    >
                                        <SmartToyTwoToneIcon fontSize="small" />
                                    </MythicActionButton>
                                </MythicStyledTooltip>
                            }
                            <span>{b64DecodeUnicode(props.filemetum.filename_text)}</span>
                            {props.deleted &&
                                <MythicStatusChip label="Deleted" status="deleted" />
                            }
                        </div>
                        <PayloadBuildMetadataChips buildMetadata={props.build_metadata} />
                    </div>
                </MythicStyledTableCell>
                <MythicStyledTableCell>
                    <div className="mythic-payload-progress-cell items-center flex flex-wrap gap-3 min-w-0">
                        <PayloadsTableRowBuildStatus {...props} />
                        <PayloadsTableRowBuildProgress {...props} />
                    </div>
                </MythicStyledTableCell>
                <MythicStyledTableCell style={{wordBreak: "break-all"}}>{props.description}</MythicStyledTableCell>
                <MythicStyledTableCell>
                    <PayloadsTableRowC2Status payloadc2profiles={props.payloadc2profiles} uuid={props.uuid} />
                </MythicStyledTableCell>
                <MythicStyledTableCell>
                    <ViewEditTags target_object={"payload_id"} target_object_id={props.id} me={props.me} />
                    <TagsDisplay tags={props.filemetum.tags} />
                    <TagsDisplay tags={props.tags} />
                </MythicStyledTableCell>
            </TableRow>
            {openDetailedView &&
              <MythicDialog fullWidth={true} maxWidth="lg" open={openDetailedView}
                  onClose={()=>{setOpenDetailedView(false);}} 
                  innerDialog={<DetailedPayloadTable {...props} payload_id={props.id} onClose={()=>{setOpenDetailedView(false);}} />}
              />}
            {openEditPayloadConfigDialog &&
                <MythicDialog fullWidth={true} maxWidth="lg" open={openEditPayloadConfigDialog}
                              onClose={()=>{setOpenEditPayloadConfigDialog(false);}}
                              innerDialog={<EditPayloadConfigDialog uuid={props.uuid} onClose={()=>{setOpenEditPayloadConfigDialog(false);}} />}
                />
            }
        </React.Fragment>
      ) : null
    )
}
