import {gql, useMutation} from '@apollo/client';
import {snackActions} from '../../utilities/Snackbar';

const CREATE_OPERATOR = gql`
    mutation SettingsCreateOperator($username: String!, $password: String!, $bot: Boolean!, $email: String) {
        createOperator(input: {username: $username, password: $password, bot: $bot, email: $email}) {
            id
            status
            error
        }
    }
`;

export function useCreateOperator() {
    const [createOperator] = useMutation(CREATE_OPERATOR, {context: {suppressErrorSnackbar: true}});

    return async (username, password, email, bot = false) => {
        const {data} = await createOperator({variables: {username, password, email, bot}});
        const result = data?.createOperator;
        if (result?.status !== 'success') {
            throw new Error(result?.error || 'Unable to create the account.');
        }
        snackActions.success(bot ? 'Bot created' : 'Operator created');
    };
}
