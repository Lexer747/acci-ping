// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package acciping

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/Lexer747/acci-ping/draw"
	"github.com/Lexer747/acci-ping/files"
	"github.com/Lexer747/acci-ping/graph"
	"github.com/Lexer747/acci-ping/graph/data"
	"github.com/Lexer747/acci-ping/gui"
	"github.com/Lexer747/acci-ping/gui/themes"
	"github.com/Lexer747/acci-ping/ping"
	"github.com/Lexer747/acci-ping/terminal"
	"github.com/Lexer747/acci-ping/utils/application"
	"github.com/Lexer747/acci-ping/utils/backoff"
	"github.com/Lexer747/acci-ping/utils/channels"
	"github.com/Lexer747/acci-ping/utils/crash"
	"github.com/Lexer747/acci-ping/utils/errors"
	"github.com/Lexer747/acci-ping/utils/exit"
	"github.com/Lexer747/acci-ping/utils/timing"
)

type Application struct {
	*GUI

	g    *graph.Graph
	term *terminal.Terminal

	toUpdate   *os.File
	config     Config
	drawBuffer *draw.Buffer

	errorChannel      chan error
	graphControlPlane chan graph.Control
	speedChange       chan<- ping.Speed

	startup *timing.Stages
}

func (app *Application) Run(
	ctx context.Context,
	cancelFunc context.CancelCauseFunc,
	channel <-chan ping.PingResults,
	existingData *data.Data,
) error {
	var fileData *data.Data
	var graphChannel, fileChannel <-chan ping.PingResults
	if app.toUpdate != nil {
		// The ping channel which is already running needs to be duplicated, providing one to the Graph and second
		// to a file writer. This de-couples the processes, we don't want the GUI to affect storing data and vice
		// versa.
		graphChannel, fileChannel = channels.TeeBufferedChannel(ctx, channel, *app.config.pingBufferingLimit)
		var err error
		fileData, err = duplicateData(app.toUpdate)
		exit.OnError(err)
		app.startup.Done("duplicateData")
	} else {
		// We don't need to duplicate the channel since we are not writing anything to a file
		graphChannel = channel
	}

	app.drawBuffer = draw.NewPaintBuffer()

	helpCh := make(chan rune)
	guiControlChannel := make(chan graph.Control)
	guiSpeedChange := make(chan ping.Speed)
	app.addFallbackListener(helpAction(helpCh))

	control := graph.Presentation{
		Following:  *app.config.followingOnStart,
		YAxisScale: app.config.YScale(),
	}

	// The graph will take ownership of the data channel and data pointer.
	app.g = graph.NewGraph(
		ctx,
		graph.GraphConfiguration{
			Input:          graphChannel,
			Terminal:       app.term,
			Gui:            app.GUIState,
			PingsPerMinute: ping.NewPingsPerMinute(*app.config.pingsPerMinute),
			DrawingBuffer:  app.drawBuffer,
			Presentation:   control,
			ControlPlane:   app.graphControlPlane,
			DebugStrict:    app.config.DebugStrict(),
			Data:           existingData,
		},
	)
	app.startup.Done("newGraph")
	app.startup.Log("startup", "file", *app.config.filePath)

	if *app.config.testErrorListener {
		app.makeErrorGenerator()
	}
	app.addListeners(control, guiSpeedChange, guiControlChannel)
	defer close(app.errorChannel)
	defer close(app.graphControlPlane)
	defer close(helpCh)
	defer close(guiControlChannel)
	defer close(guiSpeedChange)
	// Very high FPS is good for responsiveness in the UI (since it's locked) and re-drawing on a re-size.
	graph, cleanup, terminalSizeUpdates, err := app.g.Run(ctx, cancelFunc, app.listeners(), app.fallbacks)
	exit.OnError(err)
	// Leaves the alternate screen, which must only happen after the graph has stopped drawing. Background
	// go-routines are covered by the terminal's own [crash.OnPanic] subscriber.
	defer cleanup()
	_ = app.term.ClearScreen(terminal.UpdateSizeAndMoveHome)
	terminalUpdates := channels.FanInFanOut(ctx, terminalSizeUpdates, 0, 4)

	if fileData != nil {
		crash.Go(func() {
			app.writeToFile(ctx, fileData, fileChannel)
		})
	}
	crash.Go(func() {
		app.toastNotifications(ctx, terminalUpdates[0])
	})
	crash.Go(func() {
		app.help(ctx, !*app.config.hideHelpOnStart, helpCh, terminalUpdates[1])
	})
	crash.Go(func() {
		app.showControls(ctx, control, guiControlChannel, terminalUpdates[2])
	})
	crash.Go(func() {
		app.showSpeedChanges(ctx, guiSpeedChange, terminalUpdates[3])
	})
	return graph()
}

