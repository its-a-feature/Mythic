import React from 'react';
import {gql} from '@apollo/client';
import {MythicStyledTooltip} from '../../MythicComponents/MythicStyledTooltip';

export const genericAliasReferenceKeyword = "alias";
const genericAliasReferenceRegex = /(^|[^A-Za-z0-9_-])@([A-Za-z][A-Za-z0-9_-]*)/g;
const reservedTaskReferenceKeywords = new Set(["cred", "link"]);

export const parseGenericAliasReferences = (value) => {
    const text = String(value || "");
    const references = [];
    for(const match of text.matchAll(genericAliasReferenceRegex)){
        const name = String(match[2] || "").toLowerCase();
        const aliasStart = (match.index || 0) + match[1].length;
        const aliasEnd = aliasStart + name.length + 1;
        if(reservedTaskReferenceKeywords.has(name)){
            continue;
        }
        if(text[aliasEnd] === ":"){
            continue;
        }
        references.push({
            raw: text.slice(aliasStart, aliasEnd),
            keyword: genericAliasReferenceKeyword,
            selector: name,
            field: "",
            index: aliasStart,
        });
    }
    return references;
}

export const genericAliasReferenceQuery = gql`
query GenericAliasReferenceDisplay($names: [String!]!) {
    operator_alias(where: {active: {_eq: true}, alias_type: {_eq: "generic"}, name: {_in: $names}}) {
        id
        name
        alias
        payloadtype_id
        consuming_container_id
        payloadtype {
            name
        }
        consuming_container {
            name
        }
    }
}
`;

export const uniqueGenericAliasNames = (references) => {
    const names = new Set();
    references.forEach((reference) => {
        if(reference.keyword === genericAliasReferenceKeyword && reference.selector){
            names.add(reference.selector);
        }
    });
    return Array.from(names).sort((a, b) => a.localeCompare(b));
}

export const buildGenericAliasReferencesByName = (data) => {
    return (data?.operator_alias || []).reduce((previous, alias) => {
        previous[alias.name] = [...(previous[alias.name] || []), alias];
        return previous;
    }, {});
}

export const getGenericAliasTaskReferenceReviewValue = (reference, context) => {
    const aliases = context.aliasesByName?.[reference.selector] || [];
    if(aliases.length === 0){
        return "Alias will be resolved on the server";
    }
    return aliases.map((alias) => `${alias.alias}`).join("\n");
}

export function GenericAliasReferenceTokenDisplay({reference}) {
    return (
        <MythicStyledTooltip title={reference.raw}>
            <span className="mythic-reference-token text-xs font-700 leading-140 items-center inline-flex mythic-reference-token-keyword max-w-full min-w-0 wrap-anywhere rounded cursor-pointer mythic-tone-secondary bg-tone-1 border border-tone-2 font-mono">
                {reference.raw}
            </span>
        </MythicStyledTooltip>
    )
}
