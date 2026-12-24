// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import (
	"log/slog"
	"time"
)

// ReplyTimeout is how long we wait for a reply before a packet sent on a channel is considered dropped.
const ReplyTimeout = 500 * time.Millisecond

// RateEvent describes what happened to the ping rate just before a given [PingResults] was sent.
type RateEvent byte

const (
	// RateUnknown is the zero value, the [PingResults.Period] is meaningless.
	RateUnknown RateEvent = iota
	// RateUnchanged means this ping used the same period as the one before it.
	RateUnchanged
	// SessionStart means this is the very first ping of a channel.
	SessionStart
	// SpeedChange means this is the first ping after a [Speed] was received.
	SpeedChange
	// RateInferred means the period is a guess, based on when the pings were sent.
	RateInferred
)

// rate is how often we are currently pinging.
type rate struct {
	// period is the target time between pings, 0 is as fast as possible.
	period time.Duration
	// event is what the next ping should be recorded as.
	event RateEvent
}

func newRate(pingsPerMinute PingsPerMinute) *rate {
	return &rate{period: PingsPerMinuteToDuration(pingsPerMinute), event: SessionStart}
}

// change the rate, a new [rate.ticker] is required afterwards.
func (r *rate) change(speed Speed) {
	r.period = max(speed.Delta(r.period), 0)
	if r.event != SessionStart {
		r.event = SpeedChange
	}
	slog.Debug("Changed ping rate", "speed", speed, "period", r.period)
}

// ticker returns a new ticker for the current rate, nil means there is no limit.
func (r *rate) ticker() *time.Ticker {
	if r.period == 0 {
		return nil
	}
	return time.NewTicker(r.period)
}

// addTo sets the current rate on the result, the next result will be [RateUnchanged] unless the speed is
// changed again.
func (r *rate) addTo(result PingResults) PingResults {
	result.Period = r.period
	result.RateEvent = r.event
	r.event = RateUnchanged
	return result
}
