// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2025-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package tabcompletion_test

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	acciping "github.com/Lexer747/acci-ping/cmd/subcommands/acci-ping"
	"github.com/Lexer747/acci-ping/cmd/subcommands/drawframe"
	"github.com/Lexer747/acci-ping/cmd/tab_completion/tabflags"
	"github.com/Lexer747/acci-ping/gui/themes"
	"github.com/Lexer747/acci-ping/utils/sliceutils"
	"gotest.tools/v3/assert"
)

// TestTabCompletion runs the real bash script against the real program, in a temporary folder.
//
//nolint:goconst // constants are not desirable here
func TestTabCompletion(t *testing.T) {
	t.Parallel()
	program := buildAcciPing(t)
	workDir := makeWorkDir(t, "a.pings", "b.pings", "notes.txt", "mine.json", "theme", "caps/c.pings", "caps/t.json")
	run := func(t *testing.T, typed string) []string {
		t.Helper()
		actual, _ := runScript(t, workDir, program, typed)
		return actual
	}
	acciPingFlags := nonDebugFlags(acciping.GetFlags(nil).FlagSet)
	drawframeFlags := nonDebugFlags(drawframe.GetFlags(nil).FlagSet)
	drawframeFiles := []string{"a.pings", "b.pings", "caps"}
	themeChoices := slices.Concat(themes.GetBuiltInNames(), []string{"mine.json"})

	t.Run("<tab>", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping "), slices.Concat([]string{"drawframe", "rawdata", "ping", "version"}, acciPingFlags))
	})
	t.Run("start drawframe", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping d"), []string{"drawframe"})
	})
	t.Run("start drawframe 2", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping draw"), []string{"drawframe"})
	})
	t.Run("start version", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping v"), []string{"version"})
	})
	t.Run("start -", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -"), acciPingFlags)
	})
	t.Run("start drawframe <tab>", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe "), slices.Concat(drawframeFlags, drawframeFiles))
	})
	t.Run("start drawframe -t", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe -t"), []string{"-term-size", "-theme"})
	})
	t.Run("start <random>", func(t *testing.T) {
		t.Parallel()
		start := sliceutils.TakeRandom(boolFlags(acciping.GetFlags(nil).FlagSet))
		assertEqual(t, run(t, "acci-ping "+start+" "), sliceutils.Remove(acciPingFlags, start))
	})
	t.Run("start -file foobar.txt <random>", func(t *testing.T) {
		t.Parallel()
		start := sliceutils.TakeRandom(boolFlags(acciping.GetFlags(nil).FlagSet))
		assertEqual(t, run(t, "acci-ping -file foobar.txt "+start+" "), sliceutils.Remove(acciPingFlags, start, "-file"))
	})
	t.Run("start -theme", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme "), themeChoices)
	})
	t.Run("start -theme c", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme c"), []string{"complex"})
	})
	t.Run("-<tab> drawframe", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -| drawframe"), acciPingFlags)
	})

	// The remaining tests assert the correct behaviour for known bugs, each one fails until the bug is fixed.

	// Bug 1: bash splits words on '=' and ':' as well as spaces.
	t.Run("-theme=<tab>", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme="), themeChoices)
	})
	t.Run("-theme=d", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme=d"), []string{"dark"})
	})
	t.Run("-theme=dark -f", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme=dark -f"), []string{"-file", "-follow"})
	})
	t.Run("-url a:b -f", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -url a:b -f"), []string{"-file", "-follow"})
	})
	// Bug 2: repeated spaces.
	t.Run("double space d", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping  d"), []string{"drawframe"})
	})
	t.Run("double space drawframe -t", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping  drawframe -t"), []string{"-term-size", "-theme"})
	})
	// Bug 3: the cursor is not on the last word.
	t.Run("drawframe -t<tab> a.pings", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe -t| a.pings"), []string{"-term-size", "-theme"})
	})
	// Bug 4: only the working dir is searched.
	t.Run("drawframe caps/", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe caps/"), []string{"caps/c.pings"})
	})
	t.Run("drawframe ./a", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe ./a"), []string{"./a.pings"})
	})
	t.Run("-theme caps/", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme caps/"), []string{"caps/t.json"})
	})
	// Bug 5: file names with spaces are split into many suggestions.
	t.Run("rawdata my", func(t *testing.T) {
		t.Parallel()
		actual, _ := runScript(t, makeWorkDir(t, "my capture.pings"), program, "acci-ping rawdata my")
		assertEqual(t, actual, []string{"my capture.pings"})
	})
	// Bug 6: flags are suggested as the value of another flag.
	t.Run("start -file", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -file "), []string{"a.pings", "b.pings"})
	})
	t.Run("start -url", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -url "), []string{})
	})
	t.Run("start -pings-per-minute", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -pings-per-minute "), []string{})
	})
	t.Run("start ping -n", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping ping -n "), []string{})
	})
	// Bug 7: a word without a dash is treated as a flag.
	t.Run("-file theme <tab>", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -file theme "), sliceutils.Remove(acciPingFlags, "-file"))
	})
	// Bug 8: flags are suggested after go has stopped parsing them.
	t.Run("drawframe a.pings <tab>", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe a.pings "), drawframeFiles)
	})
	t.Run("drawframe -- <tab>", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping drawframe -- "), drawframeFiles)
	})
	// Bug 9: flags can start with a double dash.
	t.Run("start --the", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping --the"), []string{"--theme"})
	})
	t.Run("start --theme", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping --theme "), themeChoices)
	})
	// Bug 10: the program is run by its path and isn't on the PATH.
	t.Run("not on PATH", func(t *testing.T) {
		t.Parallel()
		actual, stderr := runScript(t, program, t.TempDir(), "./acci-ping d")
		assert.Check(t, stderr == "", "stderr is printed over the prompt: %s", stderr)
		assertEqual(t, actual, []string{"drawframe"})
	})
	// Bug 11: the install command in the script copies a file which doesn't exist.
	t.Run("install command", func(t *testing.T) {
		t.Parallel()
		script, err := os.ReadFile("acci-ping")
		assert.NilError(t, err)
		assert.Assert(t, !strings.Contains(string(script), "cmd/tab-completion/"), "folder is cmd/tab_completion/")
	})
	// Bug 12: checks the source, because the log file is only made when the debug constant is changed.
	t.Run("debug log path", func(t *testing.T) {
		t.Parallel()
		source, err := os.ReadFile("tab_completion.go")
		assert.NilError(t, err)
		assert.Assert(t, !strings.Contains(string(source), `"/home/`), "path only exists on one machine")
	})
}

