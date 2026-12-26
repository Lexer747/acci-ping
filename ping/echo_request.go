// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import (
	"github.com/Lexer747/acci-ping/utils/errors"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// echoRequest is everything needed to identify the messages caused by a single ping.
type echoRequest struct {
	echoType  icmp.Type
	echoReply icmp.Type
	id        uint16
	seq       uint16
	// rawSocket is false for unprivileged sockets, where the OS may replace our id with its own and so we
	// can't check it.
	rawSocket bool
}

func (r echoRequest) matches(id, seq int) bool {
	return seq == int(r.seq) && (!r.rawSocket || id == int(r.id))
}

// matchesOriginalDatagram determines if an ICMP error was caused by this request. Errors contain the start of
// the packet which failed (including its IP header), the RFCs call this the "original datagram".
func (r echoRequest) matchesOriginalDatagram(datagram []byte) bool {
	// the header and expected protocol depend on the request sent, trivially return false if the header
	// cannot be parsed out of the datagram.
	var headerLen, protocol int
	switch r.echoType.(type) {
	case ipv4.ICMPType:
		header, err := ipv4.ParseHeader(datagram)
		if err != nil {
			return false
		}
		headerLen, protocol = header.Len, header.Protocol
	case ipv6.ICMPType:
		header, err := ipv6.ParseHeader(datagram)
		if err != nil {
			return false
		}
		// We never send extension headers, so the echo always directly follows the fixed size header.
		headerLen, protocol = ipv6.HeaderLen, header.NextHeader
	}
	// if the protocol doesn't match after parsing then this is not the same datagram
	if protocol != r.echoType.Protocol() {
		return false
	}
	// Finally parse the full ICMP message with know correct protocol, slicing off the header bytes
	original, err := icmp.ParseMessage(protocol, datagram[headerLen:])
	if err != nil {
		return false
	}
	echo, ok := original.Body.(*icmp.Echo)
	return ok && original.Type == r.echoType && r.matches(echo.ID, echo.Seq)
}

// checkReply determines if the message was caused by the request, if it's not [matched] then it should be
// ignored. When matched [NotDropped] is a good reply, and an error is returned if the network rejected our
// packet as invalid.
func checkReply(received *icmp.Message, request echoRequest) (matched bool, reason Dropped, err error) {
	// not every received message needs a datagram match, it's only the sad paths which require matching to
	// ensure the error is for the same request.
	switch body := received.Body.(type) {
	case *icmp.Echo:
		matched = received.Type == request.echoReply && request.matches(body.ID, body.Seq)
		return matched, NotDropped, nil
	case *icmp.DstUnreach:
		return request.matchesOriginalDatagram(body.Data), DestinationUnreachable, nil
	case *icmp.TimeExceeded:
		return request.matchesOriginalDatagram(body.Data), TimeExceeded, nil
	case *icmp.ParamProb:
		// We consider this an internal error, because its hinting a bug in the `x/net/icmp`, the string we
		// use in acci-ping should always be sane.
		if request.matchesOriginalDatagram(body.Data) {
			return true, InternalError, errors.Errorf("packet rejected as invalid, code %d pointer %d", received.Code, body.Pointer)
		}
	case *icmp.PacketTooBig:
		// We consider this an internal error because the spec really says this is only an IPv6 thing at over
		// 1280 length, which we never produce.
		if request.matchesOriginalDatagram(body.Data) {
			return true, InternalError, errors.Errorf("packet rejected as too big, MTU %d", body.MTU)
		}
	}
	// this isn't a dropped packet but it also wasn't for us ...
	return false, NotDropped, nil
}
