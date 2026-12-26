// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

//nolint:testpackage // this is a whitebox test we're inspecting the internals of this package in a detailed specific manner
package ping

import (
	"math"
	"math/rand/v2"
	"net"
	"testing"

	"github.com/Lexer747/acci-ping/utils/check"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
	"gotest.tools/v3/assert"
)

// All of these tests are for a request with requestID and requestSeq, the others wrap around on overflow.
var (
	requestID   = rand.N[uint16](math.MaxUint16)
	requestSeq  = rand.N[uint16](math.MaxUint16)
	previousSeq = requestSeq - 1 // an earlier ping of ours
	// another program's ping, the offset is between 1 and [math.MaxUint16] so this never equals requestID.
	otherID = requestID + 1 + rand.N[uint16](math.MaxUint16)
)

func TestCheckReply(t *testing.T) {
	t.Parallel()
	t.Logf("requestID: %d requestSeq: %d otherID: %d", requestID, requestSeq, otherID)
	t.Run("IPv4 good",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: newEcho(requestID, requestSeq)},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    NotDropped,
		}.RunIPv4,
	)
	t.Run("IPv4 late reply to a previous ping",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: newEcho(requestID, previousSeq)},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 reply to another program",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: newEcho(otherID, requestSeq)},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 ID replaced by the OS",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: newEcho(otherID, requestSeq)},
			ExpectMatch: true,
			Expected:    NotDropped,
		}.RunIPv4,
	)
	t.Run("IPv4 our own request",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeEcho, Body: newEcho(requestID, requestSeq)},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv4.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv4(requestID, requestSeq)},
			},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    DestinationUnreachable,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable for a previous ping",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv4.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv4(requestID, previousSeq)},
			},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable for another program",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv4.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv4(otherID, requestSeq)},
			},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable without a packet",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{}},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable with a truncated packet",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv4.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv4(requestID, requestSeq)[:24]},
			},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 time exceeded",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv4.ICMPTypeTimeExceeded,
				Body: &icmp.TimeExceeded{Data: originalDatagramIPv4(requestID, requestSeq)},
			},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    TimeExceeded,
		}.RunIPv4,
	)
	t.Run("IPv4 rejected as invalid",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv4.ICMPTypeParameterProblem,
				Body: &icmp.ParamProb{Data: originalDatagramIPv4(requestID, requestSeq)},
			},
			RawSocket:     true,
			ExpectMatch:   true,
			ExpectedError: "rejected as invalid",
		}.RunIPv4,
	)
	t.Run("IPv4 unrelated message",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeRedirect, Body: &icmp.RawBody{Data: make([]byte, 32)}},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv6 good",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: newEcho(requestID, requestSeq)},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    NotDropped,
		}.RunIPv6,
	)
	t.Run("IPv6 late reply to a previous ping",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: newEcho(requestID, previousSeq)},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 reply to another program",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: newEcho(otherID, requestSeq)},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 ID replaced by the OS",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: newEcho(otherID, requestSeq)},
			ExpectMatch: true,
			Expected:    NotDropped,
		}.RunIPv6,
	)
	t.Run("IPv6 our own request",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeEchoRequest, Body: newEcho(requestID, requestSeq)},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv6(requestID, requestSeq)},
			},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    DestinationUnreachable,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable for a previous ping",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv6(requestID, previousSeq)},
			},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable for another program",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv6(otherID, requestSeq)},
			},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable without a packet",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{}},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable with a truncated packet",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypeDestinationUnreachable,
				Body: &icmp.DstUnreach{Data: originalDatagramIPv6(requestID, requestSeq)[:24]},
			},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 time exceeded",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypeTimeExceeded,
				Body: &icmp.TimeExceeded{Data: originalDatagramIPv6(requestID, requestSeq)},
			},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    TimeExceeded,
		}.RunIPv6,
	)
	t.Run("IPv6 rejected as invalid",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypeParameterProblem,
				Body: &icmp.ParamProb{Data: originalDatagramIPv6(requestID, requestSeq)},
			},
			RawSocket:     true,
			ExpectMatch:   true,
			ExpectedError: "rejected as invalid",
		}.RunIPv6,
	)
	t.Run("IPv6 too big",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypePacketTooBig,
				Body: &icmp.PacketTooBig{MTU: 1280, Data: originalDatagramIPv6(requestID, requestSeq)},
			},
			RawSocket:     true,
			ExpectMatch:   true,
			ExpectedError: "too big",
		}.RunIPv6,
	)
	t.Run("IPv6 unrelated message",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeRedirect, Body: &icmp.RawBody{Data: make([]byte, 32)}},
			RawSocket: true,
		}.RunIPv6,
	)
}

