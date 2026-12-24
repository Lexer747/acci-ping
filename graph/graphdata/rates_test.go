// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package graphdata_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Lexer747/acci-ping/graph/data"
	"github.com/Lexer747/acci-ping/graph/graphdata"
	"github.com/Lexer747/acci-ping/ping"
	"github.com/Lexer747/acci-ping/utils/sliceutils"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

func TestRates_SpeedChange(t *testing.T) {
	t.Parallel()
	t.Run("Steady",
		RateTest{
			Seed: 1,
			Segments: []RateSegment{
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
			},
			ExpectedSpanCounts: []int{60},
		}.Run,
	)
	t.Run("Slower",
		RateTest{
			Seed: 2,
			Segments: []RateSegment{
				{Count: 60, Period: 1000 * time.Millisecond, Event: ping.SessionStart},
				{Count: 60, Period: 1250 * time.Millisecond, Event: ping.SpeedChange},
				{Count: 60, Period: 1500 * time.Millisecond, Event: ping.SpeedChange},
			},
			ExpectedSpanCounts: []int{180},
		}.Run,
	)
	t.Run("Faster then slower",
		RateTest{
			Seed: 3,
			Segments: []RateSegment{
				{Count: 60, Period: 1000 * time.Millisecond, Event: ping.SessionStart},
				{Count: 60, Period: 750 * time.Millisecond, Event: ping.SpeedChange},
				{Count: 60, Period: 500 * time.Millisecond, Event: ping.SpeedChange},
				{Count: 60, Period: 750 * time.Millisecond, Event: ping.SpeedChange},
				{Count: 60, Period: 1000 * time.Millisecond, Event: ping.SpeedChange},
			},
			ExpectedSpanCounts: []int{300},
		}.Run,
	)
	t.Run("No limit then very slow",
		RateTest{
			Seed: 4,
			Segments: []RateSegment{
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
				{Count: 500, Period: 0, Gap: 10 * time.Millisecond, Event: ping.SpeedChange},
				{Count: 60, Period: 10 * time.Second, Event: ping.SpeedChange},
			},
			ExpectedSpanCounts: []int{620},
		}.Run,
	)
}

func TestRates_Gaps(t *testing.T) {
	t.Parallel()
	t.Run("Timeout with no limit",
		RateTest{
			Seed: 5,
			Segments: []RateSegment{
				{Count: 100, Period: 0, Gap: 10 * time.Millisecond, Event: ping.SessionStart},
				{Count: 100, Period: 0, Gap: 10 * time.Millisecond, Delay: ping.ReplyTimeout, Event: ping.RateUnchanged},
			},
			ExpectedSpanCounts: []int{200},
		}.Run,
	)
	t.Run("Computer went to sleep",
		RateTest{
			Seed: 6,
			Segments: []RateSegment{
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
				{Count: 60, Period: time.Second, Delay: time.Hour, Event: ping.RateUnchanged},
			},
			ExpectedSpanCounts: []int{60, 60},
		}.Run,
	)
	t.Run("Computer went to sleep after a single ping",
		RateTest{
			Seed: 7,
			Segments: []RateSegment{
				{Count: 1, Period: time.Second, Event: ping.SessionStart},
				{Count: 60, Period: time.Second, Delay: time.Hour, Event: ping.RateUnchanged},
			},
			ExpectedSpanCounts: []int{1, 60},
		}.Run,
	)
}

func TestRates_Sessions(t *testing.T) {
	t.Parallel()
	t.Run("Quick restart",
		RateTest{
			Seed: 8,
			Segments: []RateSegment{
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
			},
			ExpectedSpanCounts: []int{60, 60},
		}.Run,
	)
	t.Run("Continuing a file without rates",
		RateTest{
			// This seed matters, without a known rate we guess the spans from the statistics and some seeds
			// have enough jitter to be split.
			Seed: 9,
			Segments: []RateSegment{
				{Count: 60, Gap: time.Second, Event: ping.RateUnknown},
				{Count: 60, Period: 1000 * time.Millisecond, Event: ping.SessionStart},
				{Count: 60, Period: 1250 * time.Millisecond, Event: ping.SpeedChange},
			},
			ExpectedSpanCounts: []int{60, 120},
		}.Run,
	)
}

