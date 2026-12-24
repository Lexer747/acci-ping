// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package terminal

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Lexer747/acci-ping/gui/themes"
	"github.com/Lexer747/acci-ping/terminal/ansi"
	"github.com/Lexer747/acci-ping/utils"
	"github.com/Lexer747/acci-ping/utils/atomic"
	"github.com/Lexer747/acci-ping/utils/bytes"
	"github.com/Lexer747/acci-ping/utils/crash"
	"github.com/Lexer747/acci-ping/utils/errors"

	"golang.org/x/term"
)

// Size represents the size of a terminal, the units are in terms of numbers of characters.
type Size struct {
	Height int // Height can also be thought of as "y" in the graph context, or "number of rows"
	Width  int // Width can also be thought of as "x" in the graph context, or "number of columns"
}

func (s Size) String() string {
	return "W: " + strconv.Itoa(s.Width) + " H: " + strconv.Itoa(s.Height)
}

// ParseSize will parse a string in the form `<H>x<W>`
func ParseSize(s string) (Size, bool) {
	split := strings.Split(s, "x")
	if len(split) != 2 {
		return Size{}, false
	}
	height, hErr := strconv.ParseInt(split[0], 10, 32)
	width, wErr := strconv.ParseInt(split[1], 10, 32)
	if hErr != nil || wErr != nil {
		return Size{}, false
	}
	return Size{Height: int(height), Width: int(width)}, true
}

// Terminal is the datatype which models the terminal it's zero value is not usable and instead should be
// constructed via the functions provided:
//   - [NewTerminal]
//   - [NewFixedSizeTerminal]
//   - [NewParsedFixedSizeTerminal]
//   - [NewTestTerminal]
type Terminal struct {
	stdin                io.ReadWriter
	stdout               io.ReadWriter
	terminalSizeCallBack func() (Size, error)
	fallbacks            []Listener
	listeners            []ConditionalListener
	size                 atomic.Of[Size]
	// writeMutex guards all writes to stdout as well as [Terminal.alternateScreen] and [Terminal.crashed], so
	// that the screen can't be swapped half way through a write.
	writeMutex           sync.Mutex
	stdinFd              int
	backgroundColour     themes.Luminance
	backgroundDiscovered backgroundDiscovered
	isTestTerminal       bool
	isDynamicSize        bool
	neverRaw             bool
	// alternateScreen is true while the alternate screen buffer is being shown.
	alternateScreen bool
	// crashed is true once a panic has torn down the terminal, all further writes are dropped.
	crashed bool
}

// NewTerminal creates a new terminal which immediately tries to verify that it can operate for
// [Terminal.StartRaw] in which it listens for key strokes, it also tries to read the terminal size from the
// environment on startup.
func NewTerminal() (*Terminal, error) {
	//nolint:gosec
	// G115 the term package we rely on to make raw terminals forces this downcast
	stdoutIsTerm := term.IsTerminal(int(os.Stdout.Fd()))
	//nolint:gosec
	// G115 the term package we rely on to make raw terminals forces this downcast
	stdErrIsTerm := term.IsTerminal(int(os.Stderr.Fd()))
	if !(stdoutIsTerm || stdErrIsTerm) {
		return nil, TermSizeError
	}
	size, err := getCurrentTerminalSize(os.Stdout)
	if err != nil {
		return nil, err
	}
	t := &Terminal{
		size:          atomic.Init(size),
		listeners:     []ConditionalListener{},
		fallbacks:     []Listener{},
		stdin:         os.Stdin,
		stdout:        os.Stdout,
		isDynamicSize: true,
		//nolint:gosec
		// G115 the term package we rely on to make raw terminals forces this downcast
		stdinFd: int(os.Stdin.Fd()),
		terminalSizeCallBack: func() (Size, error) {
			if stdErrIsTerm {
				return getCurrentTerminalSize(os.Stderr)
			} else if stdoutIsTerm {
				return getCurrentTerminalSize(os.Stdout)
			} else {
				return Size{}, TermSizeError
			}
		},
		isTestTerminal: false,
	}
	return t, t.supportsRaw(os.Stdin)
}

// NewFixedSizeTerminal creates a new terminal with a starting size, note that unless [Terminal.StartRaw] is
// called this terminal will not set up for listening to key strokes which is helpful for situations in which
// a real terminal environment is not setup.
func NewFixedSizeTerminal(s Size) (*Terminal, error) {
	t := &Terminal{
		size:          atomic.Init(s),
		listeners:     []ConditionalListener{},
		fallbacks:     []Listener{},
		stdin:         os.Stdin,
		stdout:        os.Stdout,
		isDynamicSize: false,
	}
	return t, nil
}

