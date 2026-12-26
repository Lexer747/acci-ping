// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2025-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package tabcompletion_test

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	acciping "github.com/Lexer747/acci-ping/cmd/subcommands/acci-ping"
	"github.com/Lexer747/acci-ping/cmd/subcommands/drawframe"
	"github.com/Lexer747/acci-ping/cmd/tab_completion/tabflags"
	"github.com/Lexer747/acci-ping/gui/themes"
	"github.com/Lexer747/acci-ping/utils/env"
	"github.com/Lexer747/acci-ping/utils/sliceutils"
	"gotest.tools/v3/assert"
)

// TestTabCompletion runs the real script against the real program, in a temporary folder. The shell is chosen by
// [env.TAB_COMPLETION_SHELL].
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
	insertDir := makeWorkDir(t, "my cap.pings", "caps/t.json", "a folder/x.pings")
	insert := func(t *testing.T, typed string) string {
		t.Helper()
		return insertedText(t, insertDir, program, typed)
	}
	acciPingFlags := nonDebugFlags(acciping.GetFlags(nil).FlagSet)
	drawframeFlags := nonDebugFlags(drawframe.GetFlags(nil).FlagSet)
	drawframeFiles := []string{"a.pings", "b.pings", "caps"}
	themeChoices := slices.Concat(themes.GetBuiltInNames(), []string{"mine.json", "caps"})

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
		assertEqual(t, run(t, "acci-ping -theme c"), []string{"complex", "caps"})
	})
	t.Run("-<tab> drawframe", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -| drawframe"), acciPingFlags)
	})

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
	// Folders are suggested even when only a file is wanted, otherwise the files inside can't be reached.
	t.Run("-theme ca", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme ca"), []string{"caps"})
	})
	t.Run("-theme=ca", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -theme=ca"), []string{"caps"})
	})
	t.Run("-file ca", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping -file ca"), []string{"caps"})
	})
	t.Run("rawdata ca", func(t *testing.T) {
		t.Parallel()
		assertEqual(t, run(t, "acci-ping rawdata ca"), []string{"caps"})
	})
	t.Run("files before folders", func(t *testing.T) {
		t.Parallel()
		// Not [assertEqual] because the order matters.
		actual, _ := runScript(t, makeWorkDir(t, "a/x.pings", "b.pings", "c/x.pings", "d.pings"), program, "acci-ping rawdata -- ")
		assert.DeepEqual(t, actual, []string{"b.pings", "d.pings", "a", "c"})
	})
	// The shell escapes the suggestion and adds a space or slash after it.
	t.Run("insert drawframe", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping draw"), "acci-ping drawframe ")
	})
	t.Run("insert -theme ca", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping -theme ca"), "acci-ping -theme caps/")
	})
	t.Run("insert -theme=ca", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping -theme=ca"), "acci-ping -theme=caps/")
	})
	t.Run("insert -theme=da", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping -theme=da"), "acci-ping -theme=dark ")
	})
	t.Run("insert -theme=caps/", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping -theme=caps/"), "acci-ping -theme=caps/t.json ")
	})
	t.Run("insert -theme ~/ca", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping -theme ~/ca"), "acci-ping -theme ~/caps/")
	})
	t.Run("insert -theme ~/caps/", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping -theme ~/caps/"), "acci-ping -theme ~/caps/t.json ")
	})
	t.Run("insert file with a space", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "acci-ping rawdata my"), `acci-ping rawdata my\ cap.pings `)
	})
	t.Run("insert quoted file", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, `acci-ping rawdata "my`), `acci-ping rawdata "my cap.pings" `)
	})
	t.Run("insert from folder with a space", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, `acci-ping rawdata a\ folder/`), `acci-ping rawdata a\ folder/x.pings `)
	})
	t.Run("insert second command", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, insert(t, "true; acci-ping -file x.p -th"), "true; acci-ping -file x.p -theme ")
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
		assertEqual(t, run(t, "acci-ping -file "), []string{"a.pings", "b.pings", "caps"})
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

