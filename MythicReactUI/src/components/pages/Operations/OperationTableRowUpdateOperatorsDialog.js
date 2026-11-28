import React from 'react';
import {meState} from '../../../cache';
import {MythicActionButton} from '../../MythicComponents/MythicActionButton';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import {gql, useMutation, useQuery} from '@apollo/client';
import {snackActions} from '../../utilities/Snackbar';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';
import TableContainer from '@mui/material/TableContainer';
import TableHead from '@mui/material/TableHead';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import {OperationTableRowUpdateOperatorsDialogRow} from './OperationTableRowUpdateOperatorsDialogRow';
import {
  MythicDialogBody,
  MythicDialogSection
} from '../../MythicComponents/MythicDialogLayout';

const GET_Operations = gql`
query GetOperation($operation_id: Int!) {
  operation_by_pk(id: $operation_id) {
    id
    admin {
      username
      id
    }
    operatoroperations {
      view_mode
      operator {
        username
        account_type
        id
      }
      disabledcommandsprofile {
        name
        id
      }
      id
    }
  }
  operator(where: {active: {_eq: true}, deleted: {_eq: false}}) {
    id
    username
    account_type
    operation {
        id
        name
    }
  }
  disabledcommandsprofile(where: {operation_id: {_eq: $operation_id}}, distinct_on: name, order_by: {name: asc}) {
    name
    id
  }
}
`;
const Update_Lead = gql`
mutation updateLeadMutation($operation_id: Int!, $admin_id: Int!) {
  updateOperation(operation_id: $operation_id, admin_id: $admin_id) {
    status
    error
  }
}
`;
const Update_Operators = gql`
mutation updateOperatorViewMode($operation_id: Int!, $spectators: [Int], $operators: [Int], $add_users: [Int], $remove_users: [Int], $disabledCommands: [disabledCommand]) {
  updateOperatorOperation(operation_id: $operation_id, add_users: $add_users, remove_users: $remove_users, view_mode_operators: $operators, view_mode_spectators: $spectators, disabled_command_map: $disabledCommands) {
    status
    error
  }
}`;

