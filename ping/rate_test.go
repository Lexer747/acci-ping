// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping_test

import (
	"testing"
	"time"

	"github.com/Lexer747/acci-ping/ping"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

func TestRate(t *testing.T) {
	t.Parallel()
	t.Run("Faster until no limit",
		RateTest{
			PingsPerMinute: 120,
			Steps: []RateStep{
				{ExpectedPeriod: 500 * time.Millisecond, ExpectedEvent: ping.SessionStart},
				{
					Speeds:         []ping.Speed{ping.Faster},
					ExpectedPeriod: 250 * time.Millisecond, ExpectedEvent: ping.SpeedChange,
				},
				{Speeds: []ping.Speed{ping.Faster}, ExpectedPeriod: 0, ExpectedEvent: ping.SpeedChange},
				{Speeds: []ping.Speed{ping.Faster}, ExpectedPeriod: 0, ExpectedEvent: ping.SpeedChange},
				{
					Speeds:         []ping.Speed{ping.Slower},
					ExpectedPeriod: 250 * time.Millisecond, ExpectedEvent: ping.SpeedChange,
				},
			},
		}.Run,
	)
	t.Run("Speed change before the first ping",
		RateTest{
			PingsPerMinute: 60,
			Steps: []RateStep{
				{
					Speeds:         []ping.Speed{ping.Slower},
					ExpectedPeriod: 1250 * time.Millisecond, ExpectedEvent: ping.SessionStart,
				},
			},
		}.Run,
	)
}

// RateStep is a single ping, sent after applying all the speed changes.
type RateStep struct {
	Speeds         []ping.Speed
	ExpectedPeriod time.Duration
	ExpectedEvent  ping.RateEvent
}

type RateTest struct {
	Steps          []RateStep
	PingsPerMinute float64
}

func (test RateTest) Run(t *testing.T) {
	t.Parallel()
	rate := ping.NewRate(ping.NewPingsPerMinute(test.PingsPerMinute))
	for i, step := range test.Steps {
		for _, speed := range step.Speeds {
			ping.ChangeRate(rate, speed)
		}
		result := ping.AddRateTo(rate, ping.PingResults{})
		assert.Check(t, is.Equal(step.ExpectedPeriod, result.Period), "step %d", i)
		assert.Check(t, is.Equal(step.ExpectedEvent, result.RateEvent), "step %d", i)
	}
}
