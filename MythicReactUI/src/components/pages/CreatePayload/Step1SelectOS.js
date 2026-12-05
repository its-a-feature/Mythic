import React from 'react';
import {gql} from '@apollo/client';
import Select from '@mui/material/Select';
import { CreatePayloadNavigationButtons} from './CreatePayloadNavigationButtons';
import Typography from '@mui/material/Typography';
import { snackActions } from '../../utilities/Snackbar';
import MenuItem from '@mui/material/MenuItem';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {useMythicLazyQuery} from "../../utilities/useMythicLazyQuery";
import {PayloadSelect} from "../CreateWrapper/Step3SelectPayload";
import {MythicAgentSVGIcon} from "../../MythicComponents/MythicAgentSVGIcon";
import AddCircleIcon from '@mui/icons-material/AddCircle';
import {getDefaultChoices, getDefaultValueForType} from "./Step2SelectPayloadType";
import {CreatePayloadBuildParametersTable} from "./CreatePayloadBuildParametersTable";
import {ParseForDisplay} from "../Payloads/DetailedPayloadTable";
import {getModifiedC2Params} from "./Step4C2Profiles";
import { Backdrop } from '@mui/material';
import {MythicLoadingState} from "../../MythicComponents/MythicStateDisplay";


const GET_Payload_Types = gql`
query getPayloadTypesQuery {
  payloadtype(where: {deleted: {_eq: false}, wrapper: {_eq: false}, agent_type: {_in: ["agent", "service"]}}) {
    id
    supported_os
    name
    note
    semver
    payloadtypec2profiles{
        c2profile{
            name
        }
    }
  }
}
 `;

export const GetPayloads = gql`
query payloads($payloadType: String!, $os: String!) {
  payload(where: {auto_generated: {_eq: false}, os: {_eq: $os}, payloadtype: {name: {_eq: $payloadType}}, deleted: {_eq: false}}, order_by: {id: desc}) {
      id
      description
      uuid
      creation_time
      build_phase
      build_metadata
      payload_build_steps(order_by: {step_number: asc}) {
        step_name
        step_number
        step_success
        step_skip
        start_time
        end_time
        step_stdout
        step_stderr
        id
      }
      filemetum {
        agent_file_id
        filename_text
        id
      }
  }
}
 `;

export const GetBuildParametersQuery = gql`
query getPayloadTypesBuildParametersQuery($payloadtype: String!) {
  payloadtype(where: {name: {_eq: $payloadtype}}) {
    name
    id
    file_extension
    agent_type
    note
    supports_dynamic_loading
    supported_crypto_schemes
    supports_multiple_c2_in_build
    supports_multiple_c2_instances_in_build
    c2_parameter_deviations
    semver
    buildparameters(where: {deleted: {_eq: false} }, order_by: {description: asc}) {
        default_value
        description
        format_string
        id
        name
        parameter_type
        crypto_type
        randomize
        required
        verifier_regex
        choices
        group_name
        supported_os
        hide_conditions
        ui_position
        dynamic_query_function
        choices_display_names
        display_name
        json_string_schema
    }
  }
  buildparameterinstance(where: {instance_name: {_is_null: false}, buildparameter: {deleted: {_eq: false}, payloadtype: {name: {_eq: $payloadtype}}}}, distinct_on: instance_name, order_by: {instance_name: asc}) {
    instance_name
    id
  }
}
 `;
const GetBuildParameterInstanceQuery = gql`
query getBuildParameterInstanceQuery($name: String!, $payloadtype: String!) {
  buildparameterinstance(where: {instance_name: {_eq: $name}, buildparameter: {deleted: {_eq: false}, payloadtype: {name: {_eq: $payloadtype}}}}) {
    buildparameter {
      default_value
      description
      format_string
      id
      name
      parameter_type
      crypto_type
      randomize
      required
      verifier_regex
      choices
      group_name
      supported_os
      hide_conditions
      ui_position
      dynamic_query_function
      choices_display_names
      display_name
      json_string_schema
    }
    id
    value
  }
}
 `;
const GetPayloadBuildQuery = gql`
query getPayloadTypesBuildParametersQuery($payload_id: Int!) {
  payload_by_pk(id: $payload_id) {
    buildparameterinstances {
        build_parameter_id
        value
    }
    payloadcommands {
      command {
        cmd
      }
    }
    payloadtype {
        name
        id
        file_extension
        agent_type
        note
        supports_dynamic_loading
        supported_crypto_schemes
        supports_multiple_c2_in_build
        supports_multiple_c2_instances_in_build
        c2_parameter_deviations
        semver
        buildparameters(where: {deleted: {_eq: false} }, order_by: {description: asc}) {
            default_value
            description
            format_string
            id
            name
            parameter_type
            crypto_type
            randomize
            required
            verifier_regex
            choices
            group_name
            supported_os
            hide_conditions
            ui_position
            dynamic_query_function
            choices_display_names
            display_name
            json_string_schema
        }
    }
    c2profileparametersinstances{
        c2profileparameter {
          default_value
          description
          format_string
          id
          name
          parameter_type
          crypto_type
          randomize
          required
          verifier_regex
          choices
          ui_position
          choices_display_names
          display_name
          json_string_schema
          hide_conditions
          group_name
          c2profile {
              name
              id
              is_p2p
              c2profileparametersinstances(where: {instance_name: {_is_null: false}}, distinct_on: instance_name, order_by: {instance_name: asc}){
                    instance_name
                    id
                }
          }
        }
        id
        value
        count
      }
    }
}
 `;

