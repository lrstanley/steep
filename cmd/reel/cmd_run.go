// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"getsteep.dev/steep/cmd/reel/internal/play"
	"getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/reel"
)

// TapeFlags are how tapes are read.
type TapeFlags struct {
	Deny []string `name:"deny" sep:"," placeholder:"COMMAND,..." help:"Make tapes that use these commands fail, such as Env,Source,Require for tapes you do not trust."`
	Skip []string `name:"skip" sep:"," placeholder:"COMMAND,..." help:"Ignore these commands, such as Screenshot."`
}

// compile parses and compiles the tape at path, with opts.
func (f TapeFlags) compile(path string, opts ...play.CompileOption) (*play.Tape, error) {
	opts = append(opts,
		play.WithCommands(func(cmds tape.Commands) {
			for _, name := range f.Deny {
				cmds[name] = tape.Fail
			}
			for _, name := range f.Skip {
				cmds[name] = tape.Skip
			}
		}),
		play.WithReport(func(cmd tape.Command, action tape.Action) {
			if action == tape.Skip {
				warnf("%s: skipped %s", cmd.Name.Pos, cmd.Name.Text)
			}
		}),
	)
	return play.ParseFile(path, opts...)
}

// RunCmd runs tapes.
type RunCmd struct {
	TapeFlags   `embed:""`
	RenderFlags `embed:""`

	Tapes []string `arg:"" placeholder:"TAPE" help:"Tapes to run, in order."`
}

// Run runs each tape, and stops at the first that fails.
func (c *RunCmd) Run(ctx context.Context) error {
	for _, path := range c.Tapes {
		if err := c.run(ctx, path); err != nil {
			return err
		}
	}
	return nil
}

func (c *RunCmd) run(ctx context.Context, path string) error {
	tp, err := c.compile(path)
	if err != nil {
		return err
	}
	err = c.Validate()
	if err != nil {
		return err
	}
	outputs, err := c.files()
	if err != nil {
		return err
	}
	fx, err := c.effects()
	if err != nil {
		return err
	}
	lim, err := c.limits()
	if err != nil {
		return err
	}
	res, err := tp.Run(ctx,
		play.WithLook(c.Look),
		play.WithProfile(reel.Profile{Outputs: outputs, Effects: fx, Encode: c.encode(), Vars: tapeVars(c.Vars, path), Limits: lim}),
	)
	for _, w := range res.Warnings {
		warnf("%s", w)
	}
	if err != nil {
		return err
	}
	vars, err := res.Timeline.PathVars(res.Profile.Vars)
	if err != nil {
		return err
	}
	for _, f := range res.Profile.Outputs {
		for _, p := range writtenPaths(f, vars) {
			fmt.Fprintf(os.Stderr, "%s: wrote %s\n", path, p)
		}
	}
	return nil
}

// writtenPaths are the files output f was written to: one per mark for an
// output of marks, such as a tape's Screenshots, with each label written as
// reel writes it for {mark}. An output with MarkMatch keeps its {mark}, as
// which marks it matched is not known here.
func writtenPaths(f reel.File, vars map[string]string) []string {
	if len(f.Marks) == 0 || len(f.MarkMatch) > 0 {
		if p, err := reel.ExpandPath(f.Path, vars); err == nil {
			return []string{p}
		}
		return []string{f.Path}
	}
	paths := make([]string, 0, len(f.Marks))
	markVars := maps.Clone(vars)
	for _, label := range f.Marks {
		// As reel replaces the characters Windows doesn't allow in a name.
		markVars["mark"] = strings.Map(func(r rune) rune {
			if r < ' ' || strings.ContainsRune(`<>:"|?*`, r) {
				return '-'
			}
			return r
		}, label)
		p, err := reel.ExpandPath(f.Path, markVars)
		if err != nil {
			p = f.Path
		}
		paths = append(paths, p)
	}
	return paths
}

// tapeVars returns vars with {tape}, the tape's file name without its
// extension, so one -o can name the outputs of several tapes.
func tapeVars(vars map[string]string, path string) map[string]string {
	out := map[string]string{"tape": strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	maps.Copy(out, vars)
	return out
}
