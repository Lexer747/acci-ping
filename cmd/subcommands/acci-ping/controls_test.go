// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package acciping_test

import (
	"testing"

	acciping "github.com/Lexer747/acci-ping/cmd/subcommands/acci-ping"
	"github.com/Lexer747/acci-ping/graph"
	"github.com/Lexer747/acci-ping/gui"
	"github.com/Lexer747/acci-ping/terminal"
	"github.com/Lexer747/acci-ping/utils/bytes"
	"gotest.tools/v3/assert"
)

// TestControlRenderInvalidates ensures that labels which are already on screen are always cleared, otherwise
// a resize or a new label would leave remnants of the old ones.
func TestControlRenderInvalidates(t *testing.T) {
	t.Parallel()
	small, big := terminal.Size{Height: 10, Width: 40}, terminal.Size{Height: 20, Width: 80}
	buf := bytes.NewConcurrentBuf()
	c := acciping.ControlState{Following: true}

	assert.Equal(t, acciping.RenderControls(c, small, buf), gui.Paint, "nothing to clear")
	c.YAxisScale = graph.Logarithmic
	assert.Equal(t, acciping.RenderControls(c, small, buf), gui.Paint|gui.Invalidate, "new label")
	assert.Equal(t, acciping.RenderControls(c, big, buf), gui.Paint|gui.Invalidate, "resize")
}
