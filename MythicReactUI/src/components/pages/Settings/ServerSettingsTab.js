import React from 'react';
import {gql, useMutation} from '@apollo/client';
import {Container, Switch, TextField, Typography} from '@mui/material';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialogSection, MythicFormActionRow, MythicFormGrid, MythicFormField} from '../../MythicComponents/MythicDialogLayout';
import MythicTextField from '../../MythicComponents/MythicTextField';
import {snackActions} from '../../utilities/Snackbar';
import {ResponseDisplayPlaintext} from '../Callbacks/ResponseDisplayPlaintext';
import {MythicChip} from "../../MythicComponents/MythicChip";

const UPDATE_GLOBAL_SETTINGS = gql`
    mutation updateGlobalSettings($settings: jsonb!) {
        updateGlobalSettings(settings: $settings) {
            status
            error
        }
    }
`;

const behaviorSettings = [
    {name: 'debug_agent_message', label: 'Debug agent messages', description: 'Write detailed agent message parsing information to event logs.'},
    {name: 'allow_invite_links', label: 'Allow invite links', description: 'Let global admins create invite links for new accounts.'},
    {name: 'allow_webhooks_on_new_callbacks', label: 'New callback webhooks', description: 'Send webhook notifications when new callbacks arrive.'},
];

const callbackSpamSettings = [
    {name: 'callback_spam_protection_seconds', label: 'Window in seconds'},
    {name: 'callback_spam_protection_limit', label: 'Callbacks per payload'},
];

const warningSettings = [
    {name: 'alert_on_container_down', label: 'Container outage warnings', description: 'Raise a warning when a container goes offline.'},
    {name: 'alert_on_agent_message_error', label: 'Agent message processing warnings', description: 'Raise a warning when Mythic encounters an error processing an agent message.'},
];

