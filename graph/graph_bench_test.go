// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package graph_test

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/Lexer747/acci-ping/graph"
	graphTh "github.com/Lexer747/acci-ping/graph/th"
	"github.com/Lexer747/acci-ping/terminal"
)

// BenchmarkFrame measures drawing an entire frame from scratch, which happens on start up and again for every
// new ping. Run it with:
//
//	go test -run '^$' -bench Frame -benchmem ./graph
func BenchmarkFrame(b *testing.B) {
	// Every iteration looks like the first frame, which would be logged.
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	b.Cleanup(func() { slog.SetDefault(previous) })

	b.Run("Smoke", FrameBenchmark{
		FileName: "smoke",
		Size:     fullscreen,
	}.Run)
	b.Run("Huge over days", FrameBenchmark{
		FileName: hugeOverDays,
		Size:     fullscreen,
	}.Run)
	b.Run("100k", FrameBenchmark{
		FileName: "100k",
		Size:     fullscreen,
	}.Run)
}

type FrameBenchmark struct {
	FileName string
	Size     terminal.Size
}

func (fb FrameBenchmark) Run(b *testing.B) {
	d := graphTh.GetFromFile(b, fmt.Sprintf("%s/%s.pings", inputPath, fb.FileName))
	g := newTestGraph(b, fb.Size, d, graph.Linear, false)
	b.ReportAllocs()
	for b.Loop() {
		// Without this only the first iteration would draw anything, since the data never changes.
		g.ClearForPerfTest()
		g.ComputeFrame()
	}
}
