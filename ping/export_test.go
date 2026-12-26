// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import "golang.org/x/net/icmp"

var InternalErr = internalErr

// CheckReply is [checkReply] for the given request fields.
func CheckReply(
	received *icmp.Message, echoType, echoReply icmp.Type, id, seq uint16, rawSocket bool,
) (bool, Dropped, error) {
	return checkReply(received, echoRequest{
		echoType: echoType, echoReply: echoReply, id: id, seq: seq, rawSocket: rawSocket,
	})
}

var NewRate = newRate
var ChangeRate = (*rate).change
var AddRateTo = (*rate).addTo
