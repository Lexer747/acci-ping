// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2025-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package bugfixes_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Lexer747/acci-ping/utils/check"
	"github.com/Lexer747/acci-ping/utils/env"
	"gotest.tools/v3/assert"
)

//nolint:gochecknoinits
func init() {
	var err error
	path, err = preBuild()
	check.NoErr(err, "could not build acci-ping binary for test")
}

var path string

func preBuild() (string, error) {
	build := exec.CommandContext(context.Background(), "/bin/bash", "./tools/build.sh", "unit-tests")
	build.Dir = "../" + build.Dir
	return "./../out/" + runtime.GOOS + "/" + runtime.GOARCH + "/", build.Run()
}

func TestBugfixes(t *testing.T) {
	t.Parallel()
	f, err := os.Open("./")
	assert.NilError(t, err)
	dirs, err := f.Readdirnames(0)
	assert.NilError(t, err)
	for _, dir := range dirs {
		runTestCase(t, dir)
	}
}

func runTestCase(t *testing.T, dir string) {
	t.Helper()
	reproScript := "./" + dir + "/repro.sh"
	testName := "Bugfixes-'" + reproScript + "'"
	t.Run(testName, func(t *testing.T) {
		t.Parallel()
		_, err := strconv.Atoi(dir)
		if err != nil {
			return
		}
		d, err := os.Open("./" + dir)
		assert.NilError(t, err)
		results, err := d.Readdirnames(0)
		assert.NilError(t, err)
		runScriptAndAssert(t, reproScript, parseTestType(t, results, dir, testName))
	})
}

func parseTestType(t *testing.T, results []string, dir string, testName string) testType {
	t.Helper()
	for _, r := range results {
		if r == "test-type" {
			testFile, err := os.Open("./" + dir + "/" + r)
			assert.NilError(t, err)
			return parseFileTestType(t, testFile, testName)
		}
	}
	return none
}

func parseFileTestType(t *testing.T, testFile io.Reader, testName string) testType {
	t.Helper()
	bs, err := io.ReadAll(testFile)
	assert.NilError(t, err)
	switch string(bs) {
	case "panic":
		return panicAssert
	case "success":
		return successAssert
	default:
		slog.Debug("No assert done for " + testName)
	}
	return none
}

func runScriptAndAssert(t *testing.T, reproScript string, testType testType) {
	t.Helper()
	// (G204) this a directly controlled part of the repo in a test not a security risk
	cmd := exec.CommandContext(context.Background(), "/bin/bash", reproScript) //nolint:gosec
	output := strings.Builder{}
	cmd.Stdout = &output
	cmd.Stderr = &output
	cmd.Env = env.AddTo_PATH(os.Environ(), path)
	err := cmd.Run()
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == unsupportedExitCode {
		t.Skipf("%s is unsupported on this machine: %s", reproScript, output.String())
	}
	switch testType {
	case none:
	case panicAssert:
		if err != nil {
			outputCompleted := output.String()
			assert.Assert(
				t,
				!strings.Contains(outputCompleted, "panic"),
				"Expected *NO* panic message from repro case: %s. Got:\n %s",
				reproScript,
				outputCompleted,
			)
		}
	case successAssert:
		assert.NilError(t, err, "Expected repro case: %s to succeed. Got:\n %s", reproScript, output.String())
	}
}

type testType int

const (
	none testType = iota
	panicAssert
	successAssert
)

// unsupportedExitCode is used by scripts to say that this machine isn't capable of running them.
const unsupportedExitCode = 77
