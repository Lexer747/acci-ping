// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2025-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

//nolint:staticcheck
package tabcompletion

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Lexer747/acci-ping/cmd/tab_completion/tabflags"
	"github.com/Lexer747/acci-ping/utils/check"
	"github.com/Lexer747/acci-ping/utils/errors"
	"github.com/Lexer747/acci-ping/utils/exit"
	"github.com/Lexer747/acci-ping/utils/sliceutils"
)

const debug = false

const AutoCompleteString = "b2827fc8fc8c8267cb15f5a925de7e4712aa04ef2fbd43458326b595d66a36d9" // sha256 of `autoCompleteString`

type Command struct {
	Fs  *tabflags.FlagSet
	Cmd string
}

// Run will for a given command line input, write to stdout the autocomplete suggestion for the input [base]
// and subcommands.
func Run(args []string, base Command, subCommands []Command) {
	if debug {
		cleanup := makeLogFile()
		defer cleanup()
	} else {
		h := slog.DiscardHandler
		slog.SetDefault(slog.New(h))
	}
	// Catch panic's in the case of a mistake in this algorithm simply return no autocomplete suggestions.
	defer func() {
		if recovered := recover(); recovered != nil {
			if err, ok := recovered.(error); ok {
				tabExitFailure(errors.Wrap(err, "panicked"))
			} else {
				slog.Error("caught panic", "recovered", recovered)
				tabExitFailure(errors.Errorf("panicked"))
			}
		}
	}()
	slog.Debug("auto complete called with", "args", args)

	// The available args to this program are agreed by the stub script provided by this repo:
	// cmd/tab_completion/acci-ping, if these are not provided this sub command won't be called and no auto
	// completion provided. They are: the program name, [AutoCompleteString], $COMP_WORDBREAKS and then
	// $COMP_LINE up to the cursor.
	if len(args) != 4 {
		tabExitFailure(errors.Errorf("unexpected number of args %d, is the installed bash script out of date?", len(args)))
		return
	}
	line := parseLine(args[3], args[2])
	slog.Debug("inputs", "line", line)
	result, err := getChoices(line, base, subCommands)
	slog.Debug("results", "result", result, "err", err)
	if err != nil {
		tabExitFailure(err)
		return
	}
	tabExit(result, line)
}

// suggestions are the possible replacements for the whole of the word being completed.
type suggestions struct {
	names []string
	files []string
}

// getChoices is the workhorse of autocomplete, it's more functional in style in that it should not output
// anything to stdout and instead returns the autocomplete suggestions or error if something went wrong. Note
// that it can have side effects if an autocomplete wants a file as input to it's flag and therefore may read
// the file system.
func getChoices(line commandLine, base Command, cmds []Command) (suggestions, error) {
	words, cur := line.previous, line.current
	// Without a subcommand all the flags belong to the base command.
	command := base
	var names []string
	if len(words) == 0 {
		// Only the first word can be a subcommand, the base flags are also valid here and are added below.
		names = sliceutils.Map(cmds, func(s Command) string { return s.Cmd })
	} else if !strings.HasPrefix(words[0], "-") {
		i := slices.IndexFunc(cmds, func(sc Command) bool { return sc.Cmd == words[0] })
		if i == -1 {
			return suggestions{}, errors.Errorf("No sub command found for %q", words[0])
		}
		command = cmds[i]
		words = words[1:] // only the subcommand's own arguments are left
	}

	parsed := parseFlags(command.Fs, words)
	if parsed.needsValue != "" {
		// "-theme <tab>", only a value for that flag is valid.
		return flagValues(command.Fs, parsed.needsValue, "", cur)
	}
	// Go stops parsing flags at the first positional argument or "--", after that only files are valid.
	if !parsed.finished {
		// "-theme=<tab>", the flag and its value are the same word so the suggestions must include both.
		if name, value, hasValue := strings.Cut(cur, "="); hasValue && strings.HasPrefix(name, "-") {
			return flagValues(command.Fs, flagName(name), name+"=", value)
		}
		names = append(names, flagNames(command.Fs, cur, parsed.alreadySet)...)
	}
	// These are the positional arguments, there are none if the command doesn't want any files.
	files, err := getLocalOptions(command.Fs.Wants(), command.Fs.FileExt(), cur)
	return suggestions{names: filterByPrefix(names, cur), files: files}, err
}

type parsedFlags struct {
	// needsValue is the name of the last flag if its value is the next word, otherwise empty.
	needsValue string
	// alreadySet are the flags which have been used, all with a single dash.
	alreadySet []string
	// finished is true when no more flags can be given.
	finished bool
}

// parseFlags follows the same rules as [flag.FlagSet.Parse], but doesn't set any values and ignores errors.
func parseFlags(fs *tabflags.FlagSet, words []string) parsedFlags {
	var result parsedFlags
	for _, word := range words {
		if result.needsValue != "" {
			result.needsValue = ""
			continue
		}
		if word == "--" || word == "-" || !strings.HasPrefix(word, "-") {
			result.finished = true
			break
		}
		name, _, hasValue := strings.Cut(flagName(word), "=")
		result.alreadySet = append(result.alreadySet, "-"+name)
		if !hasValue && fs.TakesValue(name) {
			result.needsValue = name
		}
	}
	return result
}

// flagName removes the dashes, go accepts either one or two.
func flagName(word string) string {
	return strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-")
}

// flagNames returns the flags which can still be used, with the same number of dashes as [cur].
func flagNames(fs *tabflags.FlagSet, cur string, alreadySet []string) []string {
	includeDebug := strings.HasPrefix(flagName(cur), "d")
	names := fs.GetNames(includeDebug, alreadySet)
	if strings.HasPrefix(cur, "--") {
		return sliceutils.Map(names, func(n string) string { return "-" + n })
	}
	return names
}

