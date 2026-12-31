// SPDX-License-Identifier: GPL-3.0-only
//
// This file is part of the distrobox project:
//    https://github.com/89luca89/distrobox
//
// Copyright (C) 2021 distrobox contributors
//
// distrobox is free software; you can redistribute it and/or modify it
// under the terms of the GNU General Public License version 3
// as published by the Free Software Foundation.
//
// distrobox is distributed in the hope that it will be useful, but
// WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
// General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with distrobox; if not, see <http://www.gnu.org/licenses/>.

package containermanager

import (
	"os/exec"
	"syscall"
)

// ExitError is returned by Enter when the command it ran in the container
// exited with a non-zero status. The shell implementation exec'ed the
// container manager, so the caller saw that status unchanged; enter and
// ephemeral exit with Code to keep doing so.
type ExitError struct {
	Err *exec.ExitError
}

// Code returns the status the container manager's exec exited with, or
// 128+N if it was killed by signal N, as a shell reports it.
func (e *ExitError) Code() int {
	if status, ok := e.Err.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}

	return e.Err.ExitCode()
}

func (e *ExitError) Error() string {
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error {
	return e.Err
}
