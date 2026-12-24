// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package graph

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/Lexer747/acci-ping/graph/data"
	"github.com/Lexer747/acci-ping/graph/graphdata"
	"github.com/Lexer747/acci-ping/gui/themes"
	"github.com/Lexer747/acci-ping/ping"
	"github.com/Lexer747/acci-ping/terminal"
	"github.com/Lexer747/acci-ping/terminal/ansi"
	"github.com/Lexer747/acci-ping/terminal/typography"
	"github.com/Lexer747/acci-ping/utils/bytes"
	"github.com/Lexer747/acci-ping/utils/numeric"
)

type XAxisSpanInfo struct {
	spanStats *data.Stats
	pingStats *data.Stats
	timeSpan  *data.TimeSpan
	spans     []*graphdata.SpanInfo
	startX    int
	endX      int
	width     int
	count     int
}

func (x *XAxisSpanInfo) merge(span *graphdata.SpanInfo) {
	x.spans = append(x.spans, span)
	x.spanStats = x.spanStats.Merge(span.SpanStats)
	x.pingStats = x.pingStats.Merge(span.PingStats)
	x.timeSpan = x.timeSpan.Merge(span.TimeSpan)
	x.count += span.Count
}

type drawingXAxis struct {
	overallSpan *data.TimeSpan
	spans       []*XAxisSpanInfo
	size        int
}

type xAxisIter struct {
	*drawingXAxis

	spanIndex int
}

func (x drawingXAxis) NewIter() *xAxisIter {
	return &xAxisIter{
		drawingXAxis: &x,
		spanIndex:    0,
	}
}

func (x *xAxisIter) Get(p ping.PingDataPoint) *XAxisSpanInfo {
	currentSpan := x.spans[x.spanIndex]
	if currentSpan.timeSpan.Contains(p.Timestamp) {
		return currentSpan
	}
	x.spanIndex++
	return x.Get(p)
}

func xAxisStartup() {
	padding = themes.Primary(typography.Horizontal)
	origin = themes.TitleHighlight(typography.Bullet) + " "
}

var padding string
var origin string

func computeXAxis(
	toWriteTo, toWriteSpanBars *bytes.ConcurrentBuf,
	s terminal.Size,
	overall *data.TimeSpan,
	spans []*graphdata.SpanInfo,
	followLatestSpan bool,
	total int,
) drawingXAxis {
	space := s.Width - 6
	// First add the initial dot for A E S T H E T I C S
	fmt.Fprint(toWriteTo, ansi.CursorPosition(s.Height, 1)+origin+padding+padding+padding+padding)

	var xAxisSpans []*XAxisSpanInfo
	if followLatestSpan {
		singleSpans := spans[len(spans)-1:]
		// startX/endX drive plotting (full terminal), width drives label layout (drawable area only).
		xAxisSpans = []*XAxisSpanInfo{
			{
				spans:     singleSpans,
				spanStats: singleSpans[0].SpanStats,
				pingStats: singleSpans[0].PingStats,
				timeSpan:  singleSpans[0].TimeSpan,
				startX:    1,
				endX:      s.Width,
				width:     space,
			},
		}
		overall = singleSpans[0].TimeSpan
	} else {
		xAxisSpans = combineSpansPixelWise(spans, space, total)
		if space <= 1 {
			for _, span := range xAxisSpans {
				span.startX = 1
				span.endX = 1
			}
			return drawingXAxis{
				size:        s.Width,
				spans:       xAxisSpans,
				overallSpan: overall,
			}
		}
	}

	// Now we need to iterate every "span", where a span is some pre-determined gap in the pings which is
	// considered so large that we are reasonably confident that it was another recording session.
	//
	// In each iteration, we must determine the time in which the span lives and how much terminal space it
	// should take up. And then the actual values so that we actually plot against this axis accurately.
	cursorX := s.Width - space
	for _, span := range xAxisSpans {
		span.startX = min(s.Width, cursorX)
		cursorX += span.width
		span.endX = min(s.Width, cursorX)

		start, times := span.timeSpan.FormatDraw(span.width, 2)
		if len(times) < 1 {
			toCrop := max(min(span.width-2, len(start)-1), 0)
			cropped := start[:toCrop]
			fmt.Fprintf(toWriteTo, "%s", themes.Emphasis(cropped))
			writePadding(toWriteTo, span.width-len(cropped), padding)
		} else {
			fmt.Fprint(toWriteTo, themes.Primary("[ ")+themes.Emphasis(start)+themes.Primary(" ]"))
			toWriteTo.WriteString(padding + padding)
			xAxisDrawTimes(toWriteTo, times, span.width-(len(start)+6), padding)
		}
	}
	// Finally we add these vertical bars to indicate that the axis is not continuous and a new graph is
	// starting.
	if len(xAxisSpans) > 1 {
		addYAxisVerticalSpanIndicator(toWriteSpanBars, s, xAxisSpans)
	}
	return drawingXAxis{
		size:        s.Width,
		spans:       xAxisSpans,
		overallSpan: overall,
	}
}

