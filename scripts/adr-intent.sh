#!/usr/bin/env bash
set -eu
exec "${BASH_SOURCE[0]%/*}/../bin/adr-intent" "$@"