func TestRates_DNS(t *testing.T) {
	t.Parallel()
	t.Run("Slow DNS failures",
		RateTest{
			Seed: 10,
			Segments: []RateSegment{
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
				{Count: 1, Period: time.Second, Event: ping.RateUnchanged, DropReason: ping.DNSFailure},
				{Count: 3, Period: time.Second, Gap: 10 * time.Second, Event: ping.RateUnchanged, DropReason: ping.DNSFailure},
				{Count: 60, Period: time.Second, Delay: 14 * time.Second, Event: ping.RateUnchanged},
			},
			ExpectedSpanCounts: []int{124},
		}.Run,
	)
	t.Run("Computer went to sleep during a DNS failure",
		RateTest{
			Seed: 11,
			Segments: []RateSegment{
				{Count: 60, Period: time.Second, Event: ping.SessionStart},
				{Count: 1, Period: time.Second, Event: ping.RateUnchanged, DropReason: ping.DNSFailure},
				{Count: 60, Period: time.Second, Delay: time.Hour, Event: ping.RateUnchanged},
			},
			ExpectedSpanCounts: []int{61, 60},
		}.Run,
	)
}

// RateSegment is many pings which were all sent at the same rate.
type RateSegment struct {
	// Count is the number of pings in this segment.
	Count int
	// Period is the target time between each ping.
	Period time.Duration
	// Gap is the actual time between each ping, defaults to the [Period].
	Gap time.Duration
	// Delay is any extra time before the first ping.
	Delay time.Duration
	// Event is only for the first ping.
	Event ping.RateEvent
	// DropReason is for every ping in this segment.
	DropReason ping.Dropped
}

type RateTest struct {
	Segments           []RateSegment
	ExpectedSpanCounts []int
	// Seed is for the jitter in the timestamps.
	Seed uint64
}

func (test RateTest) Run(t *testing.T) {
	t.Parallel()
	d := data.NewData("foo.bar")
	gd := graphdata.NewGraphData(d)
	for _, point := range test.points() {
		gd.AddPoint(point)
	}
	test.assertSpanCounts(t, gd, "added live")
	test.assertSpanCounts(t, graphdata.NewGraphData(d), "from existing data")
	test.assertSpanCounts(t, graphdata.NewGraphData(d.In(time.UTC)), "from copied data")
}

func (test RateTest) points() []ping.PingResults {
	// Fixed seed, used in testing only, not sec sensitive
	rng := rand.New(rand.NewPCG(test.Seed, test.Seed)) //nolint:gosec
	points := []ping.PingResults{}
	timestamp := origin
	for _, segment := range test.Segments {
		gap := segment.Gap
		if gap == 0 {
			gap = segment.Period
		}
		event := segment.Event
		timestamp = timestamp.Add(segment.Delay)
		for range segment.Count {
			timestamp = timestamp.Add(gap)
			// A real ticker is never perfect, without this there would be no variance in the gaps.
			jitter := time.Duration(rng.Float64() * float64(5*time.Millisecond))
			points = append(points, ping.PingResults{
				Data: ping.PingDataPoint{
					Timestamp:  timestamp.Add(jitter),
					Duration:   time.Millisecond,
					DropReason: segment.DropReason,
				},
				Period:    segment.Period,
				RateEvent: event,
			})
			if event != ping.RateUnknown {
				event = ping.RateUnchanged
			}
		}
	}
	return points
}

func (test RateTest) assertSpanCounts(t *testing.T, gd *graphdata.GraphData, msg string) {
	t.Helper()
	lf := gd.Lock()
	defer gd.Unlock(lf)
	spans := gd.LockFreeSpanInfos(lf)
	actual := sliceutils.Map(spans, func(si *graphdata.SpanInfo) int { return si.Count })
	assert.Check(t, is.DeepEqual(test.ExpectedSpanCounts, actual), msg)
	assertEveryPointHasSpan(t, gd, lf, spans)
}