// combineSpansPixelWise is a very crucial pre-processing step we need to do before drawing a frame, the data
// storage part [graphdata.GraphData] of the program will have made fairly sensible decisions about which
// parts of the data were actually recorded together. However this part of the program doesn't have the
// context about how much pixel real estate we can grant per recording session. Therefore we must do this
// every frame to determine which of this recording sessions must be merged for the sake of drawing. I.e. we
// have 5 recording sessions [*graphdata.SpanInfo], but the middle two are so short they would only take up 1
// pixel in the x-axis. This function has the agency to combine those middle spans when creating the
// [XAxisSpanInfo].
//
// Sessions are only combined when there isn't the room to draw them all, see [joinSmallSpans] for which ones.
func combineSpansPixelWise(spans []*graphdata.SpanInfo, startingWidth, total int) []*XAxisSpanInfo {
	// The narrowest width which still fits the day and month from the label, e.g. "02 Jan", and its padding.
	const smallestLabel = 8
	// TODO make this configurable - right now we just use a percentage of the start width or the smallest
	// label when the screen is small.
	minPixels := max(int(float64(startingWidth)*0.05), smallestLabel)
	total = max(total, 1)
	isSmall := func(count int) bool { return startingWidth*count/total < minPixels }

	// Only half the width can be used up by the minimums, so that there's plenty left to show which spans
	// have the most pings.
	joined := joinSmallSpans(spans, startingWidth/(2*minPixels), isSmall)
	retSpans := make([]*XAxisSpanInfo, 0, len(spans))
	for i, span := range spans {
		if joined[i] {
			retSpans[len(retSpans)-1].merge(span)
			continue
		}
		retSpans = append(retSpans, &XAxisSpanInfo{
			spans:     []*graphdata.SpanInfo{span},
			spanStats: span.SpanStats,
			pingStats: span.PingStats,
			timeSpan:  span.TimeSpan,
			count:     span.Count,
		})
	}

	// Every span gets the minimum, or an equal share when there's too many to fit, then whatever is left is
	// split according to how many pings are in each span.
	minPixels = min(minPixels, startingWidth/len(retSpans))
	spare := startingWidth - minPixels*len(retSpans)
	remaining := startingWidth
	for _, span := range retSpans {
		span.width = minPixels + spare*span.count/total
		remaining -= span.width
	}
	// Give the last span anything which was lost to rounding.
	retSpans[len(retSpans)-1].width += remaining
	return retSpans
}

// spanGroup is a run of neighbouring spans which [joinSmallSpans] has joined, [first] and [last] are the
// inclusive indices of the run and [count] is how many pings are in all of it.
//
// Groups are stored in a slice at both their first and last index, which are the only places they should be
// read from. Any entries in between are stale.
type spanGroup struct {
	first, last int
	count       int
}

