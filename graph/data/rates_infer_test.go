// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package data_test

import (
	"testing"
	"time"

	"github.com/Lexer747/acci-ping/graph/data"
	"github.com/Lexer747/acci-ping/ping"
	"gotest.tools/v3/assert"
)

func TestInferRates(t *testing.T) {
	t.Parallel()
	t.Run("Steady",
		InferRatesTest{
			Gaps:     []Gaps{{Count: 60, Gap: time.Second}},
			Expected: data.Rates{{Index: 0, Period: time.Second, Event: ping.RateInferred}},
		}.Run,
	)
	t.Run("Speed change",
		InferRatesTest{
			Gaps: []Gaps{
				{Count: 60, Gap: 1000 * time.Millisecond},
				{Count: 60, Gap: 1250 * time.Millisecond},
				{Count: 60, Gap: 750 * time.Millisecond},
			},
			Expected: data.Rates{
				{Index: 0, Period: 1000 * time.Millisecond, Event: ping.RateInferred},
				{Index: 61, Period: 1250 * time.Millisecond, Event: ping.RateInferred},
				{Index: 121, Period: 750 * time.Millisecond, Event: ping.RateInferred},
			},
		}.Run,
	)
	t.Run("Restarted twice in a row",
		InferRatesTest{
			Gaps: []Gaps{
				{Count: 60, Gap: time.Second},
				{Count: 2, Gap: time.Hour},
				{Count: 60, Gap: time.Second},
			},
			Expected: data.Rates{{Index: 0, Period: time.Second, Event: ping.RateInferred}},
		}.Run,
	)
	t.Run("Starts with a gap",
		InferRatesTest{
			Gaps:     []Gaps{{Count: 1, Gap: time.Hour}, {Count: 60, Gap: time.Second}},
			Expected: data.Rates{{Index: 0, Period: time.Second, Event: ping.RateInferred}},
		}.Run,
	)
	t.Run("No limit with timeouts",
		InferRatesTest{
			Gaps: []Gaps{
				{Count: 60, Gap: 10 * time.Millisecond},
				{Count: 10, Gap: ping.ReplyTimeout},
				{Count: 60, Gap: 30 * time.Millisecond},
			},
			Expected: data.Rates{{Index: 0, Period: 0, Event: ping.RateInferred}},
		}.Run,
	)
	t.Run("Not enough data",
		InferRatesTest{
			Gaps:     []Gaps{{Count: 2, Gap: time.Second}},
			Expected: nil,
		}.Run,
	)
}

// Gaps is many of the same gap between pings.
type Gaps struct {
	Count int
	Gap   time.Duration
}

type InferRatesTest struct {
	Gaps     []Gaps
	Expected data.Rates
}

func (test InferRatesTest) Run(t *testing.T) {
	t.Parallel()
	d := data.NewData("www.google.com")
	timestamp := time.UnixMilli(0)
	add := func() {
		d.AddPoint(ping.PingResults{Data: ping.PingDataPoint{Timestamp: timestamp, Duration: time.Millisecond}})
	}
	add()
	for _, gaps := range test.Gaps {
		for range gaps.Count {
			timestamp = timestamp.Add(gaps.Gap)
			add()
		}
	}
	assert.DeepEqual(t, test.Expected, data.InferRates(d))
}
