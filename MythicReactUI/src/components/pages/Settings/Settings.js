import React from 'react';
import {gql, useQuery} from '@apollo/client';
import Tab from '@mui/material/Tab';
import {useSearchParams} from 'react-router-dom';
import {MythicPageBody} from '../../MythicComponents/MythicPageBody';
import {MythicPageHeader} from '../../MythicComponents/MythicPageHeader';
import {MythicPageTabs} from '../../MythicComponents/MythicPageTabs';
import {MythicTabPanel, a11yProps} from '../../MythicComponents/MythicTabPanel';
import {MythicErrorState, MythicLoadingState} from '../../MythicComponents/MythicStateDisplay';
import {MySettingsTab} from './MySettingsTab';
import {OperatorsTab} from './OperatorsTab';
import {InviteLinksTab} from './InviteLinksTab';
import {ServerSettingsTab} from './ServerSettingsTab';

const GET_MY_ACCOUNT = gql`
    query SettingsMyAccount($id: Int!) {
        operator_by_pk(id: $id) {
            id
            username
            email
            account_type
            admin
            view_utc_time
        }
    }
`;

const GET_GLOBAL_SETTINGS = gql`
    query SettingsGlobalSettings {
        getGlobalSettings {
            settings
        }
    }
`;

const sections = [
    {id: 'my-settings', label: 'My Settings'},
    {id: 'operators', label: 'Operators'},
    {id: 'invite-links', label: 'Invite Links', admin: true},
    {id: 'server-settings', label: 'Server Settings', admin: true},
];

export function Settings({me}) {
    const [searchParams, setSearchParams] = useSearchParams();
    const requestedSection = searchParams.get('section');
    const section = sections.find(({id}) => id === requestedSection);
    const accountQuery = useQuery(GET_MY_ACCOUNT, {
        variables: {id: me.user.user_id},
        fetchPolicy: 'network-only',
        context: {suppressErrorSnackbar: true},
    });
    const account = accountQuery.data?.operator_by_pk;
    const isAdmin = account?.admin === true;
    const visibleSections = sections.filter((item) => !item.admin || isAdmin);
    const selected = section && (!section.admin || isAdmin) ? section.id : 'my-settings';

    const serverQuery = useQuery(GET_GLOBAL_SETTINGS, {
        skip: !section?.admin || !isAdmin,
        fetchPolicy: 'network-only',
        context: {suppressErrorSnackbar: true},
    });
    const serverSettings = serverQuery.data?.getGlobalSettings?.settings;

    React.useEffect(() => {
        const unknownSection = requestedSection !== null && !section;
        const unauthorized = section?.admin && !accountQuery.loading && !accountQuery.error && !isAdmin;
        if (unknownSection || unauthorized) {
            setSearchParams((params) => {
                const next = new URLSearchParams(params);
                next.delete('section');
                return next;
            }, {replace: true});
        }
    }, [requestedSection, section, accountQuery.loading, accountQuery.error, isAdmin, setSearchParams]);

    const changeSection = (_, nextSection) => {
        setSearchParams((params) => {
            const next = new URLSearchParams(params);
            if (nextSection === 'my-settings') {
                next.delete('section');
            } else {
                next.set('section', nextSection);
            }
            return next;
        });
    };

    let content;
    if (selected === 'operators') {
        content = <OperatorsTab me={me} userIsAdmin={isAdmin} />;
    } else if (selected === 'my-settings') {
        if (accountQuery.loading) {
            content = <MythicLoadingState title="Loading your account" />;
        } else if (accountQuery.error || !account) {
            content = <MythicErrorState title="Unable to load your account" actionLabel="Retry" onAction={() => accountQuery.refetch()} />;
        } else {
            content = <MySettingsTab me={me} account={account} refreshAccount={accountQuery.refetch} />;
        }
    } else if (serverQuery.loading && !serverSettings) {
        content = <MythicLoadingState title="Loading server settings" />;
    } else if (!serverSettings?.server_config) {
        content = <MythicErrorState title="Unable to load server settings" actionLabel="Retry" onAction={() => serverQuery.refetch()} />;
    } else if (selected === 'invite-links') {
        content = <InviteLinksTab enabled={serverSettings.server_config.allow_invite_links === true} />;
    } else {
        content = <ServerSettingsTab settings={serverSettings} refreshSettings={serverQuery.refetch} />;
    }

    return (
        <MythicPageBody>
            <MythicPageHeader title="Settings" />
            <MythicPageTabs value={selected} onChange={changeSection} aria-label="Settings sections">
                {visibleSections.map(({id, label}) => (
                    <Tab key={id} value={id} label={label} {...a11yProps(id)} />
                ))}
            </MythicPageTabs>
            {visibleSections.map(({id}) => (
                <MythicTabPanel key={id} value={selected} index={id}>
                    {id === selected && content}
                </MythicTabPanel>
            ))}
        </MythicPageBody>
    );
}
