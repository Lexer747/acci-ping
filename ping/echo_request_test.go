// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping_test

import (
	"testing"

	"github.com/Lexer747/acci-ping/ping"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
	"gotest.tools/v3/assert"
)

// All of these tests are for a request with an ID of 5 and a sequence number of 7.
func TestCheckReply(t *testing.T) {
	t.Parallel()
	t.Run("IPv4 good",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 5, Seq: 7}},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    ping.NotDropped,
		}.RunIPv4,
	)
	t.Run("IPv4 late reply to a previous ping",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 5, Seq: 6}},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 reply to another program",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 9, Seq: 7}},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 ID replaced by the OS",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 9, Seq: 7}},
			ExpectMatch: true,
			Expected:    ping.NotDropped,
		}.RunIPv4,
	)
	t.Run("IPv4 our own request",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: 5, Seq: 7}},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv4.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{Data: originalDatagramIPv4(5, 7)}},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    ping.DestinationUnreachable,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable for a previous ping",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{Data: originalDatagramIPv4(5, 6)}},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 unreachable for another program",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv4.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{Data: originalDatagramIPv4(9, 7)}},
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
				Body: &icmp.DstUnreach{Data: originalDatagramIPv4(5, 7)[:24]},
			},
			RawSocket: true,
		}.RunIPv4,
	)
	t.Run("IPv4 time exceeded",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv4.ICMPTypeTimeExceeded, Body: &icmp.TimeExceeded{Data: originalDatagramIPv4(5, 7)}},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    ping.TimeExceeded,
		}.RunIPv4,
	)
	t.Run("IPv4 rejected as invalid",
		CheckReplyTest{
			Reply:         icmp.Message{Type: ipv4.ICMPTypeParameterProblem, Body: &icmp.ParamProb{Data: originalDatagramIPv4(5, 7)}},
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
			Reply:       icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 5, Seq: 7}},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    ping.NotDropped,
		}.RunIPv6,
	)
	t.Run("IPv6 late reply to a previous ping",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 5, Seq: 6}},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 reply to another program",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 9, Seq: 7}},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 ID replaced by the OS",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: &icmp.Echo{ID: 9, Seq: 7}},
			ExpectMatch: true,
			Expected:    ping.NotDropped,
		}.RunIPv6,
	)
	t.Run("IPv6 our own request",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeEchoRequest, Body: &icmp.Echo{ID: 5, Seq: 7}},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv6.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{Data: originalDatagramIPv6(5, 7)}},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    ping.DestinationUnreachable,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable for a previous ping",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{Data: originalDatagramIPv6(5, 6)}},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 unreachable for another program",
		CheckReplyTest{
			Reply:     icmp.Message{Type: ipv6.ICMPTypeDestinationUnreachable, Body: &icmp.DstUnreach{Data: originalDatagramIPv6(9, 7)}},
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
				Body: &icmp.DstUnreach{Data: originalDatagramIPv6(5, 7)[:24]},
			},
			RawSocket: true,
		}.RunIPv6,
	)
	t.Run("IPv6 time exceeded",
		CheckReplyTest{
			Reply:       icmp.Message{Type: ipv6.ICMPTypeTimeExceeded, Body: &icmp.TimeExceeded{Data: originalDatagramIPv6(5, 7)}},
			RawSocket:   true,
			ExpectMatch: true,
			Expected:    ping.TimeExceeded,
		}.RunIPv6,
	)
	t.Run("IPv6 rejected as invalid",
		CheckReplyTest{
			Reply:         icmp.Message{Type: ipv6.ICMPTypeParameterProblem, Body: &icmp.ParamProb{Data: originalDatagramIPv6(5, 7)}},
			RawSocket:     true,
			ExpectMatch:   true,
			ExpectedError: "rejected as invalid",
		}.RunIPv6,
	)
	t.Run("IPv6 too big",
		CheckReplyTest{
			Reply: icmp.Message{
				Type: ipv6.ICMPTypePacketTooBig,
				Body: &icmp.PacketTooBig{MTU: 1280, Data: originalDatagramIPv6(5, 7)},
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
	Expected      ping.Dropped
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

	matched, reason, err := ping.CheckReply(received, echoType, echoReply, 5, 7, test.RawSocket)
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

// originalDatagramIPv4 is the copy of our echo request found inside ICMP errors: the IP header then the echo header.
func originalDatagramIPv4(id, seq byte) []byte {
	packet := make([]byte, 28)
	packet[0] = 0x45 // version 4, 5 words long
	packet[9] = 1    // ICMP
	copy(packet[20:], []byte{8, 0, 0, 0, 0, id, 0, seq})
	return packet
}

// originalDatagramIPv6 is the same as [originalDatagramIPv4] but for IPv6.
func originalDatagramIPv6(id, seq byte) []byte {
	packet := make([]byte, 48)
	packet[0] = 0x60 // version 6
	packet[6] = 58   // ICMPv6
	copy(packet[40:], []byte{128, 0, 0, 0, 0, id, 0, seq})
	return packet
}
