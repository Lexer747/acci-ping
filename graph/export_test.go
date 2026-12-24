// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package graph

import (
	"strings"

	"github.com/Lexer747/acci-ping/graph/graphdata"
	"github.com/Lexer747/acci-ping/utils/check"
)

// This file contains various helper methods for unit tests but which are not safe public API methods.

// HandleControl runs the control loop, returning once the control channel is closed.
var HandleControl = (*Graph).handleControl

func (g *Graph) Data() *graphdata.GraphData { return g.data }
func (g *Graph) Presentation() Presentation { return g.presentation.Get() }

// XAxisSpans returns the x-axis layout of the last computed frame, letting tests assert layout invariants
// (e.g. the drawable area is fully used) without golden files.
func (g *Graph) XAxisSpans() []*XAxisSpanInfo { return g.lastFrame.xAxis.spans }

func (x *XAxisSpanInfo) StartX() int { return x.startX }
func (x *XAxisSpanInfo) EndX() int   { return x.endX }

func (g *Graph) ComputeFrame() string {
	var b strings.Builder
	p := g.presentation.Get()
	painter := g.computeFrame(computeFrameConfig{
		followLatestSpan: p.Following,
		drawSpinner:      false,
		yAxisScale:       p.YAxisScale,
	})
	err := painter(&b)
	check.NoErr(err, "While painting frame to string buffer")
	return b.String()
}
