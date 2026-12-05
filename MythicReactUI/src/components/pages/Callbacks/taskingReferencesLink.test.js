import React, {act} from 'react';
import {createRoot} from 'react-dom/client';
import {useQuery, useSubscription} from '@apollo/client';
import {CallbacksTabsTaskingInputPreMemo} from './CallbacksTabsTaskingInput';
import {
    formatLinkCallbackReference,
    formatLinkPayloadReference,
    getLinkTaskReferenceReviewValue,
    parseLinkReferences,
} from './taskingReferencesLink';
import {MythicDialog} from '../../MythicComponents/MythicDialog';
import {parseTaskParameterReferences, parseTaskReferences} from './taskingReferences';

jest.mock('@apollo/client', () => ({
    ...jest.requireActual('@apollo/client'),
    useQuery: jest.fn(),
    useMutation: () => [jest.fn()],
    useSubscription: jest.fn(),
    useReactiveVar: () => ({}),
}));
jest.mock('../../../cache', () => ({operatorSettingDefaults: {}}));
jest.mock('../../MythicComponents/MythicSavedUserSetting', () => ({GetMythicSetting: () => false}));
jest.mock('../../MythicComponents/MythicDialog', () => ({MythicDialog: jest.fn(() => null)}));
jest.mock('./CallbacksTabsTaskingFilterDialog', () => ({CallbacksTabsTaskingFilterDialog: () => null}));
jest.mock('./TaskParametersDialogRow', () => ({getDynamicQueryParams: {}}));
jest.mock('../Settings/SettingsOperatorAliasesDialog', () => ({SettingsOperatorAliasesDialog: () => null}));
jest.mock('./ResponseDisplay', () => ({
    b64DecodeUnicode: value => Buffer.from(value, 'base64').toString('utf8'),
}));

test('previews the same references the picker formats', () => {
    const filename = formatLinkPayloadReference("Agent, Bob's.exe", "workstation", "smb");
    expect(filename).toBe(`@link:filename="Agent, Bob's.exe",host=WORKSTATION,c2=smb`);
    const input = [filename, formatLinkCallbackReference(12), "@link:host=TARGET,filename=agent.exe"].join(' ');
    expect(parseLinkReferences(input).map(getLinkTaskReferenceReviewValue)).toEqual([
        "Agent, Bob's.exe on WORKSTATION via smb",
        "Callback 12",
        "agent.exe on TARGET",
    ]);
    expect(parseLinkReferences("@link:payload=uuid,host=TARGET,c2=smb @link:edge=42")).toEqual([]);
    expect(parseTaskReferences("@cred:3.credential @link:callback=12").map(reference => reference.keyword)).toEqual(["cred", "link"]);
});

test('finds link tokens in editor text and treats percent signs literally', () => {
    const input = '[prefix] @link:filename=Agent%202.exe,host=TARGET';
    const [link] = parseLinkReferences(input);
    expect(link.filename).toBe("Agent%202.exe");
    expect(formatLinkPayloadReference(link.filename, "TARGET")).toBe(link.raw);
});

test('parses the same quoted filename from serialized task parameters', () => {
    const name = 'Agent "@literal", @cred:3.credential \\ 100%.exe';
    const raw = formatLinkPayloadReference(name, "workstation");
    const params = JSON.stringify({conn: raw, other: "@cred:5.credential"});
    const [link, credential] = parseTaskParameterReferences(params);
    expect(link.raw).toBe(raw);
    expect(link.filename).toBe(name);
    expect(params.slice(link.index, link.index + link.sourceLength)).toBe(JSON.stringify(raw).slice(1, -1));
    expect(credential.selector).toBe("5");
});

