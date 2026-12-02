// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build aix || linux || solaris

package pty

import "golang.org/x/sys/unix"

// readTermios is the ioctl that reads a terminal's termios.
const readTermios = unix.TCGETS