// buildAcciPing returns a new folder containing the real program.
func buildAcciPing(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	//nolint:gosec // all the inputs are from this test
	build := exec.CommandContext(t.Context(),
		"go", "build", "-o", filepath.Join(dir, "acci-ping"), "github.com/Lexer747/acci-ping")
	out, err := build.CombinedOutput()
	assert.NilError(t, err, "%s", out)
	return dir
}

// makeWorkDir returns a new folder containing the given empty files.
func makeWorkDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, file := range files {
		path := filepath.Join(dir, file)
		assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		assert.NilError(t, os.WriteFile(path, nil, 0o600))
	}
	return dir
}

// callScript sets the variables which bash gives to a completion function, then prints a suggestion per line.
const callScript = `source "$1"; COMP_CWORD=$2; COMP_POINT=$3; COMP_LINE=$4; shift 4
COMP_WORDS=("$@")
_acci-ping "$1" "${COMP_WORDS[COMP_CWORD]}" "${COMP_WORDS[COMP_CWORD-1]}"
printf '%s\n' "${COMPREPLY[@]}"`

// runScript calls the bash completion function from [workDir], with only [path] on the PATH. [typed] is what
// the user has typed, with an optional '|' for the position of the cursor when it's not at the end.
func runScript(t *testing.T, workDir, path, typed string) (choices []string, stderr string) {
	t.Helper()
	script, err := filepath.Abs("acci-ping")
	assert.NilError(t, err)
	before, after, _ := strings.Cut(typed, "|")
	words := splitWords(before)
	if strings.HasSuffix(before, " ") {
		words = append(words, "")
	}
	args := slices.Concat(
		[]string{"--norc", "-c", callScript, "bash", script},
		[]string{strconv.Itoa(len(words) - 1), strconv.Itoa(len(before)), before + after},
		words,
		splitWords(after),
	)
	cmd := exec.CommandContext(t.Context(), "bash", args...)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "PATH="+path)
	var errOut strings.Builder
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	assert.NilError(t, err, errOut.String())
	choices = strings.Split(string(out), "\n")
	return sliceutils.Remove(choices, ""), errOut.String()
}

var bashWord = regexp.MustCompile(`[=:]+|[^ =:]+`)

// splitWords splits in the same way bash does for COMP_WORDS, quotes and escapes are not supported.
func splitWords(line string) []string {
	return bashWord.FindAllString(line, -1)
}

func assertEqual(t *testing.T, actual, expected []string) {
	t.Helper()
	actual, expected = slices.Sorted(slices.Values(actual)), slices.Sorted(slices.Values(expected))
	assert.Check(t, slices.Equal(actual, expected), "\n     got %q\nexpected %q", actual, expected)
}

func nonDebugFlags(fs *tabflags.FlagSet) []string {
	names := []string{}
	fs.VisitAll(func(f *flag.Flag) {
		if !strings.HasPrefix(f.Name, "debug") {
			names = append(names, "-"+f.Name)
		}
	})
	return names
}

// boolFlags are the non debug flags which don't need a value.
func boolFlags(fs *tabflags.FlagSet) []string {
	return sliceutils.Filter(nonDebugFlags(fs), func(name string) bool {
		b, ok := fs.Lookup(strings.TrimPrefix(name, "-")).Value.(interface{ IsBoolFlag() bool })
		return ok && b.IsBoolFlag()
	})
}