test('cycles link keys and values in the task editor', async () => {
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const actEnvironment = window.IS_REACT_ACT_ENVIRONMENT;
    window.IS_REACT_ACT_ENVIRONMENT = true;
    const subscriptions = {};
    useSubscription.mockImplementation((query, {onData}) => {
        subscriptions[query.definitions[0].name.value] = onData;
        return {};
    });
    const profile = name => ({c2profile: {id: name, name}});
    const build = (id, filename) => ({
        id, uuid: `build-${id}`,
        filemetum: {filename_text: Buffer.from(filename).toString('base64')},
        payloadc2profiles: [profile('smb'), profile('smb-alt')],
    });
    const peer = {id: 2, display_id: 12, host: 'WORKSTATION-2', callbackc2profiles: [profile('smb')]};
    useQuery.mockImplementation(query => ({
        data: query.definitions[0].name.value === 'LinkReferencePicker' ? {
            callback: [peer],
            payloadonhost: [{host: 'WORKSTATION-1'}],
            payload: [build(1, 'Agent.exe'), build(2, 'Agent 2.exe'), build(3, 'Different.exe')],
            callbackgraphedge: [{id: 7, source: peer, destination: {id: 1},
                c2profile: {id: 'smb', name: 'smb', is_p2p: true}}],
        } : {},
    }));
    const command = (cmd, type) => ({
        cmd,
        payloadtype: {name: 'test'},
        attributes: {supported_os: []},
        commandparameters: [{cli_name: 'conn', name: 'conn', parameter_type: type, parameter_group_name: 'Default'}],
    });
    const submit = jest.fn();
    try{
        // eslint-disable-next-line testing-library/no-unnecessary-act -- ReactDOM requires act around root.render.
        await act(async () => {
            root.render(<CallbacksTabsTaskingInputPreMemo callback_id={1} operation_id={1}
                payloadtype_name="test" hide_context={true} filterOptions={{parameterString: ""}}
                parentMountedRef={{current: true}} onSubmitCommandLine={submit} />);
        });
        subscriptions.GetLoadedCommandsSubscription({data: {data: {
            loadedcommands: [command('link', 'AgentConnect'), command('unlink', 'LinkInfo')]
                .map(loaded => ({command: loaded})),
        }}});
        const input = container.querySelector('textarea');
        const setValue = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set;
        const edit = async (text, cursor = text.length) => {
            await act(async () => {
                setValue.call(input, text);
                input.setSelectionRange(cursor, cursor);
                input.dispatchEvent(new Event('input', {bubbles: true}));
            });
        };
        const tab = async (shiftKey = false) => {
            await act(async () => {
                input.dispatchEvent(new KeyboardEvent('keydown', {key: 'Tab', bubbles: true, cancelable: true, shiftKey}));
            });
            await new Promise(resolve => window.requestAnimationFrame(resolve));
        };
        await edit('link -conn @link:');
        await tab();
        expect(input.value).toBe('link -conn @link:host=');
        await tab();
        expect(input.value).toBe('link -conn @link:callback=');
        await tab(true);
        expect(input.value).toBe('link -conn @link:host=');

        await edit('link -conn @link:host=work');
        await tab();
        expect(input.value).toBe('link -conn @link:host=WORKSTATION-1');
        await tab();
        expect(input.value).toBe('link -conn @link:host=WORKSTATION-2');
        await tab(true);
        expect(input.value).toBe('link -conn @link:host=WORKSTATION-1');
        await edit(input.value + ',');
        await tab();
        expect(input.value).toBe('link -conn @link:host=WORKSTATION-1,filename=');

        const before = 'link -conn @link:filename=ag';
        await edit(before + ',host=OTHER', before.length);
        await tab();
        expect(input.value).toBe('link -conn @link:filename=Agent.exe,host=OTHER');
        await tab();
        expect(input.value).toBe('link -conn @link:filename="Agent 2.exe",host=OTHER');
        await edit('link -conn @link:host=OTHER,filename="Agent ');
        await tab();
        expect(input.value).toBe('link -conn @link:host=OTHER,filename="Agent 2.exe"');
        const quotedPrefix = 'link -conn @link:filename="Agent ';
        await edit(quotedPrefix + 'old.exe",host=OTHER', quotedPrefix.length);
        await tab();
        expect(input.value).toBe('link -conn @link:filename="Agent 2.exe",host=OTHER');
        await edit(input.value + ',c2=sm');
        await tab();
        expect(input.value).toBe('link -conn @link:filename="Agent 2.exe",host=OTHER,c2=smb');
        await tab();
        expect(input.value).toBe('link -conn @link:filename="Agent 2.exe",host=OTHER,c2=smb-alt');

        const reference = formatLinkPayloadReference('Agent, "special" \\ file.exe', "other", "smb");
        await edit(`link -conn ${reference}`);
        await act(async () => {
            input.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true}));
        });
        expect(submit.mock.calls[0][2].conn).toBe(reference);

        await edit('unlink @link:');
        await tab();
        expect(input.value).toBe('unlink @link:callback=');
        await edit(input.value + '1');
        await tab();
        expect(input.value).toBe('unlink @link:callback=12');
        expect(MythicDialog).not.toHaveBeenCalled();
    }finally{
        await act(async () => root.unmount());
        container.remove();
        window.IS_REACT_ACT_ENVIRONMENT = actEnvironment;
    }
});