const parseJSONValue = (value, fallback) => {
    try {
        return JSON.parse(value);
    } catch (error) {
        return fallback;
    }
};

const parseBooleanValue = (value) => {
    if(typeof value === "boolean"){
        return value;
    }
    if(typeof value === "string"){
        return value.toLowerCase() === "true" || value.toLowerCase() === "t";
    }
    return Boolean(value);
};

const prepareDefaultBuildParameter = (param) => {
    const initialValue = getDefaultValueForType(param);
    return {
        ...param,
        error: false,
        default_value: initialValue,
        value: initialValue,
        trackedValue: initialValue,
        initialValue: initialValue,
        choices: getDefaultChoices(param)
    };
};

const getSavedBuildParameterValue = (param, savedValue) => {
    switch(param.parameter_type){
        case "Array":
        case "TypedArray":
        case "ChooseMultiple":
        case "FileMultiple":
            return parseJSONValue(savedValue, savedValue);
        case "Dictionary":
            return parseJSONValue(savedValue, {});
        case "File":
            return savedValue;
        case "Boolean":
            return parseBooleanValue(savedValue);
        case "Number":
            return savedValue * 1;
        default:
            return savedValue;
    }
};

const prepareSavedBuildParameter = (param, savedValue, useSavedValueAsInitial=false) => {
    const choices = getDefaultChoices(param);
    const initialValue = useSavedValueAsInitial ? getSavedBuildParameterValue(param, savedValue) : getDefaultValueForType(param);
    if(param.parameter_type === "Dictionary"){
        const finalDict = getSavedBuildParameterValue(param, savedValue);
        const finalArray = Object.keys(finalDict).map(key => {
            const choice = choices.find(c => c.name === key);
            return {
                name: key,
                value: finalDict[key],
                default_show: true,
                default_value: choice?.default_value,
            };
        });
        const preparedChoices = choices.map(c => ({...c, default_show: false}));
        return {
            ...param,
            error: false,
            value: finalArray,
            trackedValue: finalArray,
            initialValue: useSavedValueAsInitial ? finalArray : getDefaultValueForType(param),
            default_value: getDefaultValueForType(param),
            choices: preparedChoices,
        };
    }
    const value = getSavedBuildParameterValue(param, savedValue);
    return {
        ...param,
        error: false,
        value,
        trackedValue: param.parameter_type === "File" ? {name: value, legacy: true} : value,
        initialValue,
        choices,
    };
};

