#!/bin/sh

# Copyright 2026 Alexandre Mahdhaoui
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -eu

: "${NONROOT_USER:=forgetest}"

refuse_a_writable_root() {
    if "$@" 2>/dev/null; then
        rmdir /forge-nonroot-probe
        echo "this user can write to /, so this stage would prove nothing" >&2
        exit 1
    fi
}

if [ "$(id -u)" -ne 0 ]; then
    refuse_a_writable_root mkdir /forge-nonroot-probe
    echo "running the unit tests as the current user, who cannot write to /"
    exec env GOWORK=off go test -tags unit ./...
fi

if ! id "$NONROOT_USER" >/dev/null 2>&1; then
    useradd -m "$NONROOT_USER" >/dev/null 2>&1 ||
        adduser -D "$NONROOT_USER" >/dev/null 2>&1 || {
        echo "cannot create $NONROOT_USER, and this must not pass by default" >&2
        echo "set NONROOT_USER to an existing unprivileged account" >&2
        exit 1
    }
fi

home=$(getent passwd "$NONROOT_USER" | cut -d: -f6)
work="$home/forge"

rm -rf "$work"
mkdir -p "$work"
tar -cf - --exclude=./build . | (cd "$work" && tar -xf -)
mkdir -p "$home/go" "$home/.cache"
chown -R "$NONROOT_USER" "$work" "$home/go" "$home/.cache"

refuse_a_writable_root su "$NONROOT_USER" -c 'mkdir /forge-nonroot-probe'

unset FORGE_RUN_LOCAL_ENABLED FORGE_RUN_LOCAL_BASEDIR

su "$NONROOT_USER" -c "cd '$work' && \
    HOME='$home' GOPATH='$home/go' GOCACHE='$home/.cache/go-build' \
    GOWORK=off GOFLAGS=-mod=mod GOMODCACHE='${GOMODCACHE:-$home/go/pkg/mod}' \
    $(command -v go) test -tags unit ./..."