func NewDebuggingTerminal(s Size) (*Terminal, error) {
	t := &Terminal{
		size:          atomic.Init(s),
		listeners:     []ConditionalListener{},
		fallbacks:     []Listener{},
		stdin:         os.Stdin,
		stdout:        os.Stdout,
		isDynamicSize: false,
		neverRaw:      true,
	}
	return t, nil
}

// NewParsedFixedSizeTerminal will construct a new fixed size terminal which cannot change size, parsing the
// size from the input parameter string, which is in format <H>x<W>, where H and W are integers.
func NewParsedFixedSizeTerminal(size string) (*Terminal, error) {
	s, err := CreateSize(size)
	if err != nil {
		return nil, err
	}
	return NewFixedSizeTerminal(s)
}

func CreateSize(size string) (Size, error) {
	s, ok := ParseSize(size)
	if !ok {
		return Size{}, errors.Errorf(
			"Cannot parse %q as terminal a size, should be in the form \"<H>x<W>\", where H and W are integers.",
			size,
		)
	}
	return s, nil
}

// NewTestTerminal builds a terminal in which no real file interactions occur by default, instead all normal
// operations to stdout and stdin and performed on the two interfaces. And when the terminal is instructed to
// compute a new size with [Terminal.UpdateSize] it instead call the [terminalSizeCallBack] to retrieve a new
// size and store it. This is helpful for test environments so that the output of the terminal can be
// inspected and asserted on.
func NewTestTerminal(stdinReader, stdoutWriter io.ReadWriter, terminalSizeCallBack func() Size) (*Terminal, error) {
	size := terminalSizeCallBack()
	return &Terminal{
		size:                 atomic.Init(size),
		listeners:            []ConditionalListener{},
		fallbacks:            []Listener{},
		stdin:                stdinReader,
		stdout:               stdoutWriter,
		terminalSizeCallBack: func() (Size, error) { return terminalSizeCallBack(), nil },
		isTestTerminal:       true,
		isDynamicSize:        true,
	}, nil
}

// GetSize gets the cached size of the terminal, as in it returns the value most recently attained from
// [Terminal.UpdateSize], or if that has not been called the size of the terminal as initialised.
func (t *Terminal) GetSize() Size {
	return t.size.Get()
}

// UpdateSize the terminals stored size. Retrieve the result with [Terminal.GetSize].
func (t *Terminal) UpdateSize() error {
	if !t.isDynamicSize {
		return nil
	}
	size, err := t.terminalSizeCallBack()
	t.size.Set(size)
	return err
}

// ShrinkHeight makes the terminal act as if it's [lines] shorter than it really is, including after it's
// resized. This does nothing if the terminal has a fixed size.
func (t *Terminal) ShrinkHeight(lines int) error {
	if !t.isDynamicSize {
		return nil
	}
	realSize := t.terminalSizeCallBack
	t.terminalSizeCallBack = func() (Size, error) {
		size, err := realSize()
		size.Height = max(size.Height-lines, 1)
		return size, err
	}
	return t.UpdateSize()
}

type Listener struct {
	// Action the callback which will be invoked when a user inputs the applicable rune, the rune passed is
	// the same rune passed to applicable. Note the terminal size will have been updated before this called,
	// but this is actually racey if the user is typing while changing size. If an error occurs in this action
	// the terminal will panic and exit.
	Action func(rune) error
	// Name is used for if a listener errors for easier identification, it may be omitted.
	Name string
}

type ConditionalListener struct {
	// Applicable is the applicability of this listen, i.e. for which input runes do you want this action to
	// be fired
	Applicable func(rune) bool
	Listener
}

type userControlCErr struct{}

// UserCancelled is the error returned by the terminal when ctrl-c is entered by the user, this stops the
// [Terminal.StartRaw] infinite loop.
var UserCancelled = userControlCErr{}

func (userControlCErr) Error() string {
	return "user cancelled"
}

