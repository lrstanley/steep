// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"io"

	"getsteep.dev/steep/cmd/reel/internal/tape"
)

// leafErrors returns the errors err joins, with [errors.Join] or the
// like, in order and at any depth, or err alone.
func leafErrors(err error) []error {
	if err == nil {
		return nil
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var out []error
	for _, e := range joined.Unwrap() {
		out = append(out, leafErrors(e)...)
	}
	return out
}

// writeDiagnostic writes err, an error or warning as kind says, as
// compilers do: "file:line:col: kind: message" for a [*tape.Error] at a
// position, and "path: kind: message", with the path of the tape, for any
// other.
func writeDiagnostic(w io.Writer, path, kind string, err error) {
	where, msg := path, err.Error()
	if te, ok := errors.AsType[*tape.Error](err); ok {
		msg = te.Err.Error()
		if te.Pos.Line > 0 && te.Pos.File != "" {
			where = te.Pos.String()
		} else if te.Pos.Line > 0 {
			where = path + ":" + te.Pos.String()
		}
	}
	fmt.Fprintf(w, "%s: %s: %s\n", where, kind, msg)
}
