// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package graphdata

import (
	"fmt"
	"sync"
	"time"

	"github.com/Lexer747/acci-ping/graph/data"
	"github.com/Lexer747/acci-ping/ping"
	"github.com/Lexer747/acci-ping/utils/syncutils"
)

// NOTE: GraphData does not have a [data.FromCompact] implementation because it is meant to be less strict layer on-top
// the [data] package, which contains types and values which are only useful in drawing a graph but are not meaningful
// to actual data captured by a series of pings.

// We expose public locks because we provide a handful of APIs which are meant to be used while the lock is already
// held. In particular the drawing code is expected to do many large reads and unlock early while it paints this result.

type GraphData struct {
	data      *data.Data
	m         *sync.Mutex
	spans     []*SpanInfo
	spanIndex int
}

func NewGraphData(d *data.Data) *GraphData {
	g := &GraphData{
		data:  d,
		spans: []*SpanInfo{NewSpanInfo()},
		m:     &sync.Mutex{},
	}
	for i := range d.TotalCount {
		g.addPointToSpans(d.Get(i), i)
	}
	return g
}

func (gd *GraphData) AddPoint(p ping.PingResults) {
	gd.m.Lock()
	defer gd.m.Unlock()
	gd.data.AddPoint(p)
	gd.addPointToSpans(p.Data, gd.data.TotalCount-1)
}

func (gd *GraphData) TotalCount() int64 {
	gd.m.Lock()
	defer gd.m.Unlock()
	return gd.data.TotalCount
}

func (gd *GraphData) String() string {
	gd.m.Lock()
	defer gd.m.Unlock()
	return gd.data.String()
}

func (gd *GraphData) Summary() string {
	gd.m.Lock()
	defer gd.m.Unlock()
	return gd.data.Summary()
}

// This a compile time proof that the lock was actually acquired from this package, it does not guarantee if
// multiple locks are used that the correct one is given and there are still workarounds if malice is desired,
// but this is more a nice hint for the callees of the lock free API to only lock once and pass the proof
// around.
type graphDataLock struct{}
type LockFree *syncutils.LockGuard[graphDataLock]

func (gd *GraphData) Lock() LockFree {
	gd.m.Lock()
	return syncutils.New[graphDataLock](gd.m)
}
func (gd *GraphData) Unlock(proof LockFree) {
	gd.m.Unlock()
}

func (gd *GraphData) LockFreeTotalCount(proof LockFree) int64    { return gd.data.TotalCount }
func (gd *GraphData) LockFreeHeader(proof LockFree) *data.Header { return gd.data.Header }
func (gd *GraphData) LockFreeURL(proof LockFree) string          { return gd.data.URL }
func (gd *GraphData) LockFreeRuns(proof LockFree) *data.Runs     { return gd.data.Runs }
func (gd *GraphData) LockFreeRates(proof LockFree) data.Rates    { return gd.data.Rates }
func (gd *GraphData) LockFreeSpanInfos(proof LockFree) Spans     { return gd.spans }

func (gd *GraphData) LockFreeIter(proof LockFree, followLatestSpan bool) *Iter {
	offset := int64(0)
	total := gd.LockFreeTotalCount(proof)
	if followLatestSpan {
		spans := gd.LockFreeSpanInfos(proof)
		lastIndex := len(spans) - 1
		spansExceptLast := spans[:lastIndex]
		offset = int64(spansExceptLast.Count())
		lastSpan := spans[lastIndex]
		total = int64(lastSpan.Count)
	}
	return &Iter{
		Total:  total,
		d:      gd.data,
		spans:  gd.LockFreeSpanInfos(proof),
		offset: offset,
	}
}

type Iter struct {
	d      *data.Data
	spans  Spans
	Total  int64
	offset int64
}

func (i *Iter) Get(index int64) ping.PingDataPoint {
	return i.d.Get(index + i.offset)
}

func (i *Iter) IsLast(index int64) bool {
	return i.d.IsLast(index)
}

func (gd *GraphData) addPointToSpans(p ping.PingDataPoint, index int64) {
	current := gd.spans[gd.spanIndex]
	var differentSpan bool
	if rate, ok := gd.data.Rates.At(index); ok {
		differentSpan = current.addPointWithRate(p, index, rate)
	} else {
		differentSpan = current.AddPoint(p, index)
	}
	if differentSpan {
		gd.spans = append(gd.spans, NewSpanInfo())
		gd.spanIndex++
		gd.spans[gd.spanIndex].addFirstPoint(p, index)
	}
}

type SpanInfo struct {
	// SpanStats is the data about gaps between ping's, not the ping durations themselves.
	SpanStats *data.Stats
	// PingStats is the data about the actual ping's themselves contained within this span
	PingStats  *data.Stats
	TimeSpan   *data.TimeSpan
	LastPoint  ping.PingDataPoint
	Count      int
	start, end int64
}

func NewSpanInfo() *SpanInfo {
	return &SpanInfo{
		SpanStats: &data.Stats{},
		PingStats: &data.Stats{},
		TimeSpan:  &data.TimeSpan{},
		LastPoint: ping.PingDataPoint{},
	}
}

