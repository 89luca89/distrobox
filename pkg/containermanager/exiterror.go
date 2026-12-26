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
	"errors"
	"os/exec"
	"syscall"
)

// ExitError reports the exit status of the command that `distrobox enter`
// ran inside the container. The shell implementation exec'ed the container
// manager, so the caller saw that status unchanged; enter and ephemeral exit
// with Code instead of turning it into a generic failure.
type ExitError struct {
	Code int
	Err  error
}

// NewExitError wraps the error returned by the container manager's `exec`
// in an ExitError when the container manager exited with a status. Other
// errors (it could not be started at all, ...) are returned unchanged.
func NewExitError(err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}

	code := exitErr.ExitCode()
	if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		// Same convention as a shell for a child killed by a signal.
		code = 128 + int(status.Signal())
	}

	return &ExitError{Code: code, Err: err}
}

func (e *ExitError) Error() string {
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error {
	return e.Err
}
