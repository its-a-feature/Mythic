import React from 'react';
import {gql, useMutation} from '@apollo/client';
import {meState} from '../../../cache';
import {restartWebsockets} from '../../../index';
import {snackActions} from '../../utilities/Snackbar';

export const UPDATE_OPERATION = gql`
mutation MyMutation($operation_id: Int!, $channel: String!, $complete: Boolean!, $name: String!, $webhook: String!, $banner_text: String!, $banner_color: String!) {
    updateOperation(operation_id: $operation_id, channel: $channel, complete: $complete, name: $name, webhook: $webhook, banner_text: $banner_text, banner_color: $banner_color) {
        status
        error
        name
        complete
        banner_text
        banner_color
        id
    }
}
`;
export const CREATE_OPERATION = gql`
mutation newOperationMutation($name: String){
    createOperation(name: $name){
        status
        error
        operation_id
        operation_name
    }
}
`;

export const SWITCH_OPERATION = gql`
mutation updateCurrentOpertionMutation($operator_id: Int!, $operation_id: Int!) {
  updateCurrentOperation(user_id: $operator_id, operation_id: $operation_id) {
    status
    error
    operation_id
    name
    complete
    banner_text
    banner_color
  }
}
`;
export const SET_OPERATION_DELETED = gql`
mutation toggleOperationDeleted($operation_id: Int!, $deleted: Boolean!){
  updateOperation(operation_id: $operation_id, deleted: $deleted) {
    status
    error
  }
}
`;
const JOIN_OPERATION = gql`
mutation addNewOperators($operation_id: Int!, $add_users: [Int]) {
    updateOperatorOperation(operation_id: $operation_id, add_users: $add_users) {
        status
        error
    }
}
`;
export function syncCurrentOperationSummary({id, name, complete, banner_text, banner_color}) {
    const session = meState();
    const user = {
        ...session.user,
        current_operation_id: id,
        current_operation: name,
        current_operation_complete: complete,
        current_operation_banner_text: banner_text,
        current_operation_banner_color: banner_color,
    };
    meState({...session, user});
    try {
        localStorage.setItem('user', JSON.stringify(user));
    } catch {
        // The active session has already been updated.
    }
}

export function useSwitchOperation(me, onSwitched) {
    const inFlight = React.useRef(false);
    const [switching, setSwitching] = React.useState(false);
    const [switchOperation] = useMutation(SWITCH_OPERATION, {context: {suppressErrorSnackbar: true}});
    const [joinOperation] = useMutation(JOIN_OPERATION, {context: {suppressErrorSnackbar: true}});

    const makeCurrent = async (operationId) => {
        if (inFlight.current) return;
        inFlight.current = true;
        setSwitching(true);
        const userId = me.user.user_id;
        const variables = {operator_id: userId, operation_id: operationId};
        try {
            let result = (await switchOperation({variables})).data?.updateCurrentOperation;
            if (result?.status !== 'success' && result?.error?.includes('not a member')) {
                if (!me.user.admin) throw new Error(result.error);
                const {data} = await joinOperation({variables: {operation_id: operationId, add_users: [userId]}});
                if (data?.updateOperatorOperation?.status !== 'success') {
                    throw new Error(data?.updateOperatorOperation?.error || 'Unable to join the operation.');
                }
                result = (await switchOperation({variables})).data?.updateCurrentOperation;
            }
            if (result?.status !== 'success') {
                throw new Error(result?.error || 'Unable to update the current operation.');
            }
            if (meState().user?.user_id !== userId) return;
            syncCurrentOperationSummary({...result, id: result.operation_id});
            restartWebsockets();
            snackActions.success('Updated current operation');
            await onSwitched?.();
        } catch (error) {
            snackActions.error(error.message);
        } finally {
            inFlight.current = false;
            setSwitching(false);
        }
    };

    return [makeCurrent, switching];
}