// joinSmallSpans picks which neighbouring spans to combine so that there's at most [limit] left. The returned
// slice is true for every span which should be combined with the one before it.
//
// Only small spans are joined, and only until they're no longer small. A small span is never joined to a
// large one because the time between them could be huge, which would squash all of the large span into the
// edge of its own axis. This means there may still be more than [limit] left.
func joinSmallSpans(spans []*graphdata.SpanInfo, limit int, isSmall func(count int) bool) []bool {
	// no spans joined by default
	joined := make([]bool, len(spans))
	remaining := len(spans)
	if remaining <= limit {
		return joined
	}
	groups := make([]spanGroup, len(spans))
	candidates := make([]int, 0, len(spans))
	// build the candidates, every span which is small enough and has a small neighbour.
	for i, span := range spans {
		groups[i] = spanGroup{first: i, last: i, count: span.Count}
		if i > 0 && isSmall(spans[i-1].Count) && isSmall(span.Count) {
			candidates = append(candidates, i)
		}
	}

	// Join the candidate spans which are closest in time first. One pass is enough because joining spans
	// never changes the gaps between the others, and a group which isn't small will never become small again.
	gapBefore := func(i int) time.Duration {
		return spans[i].TimeSpan.Begin.Sub(spans[i-1].TimeSpan.End)
	}
	// Joining two spans leaves the time between them as empty space on their shared axis, and we stop once
	// enough are joined. So the smallest gaps must go first to waste the least space. Without the sort we'd
	// join whichever spans are the oldest, even if they were days apart.
	slices.SortStableFunc(candidates, func(a, b int) int { return cmp.Compare(gapBefore(a), gapBefore(b)) })
	for _, i := range candidates {
		if remaining <= limit {
			break
		}
		left, right := groups[i-1], groups[i]
		if !isSmall(left.count) || !isSmall(right.count) {
			continue
		}
		both := spanGroup{first: left.first, last: right.last, count: left.count + right.count}
		groups[both.first] = both
		groups[both.last] = both
		joined[i] = true
		remaining--
	}
	return joined
}

func xAxisDrawTimes(b *bytes.ConcurrentBuf, times []string, budget int, padding string) {
	labelCols, kept := computeKeep(times, budget)
	// Drop trailing labels that don't fit: overflowing [budget] would misalign every span to our right (#18).
	times = times[:kept]
	if len(times) == 0 {
		writePadding(b, max(budget, 0), padding)
		return
	}
	gaps := budget - labelCols
	per := gaps / len(times)
	extra := gaps % len(times)
	written := 0
	var g int
	for i, point := range times {
		b.WriteString(themes.Highlight(point))
		written += len(point)
		// set the padding to be per gap adding extra space to fill the int division
		g = per
		if i < extra {
			g++
		}
		writePadding(b, g, padding)
		written += g
	}
	// ensure that we always fill all the space, extra padding the last label
	if written < budget {
		writePadding(b, budget-written, padding)
	}
}

// computeKeep determines how many entries of the [times] slice can fit into [budget]. Returning the length of
// label and the indices which fit.
func computeKeep(times []string, budget int) (stringSizes int, kept int) {
	for _, point := range times {
		if stringSizes+len(point) > budget {
			break
		}
		stringSizes += len(point)
		kept++
	}
	return stringSizes, kept
}

func writePadding(b *bytes.ConcurrentBuf, n int, padding string) {
	for range n {
		b.WriteString(padding)
	}
}

func getX(t time.Time, span *XAxisSpanInfo, y drawingYAxis, s terminal.Size) int {
	newMin := min(max(1, s.Width-1), span.endX)
	newMax := max(y.labelSize, span.startX)
	timestamp := span.timeSpan.End.Sub(t)
	if span.pingStats.GoodCount+span.spanStats.PacketsDropped <= 1 || span.timeSpan.Duration == 0 {
		// Edge case, when we have exactly one datum (or multiple points sharing an identical timestamp, so
		// the span duration is zero) but the overall graph has more than one datum so we didn't short-circuit
		// and need to draw this point in an arbitrary point between the spans start and end.
		return int(numeric.NormalizeToRange(0.5, 0, 1, float64(newMin), float64(newMax)))
	}
	// These are inverted deliberately since the drawing reference is symmetric in the x
	computed := int(numeric.NormalizeToRange(
		float64(timestamp),
		0,
		float64(span.timeSpan.Duration),
		float64(newMin),
		float64(newMax),
	))
	return computed
}
