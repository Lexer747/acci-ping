// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package crash_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Lexer747/acci-ping/utils/crash"
	"gotest.tools/v3/assert"
)

const childEnv = "ACCI_PING_CRASH_TEST_CHILD"

// TestGo has to run the panic in another process, since the whole point is that the panic is still fatal.
func TestGo(t *testing.T) {
	t.Parallel()
	if os.Getenv(childEnv) != "" {
		crashingChild()
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestGo$") //nolint:gosec
	cmd.Env = append(os.Environ(), childEnv+"=1")
	raw, err := cmd.CombinedOutput()
	output := string(raw)
	assert.ErrorContains(t, err, "exit status 2", output)

	first := strings.Index(output, "teardown newest")
	second := strings.Index(output, "teardown oldest")
	trace := strings.Index(output, "panic: original")
	assert.Assert(t, first != -1 && first < second && second < trace, output)
	assert.Assert(t, !strings.Contains(output, "teardown unsubscribed"), output)
	assert.Assert(t, strings.Contains(output, "crash_test.causeOfPanic"), "stacktrace should have the cause: %s", output)
}

func crashingChild() {
	crash.OnPanic(func() { fmt.Fprintln(os.Stderr, "teardown oldest") })
	unsubscribe := crash.OnPanic(func() { fmt.Fprintln(os.Stderr, "teardown unsubscribed") })
	crash.OnPanic(func() { panic("teardown is broken") })
	var self func()
	self = crash.OnPanic(func() {
		self() // shouldn't deadlock
		fmt.Fprintln(os.Stderr, "teardown newest")
	})
	unsubscribe()
	unsubscribe()
	crash.Go(causeOfPanic)
	select {}
}

//go:noinline
func causeOfPanic() {
	panic("original")
}