export function Step1SelectOS(props){
    const [os, setOS] = React.useState('');
    const [openBackdrop, setOpenBackdrop] = React.useState(true);
    const [payloadtypeData, setPayloadtypeData] = React.useState({});
    const [payloadtypesPerOS, setPayloadtypesPerOS] = React.useState({});
    const [C2PerOS, setC2PerOS] = React.useState({});
    const [osOptions, setOSOptions] = React.useState([]);
    const [selectedPayloadType, setSelectedPayloadType] = React.useState('');
    const [payloadOptions, setPayloadOptions] = React.useState([]);
    const payloadConfigRef = React.useRef({});
    const getPayloadTypeAndPreviousData = useMythicLazyQuery(GET_Payload_Types, {fetchPolicy: "network-only",
    });
    const getPayloads = useMythicLazyQuery(GetPayloads, { fetchPolicy: "network-only",
    })
    const getPayloadConfig = useMythicLazyQuery(GetPayloadBuildQuery, { fetchPolicy: "network-only",
    })
    React.useEffect( () => {
        getPayloadTypeAndPreviousData({})
            .then(({data}) => {
                let payloadTypeOS = {};
                let C2OS = {};
                const payloadTypeData = data.payloadtype.reduce( (prev, cur) => {
                    return {...prev, [cur.name]: {...cur}};
                }, {});
                setPayloadtypeData(payloadTypeData);
                const optionsReduced= data.payloadtype.reduce((currentOptions, payloadtype) => {
                    const adds = payloadtype.supported_os.reduce( (prev, os) => {
                        if(payloadTypeOS[os] === undefined){
                            payloadTypeOS[os] = [payloadtype.name];
                        } else {
                            payloadTypeOS[os].push(payloadtype.name);
                            payloadTypeOS[os].sort();
                        }
                        if(C2OS[os] === undefined){
                            C2OS[os] = [...payloadtype.payloadtypec2profiles.map(c => c.c2profile.name)];
                        } else {
                            let newProfiles = payloadtype.payloadtypec2profiles.map(c => c.c2profile.name);
                            C2OS[os] = C2OS[os].reduce( (prevC2, curC2) => {
                                if(prevC2.includes(curC2)){
                                    return [...prevC2];
                                }
                                return [...prevC2, curC2];
                            }, [...newProfiles]).sort();
                        }
                        if(!currentOptions.includes(os)){
                            return [...prev, os];
                        }
                        return prev;
                    }, []);
                    return [...currentOptions, ...adds];
                }, []);
                const sortedOptions = optionsReduced.sort();
                if(props.prevData !== undefined){
                    setOS(props.prevData.os);
                    setSelectedPayloadType(props.prevData.payload_type);
                }
                else if(os === "" && sortedOptions.length > 0){
                    setOS(sortedOptions[0]);
                    setSelectedPayloadType(payloadTypeOS[sortedOptions[0]][0]);
                } else if(sortedOptions.length === 0){
                    snackActions.error("No Payload Types installed");
                }
                setPayloadtypesPerOS(payloadTypeOS);
                setC2PerOS(C2OS);
                setOSOptions(sortedOptions);
            })
            .catch((data) => {console.log(data)})
    }, [props.prevData, props.first])
    React.useEffect( () => {
        setOpenBackdrop(true);
        getPayloads({variables: {payloadType: selectedPayloadType, os}})
            .then(({data}) => {
                setPayloadOptions(data.payload);
                setOpenBackdrop(false);
            })
            .catch(({data}) => {
                console.log(data);
                setOpenBackdrop(false);
            });
    }, [selectedPayloadType, os]);

    const finished = (clearNextPrevious) => {
        if(props.first){
            props.finished({
                "os": os,
                "payload_type": selectedPayloadType
            }, clearNextPrevious);
        } else {
            props.finished({...payloadConfigRef.current});
        }
    }
    const canceled = () => {
        props.canceled();
    }
    const onChangeOS = (e) => {
        setOS(e.target.value);
        setSelectedPayloadType(payloadtypesPerOS[e.target.value][0]);
    }
    const onSelectedPayload = (payload) => {
        let newConfig = {
            0: {
                "os": os,
                "payload_type": selectedPayloadType,
                "payload": payload.id,
            },
        };
        getPayloadConfig({variables: {payload_id: payload.id}})
            .then(({data}) => {
                newConfig[1] = {
                    os: os,
                    payload: payload.id,
                    payload_type: selectedPayloadType,
                    agent_type: data.payload_by_pk.payloadtype.agent_type,
                    description: data.payload_by_pk.payloadtype.note,
                    file_extension: data.payload_by_pk.payloadtype.file_extension,
                    supports_dynamic_loading: data.payload_by_pk.payloadtype.supports_dynamic_loading,
                    supported_crypto_schemes: data.payload_by_pk.payloadtype.supported_crypto_schemes || [],
                    supports_multiple_c2_in_build: data.payload_by_pk.payloadtype.supports_multiple_c2_in_build,
                    supports_multiple_c2_instances_in_build: data.payload_by_pk.payloadtype.supports_multiple_c2_instances_in_build,
                    c2_parameter_deviations: data.payload_by_pk.payloadtype.c2_parameter_deviations,
                };
                const params = data.payload_by_pk.payloadtype.buildparameters.map((param) => {
                    for (let p = 0; p < data.payload_by_pk.buildparameterinstances.length; p++) {
                        if (data.payload_by_pk.buildparameterinstances[p]["build_parameter_id"] === param.id) {
                            return prepareSavedBuildParameter(
                                param,
                                data.payload_by_pk.buildparameterinstances[p]["value"],
                                true
                            );
                        }
                    }
                    return prepareDefaultBuildParameter(param);
                });
                //params.sort((a, b) => -b.description.localeCompare(a.description));
                params.sort(sortByUiPositionThenName);
                newConfig[1].parameters = params;
                newConfig[2] = data.payload_by_pk.payloadcommands.map( c => c.command.cmd);
                newConfig[3] = {
                    payload_type: selectedPayloadType,
                }
                const c2 = data.payload_by_pk.c2profileparametersinstances.reduce( (prev, cur) => {
                    let inst = {...cur, ...cur.c2profileparameter};
                    if(inst.parameter_type === "Array" || inst.parameter_type === "ChooseMultiple" || inst.parameter_type === "TypedArray" || inst.parameter_type === "FileMultiple"){
                        try{
                            inst["value"] = JSON.parse(inst["value"]);
                        }catch(error){
                            inst["value"] = inst["value"];
                        }
                        try{
                            inst["trackedValue"] = JSON.parse(inst["value"]);
                        }catch(error){
                            inst["trackedValue"] = inst["value"];
                        }
                        inst["initialValue"] = getDefaultValueForType(inst);
                        inst["choices"] = getDefaultChoices(inst);
                    } else if(inst.parameter_type === "Dictionary"){
                        //
                        let choices = getDefaultChoices(inst);
                        let finalDict = JSON.parse(inst["value"]); // this is a dictionary instead of an array, so fix it back
                        let finalDictKeys = Object.keys(finalDict);
                        let finalArray = [];
                        for(let i = 0; i < finalDictKeys.length; i++){
                            let newDict = {
                                name: finalDictKeys[i],
                                value: finalDict[finalDictKeys[i]],
                                default_show: true
                            };
                            for(let j = 0; j < choices.length; j++){
                                if(choices[j].name === finalDictKeys[i]){
                                    newDict["default_value"] = choices[j]["default_value"]
                                }
                            }
                            finalArray.push(newDict);
                        }
                        choices = choices.map(c => {return {...c, default_show: false}});
                        let initialValue = getDefaultValueForType(inst);
                        inst = {...inst, value: finalArray, choices: choices, trackedValue: finalArray, initialValue: initialValue, default_value: initialValue};
                    } else if(inst.parameter_type === "File") {
                        inst["choices"] = getDefaultChoices(inst);
                        inst["trackedValue"] = {name: inst["value"], legacy: true};
                        inst["initialValue"] = getDefaultValueForType(inst);
                    } else {
                        inst["choices"] = getDefaultChoices(inst);
                        inst["trackedValue"] = inst["value"];
                        inst["initialValue"] = getDefaultValueForType(inst);
                    }
                    for(let i = 0; i < prev.length; i++){
                        if(prev[i].name === cur.c2profileparameter.c2profile.name && prev[i].count === cur.count){
                            prev[i].c2profileparameters.push({
                                ...inst
                            });
                            return [...prev];
                        }
                    }
                    return [...prev, {
                        id: cur.c2profileparameter.c2profile.id,
                        is_p2p: cur.c2profileparameter.c2profile.is_p2p,
                        name: cur.c2profileparameter.c2profile.name,
                        count: cur.count,
                        selected_instance: "None",
                        c2profileparameters: [{
                            ...inst
                        }],
                        c2profileparametersinstances: [...cur.c2profileparameter.c2profile.c2profileparametersinstances]
                    }]
                }, []);
                //console.log("before getModifiedC2Params", c2);

                const profiles = c2.map( (profile) => {
                    const parameters = getModifiedC2Params(profile, profile.c2profileparameters, newConfig[1], true);
                    //parameters.sort((a,b) => -b.description.localeCompare(a.description));
                    parameters.sort(sortByUiPositionThenName);
                    return {...profile, c2profileparameters: parameters, "selected_instance": "None"};
                });
                newConfig[3].c2 = profiles;

                //console.log("newConfig", newConfig);
                props.setAllData(newConfig);
            })
            .catch((data) => console.log(data));

    }
    const onStartFresh = () => {
        finished(true)
    }
    const onUpdatePayloadConfig = (payload) => {
        payloadConfigRef.current = payload
    }
    return (
        <div className="mythic-create-flow-shell flex flex-column gap-6 h-full min-h-0">
            <div className="mythic-create-flow-content flex flex-fill flex-column gap-6 min-h-0 overflow-hidden">
                <div className="mythic-create-selection-grid flex-none gap-6 min-w-0 grid">
                    <section className="mythic-create-section p-6 flex flex-column gap-5 min-h-0 min-w-0 overflow-hidden rounded bg-surface-muted border-subtle">
                        <div className="mythic-create-section-header items-start flex gap-6 justify-between min-w-0">
                            <div>
                                <Typography component="div" className="mythic-create-section-title text-sm font-800 leading-125 text-primary">
                                    Select operating system
                                </Typography>
                                <Typography component="div" className="mythic-create-section-description text-xs leading-135 text-muted">
                                    Filter payload types and C2 profiles by the target platform.
                                </Typography>
                            </div>
                        </div>
                        <Select
                            className="mythic-create-select w-full"
                            value={os}
                            disabled={!props.first}
                            onChange={onChangeOS}
                        >
                            {
                                osOptions.map((opt) => (
                                    <MenuItem key={"step1" + opt} value={opt}>{opt}</MenuItem>
                                ))
                            }
                        </Select>
                        <div className="mythic-create-meta-list flex flex-column gap-4 min-w-0">
                            <div>
                                <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">Compatible payload types</span>
                                <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{payloadtypesPerOS[os]?.join(", ")}</div>
                            </div>
                            <div>
                                <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">Compatible C2 profiles</span>
                                <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{C2PerOS[os]?.join(", ")}</div>
                            </div>
                        </div>
                    </section>
                    <section className="mythic-create-section p-6 flex flex-column gap-5 min-h-0 min-w-0 overflow-hidden rounded bg-surface-muted border-subtle">
                        <div className="mythic-create-section-header items-start flex gap-6 justify-between min-w-0">
                            <div>
                                <Typography component="div" className="mythic-create-section-title text-sm font-800 leading-125 text-primary">
                                    Select payload type
                                </Typography>
                                <Typography component="div" className="mythic-create-section-description text-xs leading-135 text-muted">
                                    Choose the agent family to configure for this build.
                                </Typography>
                            </div>
                        </div>
                        <Select
                            className="mythic-create-select w-full"
                            disabled={!props.first}
                            value={selectedPayloadType}
                            onChange={evt => setSelectedPayloadType(evt.target.value)}
                        >
                            {
                                payloadtypesPerOS[os]?.map((opt) => (
                                    <MenuItem key={"step1" + opt} value={opt}>{opt}</MenuItem>
                                ))
                            }
                        </Select>
                        <div className="mythic-create-agent-summary items-start flex gap-6 min-w-0">
                            <div className="mythic-create-agent-icon items-center flex justify-center rounded bg-neutral-1 border-subtle">
                                <MythicAgentSVGIcon payload_type={selectedPayloadType} style={{width: "100%", height: "100%", objectFit: "contain"}} />
                            </div>
                            <div className="mythic-create-meta-list flex flex-column gap-4 min-w-0">
                                <div>
                                    <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">Version</span>
                                    <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{payloadtypeData[selectedPayloadType]?.semver || "Unknown"}</div>
                                </div>
                                <div>
                                    <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">Description</span>
                                    <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{payloadtypeData[selectedPayloadType]?.note || "No description available."}</div>
                                </div>
                                <div>
                                    <span className="mythic-create-meta-label text-xs font-750 leading-120 text-muted">C2</span>
                                    <div className="mythic-create-meta-value text-sm leading-135 wrap-anywhere text-primary">{payloadtypeData[selectedPayloadType]?.payloadtypec2profiles.map(c => c.c2profile.name).join(", ") || "None"}</div>
                                </div>
                            </div>
                        </div>
                    </section>
                </div>
                <section className="mythic-create-section p-6 flex flex-column gap-5 mythic-create-section-fill flex-fill min-h-0 min-w-0 overflow-hidden rounded bg-surface-muted border-subtle">
                    {props.first ? (
                        <div style={{display: "flex", flexDirection: "column", flexGrow: 1, minHeight: 0, overflow: "hidden", position: "relative"}}>
                            {openBackdrop &&
                                <Backdrop open={openBackdrop} style={{zIndex: 2000, position: "absolute"}}>
                                    <MythicLoadingState compact title="Loading payloads" description="Fetching compatible payloads." sx={{color: "inherit"}} />
                                </Backdrop>
                            }
                            {!openBackdrop &&
                                <StartFromExistingPayloadOrStartFresh first={props.first}
                                                                      last={props.last}
                                                                      canceled={canceled}
                                                                      onSelectedPayload={onSelectedPayload}
                                                                      payloadOptions={payloadOptions}
                                                                      onStartFresh={onStartFresh}
                                />
                            }
                        </div>
                    ) : (
                        <ConfigureBuildParameters os={os} selectedPayloadType={selectedPayloadType}
                                                  prevData={props.prevData}
                                                  onUpdatePayloadConfig={onUpdatePayloadConfig} />
                    )}
                </section>
            </div>
            <div className="mythic-create-flow-footer flex-none">
                <CreatePayloadNavigationButtons
                    first={props.first}
                    last={props.last}
                    canceled={canceled}
                    finished={finished}
                />
                <br/><br/>
            </div>
        </div>
    );
}

