#!/usr/bin/env sh
set -eu
go tool buf --version >/dev/null
BUF="$(go tool -n buf)"
cd ../../../../../../contracts/protos
exec "$BUF" generate
