#!/bin/bash
set -e
relative=$(dirname "${BASH_SOURCE[0]}")

ROOT=$(git rev-parse --show-toplevel)
ACCI_PING=$("$ROOT/tools/host-binary.sh")

# A router discarding our ping because the TTL ran out is a dropped packet, not an internal error:
# Internal API Error 2026-12-26T12:10:02.646282451Z reason couldn't parse body from "10.8.0.5", &{Type:time exceeded Code:0 Checksum:62719 Body:0x3d117df86060}

# The router has to forward the ping to get to 10.8.0.5, which a TTL of 1 doesn't allow.
output=$("${relative}/../router-namespace.sh" \
	bash -c 'echo 1 > /proc/sys/net/ipv4/ip_default_ttl; "$@"' -- \
	"$ACCI_PING" ping -url 10.8.0.5 -n 1) || { code=$?; echo "$output"; exit $code; }
echo "$output"

grep -q 'DROPPED, reason "TTL Exceeded"' <<< "$output"
