export const getLinkPeer = (edge, callbackID) => {
    const source = String(edge.source?.id);
    const destination = String(edge.destination?.id);
    if(source === destination){
        return undefined;
    }
    if(source === String(callbackID)){
        return edge.destination;
    }
    if(destination === String(callbackID)){
        return edge.source;
    }
    return undefined;
};

export const getPreferredLinkEdges = (edges, callbackID) => {
    const preferred = new Map();
    const ordered = [...(edges || [])].sort((first, second) => {
        if(Boolean(first.end_timestamp) !== Boolean(second.end_timestamp)){
            return first.end_timestamp ? 1 : -1;
        }
        const byEndTime = first.end_timestamp ? Date.parse(second.end_timestamp) - Date.parse(first.end_timestamp) : 0;
        return byEndTime || second.id - first.id;
    });
    for(const edge of ordered){
        const peer = getLinkPeer(edge, callbackID);
        const profile = edge.c2profile;
        if(!peer?.display_id || !profile?.is_p2p ||
            !peer.callbackc2profiles?.some(association => association.c2profile?.id === profile.id)){
            continue;
        }
        const key = `${peer.id}:${profile.id}`;
        if(!preferred.has(key)){
            preferred.set(key, edge);
        }
    }
    return [...preferred.values()];
};

export const buildLinkInfoValue = (edge, callbackID) => {
    const peer = edge && getLinkPeer(edge, callbackID);
    if(!peer){
        return {};
    }
    const parameters = peer.c2profileparametersinstances.reduce((values, parameter) => {
        if(parameter.c2_profile_id === edge.c2profile.id){
            values[parameter.c2profileparameter.name] = parameter.c2profileparameter.crypto_type ? {
                crypto_type: parameter.value,
                enc_key: parameter.enc_key_base64,
                dec_key: parameter.dec_key_base64,
            } : parameter.value;
        }
        return values;
    }, {});
    return {
        edge_id: edge.id,
        host: peer.host,
        agent_uuid: peer.payload.uuid,
        callback_uuid: peer.agent_callback_id,
        callback_display_id: peer.display_id,
        c2_profile: {name: edge.c2profile.name, parameters},
    };
};

export const buildAgentConnectValue = (host, payload, profile) => ({
    host,
    agent_uuid: payload.uuid,
    callback_uuid: payload.agent_callback_id || "",
    callback_display_id: payload.display_id,
    filename: payload.filemetum?.filename_text,
    c2_profile: {name: profile.name, parameters: Object.fromEntries(profile.parameters.map(({name, value}) => [name, value]))},
});
