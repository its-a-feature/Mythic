import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import React, {useEffect} from 'react';
import { gql, useMutation} from '@apollo/client';
import { CreatePayloadNavigationButtons} from './CreatePayloadNavigationButtons';
import Typography from '@mui/material/Typography';
import {PayloadSubscriptionNotification} from './PayloadSubscriptionNotification';
import MythicTextField from '../../MythicComponents/MythicTextField';
import {snackActions} from '../../utilities/Snackbar';
import {UploadTaskFile} from "../../MythicComponents/MythicFileUpload";
import {getSkewedNow} from "../../utilities/Time";
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import {ConfigurationSummary, GetGroupedParameters} from "./Step1SelectOS";
import MenuBookIcon from '@mui/icons-material/MenuBook';
import DriveFileRenameOutlineIcon from '@mui/icons-material/DriveFileRenameOutline';
import {MythicStyledTooltip} from "../../MythicComponents/MythicStyledTooltip";
import Split from 'react-split';

const create_payload = gql`
 mutation createPayloadMutation($payload: String!) {
  createPayload(payloadDefinition: $payload) {
    error
    status
    uuid
  }
}
 `;

function preventEmptySplitDrag(event){
    const gutter = event.target;
    // Split.js needs a nonzero combined pane width to calculate the drag.
    if(gutter.parentElement === event.currentTarget && gutter.classList.contains("gutter-horizontal") &&
        gutter.previousElementSibling.getBoundingClientRect().width === 0 &&
        gutter.nextElementSibling.getBoundingClientRect().width === 0){
        event.stopPropagation();
    }
}