func (app *Application) Init(ctx context.Context, c Config) (<-chan ping.PingResults, *data.Data) {
	app.startup = timing.Start()
	app.config = c
	app.errorChannel = make(chan error)
	app.graphControlPlane = make(chan graph.Control)
	app.GUI = newGUIState()
	p := ping.NewPing()
	var err error
	app.term, err = makeTerminal(c.debuggingTermSize)
	exit.OnError(err) // If we can't open the terminal for any reason we reasonably can't do anything this program offers.
	app.startup.Done("terminal")

	var existingData *data.Data
	if *c.filePath != "" {
		existingData, app.toUpdate = loadFile(*c.filePath, *c.url)
	} else {
		existingData = data.NewData(*c.url)
	}
	app.startup.Done("loadFile")

	// This must be done before starting the network. It may ask the terminal for its background colour, and if
	// another go-routine panics before we read the reply then the reply ends up as input to the user's shell.
	themeErr := application.LoadTheme(*c.theme, app.term)
	appThemeStartUp()
	app.startup.Done("theme")

	channel, speedChange, err := p.CreateFlexibleChannel(
		ctx,
		existingData.URL,
		ping.NewPingsPerMinute(*c.pingsPerMinute),
		*c.pingBufferingLimit,
	)
	// If Creating the channel has an error this means we cannot continue, the network errors are already
	// wrapped and retried by this channel, other errors imply some larger problem
	exit.OnError(err)
	app.speedChange = speedChange
	app.startup.Done("network")
	crash.Go(func() { app.errorChannel <- themeErr })

	return channel, existingData
}

// Finish prints the last frame and a summary to the main screen, so that they're still there after exiting.
func (app *Application) Finish() {
	_ = app.term.ClearScreen(terminal.UpdateSize)
	app.term.Print(app.g.LastFrame())
	if *app.config.filePath != "" {
		app.term.Print("\n\n# Summary\nData Successfully recorded in file '" + *app.config.filePath + "'\n\t" +
			app.g.Summarise() + "\n")
	} else {
		app.term.Print("\n\n# Summary\nData not saved, use `-file [FILE_NAME]` to save recordings in future.\n\t" +
			app.g.Summarise() + "\n")
	}
}

func appThemeStartUp() {
	helpStartup()
	graph.StartUp()
}

// addListeners will add all the listeners to the application which will be forwarded to the terminal for
// execution when the specified key is pressed.
func (app *Application) addListeners(control graph.Presentation, guiSpeedChange chan ping.Speed, guiControlChannel chan graph.Control) {
	app.addListener('f', func(rune) error {
		control.Following = !control.Following
		update := graph.Control{
			FollowLatestSpan: graph.Change[bool]{
				DidChange: true,
				Value:     control.Following,
			},
		}
		crash.Go(func() {
			app.graphControlPlane <- update
			guiControlChannel <- update
		})
		return nil
	})
	app.addListener('l', func(rune) error {
		switch control.YAxisScale {
		case graph.Linear:
			control.YAxisScale = graph.Logarithmic
		case graph.Logarithmic:
			control.YAxisScale = graph.Linear
		}
		update := graph.Control{
			YAxisScale: graph.Change[graph.YAxisScale]{
				DidChange: true,
				Value:     control.YAxisScale,
			},
		}
		crash.Go(func() {
			app.graphControlPlane <- update
			guiControlChannel <- update
		})
		return nil
	})
	app.addListener('+', func(rune) error {
		crash.Go(func() {
			app.speedChange <- ping.Faster
			guiSpeedChange <- ping.Faster
		})
		return nil
	})
	app.addListener('-', func(rune) error {
		crash.Go(func() {
			app.speedChange <- ping.Slower
			guiSpeedChange <- ping.Slower
		})
		return nil
	})
}

