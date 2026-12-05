import {MythicActionButton} from "../../MythicComponents/MythicActionButton";
import {MythicTabPanel, MythicTabLabel} from '../../MythicComponents/MythicTabPanel';
import React, {useEffect, useRef} from 'react';
import { TaskDisplayFlat } from './TaskDisplay';
import { MythicDialog } from '../../MythicComponents/MythicDialog';
import {CallbacksTabsTaskingInput} from './CallbacksTabsTaskingInput';
import LinearProgress from '@mui/material/LinearProgress';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import {MythicModifyStringDialog} from '../../MythicComponents/MythicDialog';
import { MythicStyledTooltip } from '../../MythicComponents/MythicStyledTooltip';
import Split from 'react-split';
import {TaskDisplayContainerFlat} from "./TaskDisplayContainer";
import {useCallbackTaskSubmission} from "./useCallbackTaskSubmission";
import {useCallbackTaskingData} from "./useCallbackTaskingData";
import {useTheme} from "@mui/material/styles";


export function CallbacksTabsTaskingSplitLabel(props){
    const [description, setDescription] = React.useState(props.tabInfo.payloadDescription !== props.tabInfo.callbackDescription ? props.tabInfo.callbackDescription : "Callback: " + props.tabInfo.displayID)
    const [openEditDescriptionDialog, setOpenEditDescriptionDialog] = React.useState(false);
    useEffect( () => {
        if(props.tabInfo.customDescription !== "" && props.tabInfo.customDescription !== undefined){
            setDescription(props.tabInfo.customDescription);
        }else if(props.tabInfo.payloadDescription !== props.tabInfo.callbackDescription){
            setDescription(props.tabInfo.callbackDescription);
        }else{
            setDescription("Split Callback: " + props.tabInfo.displayID);
        }
    }, [props.tabInfo.payloadDescription, props.tabInfo.customDescription])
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
        <React.Fragment>
            <MythicTabLabel label={description} highlight={props.newDataForTab[props.tabInfo.tabID]} onDragTab={props.onDragTab} me={props.me} {...props} contextMenuOptions={contextMenuOptions}/>
            {openEditDescriptionDialog &&
                <MythicDialog fullWidth={true} open={openEditDescriptionDialog}  onClose={() => {setOpenEditDescriptionDialog(false);}}
                    innerDialog={
                        <MythicModifyStringDialog title={"Edit Tab's Description - Displays as one line"} onClose={() => {setOpenEditDescriptionDialog(false);}} value={description} onSubmit={editDescriptionSubmit} />
                    }
                />
            }
        </React.Fragment>  
    )
}
export const CallbacksTabsTaskingSplitPanel = ({tabInfo, index, value, onCloseTab, me, setNewDataForTab}) =>{
    const active = index === value;
    const theme = useTheme();
    const [scrollToBottom, setScrollToBottom] = React.useState(false);
    const [filterOptions, setFilterOptions] = React.useState({
        "operatorsList": [],
        "commentsFlag": false,
        "commandsList": [],
        "parameterString": "",
        "everythingButList": [],
        "hideErrors": false,
    });
    const [selectedTask, setSelectedTask] = React.useState({id: 0});
    const mountedRef = React.useRef(true);
    const newlyIssuedTasks = useRef(null);

    const messagesEndRef = useRef(null);

    const {taskingInputProps, taskingDialogs} = useCallbackTaskSubmission({
        ...tabInfo,
        onTaskCreated: (id) => {
            newlyIssuedTasks.current = id;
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
    const taskingData = React.useMemo(() => ({
        task: tasks.map((task) => ({...task, selected: task.id === selectedTask.id})),
    }), [selectedTask.id, tasks]);
    useEffect( () => {
        return() => {
            mountedRef.current = false;
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);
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
    const changeSelectedTask = (task) => {
        setSelectedTask(task);
    }
    useEffect( () => {
        const refreshSelectedTask = () => {
            const updatedSelectedTask = tasks.find((task) => task.id === selectedTask.id) ||
                taskChildrenStore.getSnapshot(selectedTask.parent_task_id).find((task) => task.id === selectedTask.id);
            if(updatedSelectedTask && updatedSelectedTask !== selectedTask){
                setSelectedTask(updatedSelectedTask);
            }
        };
        refreshSelectedTask();
        if(newlyIssuedTasks.current){
            // we just issued a task, check if we have data on it to set it as the current one
            let index = tasks.findIndex(e => e.id === newlyIssuedTasks.current)
            if(index > -1){
                newlyIssuedTasks.current = null;
                if(tasks[index]?.operator?.username === (me?.user?.username || "")){
                    let el = document.getElementById(`taskingPanelSplit${tabInfo.callbackID}`);
                    if(el && el.scrollHeight - el.scrollTop - el.clientHeight < 100){
                        changeSelectedTask(tasks[index]);
                    }
                }
            }

        }
        if(selectedTask.parent_task_id){
            return taskChildrenStore.subscribe(selectedTask.parent_task_id, refreshSelectedTask);
        }
    }, [tasks, newlyIssuedTasks, selectedTask, taskChildrenStore]);
    return (
        <MythicTabPanel index={index} value={value} >
            {taskingDialogs}
            <Split direction="horizontal" minSize={[0,0]} sizes={[30, 70]}
                   style={{width: "100%", height: "100%", minWidth: 0, overflow: "hidden", display: "flex"}} >
                <div className="bg-gray-base" style={{display: "inline-flex", flexDirection: "column", minWidth: 0, overflow: "hidden"}} >

                    <div style={{overflowY: "auto", overflowX: "hidden", flexGrow: 1, minWidth: 0}} id={`taskingPanelSplit${tabInfo.callbackID}`}>

                        {!fetchedAllTasks &&
                            <MythicStyledTooltip title="Fetch Older Tasks" tooltipStyle={{width: "100%"}}>
                                <MythicActionButton colorMode="always" tone="success" iconOnly
                                    onClick={loadMoreTasks}
                                    variant="contained"
                                    style={{marginLeft: "50%"}}
                                    size="large"><AutorenewIcon/></MythicActionButton>
                            </MythicStyledTooltip>}
                        {!fetched && <LinearProgress color="primary" thickness={2} style={{paddingTop: "5px"}}/>}
                        {loadingMore && <LinearProgress color="info" thickness={2} style={{paddingTop: "5px"}}/>}
                        {
                            taskingData.task.map((task) => (
                                <TaskDisplayFlat key={"taskinteractdisplaysplit" + task.id} me={me} task={task}
                                                 command_id={task.command == null ? 0 : task.command.id}
                                                 filterOptions={filterOptions}
                                                 onSelectTask={(tsk) => {
                                                     changeSelectedTask(tsk)
                                                 }}
                                                 showOnSelectTask={true} selectedTask={selectedTask}
                                                 taskChildrenStore={taskChildrenStore} active={active}
                                />
                            ))
                        }
                        <div ref={messagesEndRef}/>
                    </div>

                </div>
                <div className="bg-gray-light" style={{display: "inline-flex", flexDirection: "column",
                    marginBottom: "0.2rem", borderRadius: theme.shape.borderRadius,
                    height: "100%", minWidth: 0, overflow: "hidden", width: "100%"}}>
                    {selectedTask.id > 0 && <TaskDisplayFlat key={"taskinteractdisplaysplit" + selectedTask.id} me={me} task={selectedTask}
                                                             command_id={selectedTask.command == null ? 0 : selectedTask.command.id}
                                                             filterOptions={filterOptions}
                                                             onSelectTask={(tsk) => {
                                                             }}
                                                             compact={true}
                                                             selectedTask={selectedTask}
                                                             taskChildrenStore={taskChildrenStore} active={active}
                    />}
                    <CallbacksTabsTaskingSplitTable selectedTask={selectedTask} me={me} filterOptions={filterOptions} active={active}
                                                    onSelectTask={(tsk) => {changeSelectedTask(tsk)}} changeSelectedTask={changeSelectedTask}
                    />
                </div>
            </Split>
            <CallbacksTabsTaskingInput filterTasks={true} me={me} onSubmitFilter={onSubmitFilter}
                                       payloadtype_name={tabInfo.payloadtype} focus={index === value}
                                       {...taskingInputProps}
                                       filterOptions={filterOptions} callback_id={tabInfo.callbackID}
                                       callback_display_id={tabInfo.displayID}
                                       operation_id={tabInfo.operation_id}
                                       callback_os={tabInfo.os} parentMountedRef={mountedRef} active={active} />
            
    </MythicTabPanel>
    );
}
const CallbacksTabsTaskingSplitTable = ({selectedTask, me, active=true}) => {
    const theme = useTheme();
    return (
            <div style={{width: "100%", flex: "1 1 auto", minHeight: 0, minWidth: 0,
                borderRadius: theme.shape.borderRadius, marginTop: "0.2rem",
                overflow: "hidden", display: "flex", flexDirection: "column"}} >
                    {active && selectedTask.id > 0 &&
                        <TaskDisplayContainerFlat key={selectedTask.id} me={me} task={selectedTask} />
                    }
            </div>
    )
}
