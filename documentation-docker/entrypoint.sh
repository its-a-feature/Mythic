#!/bin/sh
set -eu

# Preserve old section pages and any docs that collide with an installed service.
archive="content/.legacy-sections"
if [ ! -f "$archive/.migrated" ]; then
    mkdir -p "$archive"
    for section in "Agents" "C2 Profiles" "Wrappers"; do
        legacy="content/$section"
        [ -d "$legacy" ] && [ ! -L "$legacy" ] || continue

        for service in "$legacy"/*; do
            [ -d "$service" ] && [ ! -L "$service" ] || continue
            destination="content/${service##*/}"
            if [ -e "$destination" ] || [ -L "$destination" ]; then
                printf 'Keeping %s. Older docs from %s will be archived in %s.\n' "$destination" "$legacy" "$archive"
                continue
            fi
            mv -n "$service" content/
        done

        if ! rmdir "$legacy" 2>/dev/null; then
            mv "$legacy" "$(mktemp -d "$archive/section.XXXXXX")/"
        fi
    done
    touch "$archive/.migrated"
fi

exec hugo server -p "${DOCUMENTATION_PORT:-8090}"
