#!/usr/bin/env bash
set -eu

if [[ $# != 1 ]]; then
    printf 'Usage: %s BIN_DIRECTORY\n' "${0##*/}" >&2
    exit 2
fi

path=$(readlink -f -- "$0")
launcher=${path%/*}/r-utils
target=$1
mkdir -p -- "$target"

mapfile -t applets < <("$launcher" --list)
for applet in "${applets[@]}"; do
    link=$target/$applet
    if [[ -L $link && $(readlink -- "$link") == "$launcher" ]]; then
        continue
    fi
    ln -s -- "$launcher" "$link"
done
