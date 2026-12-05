import {buildLinkInfoValue, getPreferredLinkEdges} from './linkInfoUtils';

const callback = (id) => ({
    id,
    display_id: id + 100,
    callbackc2profiles: [{c2profile: {id: 5, name: 'mesh'}}],
    host: `HOST-${id}`,
    payload: {uuid: `payload-${id}`},
    agent_callback_id: `callback-${id}`,
    c2profileparametersinstances: [
        {c2_profile_id: 5, c2profileparameter: {name: 'port', crypto_type: false}, value: `${id}00`},
        {c2_profile_id: 6, c2profileparameter: {name: 'other', crypto_type: false}, value: 'excluded'},
        {c2_profile_id: 5, c2profileparameter: {name: 'key', crypto_type: true}, value: 'aes256_hmac',
            enc_key_base64: 'ZW5j', dec_key_base64: 'ZGVj'},
    ],
});
const edge = {id: 901, source: callback(12), destination: callback(34), c2profile: {id: 5, name: 'mesh', is_p2p: true}};

test.each([[12, 34], [34, 12], ['12', 34]])(
    'includes the peer display ID for callback %s', (currentID, peerID) => {
        const value = buildLinkInfoValue(edge, currentID);
        expect(value).toEqual({
            edge_id: 901,
            host: `HOST-${peerID}`,
            agent_uuid: `payload-${peerID}`,
            callback_uuid: `callback-${peerID}`,
            callback_display_id: peerID + 100,
            c2_profile: {name: 'mesh', parameters: {
                port: `${peerID}00`,
                key: {crypto_type: 'aes256_hmac', enc_key: 'ZW5j', dec_key: 'ZGVj'},
            }},
        });
    }
);

test('returns an empty value when no links are available', () => {
    expect(buildLinkInfoValue(undefined, 12)).toEqual({});
});

test('prefers active links then the latest end time across both directions', () => {
    const latest = {...edge, id: 899, end_timestamp: '2025-04-02T09:00:00Z'};
    const older = {...edge, id: 900, end_timestamp: '2025-04-01T09:00:00Z'};
    const active = {...edge, source: edge.destination, destination: edge.source};
    const loop = {...active, id: 902, source: edge.source, destination: edge.source};
    expect(getPreferredLinkEdges([older, loop, latest, active], 12)).toEqual([active]);
    expect(getPreferredLinkEdges([older, latest], 12)).toEqual([latest]);
    expect(getPreferredLinkEdges([older, latest], 99)).toEqual([]);
});