export function ServerSettingsTab({settings, refreshSettings}) {
    const [serverConfig, setServerConfig] = React.useState({
        name: '',
        debug_agent_message: false,
        allow_invite_links: false,
        allow_webhooks_on_new_callbacks: true,
        callback_spam_protection_seconds: 0,
        callback_spam_protection_limit: 0,
        ...settings.server_config,
    });
    const notifications = settings.notifications ?? {};
    const [notificationEdits, setNotificationEdits] = React.useState({});
    const [saving, setSaving] = React.useState(false);
    const [saveError, setSaveError] = React.useState('');
    const preferencesText = JSON.stringify(settings.preferences ?? {}, null, 2);
    const draftPreferences = React.useRef(preferencesText);
    const [updateSettings] = useMutation(UPDATE_GLOBAL_SETTINGS, {
        context: {suppressErrorSnackbar: true},
    });

    const editNotification = (name, value) => {
        setNotificationEdits((current) => ({...current, [name]: value}));
    };

    const save = async () => {
        if (saving) {
            return;
        }
        setSaveError('');
        let preferences;
        try {
            preferences = JSON.parse(draftPreferences.current);
        } catch {
            setSaveError('Enter valid JSON for the default user preferences.');
            return;
        }

        const updatedServerConfig = {...serverConfig};
        for (const {name, label} of callbackSpamSettings) {
            const value = serverConfig[name];
            if (!/^\d+$/.test(String(value)) || Number(value) < 0) {
                setSaveError(`${label} must be a whole number >= 0. Use 0 to disable`);
                return;
            }
            updatedServerConfig[name] = Number(value);
        }
        const updatedSettings = {server_config: updatedServerConfig, preferences};
        if (Object.keys(notificationEdits).length > 0) {
            updatedSettings.notifications = {...notificationEdits};
            const sources = notificationEdits.muted_warning_sources;
            if (sources !== undefined) {
                updatedSettings.notifications.muted_warning_sources = sources === '' ? [] : sources.split(/\r?\n/);
            }
        }
        setSaving(true);
        try {
            const {data} = await updateSettings({variables: {settings: updatedSettings}});
            const result = data?.updateGlobalSettings;
            if (result?.status !== 'success') {
                throw new Error(result?.error || 'Unable to update server settings.');
            }
            snackActions.success('Server settings updated');
            try {
                await refreshSettings();
                setNotificationEdits({});
            } catch {
                snackActions.warning('Unable to refresh server settings.');
            }
        } catch (error) {
            setSaveError(error.message);
        } finally {
            setSaving(false);
        }
    };

    return (
        <Container maxWidth="md" disableGutters className="flex flex-column gap-6 p-8">
            <MythicDialogSection title="Server identity">
                <MythicFormGrid>
                    <MythicFormField label="Server name" description="Used in webhook payloads. It can also be configured before first start with GLOBAL_SERVER_NAME.">
                        <MythicTextField name="Server name" showLabel={false} value={serverConfig.name} disabled={saving}
                                         onChange={(_, value) => setServerConfig((current) => ({...current, name: value}))}
                                         marginTop="0px" marginBottom="0px" />
                    </MythicFormField>
                </MythicFormGrid>
            </MythicDialogSection>
            <MythicDialogSection title="Server behavior" className={"flex flex-column gap-5"}>
                {behaviorSettings.map(({name, label, description}) => (
                    <MythicFormActionRow key={name} label={label} description={description} control={
                        <Switch checked={serverConfig[name]} disabled={saving} color="info" inputProps={{'aria-label': label}}
                                onChange={(_, checked) => setServerConfig((current) => ({...current, [name]: checked}))} />
                    } />
                ))}
                <MythicFormField label="Callback spam protection"
                                 description="Set both values above zero to enable. When a payload reaches the limit within the window, its next callback attempt is blocked.">
                    <MythicFormGrid>
                        {callbackSpamSettings.map(({name, label}) => (
                            <TextField key={name} label={label} type="number" size="small" fullWidth disabled={saving}
                                       inputProps={{min: 0, step: 1}}
                                       value={serverConfig[name]}
                                       onChange={(event) => setServerConfig((current) => ({...current, [name]: event.target.value}))} />
                        ))}
                    </MythicFormGrid>
                </MythicFormField>
            </MythicDialogSection>
            <MythicDialogSection title="Notifications" className={"flex flex-column gap-5"}>
                <MythicFormField label="New callback message" description="Shown in the toast and Event Feed. Clear the message to restore the default.">
                    <TextField fullWidth size="small" disabled={saving}
                               inputProps={{'aria-label': 'New callback message'}}
                               value={notificationEdits.new_callback_message_template ?? notifications.new_callback_message_template ?? ''}
                               onChange={(event) => editNotification('new_callback_message_template', event.target.value)} />
                    <MythicFormField description={"Available placeholders for use in {{ }}"}>
                        <div className="flex flex-wrap gap-2">
                            {settings.new_callback_template_fields?.map((field) => (
                                <MythicChip compact={true} label={field} key={field} />
                            ))}
                        </div>
                    </MythicFormField>
                </MythicFormField>
                <MythicFormField label={"Coarse Grained Warning Toggles"} description={"Enable/Disable broad categories of warnings"}>
                    {warningSettings.map(({name, label, description}) => (
                        <MythicFormActionRow key={name} label={label} description={description} control={
                                                                                                    <Switch checked={notificationEdits[name] ?? notifications[name] ?? true} disabled={saving}
                                                                                                            color="info" inputProps={{'aria-label': label}}
                                                                                                            onChange={(_, checked) => editNotification(name, checked)} />
                                                                                                } />

                    ))}
                </MythicFormField>
                <MythicFormField label="Muted warning sources"
                                 description="Enter one regular expression per line. Matching warnings are removed before they reach the Event Feed, toasts, webhooks, or alert workflows.">
                    <TextField fullWidth multiline minRows={3} maxRows={10} size="small" disabled={saving}
                               inputProps={{'aria-label': 'Muted warning sources'}}
                               placeholder={'^http_container_down$\n^agent_message_'}
                               value={notificationEdits.muted_warning_sources ?? notifications.muted_warning_sources?.join('\n') ?? ''}
                               onChange={(event) => editNotification('muted_warning_sources', event.target.value)} />
                </MythicFormField>
            </MythicDialogSection>
            <MythicDialogSection
                title="Default user preferences"
                description="These defaults apply to accounts created after you save."
            >
                <div className="mythic-form-code-editor min-w-0 overflow-hidden rounded border-subtle">
                    <ResponseDisplayPlaintext plaintext={preferencesText} autoFormat initial_mode="json"
                                              onChangeContent={(value) => { draftPreferences.current = value; }} />
                </div>
            </MythicDialogSection>
            {saveError && <Typography color="error" role="alert">{saveError}</Typography>}
            <div className="flex justify-end">
                <MythicActionButton tone="primary" colorMode="always" variant="contained" disabled={saving} onClick={save}>Save server settings</MythicActionButton>
            </div>
        </Container>
    );
}
