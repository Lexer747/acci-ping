// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import (
	"net"

	"github.com/Lexer747/acci-ping/ping/impl"
)

// By definition an IP is either v4 or v6, and we must know which to pick a socket that can reach it. But for
// some reason [net.IP] doesn't offer a way to ask that question directly, so we provide it here.

const _IPv4len = 4
const _IPv6len = 16

// isIpv4 returns true if the address is IPv4, [net] may store these as either 4 bytes or as 16 bytes in the
// IPv4-mapped form (::ffff:a.b.c.d).
func isIpv4(ip net.IP) bool {
	if len(ip) == _IPv4len {
		return true
	}
	return len(ip) == _IPv6len &&
		impl.IsZeros(ip[0:10]) &&
		ip[10] == 0xff &&
		ip[11] == 0xff
}

// isIpv6 is strictly the opposite of [isIpv4], so that every address belongs to exactly one family. It doesn't
// validate the address, we only expect to be given IPs which came from a [net.Resolver].
func isIpv6(ip net.IP) bool {
	return !isIpv4(ip)
}
