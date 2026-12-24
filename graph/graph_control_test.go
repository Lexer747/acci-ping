// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package graph_test

import (
	"context"
	"testing"
	"time"

	"github.com/Lexer747/acci-ping/draw"
	"github.com/Lexer747/acci-ping/graph"
	"github.com/Lexer747/acci-ping/terminal"
	"github.com/Lexer747/acci-ping/utils/th"
	"gotest.tools/v3/assert"
)

// TestControlsAreIndependent ensures changing one part of the presentation leaves the others untouched.
func TestControlsAreIndependent(t *testing.T) {
	t.Parallel()
	follow := graph.Control{FollowLatestSpan: graph.Change[bool]{DidChange: true, Value: true}}
	logScale := graph.Control{YAxisScale: graph.Change[graph.YAxisScale]{DidChange: true, Value: graph.Logarithmic}}
	t.Run("Follow then log", ControlTest{
		Controls: []graph.Control{follow, logScale},
		Expected: graph.Presentation{Following: true, YAxisScale: graph.Logarithmic},
	}.Run)
	t.Run("Log then follow", ControlTest{
		Controls: []graph.Control{logScale, follow},
		Expected: graph.Presentation{Following: true, YAxisScale: graph.Logarithmic},
	}.Run)
}

type ControlTest struct {
	Controls []graph.Control
	Expected graph.Presentation
}

func (ct ControlTest) Run(t *testing.T) {
	t.Parallel()
	controlPlane := make(chan graph.Control, len(ct.Controls))
	for _, c := range ct.Controls {
		controlPlane <- c
	}
	close(controlPlane)
	//nolint:staticcheck // SA1012 a nil context is explicitly supported, there's no incoming data
	g := graph.NewGraph(nil, graph.GraphConfiguration{ControlPlane: controlPlane})
	graph.HandleControl(g, t.Context())
	assert.Equal(t, g.Presentation(), ct.Expected)
}

// TestResizeSendsNewSize ensures the GUI is told about the size the terminal is now, not what it used to be.
func TestResizeSendsNewSize(t *testing.T) {
	t.Parallel()
	before := terminal.Size{Height: 10, Width: 40}
	after := terminal.Size{Height: 20, Width: 80}
	stdin, stdout, _, _, err := th.NewTestTerminal()
	assert.NilError(t, err)
	// The terminal caches [before] when created, every later query (made by the graph) observes the resize.
	size := before
	term, err := terminal.NewTestTerminal(stdin, stdout, func() terminal.Size { return size })
	assert.NilError(t, err)
	size = after

	ctx, cancel := context.WithCancelCause(t.Context())
	//nolint:staticcheck // SA1012 a nil context is explicitly supported, there's no incoming data
	g := graph.NewGraph(nil, graph.GraphConfiguration{
		Terminal:      term,
		DrawingBuffer: draw.NewPaintBuffer(),
	})
	run, _, sizes, err := g.Run(ctx, cancel, nil, nil)
	assert.NilError(t, err)
	result := make(chan error, 1)
	go func() { result <- run() }()

	select {
	case got := <-sizes:
		assert.Equal(t, got, after)
	case <-time.After(5 * time.Second):
		t.Fatal("no size update received")
	}
	stdin.WriteCtrlC(t)
	assert.ErrorIs(t, <-result, terminal.UserCancelled)
}
