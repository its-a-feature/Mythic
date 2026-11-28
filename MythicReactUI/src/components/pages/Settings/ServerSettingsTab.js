import React from 'react';
import {gql, useMutation} from '@apollo/client';
import {Container, Switch, Typography} from '@mui/material';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import {MythicDialogSection, MythicFormActionRow, MythicFormGrid, MythicFormField} from '../../MythicComponents/MythicDialogLayout';
import MythicTextField from '../../MythicComponents/MythicTextField';
import {snackActions} from '../../utilities/Snackbar';
import {ResponseDisplayPlaintext} from '../Callbacks/ResponseDisplayPlaintext';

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

export function ServerSettingsTab({settings, refreshSettings}) {
    const [serverConfig, setServerConfig] = React.useState({
        name: '',
        debug_agent_message: false,
        allow_invite_links: false,
        allow_webhooks_on_new_callbacks: true,
        ...settings.server_config,
    });
    const [saveError, setSaveError] = React.useState('');
    const preferencesText = JSON.stringify(settings.preferences ?? {}, null, 2);
    const draftPreferences = React.useRef(preferencesText);
    const [updateSettings, {loading: saving}] = useMutation(UPDATE_GLOBAL_SETTINGS, {
        context: {suppressErrorSnackbar: true},
    });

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

        try {
            const {data} = await updateSettings({variables: {settings: {server_config: serverConfig, preferences}}});
            const result = data?.updateGlobalSettings;
            if (result?.status !== 'success') {
                throw new Error(result?.error || 'Unable to update server settings.');
            }
            snackActions.success('Server settings updated');
            refreshSettings().catch(() => snackActions.warning('Unable to refresh server settings.'));
        } catch (error) {
            setSaveError(error.message);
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
            <MythicDialogSection title="Server behavior">
                {behaviorSettings.map(({name, label, description}) => (
                    <MythicFormActionRow key={name} label={label} description={description} control={
                        <Switch checked={serverConfig[name]} disabled={saving} color="info" inputProps={{'aria-label': label}}
                                onChange={(_, checked) => setServerConfig((current) => ({...current, [name]: checked}))} />
                    } />
                ))}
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
