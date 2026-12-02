// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package pty

import (
	"runtime"
	"slices"
	"strings"
)

// Term is the TERM a process on a pseudo-terminal gets. xterm-256color's
// terminfo entry is on every host, unlike the emulator's own
// (xterm-ghostty), so a program reads the same capabilities wherever it
// runs, and finds the rest with queries the terminal answers.
const Term = "xterm-256color"

// Env returns env with TERM and COLORTERM added when it leaves them out:
// [Term], and "truecolor".
func Env(env []string) []string {
	out := slices.Clip(env)
	if !slices.ContainsFunc(env, func(kv string) bool { return hasKey(kv, "TERM") }) {
		out = append(out, "TERM="+Term)
	}
	if !slices.ContainsFunc(env, func(kv string) bool { return hasKey(kv, "COLORTERM") }) {
		out = append(out, "COLORTERM=truecolor")
	}
	return out
}

// hostTerminal are the variables that describe the host's terminal, its
// multiplexer, or override the color support a program finds, which a
// program on a pseudo-terminal would otherwise take as its own. A name
// ending in "*" is a prefix.
var hostTerminal = []string{
	"TERM", "COLORTERM", "COLORFGBG", "COLUMNS", "LINES", "WINDOWID",
	"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM_SESSION_ID", "TERMINAL_EMULATOR",
	"LC_TERMINAL", "LC_TERMINAL_VERSION", "VTE_VERSION", "WT_SESSION", "WT_PROFILE_ID",
	"ALACRITTY_*", "GHOSTTY_*", "ITERM_*", "KITTY_*", "KONSOLE_*", "WEZTERM_*",
	"TMUX", "TMUX_PANE", "STY", "ZELLIJ*",
	"NO_COLOR", "FORCE_COLOR", "CLICOLOR", "CLICOLOR_FORCE",
}

// Host returns the host's environment env, as [os.Environ] returns it,
// for a process on a pseudo-terminal: without the variables that describe
// the host's terminal, and on Unix, with a UTF-8 character type when its
// locale has none, since the terminal decodes UTF-8.
func Host(env []string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		key, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(hostTerminal, func(name string) bool {
			if prefix, ok := strings.CutSuffix(name, "*"); ok {
				return len(key) >= len(prefix) && envKey(key[:len(prefix)], prefix)
			}
			return envKey(key, name)
		})
	})
	if runtime.GOOS == "windows" || utf8Locale(out) {
		return out
	}
	// LC_ALL overrides LC_CTYPE, so it is the one to change when set. C, the
	// usual one without UTF-8, is the same as C.UTF-8 but for the character
	// type.
	if envValue(out, "LC_ALL") != "" {
		return append(out, "LC_ALL="+utf8CType())
	}
	return append(out, "LC_CTYPE="+utf8CType())
}

// utf8Locale reports whether the locale env sets has a UTF-8 character
// type: LC_ALL, else LC_CTYPE, else LANG, as setlocale picks.
func utf8Locale(env []string) bool {
	locale := envValue(env, "LC_ALL")
	if locale == "" {
		locale = envValue(env, "LC_CTYPE")
	}
	if locale == "" {
		locale = envValue(env, "LANG")
	}
	locale = strings.ToLower(locale)
	return strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8")
}

// utf8CType returns a UTF-8 locale the host has: "en_US.UTF-8" on macOS,
// which has no C.UTF-8, and "C.UTF-8" elsewhere.
func utf8CType() string {
	if runtime.GOOS == "darwin" {
		return "en_US.UTF-8"
	}
	return "C.UTF-8"
}

// hasKey reports whether kv sets the environment variable name.
func hasKey(kv, name string) bool {
	key, _, _ := strings.Cut(kv, "=")
	return envKey(key, name)
}

// envKey reports whether the environment variable key is name, ignoring
// case on Windows, as its environment does.
func envKey(key, name string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(key, name)
	}
	return key == name
}

// envValue returns the value of the last name in env, which is the one a
// process sees.
func envValue(env []string, name string) string {
	var value string
	for _, kv := range env {
		if key, v, ok := strings.Cut(kv, "="); ok && envKey(key, name) {
			value = v
		}
	}
	return value
}