// AddPoint adds a point for which the ping rate is unknown, returning true if the point belongs in a new
// span.
func (si *SpanInfo) AddPoint(p ping.PingDataPoint, index int64) bool {
	const debug = false
	switch si.Count {
	case 0:
		si.addFirstPoint(p, index)
		return false
	case 1:
		si.add(p, index)
		return false
	case 2:
		// When we have exactly two packets this is the third packet we are adding in which case we won't have
		// a variance yet only mean.
		gap := p.Timestamp.Sub(si.LastPoint.Timestamp)
		if float64(gap) > si.SpanStats.Mean*allowedMeanWhenTwoPoints {
			if debug {
				fmt.Printf(
					"Case 1 | %s -> %s, (%s) > Mean (%s)*%f\n",
					si.LastPoint.Timestamp.String(),
					p.Timestamp.String(),
					gap.String(),
					time.Duration(si.SpanStats.Mean).String(),
					allowedMeanWhenTwoPoints,
				)
			}
			return true
		}
		si.add(p, index)
		return false
	}
	// Problem statement:
	//
	// We want to determine if a given new point is essentially from a new sampling domain. The main use case
	// is that we capture some packets on day 1. Then capture some more packets on day 2. When something like
	// this happens we want to essentially plot two related graphs on a single axis.
	//
	// In general anytime we encounter some large gap between samples we want to split the graph by that gap
	// to maximizes the information we are displaying (especially given the small amount of space we are
	// typically working with). However one obvious consequence which should be accounted for is that dropped
	// packets already live in their own sampling domain. As the timeout will not be the same as the ping
	// ticker frequency. Furthermore it's a requirement that two different frequency samples can be appended
	// together should be treated equally, e.g. a capture running at 5 pings/minute on day 1 would still look
	// good on the same graph when day 2 is 100 pings/minute.
	//
	// Solution:
	//
	// We record the difference in timestamps into a [data.Stats] struct which will work out the statistical
	// nature of the current sampling, if we detect the next point is some outlier then we consider a new
	// span. Where outlier is a flexible definition to just mean whatever is the best heuristic for pretty
	// graphs.
	gap := p.Timestamp.Sub(si.LastPoint.Timestamp)
	std := allowedStandardDeviations
	if p.Dropped() {
		// At low ping rate this might be too high, given a reasonable 1 ping/minute, a 1s timeout is
		// completely reasonable in which case this should just stay as 3 stds away. Scale this somehow?
		std = allowedDroppedStandardDeviations
	}
	if float64(gap) > si.SpanStats.Mean+(si.SpanStats.StandardDeviation*std) && si.SpanStats.StandardDeviation != 0.0 {
		// This gap is officially too big, don't add this point.
		// TODO account for very early small stats with low confidence
		if debug {
			fmt.Printf(
				"Case 2 | %s -> %s, (%s) > %s+(%s*%f)\n",
				si.LastPoint.Timestamp.String(),
				p.Timestamp.String(),
				gap.String(),
				time.Duration(si.SpanStats.Mean).String(),
				time.Duration(si.SpanStats.StandardDeviation).String(),
				std,
			)
		}
		return true
	} else if float64(gap) > si.SpanStats.Mean*2.0 && si.SpanStats.StandardDeviation == 0.0 {
		if debug {
			fmt.Printf(
				"Case 3 | %s -> %s, (%s) > Zero %s+(%s*%f)\n",
				si.LastPoint.Timestamp.String(),
				p.Timestamp.String(),
				gap.String(),
				time.Duration(si.SpanStats.Mean).String(),
				time.Duration(si.SpanStats.StandardDeviation).String(),
				std,
			)
		}
		return true
	} else {
		// This gap is small enough add it to this span
		si.add(p, index)
		return false
	}
}

// addPointWithRate is [SpanInfo.AddPoint] for when we know what the gap between pings should've been, so
// there's no need to guess from the statistics. Returns true if the point belongs in a new span.
func (si *SpanInfo) addPointWithRate(p ping.PingDataPoint, index int64, rate data.RateChange) bool {
	if si.Count == 0 {
		si.addFirstPoint(p, index)
		return false
	}
	if rate.Event == ping.SessionStart && rate.Index == index {
		return true
	}
	// Even within a session we could stop pinging for a long time, e.g. the computer went to sleep. A ping
	// can't be late until it's had the time to be dropped, hence the timeout is the smallest gap we
	// consider.
	expected := max(rate.Period, ping.ReplyTimeout)
	if si.LastPoint.DropReason == ping.DNSFailure {
		expected = max(expected, slowDNSFailure)
	}
	if p.Timestamp.Sub(si.LastPoint.Timestamp) > allowedMissedPings*expected {
		return true
	}
	si.add(p, index)
	return false
}

const allowedMissedPings = 4

// DNS failure can be OS level timeout which is an independent variable compared to other timeouts and rates.
const slowDNSFailure = 15 * time.Second

const allowedStandardDeviations = 4.0
const allowedDroppedStandardDeviations = 9.0
const allowedMeanWhenTwoPoints = 7.0

func (si *SpanInfo) addFirstPoint(p ping.PingDataPoint, index int64) {
	si.TimeSpan = &data.TimeSpan{Begin: p.Timestamp, End: p.Timestamp}
	if p.Dropped() {
		si.PingStats.AddDroppedPacket()
	} else {
		si.PingStats.AddPoint(p.Duration)
	}
	si.Count++
	si.LastPoint = p
	si.start = index
	si.end = index
}

func (si *SpanInfo) add(p ping.PingDataPoint, index int64) {
	gap := p.Timestamp.Sub(si.LastPoint.Timestamp)
	si.SpanStats.AddPoint(gap)
	if p.Dropped() {
		si.PingStats.AddDroppedPacket()
	} else {
		si.PingStats.AddPoint(p.Duration)
	}
	si.TimeSpan.AddTimestamp(p.Timestamp)
	si.Count++
	si.LastPoint = p
	si.end = index
}

type Spans []*SpanInfo

func (s Spans) Count() int {
	count := 0
	for _, span := range s {
		count += span.Count
	}
	return count
}
