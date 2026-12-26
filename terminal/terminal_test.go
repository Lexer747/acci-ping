// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package terminal_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Lexer747/acci-ping/terminal"
	"github.com/Lexer747/acci-ping/terminal/ansi"
	"github.com/Lexer747/acci-ping/utils/th"
	"gotest.tools/v3/assert"
)

func TestTerminalWrite(t *testing.T) {
	t.Parallel()
	_, stdout, term, _, err := th.NewTestTerminal()
	assert.NilError(t, err)
	ctx, cancelFunc := context.WithCancelCause(t.Context())
	defer cancelFunc(nil)
	_, err = term.StartRaw(ctx, cancelFunc, nil, nil)
	assert.NilError(t, err)
	const hello = "Hello world"
	term.Print(hello)
	assert.Equal(t, ansi.EnterAlternateScreen+ansi.HideCursor+hello, stdout.ReadString(t))
}

// TestTerminalAlternateScreen ensures that ctrl-c alone doesn't leave the alternate screen (since something may
// still be drawing) and that only the first cleanup writes anything.
func TestTerminalAlternateScreen(t *testing.T) {
	t.Parallel()
	stdin, stdout, term, _, err := th.NewTestTerminal()
	assert.NilError(t, err)
	ctx, cancelFunc := context.WithCancelCause(t.Context())
	defer cancelFunc(nil)
	cleanup, err := term.StartRaw(ctx, cancelFunc, nil, nil)
	assert.NilError(t, err)
	assert.Equal(t, ansi.EnterAlternateScreen+ansi.HideCursor, stdout.ReadString(t))

	assert.NilError(t, term.ClearScreen(terminal.MoveHome))
	assert.Equal(t, ansi.Clear+ansi.Home, stdout.ReadString(t))

	stdin.WriteCtrlC(t)
	<-ctx.Done()
	assert.ErrorIs(t, context.Cause(ctx), terminal.UserCancelled)
	term.Print("still drawing")
	assert.Equal(t, "still drawing", stdout.ReadString(t))

	cleanup()
	cleanup()
	term.Print("summary")
	assert.Equal(t, ansi.ExitAlternateScreen+ansi.ShowCursor+"summary", stdout.ReadString(t))

	// Back on the main screen, clearing must preserve the history by scrolling.
	assert.NilError(t, term.ClearScreen(terminal.MoveHome))
	assert.Equal(t, ansi.EraseInDisplay(ansi.CursorToScreenEnd)+strings.Repeat("\n", 5)+ansi.Home, stdout.ReadString(t))
}

func TestTerminalReading(t *testing.T) {
	t.Parallel()
	stdin, _, term, _, err := th.NewTestTerminal()
	assert.NilError(t, err)
	timeout := testErr{}
	ctx, cancelFunc := context.WithTimeoutCause(t.Context(), time.Second, timeout)
	cancelWithCause := func(err error) { cancelFunc() }
	defer cancelWithCause(nil)
	_, err = term.StartRaw(ctx, cancelWithCause, nil, nil)
	assert.NilError(t, err)
	_, _ = stdin.Write([]byte("\x03")) // ctrl-c will cause the terminal to cancel

	// Wait till the ctrl-c or timeout cancel the context
	<-ctx.Done()
	// if this is equal to our timeout error then the ctrl-c listener didn't work
	assert.Assert(t, !errors.Is(timeout, context.Cause(ctx)))
}

func TestTerminalListener(t *testing.T) {
	t.Parallel()
	stdin, stdout, term, _, err := th.NewTestTerminal()
	assert.NilError(t, err)
	ctx, cancelFunc := context.WithCancelCause(t.Context())
	defer cancelFunc(nil)
	lastRune := ' '
	testListener := terminal.ConditionalListener{
		Applicable: func(r rune) bool {
			lastRune = r
			return true
		},
		Action: func(r rune) error {
			assert.Equal(t, lastRune, r)
			err := term.Print(string(r))
			assert.NilError(t, err)
			return nil
		},
	}
	_, err = term.StartRaw(ctx, cancelFunc, []terminal.ConditionalListener{testListener}, nil)
	assert.NilError(t, err)
	_ = stdout.ReadString(t)
	_, _ = stdin.Write([]byte("a"))
	a := stdout.ReadString(t)
	assert.Equal(t, "a", a)
	_, _ = stdin.Write([]byte("b"))
	b := stdout.ReadString(t)
	assert.Equal(t, "b", b)
	_, _ = stdin.Write([]byte("c"))
	c := stdout.ReadString(t)
	assert.Equal(t, "c", c)
}

type testErr struct{}

func (testErr) Error() string {
	return "testErr"
}

func TestTerminalFallbackListener(t *testing.T) {
	t.Parallel()
	stdin, _, term, _, err := th.NewTestTerminal()
	assert.NilError(t, err)
	ctx, cancelFunc := context.WithCancelCause(t.Context())
	defer cancelFunc(nil)
	lastRune := ' '
	m1 := make(chan struct{})
	m2 := make(chan struct{})
	defer close(m1)
	defer close(m2)
	testListener := terminal.ConditionalListener{
		Applicable: func(r rune) bool {
			return r == 'a'
		},
		Action: func(r rune) error {
			<-m1
			m2 <- struct{}{}
			return nil
		},
	}
	fallback := terminal.Listener{
		Action: func(r rune) error {
			<-m1
			lastRune = r
			m2 <- struct{}{}
			return nil
		},
	}
	_, err = term.StartRaw(ctx, cancelFunc, []terminal.ConditionalListener{testListener}, []terminal.Listener{fallback})
	assert.NilError(t, err)
	_, _ = stdin.Write([]byte("a"))
	m1 <- struct{}{}
	<-m2
	assert.Equal(t, ' ', lastRune)
	_, _ = stdin.Write([]byte("b"))
	m1 <- struct{}{}
	<-m2
	assert.Equal(t, 'b', lastRune)
	_, _ = stdin.Write([]byte("c"))
	m1 <- struct{}{}
	<-m2
	assert.Equal(t, 'c', lastRune)
}

func TestParseBackgroundColour(t *testing.T) {
	t.Parallel()
	t.Run("Two digits",
		BackgroundColourTest{
			Response: ansi.OSC + "11;rgb:12/ab/ff\x07",
			R:        0x1212, G: 0xabab, B: 0xffff,
		}.Run)
	t.Run("With alpha",
		BackgroundColourTest{
			Response: ansi.OSC + "11;rgba:1234/abcd/ffff/8000\x1b\\",
			R:        0x1234, G: 0xabcd, B: 0xffff,
		}.Run)
	t.Run("Mixed digits and empty alpha",
		BackgroundColourTest{
			Response: ansi.OSC + "11;rgba:0/0/abcd/\x07",
			R:        0, G: 0, B: 0xabcd,
		}.Run)
}

type BackgroundColourTest struct {
	Response string
	R, G, B  int
}

func (tc BackgroundColourTest) Run(t *testing.T) {
	t.Parallel()
	p := &terminal.Parser{
		Ctx:          t.Context(),
		ToStreamFrom: strings.NewReader(tc.Response),
		Buffer:       make([]byte, len(tc.Response)),
	}
	colour, err := terminal.ParseBackgroundColour(p)
	assert.NilError(t, err)
	assert.Equal(t, tc.R, colour.R)
	assert.Equal(t, tc.G, colour.G)
	assert.Equal(t, tc.B, colour.B)
}