export function Step5Build(props){
    const [fromNow, setFromNow] = React.useState( (getSkewedNow().toISOString()));
    const [filename, setFilename] = React.useState("");
    const [description, setDescription] = React.useState("");
    const [startSubscription, setStartSubscription] = React.useState(false);
    const [subscriptionID, setSubscriptionID] = React.useState("");
    const [createPayloadMutation] = useMutation(create_payload, {
        update: (cache, {data}) => {
            setSubscriptionID(data.createPayload.uuid);
            if(data.createPayload.status === "success"){
                snackActions.info("Submitted payload to build pipeline", {autoClose: 1000});
                if(!startSubscription){
                    setStartSubscription(true);
                }
            }else{
                snackActions.error(data.createPayload.error);
            }
        },
        onError: () => {
            snackActions.error("Failed to create Payload. Do you have an active operation set?")
        }
    });

    useEffect( () => {
        if(props.buildOptions[1]["file_extension"] !== ""){
            setFilename(props.buildOptions[1]["payload_type"] + "." + props.buildOptions[1]["file_extension"]);
        }else{
            setFilename(props.buildOptions[1]["payload_type"] );
        }
        
    }, [props.buildOptions]);
    const onChangeFilename = (name, value, error) => {
        setFilename(value);
    }
    const onChangeDescription = (name, value, error) => {
        setDescription(value);
    }
    const finished = async () => {
        let buildParameters = [];
        let params = GetGroupedParameters({
            buildParameters: props.buildOptions[1]["parameters"],
            os: props.buildOptions[1].os,
            c2_name: undefined}).reduce( (prev, cur) => {
               return [...prev, ...cur.parameters];
        }, []);
        for(let i = 0; i < params.length; i++){
            let param = params[i];
            if (param.parameter_type === "Dictionary") {
                const newDict = param.value.reduce((prev, cur) => {
                    if (cur.default_show) {
                        return {...prev, [cur.name]: cur.value};
                    }
                    return {...prev}
                }, {});
                buildParameters.push({name: param.name, value: newDict});
            } else if (param.parameter_type === "File") {
                if (typeof param.value === "string") {
                    buildParameters.push({name: param.name, value: param.value});
                }else if(param.value.legacy){
                    buildParameters.push({name: param.name, value: param.value.name});
                } else {
                    const newUUID = await UploadTaskFile(param.value, "Uploaded as build parameter for " + filename);
                    if (newUUID) {
                        if (newUUID !== "Missing file in form") {
                            buildParameters.push({name: param.name, value: newUUID});
                        }
                    } else {
                        snackActions.error("Failed to upload files")
                        return;
                    }
                }
            }else if(param.parameter_type === "FileMultiple"){
                let fileMultipleValues = [];
                for(let j = 0; j < param.value.length; j++){
                    if (typeof param.value[j] === "string") {
                        fileMultipleValues.push(param.value[j]);
                    }else if(param.value[j].legacy){
                        fileMultipleValues.push(param.value[j].name);
                    } else {
                        const newUUID = await UploadTaskFile(param.value[j], "Uploaded as build parameter for " + filename);
                        if (newUUID) {
                            if (newUUID !== "Missing file in form") {
                                fileMultipleValues.push(newUUID);
                            }
                        } else {
                            snackActions.error("Failed to upload files")
                            return;
                        }
                    }
                }
                buildParameters.push({name: param.name, value: fileMultipleValues});
            } else {
                buildParameters.push({name: param.name, value: param.value});
            }
        }
        let c2Profiles = [];
        for(let i = 0; i < props.buildOptions[3]?.c2?.length; i++){
            let instanceParam = {};
            let c2params = GetGroupedParameters({
                buildParameters: props.buildOptions[3].c2[i].c2profileparameters,
                os: props.buildOptions[1].os,
                c2_name: props.buildOptions[3].c2[i].name}).reduce( (prev, cur) => {
                return [...prev, ...cur.parameters];
            }, []);
            for(let j = 0; j < c2params.length; j++){
                let param = c2params[j];
                if(param.parameter_type === "Dictionary"){
                    const newDict = param.value.reduce( (prev, cur) => {
                        if(cur.default_show){
                            return {...prev, [cur.name]: cur.value};
                        }
                        return {...prev}
                    }, {});
                    instanceParam = {...instanceParam, [param.name]: newDict};
                } else if (param.parameter_type === "File") {
                    if (typeof param.value === "string") {
                        instanceParam = {...instanceParam, [param.name]: param.value};
                    } else {
                        const newUUID = await UploadTaskFile(param.value, "Uploaded as c2 parameter for " + filename);
                        if (newUUID) {
                            if (newUUID !== "Missing file in form") {
                                instanceParam = {...instanceParam, [param.name]: newUUID};
                            } else {
                                snackActions.error("Failed to upload files, missing file")
                            }
                        } else {
                            snackActions.error("Failed to upload files")
                            return;
                        }
                    }
                }else if(param.parameter_type === "FileMultiple"){
                    let fileMultipleValues = [];
                    for(let j = 0; j < param.value.length; j++){
                        if (typeof param.value[j] === "string") {
                            fileMultipleValues.push(param.value[j]);
                        } else {
                            const newUUID = await UploadTaskFile(param.value[j], "Uploaded as c2 parameter for " + filename);
                            if (newUUID) {
                                if (newUUID !== "Missing file in form") {
                                    fileMultipleValues.push(newUUID);
                                } else {
                                    snackActions.error("Failed to upload files, missing file")
                                }
                            } else {
                                snackActions.error("Failed to upload files")
                                return;
                            }
                        }
                    }
                    instanceParam = {...instanceParam, [param.name]: fileMultipleValues};
                } else {
                    instanceParam = {...instanceParam, [param.name]: param.value};
                    //return {...prev, [param.name]: param.value}
                }
            }
            c2Profiles.push({
                "c2_profile": props.buildOptions[3].c2[i].name,
                "c2_profile_parameters": instanceParam,
            })

        }
        const finishedPayload = {
            "selected_os": props.buildOptions[1].os,
            "payload_type": props.buildOptions[1].payload_type,
            "filename": filename,
            "description": description,
            "commands": props.buildOptions[2],
            "build_parameters": buildParameters,
            "c2_profiles": c2Profiles
            };
        //console.log("finishedPayload", finishedPayload)
        snackActions.info("Submitted Creation to Mythic...", {autoClose: 1000});
        createPayloadMutation({variables: {payload: JSON.stringify(finishedPayload)}}).catch( (e) => {console.log(e)} );
    }
    const canceled = () => {
        props.canceled();
    }

    return (
        <div className="flex flex-column gap-6 h-full min-h-0">
            <div className="flex flex-fill flex-column gap-6 min-h-0 overflow-hidden">
                <div className="mythic-create-selection-grid flex-none gap-6 min-w-0 grid">
                    <section className="mythic-create-section p-6 flex flex-column gap-5 min-h-0 min-w-0 overflow-hidden rounded bg-surface-muted border-subtle">
                        <div className="mythic-create-agent-summary items-start flex gap-6 min-w-0">
                            <div className="mythic-create-agent-icon items-center flex justify-center rounded bg-neutral-1 border-subtle">
                                <MythicAgentSVGIcon payload_type={props.buildOptions[1].payload_type} style={{width: "100%", height: "100%", objectFit: "contain"}} />
                            </div>
                            <div className="mythic-create-meta-list flex flex-column gap-4 min-w-0">
                                <div>
                                    <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">Operating system</span>
                                    <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{props.buildOptions[1].os}</div>
                                </div>
                                <div>
                                    <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">Description</span>
                                    <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{props.buildOptions[1].description}</div>
                                </div>
                                <MythicStyledTooltip title={"Edit OS / Payload Type"}>
                                    <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="info" size="small" onClick={() => props.moveToStep(0)}>
                                        <DriveFileRenameOutlineIcon />
                                    </MythicActionButton>
                                </MythicStyledTooltip>
                            </div>
                        </div>
                    </section>
                    <section className="mythic-create-section p-6 flex flex-column gap-5 min-h-0 min-w-0 overflow-hidden rounded bg-surface-muted border-subtle">
                        <div className="mythic-create-section-header items-start flex gap-6 justify-between min-w-0">
                            <div>
                                <Typography component="div" className="mythic-create-section-title text-sm font-800 leading-125 text-primary">
                                    Payload name and description
                                </Typography>
                                <Typography component="div" className="mythic-create-section-description text-xs leading-135 text-muted">
                                    These values are used for the generated file and operator-facing description.
                                </Typography>
                            </div>
                        </div>
                        <div className="mythic-form flex flex-column gap-6 min-w-0 w-full">
                            <MythicTextField onEnter={finished} autoFocus={true} required={false} placeholder={"Filename"}
                                             value={filename} multiline={false} onChange={onChangeFilename} display="inline-block"/>
                            <MythicTextField onEnter={finished} required={false} placeholder={"description"} value={description}
                                             multiline={false} onChange={onChangeDescription} display="inline-block"/>
                        </div>
                    </section>
                </div>

                <Split direction="horizontal"
                       sizes={[30, 30, 40]}
                       minSize={0}
                       gutterSize={0}
                       snapOffset={0}
                       onMouseDownCapture={preventEmptySplitDrag}
                       onTouchStartCapture={preventEmptySplitDrag}
                       className="flex flex-fill min-h-0 overflow-hidden"
                >
                    <div className="min-w-0 overflow-hidden">
                        <section className="mythic-create-section p-6 flex flex-column gap-5 h-full overflow-auto rounded bg-surface-muted border-subtle">
                            <Typography component="div" className="text-center text-sm font-800 leading-125 text-primary">
                                Build parameter configuration
                                <MythicStyledTooltip title={"Edit Build Parameters"}>
                                    <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="info" size="small" onClick={() => props.moveToStep(1)}>
                                        <DriveFileRenameOutlineIcon />
                                    </MythicActionButton>
                                </MythicStyledTooltip>
                            </Typography>
                            <ConfigurationSummary buildParameters={props.buildOptions[1].parameters} os={props.buildOptions[1].os} />
                        </section>
                    </div>
                    <div className="min-w-0 overflow-hidden">
                        <section className="mythic-create-section p-6 flex flex-column gap-5 h-full overflow-auto rounded bg-surface-muted border-subtle">
                            <Typography component="div" className="text-center text-sm font-800 leading-125 text-primary">
                                Command selection
                                <MythicStyledTooltip title={"Edit Commands"}>
                                    <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="info" size="small" onClick={() => props.moveToStep(2)}>
                                        <DriveFileRenameOutlineIcon />
                                    </MythicActionButton>
                                </MythicStyledTooltip>
                            </Typography>
                            {props.buildOptions[2]?.map(c => (
                                <div key={c} className="flex items-center justify-between">
                                    {c}
                                    <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="info" size="small" onClick={(e) => e.stopPropagation()}
                                                href={"/docs/" + props.buildOptions[1].payload_type.toLowerCase() + "/commands/" + c + "/"}
                                                style={{marginLeft: "10px", float: "right"}} target="_blank">
                                        <MenuBookIcon fontSize="small"/>
                                    </MythicActionButton>
                                </div>
                            ))}
                        </section>
                    </div>
                    <div className="min-w-0 overflow-hidden">
                        <section className="mythic-create-section p-6 flex flex-column gap-5 h-full overflow-auto rounded bg-surface-muted border-subtle">
                            <Typography component="div" className="text-center text-sm font-800 leading-125 text-primary">
                                C2 configuration
                                <MythicStyledTooltip title={"Edit C2 Parameters"}>
                                    <MythicActionButton iconOnly appearance="raised" colorMode="hover" tone="info" size="small" onClick={() => props.moveToStep(3)}>
                                        <DriveFileRenameOutlineIcon />
                                    </MythicActionButton>
                                </MythicStyledTooltip>
                            </Typography>
                            {props.buildOptions[3]?.c2?.map( (c, index) => (
                                <ConfigurationSummary key={c.name + index} buildParameters={c.c2profileparameters}
                                                      os={props.buildOptions[1].os} c2_name={c.name} />
                            ))}
                        </section>
                    </div>
                </Split>
            </div>

            <CreatePayloadNavigationButtons
                first={props.first}
                last={props.last}
                canceled={canceled}
                finished={finished}
            />
            {startSubscription &&
                <PayloadSubscriptionNotification me={props.me} subscriptionID={subscriptionID} fromNow={fromNow}/>}
        </div>

    );
} 
/*
<div style={{display: "flex", flexDirection: "column", height: "100%", width: "100%"}}>
            <Typography variant="h3" align="left" id="selectc2profiles" component="div"
                        style={{"marginLeft": "10px"}}>
                Payload Review
            </Typography>
            <br/>
            <div style={{display: "flex", flexDirection: "column", flexGrow: 1}}>
                <MythicTextField onEnter={finished} autoFocus={true} required={false} placeholder={"Filename"}
                                 value={filename} multiline={false} onChange={onChangeFilename} display="inline-block"/>
                <MythicTextField onEnter={finished} required={false} placeholder={"description"} value={description}
                                 multiline={false} onChange={onChangeDescription} display="inline-block"/>
            </div>
            <CreatePayloadNavigationButtons first={props.first} last={props.last} canceled={canceled}
                                            finished={finished} startOver={props.startOver} showExtraOptions={showExtraOptions}/>
            <br/><br/>
            {startSubscription &&
                <PayloadSubscriptionNotification me={props.me} subscriptionID={subscriptionID} fromNow={fromNow}/>}

        </div>
 */
