#!/bin/bash
set -e
relative=$(dirname "${BASH_SOURCE[0]}")

ROOT=$(git rev-parse --show-toplevel)
ACCI_PING=$("$ROOT/tools/host-binary.sh")

# Raw sockets are given all the ICMP traffic for this machine, traffic which wasn't for us was reported as our own
# dropped packets:
# 10.9.0.2 | 2026-12-26T11:58:42.006990686Z | DROPPED, reason "Destination Unreachable"

# 10.9.0.2 always replies, while another program is constantly being told that 10.7.0.1 is unreachable.
output=$("${relative}/../router-namespace.sh" \
	bash -c '"$0" ping -url 10.7.0.1 -pings-per-minute 1200 -n 0 > /dev/null & other=$!; "$0" ping -url 10.9.0.2 -pings-per-minute 1200 -n 4; kill $other' \
	"$ACCI_PING") || { code=$?; echo "$output"; exit $code; }
echo "$output"

# Every ping should be good, e.g: "10.9.0.2 | 2026-12-26T11:58:42.003979829Z | 1.798393ms"
[[ $(grep -cE '^10\.9\.0\.2 \| [^ ]+ \| [0-9.]+(µs|ms)$' <<< "$output") == 4 ]]
