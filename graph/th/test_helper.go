// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package th

import (
	"os"
	"testing"

	"github.com/Lexer747/acci-ping/graph/data"
	"gotest.tools/v3/assert"
)

func GetFromFile(tb testing.TB, FileName string) *data.Data {
	tb.Helper()
	f, err := os.OpenFile(FileName, os.O_RDONLY, 0)
	assert.NilError(tb, err)
	defer f.Close()
	d, err := data.ReadData(f)
	assert.NilError(tb, err)
	return d
}
