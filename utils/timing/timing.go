// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package timing

import (
	"log/slog"
	"time"
)

// Stages records how long each stage of a larger piece of work took, so that they can be logged together on
// one line. A nil [Stages] is valid and does nothing, for when only some of the work should be logged.
type Stages struct {
	start time.Time
	last  time.Time
	attrs []any
}

// Start begins timing the first stage.
func Start() *Stages {
	now := time.Now()
	return &Stages{start: now, last: now}
}

// Done marks the end of the named stage, the next stage starts immediately.
func (s *Stages) Done(stage string) {
	if s == nil {
		return
	}
	now := time.Now()
	s.attrs = append(s.attrs, slog.Duration(stage, now.Sub(s.last)))
	s.last = now
}

// Log writes the total and every stage to the log, followed by any extra [args] in the same format as
// [slog.Info].
func (s *Stages) Log(msg string, args ...any) {
	if s == nil {
		return
	}
	attrs := append([]any{slog.Duration("total", s.last.Sub(s.start))}, s.attrs...)
	slog.Info(msg, append(attrs, args...)...)
}
