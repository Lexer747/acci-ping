// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package terminal

import (
	"strconv"

	"github.com/Lexer747/acci-ping/terminal/ansi"
	"github.com/Lexer747/acci-ping/utils/errors"
)

const (
	bell   = '\x07'
	escape = '\x1b'

	maxChannelDigits = 4
	maxChannel       = 0xFFFF
)

// rgb is a colour with 16 bits per channel.
type rgb struct {
	R, G, B int
}

// parseBackgroundColour parses the whole response to a background colour query, including the terminator (either
// `\a` or `\e\\`) so that no part of the response is left to be mistaken for user input. The supported forms
// are:
//
//	\e]11;rgb:R/G/B\a
//	\e]11;rgba:R/G/B/A\a
//
// Where every channel is independently 1 to 4 hex digits, and is scaled up to 16 bits. The alpha is discarded
// and may be empty.
func (p *parser) parseBackgroundColour() (rgb, error) {
	err := p.Consume([]byte(ansi.OSC + "11;rgb"))
	if err != nil {
		return rgb{}, err
	}
	next, err := p.next()
	if err != nil {
		return rgb{}, err
	}
	hasAlpha := next == 'a'
	if hasAlpha {
		next, err = p.next()
		if err != nil {
			return rgb{}, err
		}
	}
	if next != ':' {
		return rgb{}, errors.Errorf("Unexpected %q in colour format, wanted ':'", next)
	}

	red, err := parseChannelThenSlash(p)
	if err != nil {
		return rgb{}, errors.Wrap(err, "red")
	}
	green, err := parseChannelThenSlash(p)
	if err != nil {
		return rgb{}, errors.Wrap(err, "green")
	}
	var blue int
	var end byte
	if hasAlpha {
		blue, err = parseChannelThenSlash(p)
		if err != nil {
			return rgb{}, errors.Wrap(err, "blue")
		}
		_, end, err = p.hexDigits(maxChannelDigits)
		if err != nil {
			return rgb{}, errors.Wrap(err, "alpha")
		}
	} else {
		blue, end, err = parseChannel(p)
		if err != nil {
			return rgb{}, errors.Wrap(err, "blue")
		}
	}

	switch end {
	case bell:
	case escape:
		err = p.Consume([]byte(`\`))
		if err != nil {
			return rgb{}, err
		}
	default:
		return rgb{}, errors.Errorf("Unexpected %q after colour, wanted a terminator", end)
	}
	return rgb{R: red, G: green, B: blue}, nil
}

func parseChannelThenSlash(p *parser) (int, error) {
	value, end, err := parseChannel(p)
	if err != nil {
		return 0, err
	}
	if end != '/' {
		return 0, errors.Errorf("Unexpected %q after colour channel, wanted '/'", end)
	}
	return value, nil
}

// parseChannel parses a single colour channel, scaling it to 16 bits such that the largest value for the number
// of digits is always full intensity, i.e. `F`, `FF` and `FFFF` are all equal. Also returns the byte which
// ended the channel.
func parseChannel(p *parser) (int, byte, error) {
	digits, end, err := p.hexDigits(maxChannelDigits)
	if err != nil {
		return 0, 0, err
	}
	value, err := strconv.ParseUint(digits, 16, 16)
	if err != nil {
		return 0, 0, err
	}
	// The largest value representable in this many hex digits (4 bits each), e.g. 0xFF for 2 digits.
	largest := 1<<(4*len(digits)) - 1
	return int(value) * maxChannel / largest, end, nil
}
