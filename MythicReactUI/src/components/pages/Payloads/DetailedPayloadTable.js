import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import React from 'react';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableContainer from '@mui/material/TableContainer';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import {useQuery, gql, useMutation} from '@apollo/client';
import LinearProgress from '@mui/material/LinearProgress';
import {useTheme} from '@mui/material/styles';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import {Link} from '@mui/material';
import { toLocalTime } from '../../utilities/Time';
import {PayloadsTableRowBuildProcessPerStep} from './PayloadsTableRowBuildProgress';
import {b64DecodeUnicode} from '../Callbacks/ResponseDisplay';
import {AddRemoveCommandsDialog} from './AddRemoveCommandsDialog';
import { MythicDialog } from '../../MythicComponents/MythicDialog';
import { snackActions } from '../../utilities/Snackbar';
import Box from '@mui/material/Box';
import Dialog from '@mui/material/Dialog';
import PublicIcon from '@mui/icons-material/Public';
import {HostFileDialog, HostedFileLocationsTable} from "./HostFileDialog";
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import {MythicFileContext} from "../../MythicComponents/MythicFileContext";
import MenuBookIcon from '@mui/icons-material/MenuBook';
import PlayCircleFilledTwoToneIcon from '@mui/icons-material/PlayCircleFilledTwoTone';
import {TableRowSizeCell} from "../Callbacks/CallbacksTabsFileBrowserTable";
import {payloadsCallbackAllowed} from "./Payloads";
import Switch from '@mui/material/Switch';
import Split from 'react-split';
import Select from '@mui/material/Select';
import MenuItem from '@mui/material/MenuItem';
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import {ViewPayloadConfigJSON} from "./EditPayloadConfigDialog";
import {meState} from "../../../cache";
import { useReactiveVar } from '@apollo/client';
import {MythicErrorState, MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";
import {MythicSectionHeader} from "../../MythicComponents/MythicPageHeader";
import {FileDownloadLinkWithAuth} from "../../utilities/FileDownloadWithAuth";
import {ScriptingCommandDialog} from "../PayloadTypesC2Profiles/PayloadTypeCommandsDialog";


const GET_Payload_Details = gql`
query GetPayloadDetails($payload_id: Int!) {
  payload(where: {id: {_eq: $payload_id}}) {
    uuid
    wrapped_payload_id
    callback_allowed
    payloadtype{
        name
    }
    operator {
        username
    }
    eventstepinstance {
        eventgroupinstance {
            id
            eventgroup {
                id
                name
            }   
        }
        eventstep {
            name
        }
    }
    creation_time
    payloadcommands {
      id
      version
      command {
        cmd
        id
        version
      }
    }
    filemetum {
      filename_text
      agent_file_id
      id
      md5
      sha1
      size
      c2profile_file_hosts {
        id
        host_url
        alert_on_download
        status
        error
        c2profile {
            id
            name
        }
      }
    }
    payload_build_steps(order_by: {step_number: asc}) {
      step_name
      step_number
      step_success
      step_stdout
      step_stderr
      step_skip
      step_description
      start_time
      end_time
      id
    }
    buildparameterinstances {
      value
      id
      enc_key_base64
      dec_key_base64
      buildparameter {
        description
        parameter_type
        name
      }
    }
    os
    c2profileparametersinstances(order_by: {c2profile: {name: asc}}) {
      value
      count
      c2profileparameter {
        description
        parameter_type
        name
      }
      c2profile {
        name
      }
      enc_key_base64
      dec_key_base64
    }
  }
}
`;
const addCommandsMutation = gql`
mutation addCommandsMutation($command_id: Int!, $payload_id: Int!) {
  insert_payloadcommand_one(object: {command_id: $command_id, payload_id: $payload_id}) {
    id
    command {
      cmd
    }
  }
}
`;
const removeCommandsMutation = gql`
mutation removeCommandsMutation($command_id: Int!, $payload_id: Int!) {
  delete_payloadcommand(where: {command_id: {_eq: $command_id}, payload_id: {_eq: $payload_id}}) {
    returning {
      command {
        cmd
      }
    }
  }
}
`;
const GetPayloads = gql`
    query GetPayloads {
        payload(where: {deleted: {_eq: false}}, order_by: {id: desc}) {
            id
            uuid
            description
            payloadtype {
                name
            }
            filemetum {
              filename_text
            }
        }
    }
`;
export function DetailedPayloadTable(props){
    return (
        <React.Fragment>
          <DialogTitle id="form-dialog-title">Payload Configuration</DialogTitle>
          <DialogContent dividers={true}>
           <DetailedPayloadInnerTable {...props} />
          </DialogContent>
          <DialogActions>
            <MythicActionButton colorMode="always" onClick={props.onClose} tone="primary" variant="contained">
              Close
            </MythicActionButton>
        </DialogActions>
        </React.Fragment>
        )
}

export function DetailedPayloadComparisonTable(props){
    const [payloads, setPayloads] = React.useState([]);
    const [selectedPayload1, setSelectedPayload1] = React.useState("");
    const [selectedPayload2, setSelectedPayload2] = React.useState("");
    const [splitSizes, setSplitSizes] = React.useState([50, 50]);
    const [view, setView] = React.useState('table');
    const viewOptions = ['table', 'json'];
    const handleChangePayload1 = (event) => {
        setSelectedPayload1(event.target.value);
    }
    const handleChangePayload2 = (event) => {
        setSelectedPayload2(event.target.value);
    }
    const handleViewChange = (event) => {
        setView(event.target.value);
    }
    useQuery(GetPayloads, {
        onCompleted: (data) => {
            setPayloads(data.payload);
            if(data.payload.length > 0){
                setSelectedPayload2(data.payload[0]);
            }
            let matchedPayload = data.payload.filter(p => p.id === props.payload_id)
            if(matchedPayload.length > 0){
                setSelectedPayload1(matchedPayload[0]);
            }
        },
        onError: (data) => {

        }
    })
    return (
        <React.Fragment>
            <DialogTitle id="form-dialog-title">
                <div className="mythic-dialog-title-row items-center flex flex-wrap gap-5 justify-between min-w-0">
                    <span>Compare Payload Configurations</span>
                    <Select
                        className="mythic-dialog-title-select rounded bg-neutral-2"
                        size="small"
                        value={view}
                        onChange={handleViewChange}
                    >
                        {viewOptions.map(p => (
                            <MenuItem
                                key={p}
                                value={p}
                            > {p}</MenuItem>
                        ))}
                    </Select>
                </div>
            </DialogTitle>
            <DialogContent dividers={true} style={{padding: 0, margin: 0, height: "100%"}}>
                <Split direction="horizontal"
                       sizes={splitSizes}
                       minSize={[0, 0]}
                       onDrag={()=>{}}
                       style={{display: "flex", height: "100%"}}>
                    <div style={{display: 'flex',
                        flexDirection: 'column',
                        flexGrow: 1,
                        width: '100%',
                        maxWidth: '100%',
                        overflowY: "auto",}}>
                            <Select
                                value={selectedPayload1}
                                onChange={handleChangePayload1}
                                style={{width: "100%"}}
                            >
                                {payloads.map(p => (
                                    <MenuItem
                                        key={p.id}
                                        value={p}
                                    >
                                        <div style={{display: "flex", alignItems: "center"}}>
                                            <MythicStyledTooltip title={p.payloadtype.name} tooltipStyle={{display: "inline-block"}}>
                                                <MythicAgentSVGIcon payload_type={p.payloadtype.name} style={{width: "35px", height: "35px"}} />
                                            </MythicStyledTooltip>
                                            {" "}{b64DecodeUnicode(p.filemetum.filename_text)}{" - "}{p.description}
                                        </div>

                                    </MenuItem>
                                ))}
                            </Select>
                        {view === 'table' && selectedPayload1 !== "" &&
                                <DetailedPayloadInnerTable me={props.me} payload_id={selectedPayload1.id}/>
                        }
                        {view === 'json' && selectedPayload1 !== "" &&
                            <ViewPayloadConfigJSON uuid={selectedPayload1.uuid} />
                        }
                    </div>
                    <div style={{display: 'flex',
                        flexDirection: 'column',
                        flexGrow: 1,
                        width: '100%',
                        maxWidth: '100%',
                        overflowY: "auto",}}>
                        <Select
                            value={selectedPayload2}
                            onChange={handleChangePayload2}
                            style={{width: "100%"}}
                        >
                            {payloads.map(p => (
                                <MenuItem
                                    key={p.id}
                                    value={p}
                                >
                                    <div style={{display: "flex", alignItems: "center"}}>
                                        <MythicStyledTooltip title={p.payloadtype.name}
                                                             tooltipStyle={{display: "inline-block"}}>
                                            <MythicAgentSVGIcon payload_type={p.payloadtype.name}
                                                                style={{width: "35px", height: "35px"}}/>
                                        </MythicStyledTooltip>
                                        {" "}{b64DecodeUnicode(p.filemetum.filename_text)}{" - "}{p.description}
                                    </div>
                                </MenuItem>
                            ))}
                        </Select>
                        {view === 'table' && selectedPayload2 !== "" &&
                                <DetailedPayloadInnerTable me={props.me} payload_id={selectedPayload2.id} />
                        }
                        {view === 'json' && selectedPayload2 !== "" &&
                            <ViewPayloadConfigJSON uuid={selectedPayload2.uuid} />
                        }
                    </div>
                </Split>
            </DialogContent>
                <DialogActions>
                    <MythicActionButton colorMode="always" onClick={props.onClose} tone="primary" variant="contained">
                        Close
                    </MythicActionButton>
                </DialogActions>
        </React.Fragment>
)
}

export const ParseForDisplay = ({
    cmd, filename
}) => {
    const [renderObj, setRenderObj] = React.useState('');
    const [fileMultipleValue, setFileMultipleValue] = React.useState([]);
    React.useEffect( () => {
        if(cmd.parameter_type === "Dictionary") {
            try{
                if(typeof cmd.value === 'string'){
                    let parsedValue = JSON.parse(cmd.value);
                    setRenderObj(JSON.stringify(parsedValue, null, 2));
                } else {
                    const newDict = cmd.value.reduce((prev, cur) => {
                        if (cur.default_show) {
                            return {...prev, [cur.name]: cur.value};
                        }
                        return {...prev}
                    }, {});
                    setRenderObj(JSON.stringify(newDict, null, 2));
                }
            }catch(error){
                console.log("Failed to parse parameter value as dictionary", cmd.value, error)
                return setRenderObj(cmd.value);
            }
        }else if(cmd.parameter_type === "Array" || cmd.parameter_type === "ChooseMultiple") {
            try {
                if(typeof cmd.value === 'string'){
                    let parsedValue = JSON.parse(cmd.value);
                    setRenderObj(parsedValue.map(c => c + "\n"));
                } else {
                    setRenderObj(cmd.value.map(c => c + "\n"));
                }

            } catch (error) {
                console.log("Failed to parse parameter value as array or choose multiple", cmd.value, error)
                setRenderObj(cmd.value);
            }
        } else if(cmd.parameter_type === "File") {
        } else if(cmd.parameter_type === "FileMultiple") {
            try {
                if(typeof cmd.value === 'string'){
                    let parsedValue = JSON.parse(cmd.value);
                    setFileMultipleValue(parsedValue);
                } else {
                    setFileMultipleValue(cmd.value);
                }

            } catch (error) {
                console.log("Failed to parse parameter value as file multiple", cmd.value, error);
            }
        } else if(cmd.parameter_type === "Boolean"){
            let val = String(cmd.value).toLowerCase();
            if(val === 'true' || val === 't'){
                setRenderObj("True");
            } else {
                setRenderObj("False");
            }

        } else {
            setRenderObj(cmd.value);
        }
    }, [cmd]);

    return (
        cmd.parameter_type === "File" ? (
            <MythicFileContext agent_file_id={cmd?.value?.name === undefined ? cmd.value : cmd?.value?.name}
                               display_link={""}
                               extraStyles={{marginRight: "5px"}}/>
        ) : cmd.parameter_type === "FileMultiple" ? (
            fileMultipleValue?.map(f => (
                <React.Fragment key={f}>
                    <MythicFileContext agent_file_id={f} display_link={""} extraStyles={{marginRight: "5px"}} /><br/>
                </React.Fragment>
            ))
        ) : (renderObj)
    )
}

function DetailedPayloadInnerTable(props){
    const me = useReactiveVar(meState);
    const theme = useTheme();
    const [commands, setCommands] = React.useState([]);
    const [buildParameters, setBuildParameters] = React.useState([]);
    const [c2Profiles, setC2Profiles] = React.useState([]);
    const [buildSteps, setBuildSteps] = React.useState([]);
    const [openAddRemoveCommandsDialog, setOpenAddRemoveCommandsDialog] = React.useState(false);
    const [openScriptDialog, setOpenScriptDialog] = React.useState({
        open: false,
        command_id: 0,
        command_name: "",
    });
    const [openProgressIndicator, setOpenProgressIndicator] = React.useState(false);
    const [addProgress, setAddProgress] = React.useState(0);
    const [openHostDialog, setOpenHostDialog] = React.useState(false);
    const addTotal = React.useRef(0);
    const [removeProgress, setRemoveProgress] = React.useState(0);
    const removeTotal = React.useRef(0);
    const commandMods = React.useRef({"add": 0, 
                                      "remove": 0,
                                      "commandsToAdd": [],
                                      "commandsToRemove": []})
    const [payloadCallbackAllowed, setPayloadCallbackAllowed] = React.useState(true);
    const { loading, error, data } = useQuery(GET_Payload_Details, {
        variables: {payload_id: props.payload_id},
        fetchPolicy: "no-cache",
        onCompleted: data => {
            const commandState = data.payload[0].payloadcommands.map( (c) => 
            { 
                return {
                    cmd: c.command.cmd,
                    command_id: c.command.id,
                    mythic: c.command.version,
                    payload: c.version,
                }
            }).sort((a,b) => (a.cmd > b.cmd) ? 1: ((b.cmd > a.cmd) ? -1 : 0));
            setCommands(commandState);
            const buildParametersState = data.payload[0].buildparameterinstances.map( (b) =>
            {
                return {description: b.buildparameter.description, name: b.buildparameter.name,
                  value: b.value, 
                  parameter_type: b.buildparameter.parameter_type,
                  enc_key: b.enc_key_base64,
                  dec_key: b.dec_key_base64
                }
            }).sort((a,b) => (a.description > b.description) ? 1: ((b.description > a.description) ? -1 : 0));
            setBuildParameters(buildParametersState);
            const c2Profiles = data.payload[0].c2profileparametersinstances.reduce( (prev, cur) => {
                let headerName = cur.c2profile.name + (cur.count > 0 ? " ( " + cur.count + " )" : "");
                if( !(headerName in prev) ){
                    return {...prev, [headerName]:
                            [{description: cur.c2profileparameter.description,
                                name: cur.c2profileparameter.name,
                              value: cur.value,
                              count: cur.count,
                              enc_key: cur.enc_key_base64,
                              dec_key: cur.dec_key_base64,
                              parameter_type: cur.c2profileparameter.parameter_type,
                            }]
                    }
                }
                return {...prev, [headerName]: [...prev[headerName],
                        {description: cur.c2profileparameter.description,
                            name: cur.c2profileparameter.name,
                          value: cur.value,
                          count: cur.count,
                          enc_key: cur.enc_key_base64,
                          dec_key: cur.dec_key_base64,
                          parameter_type: cur.c2profileparameter.parameter_type,
                        }]
                }
            }, {});
            const c2ProfilesState = Object.keys(c2Profiles).reduce( (prev, cur) => {
                return [...prev, {
                    c2_profile: cur,
                    parameters: c2Profiles[cur].sort((a,b) => (a.name > b.name) ? 1: ((b.name > a.name) ? -1 : 0))
                }];
            }, []);
            setC2Profiles(c2ProfilesState);
            setBuildSteps(data.payload[0].payload_build_steps);
            setPayloadCallbackAllowed(data.payload[0].callback_allowed);
        }
        });
    const [addCommandMutation] = useMutation(addCommandsMutation, {
      onCompleted: (data) => {
        commandMods.current.add += 1;
        setAddProgress(commandMods.current.add);
        issueNextMod();
      },
      onError: (error) => {
        snackActions.error(error.message);
        commandMods.current.add += 1;
        issueNextMod();
      }
    })
    const [removeCommandMutation] = useMutation(removeCommandsMutation, {
      onCompleted: (data) => {
        for(let i = 0; i < data.delete_payloadcommand.returning.length; i++){
          commandMods.current.remove += 1;
        }
        setRemoveProgress(commandMods.current.remove);
        issueNextMod();
        
      },
      onError: (error) => {
        snackActions.error(error.message);
        issueNextMod();
      }
    })
    const [toggleCallbackAllowedMutation] = useMutation(payloadsCallbackAllowed, {
        onCompleted: (data) => {
            if(data.updatePayload.status === "success"){
                setPayloadCallbackAllowed(data.updatePayload.callback_allowed);
                if(data.updatePayload.callback_allowed){
                    snackActions.success("New Callbacks allowed from this Payload");
                } else {
                    snackActions.warning("No new Callback allowed from this Payload");
                }
            } else {
                console.log(data.updatePayload);
            }
        },
        onError: (data) => {
            console.log(data);
        }
    });
    const onToggleCallbackAllowed = () => {
        toggleCallbackAllowedMutation({variables: {payload_uuid: data.payload[0].uuid, callback_allowed: !payloadCallbackAllowed}})
    }
    const issueNextMod = () => {
      if(commandMods.current.add >= addTotal.current){
        if(commandMods.current.remove >= removeTotal.current) {
          snackActions.success("Finished adjusting commands");
        } else {
          removeCommandMutation({variables: {command_id: commandMods.current.commandsToRemove[commandMods.current.remove].command.id, payload_id: props.payload_id}})
        }
      } else {
        addCommandMutation({variables: {command_id: commandMods.current.commandsToAdd[commandMods.current.add].id, payload_id: props.payload_id}})
      }
    }
    const addRemoveCommandsSubmit = ({commandsToAdd, commandsToRemove}) => {
      addTotal.current = commandsToAdd.length;
      removeTotal.current = commandsToRemove.length;
      commandMods.current.commandsToAdd = commandsToAdd
      commandMods.current.commandsToRemove = commandsToRemove
      if(commandsToAdd.length === 0 && commandsToRemove.length === 0){
        snackActions.info("Not adding or removing any commands")
      } else {
        setOpenProgressIndicator(true);
        issueNextMod();
      }
    }
    const normalizeAdd = (value) => ((value - 0) * 100) / (Math.max(addTotal.current - 0, 1));
    const normalizeRemove = (value) => ((value - 0) * 100) / (Math.max(removeTotal.current - 0, 1));
    const onCloseProgress = () => {
      setOpenProgressIndicator(false);
      setAddProgress(0);
      setRemoveProgress(0);
      commandMods.current.add = 0;
      commandMods.current.remove = 0;
      commandMods.current.commandsToAdd = [];
      commandMods.current.commandsToRemove = [];
    }
    if (loading) {
     return <MythicLoadingState title="Loading payload details" description="Fetching payload configuration, C2 profiles, commands, and build metadata." minHeight={220} />;
    }
    if (error) {
     console.error(error);
     return <MythicErrorState title="Unable to load payload details" description={error.message} minHeight={220} />;
    }
    return (
      <React.Fragment>
            <MythicSectionHeader title="Payload Information" sx={{mt: 0}} />
            <TableContainer>
            <Table size="small" aria-label="details" style={{ "overflowWrap": "break-word"}}>
                <TableHead>
                  <TableRow hover>
                    <TableCell >Payload Info</TableCell>
                    <TableCell>Value</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                    <TableRow hover>
                        <TableCell>Payload Type</TableCell>
                        <TableCell>{data.payload[0].payloadtype.name}</TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>Selected OS</TableCell>
                        <TableCell>{data.payload[0].os}</TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>UUID</TableCell>
                        <TableCell>{data.payload[0].uuid}</TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>Creation Time</TableCell>
                        <TableCell>{toLocalTime(data.payload[0].creation_time, me?.user?.view_utc_time)}</TableCell>
                    </TableRow>
                    { data.payload[0].filemetum &&
                        <TableRow key={'filename_text'} hover>
                            <TableCell>Filename</TableCell>
                            <TableCell>{b64DecodeUnicode(data.payload[0].filemetum.filename_text)}</TableCell>
                        </TableRow>
                    }

                    <TableRow hover>
                        <TableCell>
                            Browser Download URL
                        </TableCell>
                        <TableCell style={{display: "flex", alignItems: "center"}}>
                            <FileDownloadLinkWithAuth style={{wordBreak: "break-all"}} color="textPrimary" underline="always" href={"/direct/download/" + data.payload[0].filemetum.agent_file_id}>
                                {window.location.origin + "/direct/download/" + data.payload[0].filemetum.agent_file_id}
                            </FileDownloadLinkWithAuth>
                            <MythicStyledTooltip title={"Host Payload Through C2"} tooltipStyle={{marginLeft: "0.5rem"}}>
                                <MythicActionButton iconOnly
                                    appearance="raised" colorMode="always" tone="info"
                                    size="small"
                                    onClick={()=>{setOpenHostDialog(true);}}
                                >
                                    <PublicIcon fontSize="small" />
                                </MythicActionButton>
                            </MythicStyledTooltip>
                            {openHostDialog &&
                                <MythicDialog fullWidth={true} maxWidth="md" open={openHostDialog}
                                              onClose={()=>{setOpenHostDialog(false);}}
                                              innerDialog={<HostFileDialog file_uuid={data.payload[0].filemetum.agent_file_id}
                                                                           file_name={b64DecodeUnicode(data.payload[0].filemetum.filename_text)}
                                                                           onClose={()=>{setOpenHostDialog(false);}} />}
                                />
                            }
                        </TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>Agent File ID</TableCell>
                        <TableCell>{data.payload[0].filemetum.agent_file_id}</TableCell>
                    </TableRow>
                    {data.payload[0].filemetum.c2profile_file_hosts?.length > 0 ? (
                        <TableRow hover>
                            <TableCell>Hosted Locations</TableCell>
                            <TableCell>
                                <HostedFileLocationsTable hostedFiles={data.payload[0].filemetum.c2profile_file_hosts} />
                            </TableCell>
                        </TableRow>
                    ) : null}
                    <TableRow hover>
                        <TableCell>SHA1</TableCell>
                        <TableCell>{data.payload[0].filemetum.sha1}</TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>MD5</TableCell>
                        <TableCell>{data.payload[0].filemetum.md5}</TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>Size</TableCell>
                        <TableCell>
                            <TableRowSizeCell cellData={data.payload[0].filemetum.size} />
                        </TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>Created By</TableCell>
                        <TableCell>{data.payload[0]?.operator?.username}</TableCell>
                    </TableRow>
                    <TableRow hover>
                        <TableCell>New Callbacks Allowed?</TableCell>
                        <TableCell>
                            <Switch
                                checked={payloadCallbackAllowed}
                                onChange={onToggleCallbackAllowed}
                                color="info"
                                inputProps={{'aria-label': 'primary checkbox'}}
                                name="callback_allowed"
                            />
                        </TableCell>
                    </TableRow>
                    {data.payload[0]?.eventstepinstance &&
                        <>
                            <TableRow hover>
                                <TableCell>Generated via Eventing</TableCell>
                                <TableCell>
                                    <Link color="textPrimary" underline="always"
                                          href={"/new/eventing?eventgroup=" +
                                    data.payload[0]?.eventstepinstance?.eventgroupinstance?.eventgroup.id +
                                        "&eventgroupinstance=" +
                                    data.payload[0]?.eventstepinstance?.eventgroupinstance?.id
                                    }>
                                        {data.payload[0]?.eventstepinstance?.eventgroupinstance?.eventgroup?.name} -
                                        {data.payload[0]?.eventstepinstance?.eventstep?.name}
                                    </Link>
                                </TableCell>
                            </TableRow>
                        </>
                    }
                </TableBody>
              </Table>
              </TableContainer>
              <MythicSectionHeader title="Build Parameters" />
              <TableContainer>
              <Table size="small" aria-label="details" style={{ "overflowWrap": "break-word"}}>
                <TableHead>
                  <TableRow>
                    <TableCell style={{width: "50%"}}>Parameter</TableCell>
                    <TableCell>Value</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody style={{whiteSpace: "pre-line", "overflowWrap": "break-word"}}>
                  {
                    buildParameters.map( (cmd, i) => (
                        <TableRow key={"buildprop" + i + "for" + props.payload_id} hover>
                            <TableCell>
                                <Typography style={{fontWeight: "600"}} >
                                    {cmd.name}
                                </Typography>
                                <Typography style={{fontSize: theme.typography.pxToRem(15), marginLeft: "10px"}}>
                                    {cmd.description}
                                </Typography>
                            </TableCell>
                            <TableCell>
                                <ParseForDisplay cmd={cmd} />
                                  {cmd.enc_key === null ? null : (<React.Fragment>
                                    <br/><b>Encryption Key: </b> {cmd.enc_key}
                                  </React.Fragment>) }
                                {cmd.dec_key === null ? null : (<React.Fragment>
                                    <br/><b>Decryption Key: </b> {cmd.dec_key}
                                </React.Fragment>) }
                            </TableCell>
                        </TableRow>
                    ))
                    
                  }
                </TableBody>
              </Table>
              </TableContainer>
              <MythicSectionHeader title="Build Steps" />
              <TableContainer>
              <Table size="small" aria-label="details" style={{ "overflowWrap": "break-word"}}>
                <TableHead>
                  <TableRow>
                    <TableCell style={{width: "30%"}}>Name</TableCell>
                    <TableCell>Description</TableCell>
                    <TableCell>Status</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {
                    buildSteps.map( (step, i) => (
                        <TableRow key={"buildstep" + i + "for" + props.payload_id}>
                            <TableCell>{step.step_name}</TableCell>
                            <TableCell>{step.step_description}</TableCell>
                            <TableCell>
                              <PayloadsTableRowBuildProcessPerStep key={'buildstepicon' + i + "for" + props.payload_id} payload_build_steps={buildSteps} step_number={step.step_number} />
                            </TableCell>
                        </TableRow>
                    ))
                    
                  }
                </TableBody>
              </Table>
              </TableContainer>
                { c2Profiles.map( (c2) => (
                    <React.Fragment key={"c2frag" + props.payload_id + c2.c2_profile}>
                          <MythicSectionHeader title={c2.c2_profile} />
                        <TableContainer>
                        <Table size="small" aria-label="details" style={{"overflowWrap": "break-word"}}>
                            <TableHead>
                              <TableRow>
                                <TableCell style={{width: "50%"}}>Parameter</TableCell>
                                <TableCell>Value</TableCell>
                              </TableRow>
                            </TableHead>
                            <TableBody style={{whiteSpace: "pre-line"}}>
                              {
                                c2.parameters.map( (cmd, j) => (
                                    <TableRow key={"c2frag" + props.payload_id + c2.c2_profile + j} hover>
                                        <TableCell>
                                            <Typography style={{fontWeight: "600"}} >
                                                {cmd.name}
                                            </Typography>
                                            <Typography style={{fontSize: theme.typography.pxToRem(15), marginLeft: "10px"}}>
                                                {cmd.description}
                                            </Typography>
                                        </TableCell>
                                        <TableCell>
                                            <ParseForDisplay cmd={cmd} />
                                          {cmd.enc_key === null ? null : (<React.Fragment>
                                            <br/><b>Encryption Key: </b> {cmd.enc_key}
                                          </React.Fragment>) }
                                        {cmd.dec_key === null ? null : (<React.Fragment>
                                            <br/><b>Decryption Key: </b> {cmd.dec_key}
                                        </React.Fragment>) }
                                        </TableCell>
                                    </TableRow>
                                ))
                                
                              }
                            </TableBody>
                          </Table>
                          </TableContainer>
                      </React.Fragment>
                ))}
                
                <React.Fragment>
                    <MythicSectionHeader
                        title="Loaded Commands"
                        actions={
                            <MythicActionButton variant="outlined" size="small" onClick={()=>{setOpenAddRemoveCommandsDialog(true)}}>Add/Remove Commands</MythicActionButton>
                        }
                    />
                    {commands.length > 0 &&
                      <TableContainer>
                      <Table size="small" aria-label="details" style={{"overflowWrap": "break-word"}}>
                      <TableHead>
                        <TableRow>
                          <TableCell>Command Name</TableCell>
                          <TableCell>Mythic Version</TableCell>
                          <TableCell>Loaded Version</TableCell>
                          <TableCell style={{width: "6.5rem"}}>Actions</TableCell>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {
                          commands.map( (cmd) => (
                              <TableRow key={cmd.cmd + props.payload_id} hover style={{background: cmd.mythic > cmd.payload ? (theme.palette.error.main) : ("")}}>
                                  <TableCell>{cmd.cmd}</TableCell>
                                  <TableCell>{cmd.mythic}</TableCell>
                                  <TableCell>{cmd.payload}</TableCell>
                                  <TableCell>
                                    <div className="items-center flex flex-wrap gap-3 flex-nowrap">
                                      <MythicStyledTooltip title="Open command documentation">
                                          <MythicActionButton iconOnly
                                              appearance="raised" colorMode="hover" tone="info"
                                              size="small"
                                              target="_blank"
                                              href={"/docs/" + data.payload[0].payloadtype.name.toLowerCase() + "/commands/" + cmd.cmd + "/"}
                                          >
                                              <MenuBookIcon fontSize="small" />
                                          </MythicActionButton>
                                      </MythicStyledTooltip>
                                      <MythicStyledTooltip title="Scripting parameters">
                                        <MythicActionButton iconOnly
                                            appearance="raised" colorMode="hover" tone="info"
                                            size="small"
                                            onClick={() => setOpenScriptDialog({
                                                open: true,
                                                command_id: cmd.command_id,
                                                command_name: cmd.cmd,
                                            })}
                                        >
                                          <PlayCircleFilledTwoToneIcon fontSize="small" />
                                        </MythicActionButton>
                                      </MythicStyledTooltip>
                                    </div>
                                  </TableCell>
                              </TableRow>
                          ))
                          
                        }
                          </TableBody>
                        </Table>
                        </TableContainer>
                      }
                </React.Fragment>

                {openScriptDialog.open &&
                  <MythicDialog
                      fullWidth={true}
                      maxWidth="lg"
                      open={openScriptDialog.open}
                      onClose={() => setOpenScriptDialog({open: false, command_id: 0, command_name: ""})}
                      innerDialog={
                        <ScriptingCommandDialog
                            command_id={openScriptDialog.command_id}
                            command_name={openScriptDialog.command_name}
                            onClose={() => setOpenScriptDialog({open: false, command_id: 0, command_name: ""})}
                        />
                      }
                  />
                }
                
                {openAddRemoveCommandsDialog &&
                  <MythicDialog fullWidth={true} maxWidth="md" open={openAddRemoveCommandsDialog} 
                      onClose={()=>{setOpenAddRemoveCommandsDialog(false);}} 
                      innerDialog={<AddRemoveCommandsDialog uuid={data.payload[0].uuid} filename={b64DecodeUnicode(data.payload[0].filemetum.filename_text)} onClose={()=>{setOpenAddRemoveCommandsDialog(false);}} onSubmit={addRemoveCommandsSubmit} />}
                  />
                }
                {openProgressIndicator &&
                    <Dialog
                      open={openProgressIndicator}
                      onClose={onCloseProgress}
                      scroll="paper"
                      fullWidth={true}
                      aria-labelledby="scroll-dialog-title"
                      aria-describedby="scroll-dialog-description"
                    >
                        <DialogContent>
                          {addProgress === addTotal.current ? (
                            "Adding Commands - Complete!"
                          ) : (
                            "Adding Commands..."
                          )}
                          <Box sx={{ display: 'flex', alignItems: 'center' }}>
                            <Box sx={{ width: '100%', mr: 1 }}>
                              <LinearProgress variant="determinate" value={normalizeAdd(addProgress)} valueBuffer={addProgress + 1} />
                            </Box>
                              <Typography  style={{width: "5rem"}} variant="body2" color="text.secondary">{addProgress} / {addTotal.current} </Typography>
                            </Box>
                          {removeProgress === removeTotal.current ? (
                            "Removing Commands - Complete!"
                          ) : (
                            "Removing Commands..."
                          )}
                          <Box sx={{ display: 'flex', alignItems: 'center' }}>
                            <Box sx={{ width: '100%', mr: 1 }}>
                              <LinearProgress variant="determinate" value={normalizeRemove(removeProgress)} valueBuffer={removeProgress + 1} />
                            </Box>
                              <Typography style={{width: "5rem"}} variant="body2" color="text.secondary">{removeProgress} / {removeTotal.current} </Typography>
                          </Box>
                        </DialogContent>
                    </Dialog>
                    
                  }
              {data.payload[0].wrapped_payload_id !== null &&
                <React.Fragment>
                  <MythicSectionHeader title="Wrapped Payload Information" dense={false} />
                  <DetailedPayloadInnerTable me={props.me} payload_id={data.payload[0].wrapped_payload_id} />
                </React.Fragment>
              }
          </React.Fragment>
        )
}
