// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package terminal

// ParseBackgroundColour is exported because the parsing can't be tested through [Terminal.BackgroundColour]:
// a test terminal never sends the query, since doing so needs a real terminal to put into raw mode. It would
// also only give back a single luminance, rather than the individual channels, and be subject to the query's
// timeout.
var ParseBackgroundColour = (*Parser).parseBackgroundColour

// Parser is exported so that tests can construct the argument to [ParseBackgroundColour].
type Parser = parser