func (app *Application) writeToFile(ctx context.Context, ourData *data.Data, input <-chan ping.PingResults) {
	defer app.toUpdate.Close()
	exp := backoff.NewExponentialBackoff(500 * time.Millisecond)
	for {
		select {
		case <-ctx.Done():
			return
		case p, ok := <-input:
			if !ok {
				return
			}
			ourData.AddPoint(p)
			_, err := app.toUpdate.Seek(0, 0)
			if err != nil {
				app.errorChannel <- err
				exp.Wait()
				continue
			}
			err = ourData.AsCompact(app.toUpdate)
			if err != nil {
				app.errorChannel <- err
				exp.Wait()
				continue
			}
			exp.Success()
		}
	}
}

func (app *Application) makeErrorGenerator() {
	app.addListener('e', func(r rune) error {
		crash.Go(func() { app.errorChannel <- errors.New("Test Error") })
		return nil
	})
	app.addListener('p', func(r rune) error {
		crash.Go(func() { panic("Test Panic") })
		return nil
	})
	helpCopy = append(helpCopy,
		gui.Typography{ToPrint: "Press " + themes.Positive("e") + " to generate a test error.", TextLen: 6 + 1 + 26, Alignment: gui.Left},
		gui.Typography{ToPrint: "Press " + themes.Negative("p") + " to generate a test panic.", TextLen: 6 + 1 + 26, Alignment: gui.Left},
	)
}

// addListener ensures that no key was double registered and creates the boiler plate required by the
// terminal.
func (app *Application) addListener(r rune, Action func(rune) error) {
	if _, found := app.listeningChars[r]; found {
		panic(fmt.Sprintf("Adding more than one listener for '%v'", r))
	}
	app.listeningChars[r] = terminal.ConditionalListener{
		Action: Action,
		Name:   "GUI Listener " + strconv.QuoteRune(r),
		Applicable: func(in rune) bool {
			return in == r
		},
	}
}

// creates a fallback listener see [terminal.Listener]
func (app *Application) addFallbackListener(Action func(rune) error) {
	app.fallbacks = append(app.fallbacks, terminal.Listener{
		Action: Action,
		Name:   "GUI Fallback Listener",
	})
}

func (app *Application) listeners() []terminal.ConditionalListener {
	ret := make([]terminal.ConditionalListener, 0, len(app.listeningChars))
	return slices.AppendSeq(ret, maps.Values(app.listeningChars))
}

func duplicateData(f *os.File) (*data.Data, error) {
	d := &data.Data{}
	file, fileErr := io.ReadAll(f)
	_, readingErr := d.FromCompact(file)
	return d, errors.Join(fileErr, readingErr)
}

// TODO incremental read/writes, get the URL ASAP then start the channel, then incremental continuation.
func loadFile(file, url string) (*data.Data, *os.File) {
	d, f, err := files.LoadOrCreateFile(file, url)
	exit.OnError(err)
	return d, f
}

func makeTerminal(termSize *string) (*terminal.Terminal, error) {
	if termSize != nil && *termSize != "" {
		s, err := terminal.CreateSize(*termSize)
		if err != nil {
			return nil, err
		}
		return terminal.NewDebuggingTerminal(s)
	} else {
		return terminal.NewTerminal()
	}
}
