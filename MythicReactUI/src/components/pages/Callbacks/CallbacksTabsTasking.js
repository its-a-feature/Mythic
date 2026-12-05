import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import {MythicTabPanel, MythicTabLabel} from '../../MythicComponents/MythicTabPanel';
import React, {useEffect, useRef} from 'react';
import { TaskDisplay } from './TaskDisplay';
import { MythicDialog } from '../../MythicComponents/MythicDialog';
import {CallbacksTabsTaskingInput} from './CallbacksTabsTaskingInput';
import LinearProgress from '@mui/material/LinearProgress';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import {MythicModifyStringDialog} from '../../MythicComponents/MythicDialog';
import { MythicStyledTooltip } from '../../MythicComponents/MythicStyledTooltip';
import {useCallbackTaskSubmission} from "./useCallbackTaskSubmission";
import {useCallbackTaskingData} from "./useCallbackTaskingData";


export function CallbacksTabsTaskingLabel(props){
    const [description, setDescription] = React.useState(props.tabInfo.payloadDescription !== props.tabInfo.callbackDescription ? props.tabInfo.callbackDescription : "Callback: " + props.tabInfo.displayID)
    const [openEditDescriptionDialog, setOpenEditDescriptionDialog] = React.useState(false);
    useEffect( () => {
        if(props.tabInfo.customDescription !== "" && props.tabInfo.customDescription !== undefined){
            setDescription(props.tabInfo.customDescription);
        }else if(props.tabInfo.payloadDescription !== props.tabInfo.callbackDescription){
            setDescription(props.tabInfo.callbackDescription);
        }else{
            setDescription("Callback: " + props.tabInfo.displayID);
        }
    }, [props.tabInfo.payloadDescription, props.tabInfo.customDescription]);
    useEffect( () => {
        let savedDescription = localStorage.getItem(`${props.me.user.id}-${props.tabInfo.operation_id}-${props.tabInfo.tabID}`);
        if(savedDescription && savedDescription !== ""){
            setDescription(savedDescription);
        }
    }, []);
    const editDescriptionSubmit = (description) => {
        props.onEditTabDescription(props.tabInfo, description);
        localStorage.setItem(`${props.me.user.id}-${props.tabInfo.operation_id}-${props.tabInfo.tabID}`, description);
    }
    const contextMenuOptions = props.contextMenuOptions.concat([
        {
            name: 'Set Tab Description', 
            click: ({event}) => {
                setOpenEditDescriptionDialog(true);
            }
        },
    ]);
    return (
        <>
            <MythicTabLabel highlight={props.newDataForTab[props.tabInfo.tabID]} label={description} onDragTab={props.onDragTab} me={props.me} {...props} contextMenuOptions={contextMenuOptions}/>
            {openEditDescriptionDialog &&
                <MythicDialog fullWidth={true} open={openEditDescriptionDialog}  onClose={() => {setOpenEditDescriptionDialog(false);}}
                    innerDialog={
                        <MythicModifyStringDialog title={"Edit Tab's Description - Displays as one line"} onClose={() => {setOpenEditDescriptionDialog(false);}} value={description} onSubmit={editDescriptionSubmit} />
                    }
                />
            }
        </>
    )
}

export const CallbacksTabsTaskingPanel = ({tabInfo, index, value, onCloseTab, me, collapseTaskRequest, setNewDataForTab}) =>{
    const active = index === value;
    const [scrollToBottom, setScrollToBottom] = React.useState(false);
    const [filterOptions, setFilterOptions] = React.useState({
        "operatorsList": [],
        "commentsFlag": false,
        "commandsList": [],
        "parameterString": "",
        "everythingButList": [],
        "hideErrors": false
    });
    const mountedRef = React.useRef(true);
    const messagesEndRef = useRef(null);
    const newlyIssuedTasks = useRef([]);
    const {taskingInputProps, taskingDialogs} = useCallbackTaskSubmission({
        ...tabInfo,
        onTaskCreated: (id) => {
            newlyIssuedTasks.current.push(id);
        },
    });
    const onBackgroundChange = React.useCallback(() => {
        setNewDataForTab((previous) => previous[tabInfo.tabID] ? previous : {...previous, [tabInfo.tabID]: true});
    }, [setNewDataForTab, tabInfo.tabID]);
    const {
        fetched,
        fetchedAllTasks,
        loadingMore,
        loadMoreTasks,
        taskChildrenStore,
        tasks,
    } = useCallbackTaskingData({
        callbackID: tabInfo.callbackID,
        active,
        onBackgroundChange,
        onMissingCallback: () => onCloseTab(tabInfo),
    });
    const taskingData = React.useMemo(() => ({task: tasks}), [tasks]);
    useEffect( () => {
        return() => {
            mountedRef.current = false;
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])
    useEffect( () => {
        if(fetched && tasks.length > 0 && !scrollToBottom){
            setScrollToBottom(true);
        }
        if(scrollToBottom){
            messagesEndRef.current?.scrollIntoView();
        }
    }, [fetched, scrollToBottom, tasks.length]);
    const onSubmitFilter = (newFilter) => {
        setFilterOptions(newFilter);
    }
    const [collapseAllRequest, setCollapseAllRequest] = React.useState(0);
    React.useEffect( () => {
        if(collapseTaskRequest[index] !== undefined){
            setCollapseAllRequest(collapseAllRequest + 1);
        }
    }, [collapseTaskRequest]);
    return (
        <MythicTabPanel index={index} value={value} >
            {!fetched && <LinearProgress color="primary" thickness={2} style={{paddingTop: "5px"}}/>}
            {loadingMore && <LinearProgress color="primary" thickness={2} style={{paddingTop: "5px"}}/>}
            {taskingDialogs}
            <div style={{overflowY: "auto", flexGrow: 1, width: "100%"}} id={`taskingPanel${tabInfo.callbackID}`}>
                {!fetchedAllTasks &&
                    <MythicStyledTooltip tooltipStyle={{marginLeft: "50%", width: "100%"}} title="Fetch Older Tasks">
                        <MythicActionButton colorMode="always" tone="success" iconOnly
                            onClick={loadMoreTasks}
                            variant="contained"
                            size="large"><AutorenewIcon/></MythicActionButton>
                    </MythicStyledTooltip>}
                {
                    taskingData.task.map((task) => (
                        <TaskDisplay key={"taskinteractdisplay" + task.id} me={me} task={task}
                                     command_id={task.command == null ? 0 : task.command.id}
                                     collapseAllRequest={collapseAllRequest}
                                     filterOptions={filterOptions} newlyIssuedTasks={newlyIssuedTasks.current}
                                     taskChildrenStore={taskChildrenStore} active={active}/>
                    ))
                }
                <div ref={messagesEndRef}/>
            </div>

            <CallbacksTabsTaskingInput filterTasks={true} me={me}
                                       onSubmitFilter={onSubmitFilter}
                                       {...taskingInputProps}
                                       filterOptions={filterOptions}
                                       focus={index === value}
                                       callback_id={tabInfo.callbackID}
                                       callback_display_id={tabInfo.displayID}
                                       operation_id={tabInfo.operation_id}
                                       payloadtype_name={tabInfo.payloadtype}
                                       callback_os={tabInfo.os} parentMountedRef={mountedRef} active={active} />
            
    </MythicTabPanel>
    );
}
