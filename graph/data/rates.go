// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package data

import (
	"cmp"
	"slices"
	"time"

	"github.com/Lexer747/acci-ping/ping"
)

// RateChange records that from [RateChange.Index] onwards pings were sent every [RateChange.Period], until
// the next change.
type RateChange struct {
	// Index is the insert order index of the first ping at this rate.
	Index int64
	// Period is the target time between pings, 0 is as fast as possible.
	Period time.Duration
	Event  ping.RateEvent
}

// Rates are all the known changes, sorted by index. Any pings before the first change have an unknown rate.
type Rates []RateChange

// At returns the rate in effect for the given ping index, false if the rate isn't known.
func (r *Rates) At(index int64) (RateChange, bool) {
	i, found := slices.BinarySearchFunc(*r, index, RateChange.compareIndex)
	if found {
		return (*r)[i], true
	}
	if i == 0 {
		return RateChange{}, false
	}
	return (*r)[i-1], true
}

func (r *Rates) add(index int64, p ping.PingResults) {
	switch p.RateEvent {
	case ping.SessionStart, ping.SpeedChange, ping.RateInferred:
		*r = append(*r, RateChange{Index: index, Period: p.Period, Event: p.RateEvent})
	case ping.RateUnknown, ping.RateUnchanged:
	}
}

// setRate looks up the rate which the ping at [index] was sent at and sets it on [p]. If the rate isn't known
// then [p] is unchanged.
func (r *Rates) setRate(index int64, p *ping.PingResults) {
	rate, ok := r.At(index)
	if !ok {
		return
	}
	p.Period = rate.Period
	p.RateEvent = ping.RateUnchanged
	if rate.Index == index {
		p.RateEvent = rate.Event
	}
}

// compareIndex orders a change against a ping index.
func (c RateChange) compareIndex(index int64) int {
	return cmp.Compare(c.Index, index)
}
