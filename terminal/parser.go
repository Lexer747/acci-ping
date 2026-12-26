// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2025-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package terminal

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/Lexer747/acci-ping/gui/themes"
	"github.com/Lexer747/acci-ping/terminal/ansi"
	"github.com/Lexer747/acci-ping/utils/crash"
	"github.com/Lexer747/acci-ping/utils/errors"
	"golang.org/x/term"
)

// Longest expected response, see [parseBackgroundColour] for all the supported forms. The padding is because we
// use this to allocate a correctly sized buffer and we want some extra room incase we get more text than
// expected.
var expectedBGOutput = []byte(ansi.OSC + "11;rgba:RRRR/GGGG/BBBB/AAAA<-----padding---->")

// tryGetBackgroundColour uses a somewhat standard xterm [ctlseqs] control sequences. To get the back ground
// colour of the terminal. In this case it's collapsed to a single luminance value through the [themes]
// package.
//
// In Chapter [OSC] there is special documentation about the `?` character which can be used as a query
// instead of setting a value.
//
//	If a "?" is given rather than a name or RGB specification,
//	xterm replies with a control sequence of the same form which
//	can be used to set the corresponding dynamic color.
//
// [ctlseqs]: https://invisible-island.net/xterm/ctlseqs/ctlseqs.html
// [OSC]: https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-Operating-System-Commands
func (t *Terminal) tryGetBackgroundColour() bool {
	if t.isTestTerminal || !t.isDynamicSize || t.neverRaw {
		return false
	}
	// First put the terminal in raw mode, this is needed so that we can intercept the output of the query
	// from the terminal and it's not just printed unhelpfully for the user.
	oldState, _ := term.MakeRaw(t.stdinFd)
	// Always put the terminal back no matter if we succeeded or failed.
	restore := func() { _ = term.Restore(t.stdinFd, oldState) }
	// Other go-routines may already running at this point, if they panic they also need to restore it.
	// Deferred first so that we only unsubscribe once the terminal is restored.
	defer crash.OnPanic(restore)()
	defer restore()
	// Since read may block forever (a unhelpful terminal for example) therefore we need a sane timeout here.
	// Note that this does leak the go-routine if the terminal does actually never return.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	// the parser helper will encapsulate the reads for us, we can't use an [io.ReadAll] because from testing
	// terminals don't return EOF at the end of the query (normally a null byte) so we need to do the reads
	// ourself.
	p := &parser{
		Ctx:          ctx,
		Buffer:       make([]byte, len(expectedBGOutput)),
		ToStreamFrom: t.stdout,
	}
	fail := func(err error) {
		slog.Info("Failed to get background colour falling back to dark theme", "underlying reason", err.Error())
	}
	slog.Info("Reading background colour query from terminal")

	_, err := t.stdin.Write([]byte(ansi.OSC + "11;?\x07"))
	if err != nil {
		fail(err)
		return false
	}

	// Since we are doing the read asynchronously and it may fail we get the results of the parsing from this
	// channel instead of synchronously.
	result := make(chan rgb, 1)

	crash.Go(func() {
		defer close(result)
		colour, err := p.parseBackgroundColour()
		if err != nil {
			fail(err)
			return
		}
		slog.Info("background colour query done", "r", colour.R, "g", colour.G, "b", colour.B)
		result <- colour
	})

	// Now finally conclude this saga by waiting on the timeout signal or the valid result from the terminal.
	select {
	case <-ctx.Done():
		fail(errors.Errorf("Timeout"))
	case res, ok := <-result:
		if !ok {
			// Parsing failed, which has already been logged.
			return false
		}
		t.backgroundColour = themes.ParseRGB_48bit(res.R, res.G, res.B)
		return true
	}
	return false
}

// parser is a helper type for consuming content from a non-EoF based stream. It's API is the public methods
// and the private methods while usable from this package are probably not what you need.
type parser struct {
	// intialise these before usage:

	//nolint:containedctx
	Ctx          context.Context
	ToStreamFrom io.Reader
	Buffer       []byte
	parserHead   int
	pointer      int
}

// Consume the exact bytes passed, errors if the stream produced different bytes.
func (p *parser) Consume(bytes []byte) error {
	for _, toConsume := range bytes {
		next, err := p.next()
		if err != nil {
			return err
		}
		if next != toConsume {
			return errors.Errorf("Failed to consume %q, got %q instead", toConsume, next)
		}
	}
	return nil
}

// hexDigits consumes up to [limit] hex digits, returning them and the first byte which isn't a hex digit (which
// is also consumed). Errors if there are more than [limit] digits or the underlying stream read failed.
func (p *parser) hexDigits(limit int) (string, byte, error) {
	var b strings.Builder
	for {
		next, err := p.next()
		if err != nil {
			return "", 0, err
		}
		isHex := (next >= '0' && next <= '9') || (next >= 'a' && next <= 'f') || (next >= 'A' && next <= 'F')
		if !isHex {
			return b.String(), next, nil
		}
		if b.Len() == limit {
			return "", 0, errors.Errorf("Too many hex digits, wanted at most %d", limit)
		}
		b.WriteByte(next)
	}
}

// next is the streaming API for the internal usage of the parser, it yields exactly one byte at a time and
// cannot be peeked.
func (p *parser) next() (byte, error) {
	for p.pointer <= p.parserHead {
		err := p.waitForMore()
		if err != nil {
			return 0, err
		}
	}
	result := p.Buffer[p.parserHead]
	p.parserHead++
	if result == 0 {
		return p.next()
	}
	return result, nil
}

// since we are treating the underlying reader as "stream" this function does the actual non-stream like
// reading from the [io.Reader] and stores the chunk read into the parser buffer, it must only be
// called once the previous chunk is fully consumed because that chunk is overwritten.
func (p *parser) waitForMore() error {
	select {
	case <-p.Ctx.Done():
		return errors.Errorf("closed")
	default:
	}
	n, err := p.ToStreamFrom.Read(p.Buffer)
	p.parserHead = 0
	p.pointer = n
	if err != nil {
		// We treat EoF as an actual error
		return err
	}
	return nil
}
