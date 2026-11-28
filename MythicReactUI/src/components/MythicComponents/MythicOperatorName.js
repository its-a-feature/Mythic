import React from 'react';
import SmartToyTwoToneIcon from '@mui/icons-material/SmartToyTwoTone';

export function MythicOperatorName({operator, className = ''}) {
    return (
        <span className={`inline-flex items-center gap-3 min-w-0 ${className}`}>
            {operator.account_type === 'bot' && <SmartToyTwoToneIcon className="flex-none" titleAccess="Bot account" />}
            <span className="wrap-anywhere">{operator.username}</span>
        </span>
    );
}
