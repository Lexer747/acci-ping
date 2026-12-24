// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package files_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Lexer747/acci-ping/files"
	"github.com/Lexer747/acci-ping/graph/data"
	"github.com/Lexer747/acci-ping/utils/errors"
	"gotest.tools/v3/assert"
)

func TestUnsupportedVersion(t *testing.T) {
	t.Parallel()
	t.Run("Newer",
		UnsupportedVersionTest{
			Version:       0xff,
			ExpectedError: "please upgrade acci-ping to read this file",
		}.Run,
	)
	t.Run("Invalid",
		UnsupportedVersionTest{
			Version:       0,
			ExpectedError: "the file may be corrupt",
		}.Run,
	)
}

type UnsupportedVersionTest struct {
	ExpectedError string
	Version       byte
}

func (test UnsupportedVersionTest) Run(t *testing.T) {
	t.Parallel()
	const url = "www.google.com"
	path, raw := writeWithVersion(t, url, test.Version)

	_, _, err := files.LoadOrCreateFile(path, url)
	assert.ErrorContains(t, err, test.ExpectedError)
	assert.ErrorContains(t, err, path)
	var unsupported *data.UnsupportedVersionError
	assert.Assert(t, errors.As(err, &unsupported))
	assert.Equal(t, test.Version, unsupported.Version)

	_, err = data.ReadData(bytes.NewReader(raw))
	assert.ErrorContains(t, err, test.ExpectedError)

	// The file must never be modified when we can't read it.
	after, err := os.ReadFile(path)
	assert.NilError(t, err)
	assert.DeepEqual(t, raw, after)
}

// writeWithVersion creates an otherwise valid '.pings' file which claims to be the given version.
func writeWithVersion(t *testing.T, url string, version byte) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	assert.NilError(t, data.NewData(url).AsCompact(&b))
	raw := b.Bytes()
	raw[1] = version // byte 0 is the [data.DataID]
	path := filepath.Join(t.TempDir(), "test.pings")
	assert.NilError(t, os.WriteFile(path, raw, 0o600))
	return path, raw
}
