// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

// Package crash lets process wide state (e.g. a terminal in raw mode) be torn down before a panic kills the
// program, no matter which go-routine panicked.
//
// Go has no hook for an uncaught panic and only runs the deferred functions of the go-routine which panicked.
// So this only works for go-routines which are started with [Go], prefer it over a bare `go` statement.
//
// https://go.dev/ref/spec#Handling_panics
// https://go.dev/blog/defer-panic-and-recover
package crash

import (
	"log/slog"
	"slices"
	"sync"
)

// OnPanic subscribes [teardown] to be called if any go-routine started by [Go] panics. Like defers the most
// recent subscriber is called first. The teardown should be quick and may be called from any go-routine.
//
// The returned function will unsubscribe the teardown, it's safe to call many times.
func OnPanic(teardown func()) (unsubscribe func()) {
	s := &subscriber{teardown: teardown}
	subscribersMutex.Lock()
	defer subscribersMutex.Unlock()
	subscribers = append(subscribers, s)
	return func() {
		subscribersMutex.Lock()
		defer subscribersMutex.Unlock()
		subscribers = slices.DeleteFunc(subscribers, func(other *subscriber) bool { return other == s })
	}
}

// Go runs [f] in a new go-routine. If it panics then every [OnPanic] subscriber is called before the panic
// continues, which will end the program as normal and still include the original stacktrace.
func Go(f func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				teardownAll()
				panic(r)
			}
		}()
		f()
	}()
}

type subscriber struct {
	teardown func()
}

var (
	// subscribersMutex guards [subscribers], it's never held while running a teardown so that a teardown is
	// free to unsubscribe itself.
	subscribersMutex sync.Mutex
	subscribers      []*subscriber

	// teardownMutex ensures that when many go-routines panic at once none of them can kill the program until
	// the first has finished tearing down.
	teardownMutex sync.Mutex
)

func teardownAll() {
	teardownMutex.Lock()
	defer teardownMutex.Unlock()

	// clear the slice upfront so that this is idempotent
	subscribersMutex.Lock()
	toRun := subscribers
	subscribers = nil
	subscribersMutex.Unlock()

	for _, s := range slices.Backward(toRun) {
		s.run()
	}
}

// run the teardown, if that itself panics it's only logged, otherwise we would hide the original panic and
// skip the other subscribers.
func (s *subscriber) run() {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic during crash teardown", "panic", r)
		}
	}()
	s.teardown()
}
