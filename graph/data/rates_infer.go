// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package data

import (
	"slices"
	"time"

	"github.com/Lexer747/acci-ping/ping"
)

// inferRates guesses the rates for data which was recorded before they were stored. All we have are the gaps
// between pings, so a rate is only believed once a few gaps in a row agree with each other. This means that
// the lone large gaps, from the program being restarted, are ignored.
//
// Returns no rates if there isn't enough data to make a guess.
func inferRates(d *Data) Rates {
	const requiredGaps = 3
	var ret Rates
	pending := make([]time.Duration, 0, requiredGaps)
	for i := int64(1); i < d.TotalCount; i++ {
		gap := inferPeriod(d.Get(i).Timestamp.Sub(d.Get(i - 1).Timestamp))
		if len(ret) > 0 && similarPeriod(gap, ret[len(ret)-1].Period) {
			pending = pending[:0]
			continue
		}
		if len(pending) > 0 && !similarPeriod(gap, pending[0]) {
			pending = pending[:0]
		}
		pending = append(pending, gap)
		if len(pending) < requiredGaps {
			continue
		}
		index := i - requiredGaps + 1
		if len(ret) == 0 {
			// There's nothing better to use for any pings before this.
			index = 0
		}
		slices.Sort(pending)
		median := pending[requiredGaps/2].Round(10 * time.Millisecond)
		ret = append(ret, RateChange{Index: index, Period: median, Event: ping.RateInferred})
		pending = pending[:0]
	}
	return ret
}

// inferPeriod treats anything around or below the timeout as having no limit. Without a limit the gaps are
// just how long each reply took, or the timeout when it was dropped, neither of which is a rate.
func inferPeriod(gap time.Duration) time.Duration {
	const noLimit = ping.ReplyTimeout + 50*time.Millisecond
	if gap < noLimit {
		return 0
	}
	return gap
}

// similarPeriod is true when a is within 10% of b, which is enough to absorb the jitter between pings. A
// single 250ms [ping.Speed] step is missed once the period reaches 2.5s, but an error that small won't change
// where the spans are. No limit (0) is only similar to itself.
func similarPeriod(a, b time.Duration) bool {
	return (a - b).Abs() <= b/10
}
