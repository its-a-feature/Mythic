import React from 'react';
import Tab from '@mui/material/Tab';
import Typography from '@mui/material/Typography';
import {Link, useSearchParams} from 'react-router-dom';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicPageBody} from '../../MythicComponents/MythicPageBody';
import {MythicPageHeader} from '../../MythicComponents/MythicPageHeader';
import {MythicPageTabs} from '../../MythicComponents/MythicPageTabs';
import {MythicTabPanel, a11yProps} from '../../MythicComponents/MythicTabPanel';
import {CommandBlockListsTab} from './CommandBlockListsTab';
import {OperationsDirectoryTab} from './OperationsDirectoryTab';

const directory = 'operations';
const blockLists = 'command-block-lists';

export function Operations({me}) {
    const [searchParams, setSearchParams] = useSearchParams();
    const section = searchParams.get('section') === blockLists ? blockLists : directory;
    const currentOperationId = me?.user?.current_operation_id || 0;

    const changeSection = (_, nextSection) => {
        const params = new URLSearchParams(searchParams);
        if (nextSection === directory) {
            params.delete('section');
        } else {
            params.set('section', nextSection);
        }
        setSearchParams(params);
    };

    return (
        <MythicPageBody>
            <MythicPageHeader title="Operations" />
            <MythicPageTabs value={section} onChange={changeSection} aria-label="Operations sections">
                <Tab label="Operations" value={directory} {...a11yProps(directory)} />
                <Tab label="Command Block Lists" value={blockLists} {...a11yProps(blockLists)} />
            </MythicPageTabs>
            <div className="items-center flex flex-none flex-wrap gap-4 justify-between px-6 py-4 rounded bg-surface-muted border-subtle">
                {currentOperationId ? (
                    <>
                        <div className="items-center flex flex-wrap gap-4 min-w-0">
                            <Typography variant="body2" color="textSecondary">Current operation</Typography>
                            <Typography className="font-700 wrap-anywhere">{me?.user?.current_operation}</Typography>
                        </div>
                        <MythicActionButton component={Link} to="/new">Open dashboard</MythicActionButton>
                    </>
                ) : <Typography variant="body2" color="textSecondary">No current operation</Typography>}
            </div>
            <MythicTabPanel value={section} index={directory}>
                {section === directory && <OperationsDirectoryTab me={me} />}
            </MythicTabPanel>
            <MythicTabPanel value={section} index={blockLists}>
                {section === blockLists && (
                    <CommandBlockListsTab key={currentOperationId} operationId={currentOperationId}
                                          canEdit={me.user.view_mode !== 'spectator' || me.user.admin}
                                          onChooseOperation={() => changeSection(null, directory)} />
                )}
            </MythicTabPanel>
        </MythicPageBody>
    );
}