// StartRaw takes ownership of the stdin/stdout and control of the incoming context. It will asynchronously
// block on the users input and forward characters to the relevant listener. By default a `ctrl+C` listener is
// added which will call the [stop] function when detected.
//
// While raw the terminal shows the alternate screen buffer, so nothing drawn will end up in the user's scroll
// back and whatever was on their screen before is restored by the clean up.
//
// The first return value is a clean up function which puts the terminal back into normal mode, showing the main
// screen again. The caller must call it once they have stopped drawing, `ctrl+C` only cancels the context
// because at that point another thread may still be part way through drawing. It's safe to call many times. If
// a go-routine started by [crash.Go] panics then the clean up is done automatically. It should be called like
// so:
//
//	term, _ := terminal.NewTerminal()
//	cleanup, _ := term.StartRaw(ctx, stop)
//	defer cleanup() // Restore the terminal
//	<-ctx.Done() // Wait till user cancels with ctrl+C
//
// To block a main thread until the `ctrl+C` listener is hit, simply wait on the input [ctx.Done()] channel.
//
// The `ctrl-c` listener will also provide the [terminal.UserControlCErr] cause when this happens for use with
// [error.Is].
func (t *Terminal) StartRaw(
	ctx context.Context,
	stop context.CancelCauseFunc,
	listeners []ConditionalListener,
	fallbacks []Listener,
) (func(), error) {
	if t.neverRaw {
		return func() {}, nil
	}
	restoreMode := func() {}
	if !t.isTestTerminal {
		oldState, err := term.MakeRaw(t.stdinFd)
		if err != nil {
			return nil, errors.Wrap(err, "failed to set terminal to raw mode")
		}
		restoreMode = func() { _ = term.Restore(t.stdinFd, oldState) }
	}
	unsubscribe := crash.OnPanic(func() {
		t.exitAlternateScreen(true)
		restoreMode()
	})
	cleanup := sync.OnceFunc(func() {
		t.exitAlternateScreen(false)
		restoreMode()
		unsubscribe()
		stop(UserCancelled)
	})

	controlCListener := ConditionalListener{
		Applicable: func(r rune) bool { return r == '\x03' },
		Name:       "ctrl+c",
		Action: func(rune) error {
			stop(UserCancelled)
			return nil
		},
	}
	t.listeners = slices.Concat(t.listeners, []ConditionalListener{controlCListener}, listeners)
	if fallbacks != nil {
		t.fallbacks = fallbacks
	}
	t.enterAlternateScreen()
	crash.Go(func() { t.beingListening(ctx, stop) })
	return cleanup, nil
}

type ClearBehaviour int

const (
	UpdateSize            ClearBehaviour = 1 // Ensures the size is updated before the clear is called.
	MoveHome              ClearBehaviour = 2 // Move home will move the cursor back to the home position after the clear completes.
	UpdateSizeAndMoveHome ClearBehaviour = 3 // Does both.
)

// ClearScreen will clear the screen currently being shown. On the main screen this is done by scrolling the
// existing contents into the terminal's history so that they aren't lost, the alternate screen has no history so
// it's simply erased. The parameter indicates what should happen before and after the terminal is cleared.
func (t *Terminal) ClearScreen(behaviour ClearBehaviour) error {
	if behaviour == UpdateSize || behaviour == UpdateSizeAndMoveHome {
		err := t.UpdateSize()
		if err != nil {
			return errors.Wrap(err, "while ClearScreen")
		}
	}
	toClear := ansi.Clear
	if !t.onAlternateScreen() {
		// Don't use [ansi.Clear] here, many terminals (e.g. Windows Terminal) implement it by scrolling the
		// whole screen into the history, which would add a page of whitespace for each clear (See #48).
		toClear = ansi.EraseInDisplay(ansi.CursorToScreenEnd) + strings.Repeat("\n", t.linesToScroll())
	}
	err := t.Print(toClear)
	if behaviour == MoveHome || behaviour == UpdateSizeAndMoveHome {
		err = errors.Join(err, t.Print(ansi.Home))
	}
	return errors.Wrap(err, "while ClearScreen")
}

// Print will write the string [s] to the stdout controlled by the terminal, returning an error if that fails.
func (t *Terminal) Print(s string) error {
	err := utils.Err(t.Write([]byte(s)))
	return err
}

// Write will print the passed bytes to the stdout controlled by the terminal, returning the standard number
// of bytes written and error.
func (t *Terminal) Write(b []byte) (int, error) {
	t.writeMutex.Lock()
	defer t.writeMutex.Unlock()
	if t.crashed {
		return len(b), nil
	}
	return t.stdout.Write(b)
}

// BackgroundColour attempts to get the background colour from the terminal using xterm [ctlseqs] control
// sequences, if it fails it returns the fallback of the terminal and false.
//
// [ctlseqs]: https://invisible-island.net/xterm/ctlseqs/ctlseqs.html
func (t *Terminal) BackgroundColour() (themes.Luminance, bool) {
	if t.backgroundDiscovered == nothing {
		// fallback colour:
		t.backgroundColour = themes.Dark
		if t.tryGetBackgroundColour() {
			t.backgroundDiscovered = foundSuccess
		} else {
			t.backgroundDiscovered = fallback
		}
	}
	return t.backgroundColour, t.backgroundDiscovered == foundSuccess
}

func (t *Terminal) enterAlternateScreen() {
	t.writeMutex.Lock()
	defer t.writeMutex.Unlock()
	_, _ = t.stdout.Write([]byte(ansi.EnterAlternateScreen + ansi.HideCursor))
	t.alternateScreen = true
}