// runScript gets the suggestions from [workDir], with only [path] on the PATH. [typed] is what the user has
// typed, with an optional '|' for the position of the cursor when it's not at the end.
func runScript(t *testing.T, workDir, path, typed string) (choices []string, stderr string) {
	t.Helper()
	before, after, _ := strings.Cut(typed, "|")
	if env.TAB_COMPLETION_SHELL() == env.Zsh {
		choices, _ = runZsh(t, workDir, path, before, after)
		return choices, ""
	}
	script, err := filepath.Abs("acci-ping")
	assert.NilError(t, err)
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

// zshrc presses tab as soon as the first prompt is ready. The real compadd is still called, but it's wrapped to
// record which of the suggestions zsh accepted.
//
//   - zsh calls [zle-line-init] when it's ready for input.
//   - [compadd] with -O only stores the matches, it doesn't suggest them.
//   - .zshrc is read from [ZDOTDIR].
//
// [zle-line-init]: https://zsh.sourceforge.io/Doc/Release/Zsh-Line-Editor.html#Special-Widgets
// [compadd]: https://zsh.sourceforge.io/Doc/Release/Completion-Widgets.html#Completion-Builtin-Commands
// [ZDOTDIR]: https://zsh.sourceforge.io/Doc/Release/Files.html#Startup_002fShutdown-Files
const zshrc = `source "$TEST_SCRIPT"
typeset -a accepted
compadd() {
	local -a matches
	builtin compadd -O matches "$@"
	local match
	for match in "${matches[@]}"; do accepted+=("${IPREFIX##*=}$match"); done
	builtin compadd "$@"
}
zle-line-init() {
	LBUFFER=$TEST_BEFORE RBUFFER=$TEST_AFTER
	zle complete-word
	print -r -- "$BUFFER" > "$ZDOTDIR/result"
	print -rl -- "${accepted[@]}" >> "$ZDOTDIR/result"
	exit
}
zle -N zle-line-init
`

// zshTerminal starts an interactive zsh in a new terminal using [zpty], then waits for it to exit.
//
// [zpty]: https://zsh.sourceforge.io/Doc/Release/Zsh-Modules.html#The-zsh_002fzpty-Module
const zshTerminal = `zmodload zsh/zpty && zpty child "${(q)1}" -d -i && while zpty -r child output; do :; done`

// runZsh presses tab in a real interactive zsh using [zshrc], returning the suggestions and the whole line afterwards.
func runZsh(t *testing.T, workDir, path, before, after string) (choices []string, line string) {
	t.Helper()
	script, err := filepath.Abs("acci-ping")
	assert.NilError(t, err)
	zsh, err := exec.LookPath("zsh")
	assert.NilError(t, err)
	configDir := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(configDir, ".zshrc"), []byte(zshrc), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, zsh, "-f", "-c", zshTerminal, "zsh", zsh)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "PATH="+path, "HOME="+workDir, "ZDOTDIR="+configDir, "TERM=vt100",
		"TEST_SCRIPT="+script, "TEST_BEFORE="+before, "TEST_AFTER="+after)
	out, err := cmd.CombinedOutput()
	result, readErr := os.ReadFile(filepath.Join(configDir, "result"))
	assert.NilError(t, readErr, "zsh: %v %s", err, out)
	line, suggestions, _ := strings.Cut(string(result), "\n")
	return sliceutils.Remove(strings.Split(suggestions, "\n"), ""), line
}

// bashrc replaces the program with a function which saves the line it was called from. The completion script isn't
// affected because it only looks for programs.
const bashrc = `source "$TEST_SCRIPT"
acci-ping() { history 1 > "$TEST_RESULT"; }
`

// insertedText returns the whole line after pressing tab at the end of [typed]. The home folder is [workDir].
func insertedText(t *testing.T, workDir, path, typed string) string {
	t.Helper()
	if env.TAB_COMPLETION_SHELL() == env.Zsh {
		_, line := runZsh(t, workDir, path, typed, "")
		return line
	}
	script, err := filepath.Abs("acci-ping")
	assert.NilError(t, err)
	configDir := t.TempDir()
	rcFile, resultFile := filepath.Join(configDir, "bashrc"), filepath.Join(configDir, "result")
	assert.NilError(t, os.WriteFile(rcFile, []byte(bashrc), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--rcfile", rcFile, "-i")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "PATH="+path, "HOME="+workDir, "TERM=dumb", "HISTFILE=", "HISTCONTROL=",
		"HISTTIMEFORMAT=", "INPUTRC=/dev/null", "TEST_SCRIPT="+script, "TEST_RESULT="+resultFile)
	// An interactive bash takes over the terminal running the tests unless it's in a new session.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// The marker shows if there's a space at the end, bash would remove it otherwise.
	const marker = "END"
	cmd.Stdin = strings.NewReader(typed + "\t" + marker + "\nexit\n")
	out, err := cmd.CombinedOutput()
	result, readErr := os.ReadFile(resultFile)
	assert.NilError(t, readErr, "bash: %v %s", err, out)
	line := historyNumber.ReplaceAllString(strings.TrimSuffix(string(result), "\n"), "")
	return strings.TrimSuffix(line, marker)
}

var historyNumber = regexp.MustCompile(`^ *[0-9]+  `)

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