export function OperationTableRowUpdateOperatorsDialog(props) {
    const [operators, setOperators] = React.useState([]);
    const [admin, setAdmin] = React.useState({});
    const [originalOperators, setOriginalOperators] = React.useState([]);
    const [commandBlockLists, setCommandBlockLists] = React.useState([]);
    const [saving, setSaving] = React.useState(false);
    const {loading, error} = useQuery(GET_Operations, {variables: {operation_id: props.id}, fetchPolicy: "no-cache",
      onCompleted: (data) => {
        if (!data.operation_by_pk) return;
        const allOperators = data.operator.map( (operator) => {
          return {...operator, checked: false}
        });
        setOriginalOperators(data.operation_by_pk.operatoroperations);
        setAdmin(data.operation_by_pk.admin);
        const updateAssignments = allOperators.map( (operator) => {
          const assigned = data.operation_by_pk.operatoroperations.find( (op) => op.operator?.id === operator.id );
          if( assigned ){
            if(assigned.operator.id === data.operation_by_pk.admin?.id){
              return {...operator, checked: true, view_mode: "lead", operatoroperation_id: assigned.id, disabledcommandsprofile: assigned.disabledcommandsprofile};
            }
            return {...operator, checked: true, view_mode: assigned.view_mode, operatoroperation_id: assigned.id, disabledcommandsprofile: assigned.disabledcommandsprofile};
          }
          return {...operator, view_mode: "operator"};
        });
        updateAssignments.sort( (a,b) => a.username > b.username ? 1 : -1)
        setOperators(updateAssignments);
        const blockListNames = [...data.disabledcommandsprofile];
        setCommandBlockLists(blockListNames)
      },
      onError: (data) => {
        snackActions.error("Failed to get operational data");
        console.error(data);
      }
    });
    const [updateOperationLead] = useMutation(Update_Lead, {context: {suppressErrorSnackbar: true}});
    const [updateOperationMembers] = useMutation(Update_Operators, {context: {suppressErrorSnackbar: true}});
    const onAccept = async () => {
      if (saving || loading || error) return;
      const newAdmin = operators.find((operator) => operator.checked && operator.view_mode === "lead");
      if (!newAdmin) {
        snackActions.error("Choose an operation lead.");
        return;
      }
      const transferringLead = newAdmin.id !== admin?.id;
      const isGlobalAdmin = meState().user?.admin;
      const previousLead = operators.find(({id}) => id === admin?.id);
      if (transferringLead && !isGlobalAdmin && previousLead && (!previousLead.checked || previousLead.view_mode !== "operator")) {
        snackActions.error("A global admin can change the outgoing lead’s assignment during a transfer.");
        return;
      }
      const variables = {
        operation_id: props.id, add_users: [], remove_users: [], operators: [], spectators: [], disabledCommands: [],
      };
      const existing = new Map(originalOperators.map((assignment) => [assignment.operator?.id, assignment]));
      for (const operator of operators) {
        const original = existing.get(operator.id);
        if (!operator.checked) {
          if (original) variables.remove_users.push(operator.id);
          continue;
        }
        if (!original) variables.add_users.push(operator.id);
        if (operator.view_mode !== original?.view_mode && !(!isGlobalAdmin && operator.id === admin?.id)) {
          if (operator.view_mode === "operator") variables.operators.push(operator.id);
          if (operator.view_mode === "spectator") variables.spectators.push(operator.id);
        }
        const profileId = operator.disabledcommandsprofile?.id ?? 0;
        if (profileId !== (original?.disabledcommandsprofile?.id ?? 0)) {
          variables.disabledCommands.push({user_id: operator.id, disabled_command_profile_id: profileId});
        }
      }

      let saved = false;
      const transfer = async () => {
        const {data} = await updateOperationLead({variables: {operation_id: props.id, admin_id: newAdmin.id}});
        if (data?.updateOperation?.status !== "success") {
          throw new Error(data?.updateOperation?.error || "Unable to transfer the operation lead.");
        }
        saved = true;
        setAdmin(newAdmin);
      };
      setSaving(true);
      try {
        // Global admins retain permission after the transfer. A lead must finish other edits first.
        if (transferringLead && isGlobalAdmin) await transfer();
        if (Object.values(variables).some((value) => Array.isArray(value) && value.length)) {
          const {data} = await updateOperationMembers({variables});
          if (data?.updateOperatorOperation?.status !== "success") {
            throw new Error(data?.updateOperatorOperation?.error || "Unable to update operator assignments.");
          }
          saved = true;
        }
        if (transferringLead && !isGlobalAdmin) await transfer();
        snackActions.success("Operator assignments updated");
        props.onClose();
      } catch (error) {
        snackActions.error(error.message);
      } finally {
        setSaving(false);
        if (saved) await props.onSaved?.();
      }
    };
    const updateOperator = (op) => {
      let updates = [...operators];
      if(op.view_mode === "lead"){
        //make sure nobody else has this, if they do, demote them down to "operator"
        updates = updates.map( (operator) => {
          if(operator.view_mode === "lead"){
            return {...operator, view_mode: "operator"}
          }
          return {...operator}
        });
      }
      updates = updates.map( (operator) => {
        if(operator.id === op.id){
          return {...op};
        }
        return {...operator};
      });
      setOperators(updates);
    }
  return (
    <React.Fragment>
        <DialogTitle id="form-dialog-title">Modify Operator Assignments</DialogTitle>
        <DialogContent dividers={true}>
          <MythicDialogBody>
            <MythicDialogSection title="Operator Access">
              <TableContainer className="mythic-dialog-table-wrap" style={{marginTop: "0px"}}>
                  <Table stickyHeader={true} size="small" style={{"tableLayout": "fixed", "maxWidth": "calc(100vw)", "overflow": "scroll"}}>
                      <TableHead>
                          <TableRow>
                              <TableCell style={{width: "8rem"}}>Assigned</TableCell>
                              <TableCell style={{}}>Operator</TableCell>
                              <TableCell style={{width: "10rem"}}>Role</TableCell>
                              <TableCell >Block List</TableCell>
                              <TableCell style={{width: "4rem"}}></TableCell>
                          </TableRow>
                      </TableHead>
                      <TableBody>

                      {operators.map( (op) => (
                          <OperationTableRowUpdateOperatorsDialogRow
                              key={"operator" + op.id}
                              operator={op} updateOperator={updateOperator}
                              commandBlockLists={commandBlockLists}
                              operation_id={props.id}
                          />
                      ))}
                      </TableBody>
                  </Table>
              </TableContainer>
            </MythicDialogSection>
          </MythicDialogBody>
        </DialogContent>
        <DialogActions>
            <MythicActionButton colorMode="always" onClick={props.onClose} tone="primary" variant="contained">
            Cancel
            </MythicActionButton>
            <MythicActionButton colorMode="always" onClick={onAccept} disabled={saving || loading || Boolean(error)} tone="warning" variant="contained">
            Update
            </MythicActionButton>
        </DialogActions>
  </React.Fragment>
  );
}