export const StartFromExistingPayloadOrStartFresh = (
    {first, last, canceled, onSelectedPayload, payloadOptions, onStartFresh}
) => {
    return (
        <>
            <div className="mythic-create-section-header items-start flex gap-6 justify-between min-w-0">
                <div>
                    <Typography component="div" className="mythic-create-section-title text-sm font-800 leading-125 text-primary">
                        Continue from existing payload
                    </Typography>
                    <Typography component="div" className="mythic-create-section-description text-xs leading-135 text-muted">
                        Select a compatible payload to reuse its configuration, or start with defaults.
                    </Typography>
                </div>
                <div className="mythic-create-section-actions items-center flex flex-none flex-wrap gap-3">
                    <MythicActionButton
                            compact
                            tone="success"
                            size="small"
                            variant="contained"
                            onClick={onStartFresh}
                            startIcon={<AddCircleIcon fontSize="small" />} >
                        Start Fresh
                    </MythicActionButton>
                </div>
            </div>

            <div style={{
                flexGrow: 1,
                display: "flex",
                flexDirection: "column",
                overflow: "hidden",
                minHeight: 0 // Important for flex shrinking
            }}>
                <PayloadSelect
                    payloadOptions={payloadOptions}
                    first={first}
                    last={last}
                    canceled={canceled}
                    finished={onSelectedPayload}
                />
            </div>
        </>
    )
}
export const ConfigureBuildParameters = (
    {os, onUpdatePayloadConfig, selectedPayloadType, prevData}
) => {
    const [payloadTypeConfigPieces, setPayloadTypeConfigPieces] = React.useState({});
    const [payloadTypeParameters, setSelectedPayloadTypeParameters] = React.useState([]);
    const [basePayloadTypeParameters, setBasePayloadTypeParameters] = React.useState([]);
    const [buildParameterInstances, setBuildParameterInstances] = React.useState([]);
    const [selectedBuildParameterInstance, setSelectedBuildParameterInstance] = React.useState(prevData?.selected_build_parameter_instance || "None");
    const getPayloadTypeBuildParameters = useMythicLazyQuery(GetBuildParametersQuery, {fetchPolicy: "network-only"});
    const getBuildParameterInstance = useMythicLazyQuery(GetBuildParameterInstanceQuery, {fetchPolicy: "no-cache"});
    const updatePayloadConfig = (parameters, extraConfig, instanceName) => {
        onUpdatePayloadConfig({
            "payload_type": selectedPayloadType,
            "parameters": parameters,
            ...extraConfig,
            "os": os,
            "selected_build_parameter_instance": instanceName,
        });
    }
    const onChange = (name, value, error) => {
        const newParams = payloadTypeParameters.map( (param) => {
            if(param.name === name){
                return {...param, value, trackedValue: value, error}
            }
            return {...param};
        });
        setSelectedPayloadTypeParameters(newParams);
        updatePayloadConfig(newParams, payloadTypeConfigPieces, selectedBuildParameterInstance);
    }
    React.useEffect( () => {
        if(selectedPayloadType === ""){return}
        setBuildParameterInstances([]);
        setBasePayloadTypeParameters([]);
        setSelectedPayloadTypeParameters([]);
        getPayloadTypeBuildParameters({variables: {payloadtype: selectedPayloadType}})
            .then(({data}) => {
                if(data.payloadtype.length === 0){
                    return
                }
                const savedInstances = data.buildparameterinstance || [];
                const requestedInstance = prevData?.selected_build_parameter_instance || "None";
                const selectedInstance = requestedInstance === "None" ||
                    savedInstances.some(instance => instance.instance_name === requestedInstance) ? requestedInstance : "None";
                setBuildParameterInstances(savedInstances);
                setSelectedBuildParameterInstance(selectedInstance);
                let extraConfig = {
                    "file_extension": data.payloadtype[0].file_extension,
                    "agent_type": data.payloadtype[0].agent_type,
                    "supports_dynamic_loading": data.payloadtype[0].supports_dynamic_loading,
                    "supported_crypto_schemes": data.payloadtype[0].supported_crypto_schemes || [],
                    "description": data.payloadtype[0].note,
                    "supports_multiple_c2_in_build": data.payloadtype[0].supports_multiple_c2_in_build,
                    "supports_multiple_c2_instances_in_build": data.payloadtype[0].supports_multiple_c2_instances_in_build,
                    "c2_parameter_deviations": data.payloadtype[0].c2_parameter_deviations,
                    "payload": prevData?.payload,
                    "payload_type_id": data.payloadtype[0].id,
                }
                setPayloadTypeConfigPieces(extraConfig);
                const defaultParams = data.payloadtype[0].buildparameters.map(prepareDefaultBuildParameter);
                defaultParams.sort(sortByUiPositionThenName);
                setBasePayloadTypeParameters(defaultParams);
                if (prevData) {
                    const params = data.payloadtype[0].buildparameters.map((param) => {
                        for (let p = 0; p < prevData.parameters.length; p++) {
                            if (prevData.parameters[p]["name"] === param.name) {
                                return {
                                    ...param, error: false,
                                    value: prevData.parameters[p]["value"],
                                    trackedValue: prevData.parameters[p]["value"],
                                    initialValue: getDefaultValueForType(param),
                                    choices: getDefaultChoices(param)
                                }
                            }
                        }
                        const initialValue = getDefaultValueForType(param);
                        return {
                            ...param, error: false,
                            value: initialValue,
                            trackedValue: initialValue,
                            initialValue: initialValue,
                            choices: getDefaultChoices(param)
                        }
                    });
                    //params.sort((a, b) => -b.description.localeCompare(a.description));
                    params.sort(sortByUiPositionThenName);
                    setSelectedPayloadTypeParameters(params);
                    updatePayloadConfig(params, extraConfig, selectedInstance);
                    return;
                }
                setSelectedPayloadTypeParameters(defaultParams);
                updatePayloadConfig(defaultParams, extraConfig, "None");
            })
            .catch((data) => console.log(data));
    }, [selectedPayloadType, prevData?.payload]);
    const onChangeBuildParameterInstance = (evt) => {
        const instanceName = evt.target.value;
        if(instanceName === "None"){
            const resetParams = basePayloadTypeParameters.map(p => ({...p}));
            setSelectedPayloadTypeParameters(resetParams);
            setSelectedBuildParameterInstance(instanceName);
            updatePayloadConfig(resetParams, payloadTypeConfigPieces, instanceName);
            return;
        }
        getBuildParameterInstance({variables: {name: instanceName, payloadtype: selectedPayloadType}})
            .then(({data}) => {
                const updates = data.buildparameterinstance.map( (cur) => {
                    return prepareSavedBuildParameter(cur.buildparameter, cur.value);
                });
                updates.sort(sortByUiPositionThenName);
                setSelectedPayloadTypeParameters(updates);
                setSelectedBuildParameterInstance(instanceName);
                updatePayloadConfig(updates, payloadTypeConfigPieces, instanceName);
            })
            .catch((data) => {
                snackActions.error("Failed to fetch build parameter instance data: " + data);
                console.log("error fetching build parameter instance", data);
            });
    }
    return (
        <>
            <div className="mythic-create-section-header items-start flex gap-6 justify-between min-w-0">
                <div>
                    <Typography component="div" className="mythic-create-section-title text-sm font-800 leading-125 text-primary">
                        Configure payload build parameters
                    </Typography>
                    <Typography component="div" className="mythic-create-section-description text-xs leading-135 text-muted">
                        Review defaults, required fields, and any values changed from the payload type baseline.
                    </Typography>
                </div>
                {buildParameterInstances.length > 0 &&
                    <div className="mythic-create-section-actions items-center flex flex-none flex-wrap gap-3" style={{minWidth: "260px"}}>
                        <Select
                            className="mythic-create-select w-full"
                            value={selectedBuildParameterInstance}
                            onChange={onChangeBuildParameterInstance}
                        >
                            <MenuItem key={"buildparaminstanceopt-none"} value={"None"}>None</MenuItem>
                            {
                                buildParameterInstances.map((opt, i) => (
                                    <MenuItem key={"buildparaminstanceopt" + i}
                                              value={opt.instance_name}>{opt.instance_name}</MenuItem>
                                ))
                            }
                        </Select>
                    </div>
                }
            </div>
            <div className="mythic-create-builder-split flex-fill gap-6 min-h-0 overflow-hidden grid">
                <section className="mythic-create-section p-6 flex flex-column gap-5 mythic-create-section-scroll min-h-0 min-w-0 overflow-hidden overflow-auto rounded bg-surface-muted border-subtle">
                    <Typography component="div" className="mythic-create-section-title text-sm font-800 leading-125 text-primary" style={{textAlign: "center"}}>
                        Configuration Summary
                    </Typography>
                    <ConfigurationSummary buildParameters={payloadTypeParameters} os={os} />
                </section>
                <section className="mythic-create-section p-6 flex flex-column gap-5 mythic-create-section-scroll min-h-0 min-w-0 overflow-hidden overflow-auto rounded bg-surface-muted border-subtle">
                    <CreatePayloadBuildParametersTable onChange={onChange} buildParameters={payloadTypeParameters} os={os}
                    supported_crypto_schemes={payloadTypeConfigPieces.supported_crypto_schemes}
                    payload_type={selectedPayloadType} instance_name={selectedBuildParameterInstance}/>
                </section>
            </div>
        </>
    )
}
export const sortByUiPositionThenName = (a, b) => {
    if(a.ui_position === b.ui_position){
        return -b.name.localeCompare(a.name);
    }else if(a.ui_position < b.ui_position){
        return -1;
    }else if(a.ui_position > b.ui_position){
        return 1;
    }
    return 0;
}
const HideConditionOperandEQ                  = "eq"
const HideConditionOperandNotEQ                                   = "neq"
const HideConditionOperandIN                                      = "in"
const HideConditionOperandNotIN                                   = "nin"
const HideConditionOperandLessThan                                = "lt"
const HideConditionOperandGreaterThan                             = "gt"
const HideConditionOperandLessThanOrEqual                         = "lte"
const HideConditionOperandGreaterThanOrEqual                      = "gte"
const HideConditionOperationStartsWith                            = "sw"
const HideConditionOperationEndsWith                              = "ew"
const HideConditionOperationContains                              = "co"
const HideConditionOperationNotContains                           = "nco"
export const GetGroupedParameters = ({buildParameters, os, c2_name}) => {
    const parameters = [...(buildParameters || [])];
    const hasExplicitGroups = parameters.some(cur => cur?.group_name !== undefined && cur?.group_name !== "");
    const getGroupName = (param) => {
        if(param?.group_name !== undefined && param.group_name !== ""){
            return param.group_name;
        }
        return hasExplicitGroups ? "" : (c2_name || "");
    };
    let groups = parameters.reduce( (prev, cur) => {
        const groupName = getGroupName(cur);
        if(prev.includes(groupName)){return [...prev]}
        return [...prev, groupName];
    }, []);
    let groupedData = groups.map(g => {
        return {name: g, parameters: []}
    });
    parameters.sort(sortByUiPositionThenName);
    for(let i = 0; i < parameters.length; i++){
        for(let j = 0; j < groupedData.length; j++){
            if(getGroupName(parameters[i]) === groupedData[j].name){
                // only add the parameter if it doesn't meet a hide_condition
                let should_hide = false;
                if(os !== undefined && os !== "" && (parameters[i]?.supported_os?.length || 0) > 0){
                    if(!parameters[i]?.supported_os?.includes(os)){
                        should_hide = true;
                    }
                }
                for(let k = 0; k < (parameters[i]?.hide_conditions?.length || 0); k++){
                    for(let l = 0; l < parameters.length; l++){
                        if(parameters[l].name === parameters[i].hide_conditions[k].name){
                            switch(parameters[i].hide_conditions[k].operand){
                                case HideConditionOperandEQ:
                                    if(String(parameters[i].hide_conditions[k].value) === String(parameters[l].value)){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperandNotEQ:
                                    if(String(parameters[i].hide_conditions[k].value) !== String(parameters[l].value)){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperandIN:
                                    if(parameters[i].hide_conditions[k].choices.includes(parameters[l].value)){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperandNotIN:
                                    if(!parameters[i].hide_conditions[k].choices.includes(parameters[l].value)){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperandLessThan:
                                    try{
                                        if(parseInt(parameters[l].value) < parseInt(parameters[i].hide_conditions[k].value)){
                                            should_hide = true;
                                        }
                                    }catch(e){
                                        console.log("couldn't parse build parameter value as int", e);
                                    }

                                    break;
                                case HideConditionOperandLessThanOrEqual:
                                    try{
                                        if(parseInt(parameters[l].value) <= parseInt(parameters[i].hide_conditions[k].value)){
                                            should_hide = true;
                                        }
                                    }catch(e){
                                        console.log("couldn't parse build parameter value as int", e);
                                    }
                                    break;
                                case HideConditionOperandGreaterThan:
                                    try{
                                        if(parseInt(parameters[l].value) > parseInt(parameters[i].hide_conditions[k].value) ){
                                            should_hide = true;
                                        }
                                    }catch(e){
                                        console.log("couldn't parse build parameter value as int", e);
                                    }
                                    break;
                                case HideConditionOperandGreaterThanOrEqual:
                                    try{
                                        if(parseInt(parameters[l].value) >= parseInt(parameters[i].hide_conditions[k].value)){
                                            should_hide = true;
                                        }
                                    }catch(e){
                                        console.log("couldn't parse build parameter value as int", e);
                                    }
                                    break;
                                case HideConditionOperationStartsWith:
                                    if(String(parameters[l].value).startsWith(String(parameters[i].hide_conditions[k].value))){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperationEndsWith:
                                    if(String(parameters[l].value).endsWith(String(parameters[i].hide_conditions[k].value))){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperationContains:
                                    if(String(parameters[l].value).includes(String(parameters[i].hide_conditions[k].value))){
                                        should_hide = true;
                                    }
                                    break;
                                case HideConditionOperationNotContains:
                                    if(!String(parameters[l].value).includes(String(parameters[i].hide_conditions[k].value))){
                                        should_hide = true;
                                    }
                                    break;
                            }
                        }
                    }
                }
                if(should_hide){
                    break;
                }
                groupedData[j].parameters.push(parameters[i]);
                groupedData[j].parameters.sort(sortByUiPositionThenName);
                break;
            }
        }
    }
    groupedData.sort(sortByUiPositionThenName)
    //groupedData.sort((a,b) => -b.name.localeCompare(a.name));
    return groupedData;
}
export const ConfigurationSummary = ({buildParameters, os, c2_name}) => {
    const [groupedParameters, setGroupedParameters] = React.useState([]);
    React.useEffect( () => {
        // grouped should be array of groupName
        setGroupedParameters(GetGroupedParameters({buildParameters, os, c2_name}));
    }, [buildParameters, c2_name, os]);
    return (
        groupedParameters?.map((b) => (
            <div className="mythic-create-summary-group flex flex-column gap-3 min-w-0" key={b.name || "default-configuration-group"} >
                {b.name !== '' && b.name !== undefined && b.parameters.length > 0 &&
                    <div className="mythic-create-summary-group-header text-sm font-800 leading-125 rounded border-subtle text-primary">
                        {b.name}
                    </div>
                }
                {b?.parameters?.map( (p) => (
                    <div className="mythic-create-summary-row border-b-subtle" key={p.name}>
                        <Typography component="div" className="mythic-create-summary-name text-primary text-xs font-800 leading-125">
                            {p.name}
                        </Typography>
                        <div className="mythic-create-summary-value text-xs leading-135 wrap-anywhere text-muted whitespace-pre-wrap">
                            <ParseForDisplay cmd={p} />
                        </div>
                    </div>
                ))}
            </div>
        ))
    )
}
