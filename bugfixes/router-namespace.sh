#!/bin/bash
# Runs a command inside a throwaway network, nothing outside of it is affected or reachable:
#
#   10.9.0.1 (the command) <---> 10.9.0.2 (router) <---> 10.8.0.0/24 (empty network)
#
# The router replies with "destination unreachable" for every other address. Exits with 77 if this machine isn't
# able to make the network.
set -e

readonly UNSUPPORTED=77

if [[ $1 != "--inside" ]]; then
	for tool in ip unshare nsenter; do
		if ! command -v "$tool" > /dev/null; then
			echo "$tool is required"
			exit $UNSUPPORTED
		fi
	done
	# Only a new network namespace has no ping_group_range, which means acci-ping will use a raw socket.
	if unshare --map-root-user --net ip link set lo up 2> /dev/null; then
		exec unshare --map-root-user --net "$0" --inside "$@"
	elif [[ $CI == "true" ]] && sudo -n unshare --net ip link set lo up 2> /dev/null; then
		# CI may disallow unprivileged namespaces, but does have password-less sudo.
		exec sudo -n unshare --net "$0" --inside "$@"
	fi
	echo "not able to create a network namespace"
	exit $UNSUPPORTED
fi
shift

# The router is only a namespace, which needs a process to keep it alive.
unshare --net sleep 60 &
router=$!
trap 'kill $router 2> /dev/null' EXIT
for _ in {1..100}; do
	[[ $(readlink "/proc/$router/ns/net") != "$(readlink /proc/self/ns/net)" ]] && break
	sleep 0.05
done

in_router() {
	nsenter --target "$router" --net "$@"
}

if ! ip link add veth0 type veth peer name veth1 netns "$router"; then
	exit $UNSUPPORTED
fi
in_router ip addr add 10.9.0.2/24 dev veth1
in_router ip link set veth1 up
in_router ip link add empty0 type veth peer name empty1
in_router ip addr add 10.8.0.1/24 dev empty0
in_router ip link set empty0 up
in_router ip link set empty1 up
in_router sh -c 'echo 1 > /proc/sys/net/ipv4/ip_forward'

ip link set lo up
ip addr add 10.9.0.1/24 dev veth0
ip link set veth0 up
ip route add default via 10.9.0.2

"$@"