// exitAlternateScreen goes back to the main screen. It does nothing if that's already being shown, because
// repeating the sequence would move the cursor back to where it was saved. If [crashed] then nothing else will
// be written by this terminal, otherwise a thread which is still drawing could erase the stacktrace.
func (t *Terminal) exitAlternateScreen(crashed bool) {
	t.writeMutex.Lock()
	defer t.writeMutex.Unlock()
	t.crashed = t.crashed || crashed
	if !t.alternateScreen {
		return
	}
	_, _ = t.stdout.Write([]byte(ansi.ExitAlternateScreen + ansi.ShowCursor))
	t.alternateScreen = false
}

// linesToScroll is how many new lines are needed to scroll everything above the cursor off the screen.
func (t *Terminal) linesToScroll() int {
	height := t.GetSize().Height
	if t.isDynamicSize {
		return height
	}
	// A fixed size may be smaller than the real screen, which would leave some of the old contents behind.
	realSize, err := getCurrentTerminalSize(os.Stdout)
	if err == nil {
		height = max(height, realSize.Height)
	}
	return height
}

func (t *Terminal) onAlternateScreen() bool {
	t.writeMutex.Lock()
	defer t.writeMutex.Unlock()
	return t.alternateScreen
}

var TermSizeError = errors.New("failed to get terminal size")
var TermRawError = errors.New("failed to set terminal to raw mode")

type backgroundDiscovered int

const (
	nothing      backgroundDiscovered = 0
	foundSuccess backgroundDiscovered = 1
	fallback     backgroundDiscovered = 2
)

type listenResult struct {
	err error
	n   int
}

func (t *Terminal) beingListening(ctx context.Context, stop context.CancelCauseFunc) {
	buffer := make([]byte, 20)
	listenChannel := make(chan listenResult, 20)
	processingChannel := make(chan struct{})
	// Create a go-routine which continuously reads from stdin
	crash.Go(func() {
		// This is blocking hence why the go-routine wrapper exists, we still only free ourself when
		// the outer context is done which is racey.
		t.listen(ctx, listenChannel, processingChannel, buffer)
	})

	for {
		// Spin forever, waiting on input from the context which has cancelled us from else where, or a new
		// input char.
		select {
		case <-ctx.Done():
			return
		case received := <-listenChannel:
			if received.err != nil {
				panic(errors.Wrap(received.err, "unexpected read failure in terminal"))
			}
			err := t.UpdateSize()
			if err != nil {
				panic(errors.Wrap(err, "unexpected read failure in terminal"))
			}
			if received.n <= 0 {
				stop(UserCancelled)
				return // cancelled
			}
			heard := string(buffer[:received.n])
			slog.Debug("got keyboard input", "received", heard)
			for _, r := range heard {
				t.processListenedRune(r)
			}
			// if we don't have the processing signal this clear would be racey against stdin.
			bytes.Clear(buffer, received.n)
			processingChannel <- struct{}{}
		}
	}
}

// processListenedRune should only be called by the listener thread
func (t *Terminal) processListenedRune(r rune) {
	runFallback := true
	for _, l := range t.listeners {
		if !l.Applicable(r) {
			continue
		}
		err := l.Action(r)
		if err != nil {
			panic(errors.Wrapf(err, "unexpected failure Action %q in terminal", l.Name))
		}
		runFallback = false
	}
	if runFallback {
		for _, l := range t.fallbacks {
			err := l.Action(r)
			if err != nil {
				panic(errors.Wrapf(err, "unexpected failure Action %q in terminal", l.Name))
			}
		}
	}
}

func (t *Terminal) listen(
	ctx context.Context,
	listenChannel chan<- listenResult,
	processingChannel <-chan struct{},
	buffer []byte,
) {
	defer close(listenChannel)
	for {
		select {
		case <-ctx.Done():
			return
		default:
			// We "listen" on the stdin waiting for user input.
			n, readErr := t.stdin.Read(buffer)
			listenChannel <- listenResult{n: n, err: readErr}
			// Now wait for the main loop to be done with that last read
			<-processingChannel
		}
	}
}

// getCurrentTerminalSize gets the current terminal size or error if the program doesn't have a terminal
// attached (e.g. go tests).
func getCurrentTerminalSize(file *os.File) (Size, error) {
	//nolint:gosec
	// G115 the term package we rely on to make raw terminals forces this downcast
	w, h, err := term.GetSize(int(file.Fd()))
	return Size{Height: h, Width: w}, errors.WrapErr(err, TermSizeError)
}

func (t *Terminal) supportsRaw(file *os.File) error {
	//nolint:gosec
	// G115 the term package we rely on to make raw terminals forces this downcast
	inFd := int(file.Fd())
	oldState, makeRawErr := term.MakeRaw(inFd)
	var restoreErr error
	if oldState != nil {
		restoreErr = term.Restore(inFd, oldState)
	}
	return errors.WrapErr(errors.Join(makeRawErr, restoreErr), TermRawError)
}