// flagValues suggests values for the flag [name], [prefix] is added to the start of every suggestion.
func flagValues(fs *tabflags.FlagSet, name, prefix, value string) (suggestions, error) {
	ac := fs.GetAutoCompleteFor(name)
	if ac == nil {
		return suggestions{}, nil
	}
	files, err := getLocalOptions(ac.Completion, ac.FileExt, value)
	addPrefix := func(s string) string { return prefix + s }
	return suggestions{
		names: sliceutils.Map(filterByPrefix(ac.Choices, value), addPrefix),
		files: sliceutils.Map(files, addPrefix),
	}, err
}

// getLocalOptions searches for the possible continuations of the path [cur], which is relative to the working
// dir. The continuations depend on the parameters passed, see [tabflags.Wants] and for files, further
// filtered by the file extension.
func getLocalOptions(wants tabflags.Wants, fileExt, cur string) ([]string, error) {
	if !wants.WantsFolderOrFile() {
		return nil, nil
	}
	// For "caps/c" read the folder "caps/" and suggest the names starting with "c".
	dir, namePrefix := filepath.Split(cur)
	entries, err := readDir(dir)
	if err != nil {
		return nil, err
	}

	wantsFolder := wants.IsSet(tabflags.Folder)
	wantsAnything := fileExt == "" && !wantsFolder
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, namePrefix) {
			continue
		}
		var include bool
		switch {
		case wantsAnything:
			include = true
		case wantsFolder && entry.IsDir():
			include = true
		default:
			// Without an extension only folders are wanted, so don't match files which have no extension.
			include = fileExt != "" && filepath.Ext(name) == fileExt
		}
		if include {
			// Suggestions replace the whole word so add back the folder. [filepath.Join] would change what the
			// user typed, e.g. removing a leading "./".
			files = append(files, dir+name)
		}
	}
	return files, nil
}

// readDir reads a folder as typed by the user, so it may be empty for the working dir or start with a '~'.
func readDir(dir string) ([]os.DirEntry, error) {
	path := dir
	if rest, inHome := strings.CutPrefix(dir, "~/"); inHome {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.Wrap(err, "failed to find home dir")
		}
		path = filepath.Join(home, rest)
	}
	if path == "" {
		path = "."
	}
	entries, err := os.ReadDir(path)
	return entries, errors.Wrapf(err, "failed to read dir %q", path)
}

func filterByPrefix(options []string, prefix string) []string {
	return sliceutils.Filter(options, func(s string) bool { return strings.HasPrefix(s, prefix) })
}

// commandLine is what the user has typed before the cursor, excluding the program name.
type commandLine struct {
	// current is the word being completed, it's empty if the cursor is after a space.
	current string
	// previous are the complete words before [commandLine.current].
	previous []string
	// replaceFrom is the index into [commandLine.current] from which bash will replace the text, anything
	// before this index must not be part of the suggestions.
	replaceFrom int
}

// parseLine splits [line] into words in the way a shell does, removing quotes and backslashes. Bash itself
// further splits words by [wordBreaks] (e.g. '=' and ':') but only when choosing which text to replace.
func parseLine(line, wordBreaks string) commandLine {
	var words []string
	var word strings.Builder
	var quote rune
	inWord, escaped := false, false
	replaceFrom := 0
	for _, r := range line {
		isSpace := r == ' ' || r == '\t' || r == '\n'
		switch {
		case escaped:
			escaped = false
			if quote == '"' && !strings.ContainsRune("\"\\$`", r) {
				word.WriteRune('\\')
			}
			word.WriteRune(r)
		case r == '\\' && quote != '\'':
			escaped, inWord = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
			replaceFrom = word.Len()
		case isSpace:
			if inWord {
				words = append(words, word.String())
			}
			word.Reset()
			inWord, replaceFrom = false, 0
		default:
			inWord = true
			if r == '@' && strings.ContainsRune(wordBreaks, r) {
				// Unlike the others, bash includes the '@' in the text to replace.
				replaceFrom = word.Len()
			}
			word.WriteRune(r)
			if r != '@' && strings.ContainsRune(wordBreaks, r) {
				replaceFrom = word.Len()
			}
		}
	}
	if len(words) > 0 {
		words = words[1:] // the program name
	}
	return commandLine{previous: words, current: word.String(), replaceFrom: replaceFrom}
}

// tabExit prints the format expected by cmd/tab_completion/acci-ping, the first line is "filenames" if bash
// should treat the suggestions as files (escaping spaces and adding a slash to folders). Then every
// suggestion is on its own line.
func tabExit(result suggestions, line commandLine) {
	kind := "words"
	if len(result.files) > 0 {
		kind = "filenames"
	}
	fmt.Fprintln(os.Stdout, kind)
	for _, s := range slices.Concat(result.names, result.files) {
		fmt.Fprintln(os.Stdout, s[line.replaceFrom:])
	}
	exit.Success()
}

func tabExitFailure(err error) {
	slog.Error("tabExitFailure", "err", err)
	exit.Success()
}

func makeLogFile() (toDefer func()) {
	f, err := os.CreateTemp("", "acci-ping-tab-completion-*.log")
	check.NoErr(err, "could not create Log file")
	h := slog.NewTextHandler(f, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})
	logger := slog.New(h)
	slog.SetDefault(logger)
	slog.Debug("Logging started")
	return func() {
		slog.Debug("Logging finished, closing")
		check.NoErr(f.Close(), "failed to close log file")
	}
}