type CheckReplyTest struct {
	Reply         icmp.Message
	ExpectedError string
	Expected      Dropped
	RawSocket     bool
	ExpectMatch   bool
}

func (test CheckReplyTest) RunIPv4(t *testing.T) {
	t.Parallel()
	test.run(t, ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply)
}

func (test CheckReplyTest) RunIPv6(t *testing.T) {
	t.Parallel()
	test.run(t, ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply)
}

func (test CheckReplyTest) run(t *testing.T, echoType, echoReply icmp.Type) {
	t.Helper()
	// Round trip the reply so that we test the body types which the parser really gives us.
	raw, err := test.Reply.Marshal(nil)
	assert.NilError(t, err)
	received, err := icmp.ParseMessage(echoReply.Protocol(), raw)
	assert.NilError(t, err)

	matched, reason, err := checkReply(received, echoRequest{
		echoType:  echoType,
		echoReply: echoReply,
		id:        requestID,
		seq:       requestSeq,
		rawSocket: test.RawSocket,
	})
	assert.Equal(t, test.ExpectMatch, matched)
	if test.ExpectedError != "" {
		assert.ErrorContains(t, err, test.ExpectedError)
		return
	}
	assert.NilError(t, err)
	if matched {
		assert.Equal(t, test.Expected, reason)
	}
}

// originalDatagramIPv4 is the copy of our echo request found inside ICMP errors: the IP header then the echo.
func originalDatagramIPv4(id, seq uint16) []byte {
	echo := marshalEcho(ipv4.ICMPTypeEcho, id, seq)
	header := ipv4.Header{
		Version:  ipv4.Version,
		Len:      ipv4.HeaderLen,
		TotalLen: ipv4.HeaderLen + len(echo),
		Protocol: ipv4.ICMPTypeEcho.Protocol(),
		Dst:      net.IPv4(127, 0, 0, 1), // Marshal requires a destination
	}
	return append(check.Must(header.Marshal()), echo...)
}

// originalDatagramIPv6 is the same as [originalDatagramIPv4] but for IPv6.
func originalDatagramIPv6(id, seq uint16) []byte {
	// Unlike IPv4, [ipv6.Header] has no Marshal, so set the only fields we need by hand.
	const (
		versionOffset    = 0
		versionShift     = 4 // the version is the top 4 bits of its byte
		nextHeaderOffset = 6
		protocolICMPv6   = 58
	)
	echo := marshalEcho(ipv6.ICMPTypeEchoRequest, id, seq)
	packet := make([]byte, ipv6.HeaderLen+len(echo))
	packet[versionOffset] = ipv6.Version << versionShift
	packet[nextHeaderOffset] = protocolICMPv6
	copy(packet[ipv6.HeaderLen:], echo)
	return packet
}

func marshalEcho(echoType icmp.Type, id, seq uint16) []byte {
	message := icmp.Message{Type: echoType, Body: newEcho(id, seq)}
	return check.Must(message.Marshal(nil))
}

func newEcho(id, seq uint16) *icmp.Echo {
	return &icmp.Echo{ID: int(id), Seq: int(seq)}
}
