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

const url = "www.google.com"

// writeWithVersion creates an otherwise valid '.pings' file which claims to be the given version.
func writeWithVersion(t *testing.T, version byte) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	assert.NilError(t, data.NewData(url).AsCompact(&b))
	raw := b.Bytes()
	raw[1] = version // byte 0 is the [data.DataID]
	path := filepath.Join(t.TempDir(), "test.pings")
	assert.NilError(t, os.WriteFile(path, raw, 0o600))
	return path, raw
}

func TestUnsupportedVersion(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		expected string
		version  byte
	}{
		"newer":   {version: 0xff, expected: "please upgrade acci-ping to read this file"},
		"invalid": {version: 0, expected: "the file may be corrupt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path, raw := writeWithVersion(t, test.version)

			_, _, err := files.LoadOrCreateFile(path, url)
			assert.ErrorContains(t, err, test.expected)
			assert.ErrorContains(t, err, path)
			var unsupported *data.UnsupportedVersionError
			assert.Assert(t, errors.As(err, &unsupported))
			assert.Equal(t, test.version, unsupported.Version)

			_, err = data.ReadData(bytes.NewReader(raw))
			assert.ErrorContains(t, err, test.expected)

			// The file must never be modified when we can't read it.
			after, err := os.ReadFile(path)
			assert.NilError(t, err)
			assert.DeepEqual(t, raw, after)
		})
	}
}
