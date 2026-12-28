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

package containermanager_test

import (
	"fmt"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/containermanager"
)

// runExitError runs script with sh and returns the *exec.ExitError it fails with.
func runExitError(t *testing.T, script string) *exec.ExitError {
	t.Helper()

	var execErr *exec.ExitError
	require.ErrorAs(t, exec.CommandContext(t.Context(), "sh", "-c", script).Run(), &execErr)

	return execErr
}

func TestExitErrorCode(t *testing.T) {
	exitErr := &containermanager.ExitError{Err: runExitError(t, "exit 42")}

	assert.Equal(t, 42, exitErr.Code())
	assert.EqualError(t, exitErr, "exit status 42")
}

func TestExitErrorCodeSignal(t *testing.T) {
	exitErr := &containermanager.ExitError{Err: runExitError(t, "kill -TERM $$")}

	// Same convention as a shell for a child killed by a signal.
	assert.Equal(t, 128+15, exitErr.Code())
}

func TestExitErrorUnwrap(t *testing.T) {
	execErr := runExitError(t, "exit 3")
	err := fmt.Errorf("failed to enter the container: %w", &containermanager.ExitError{Err: execErr})

	var exitErr *containermanager.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.Code())

	// The *exec.ExitError stays reachable.
	assert.ErrorIs(t, err, execErr)
}
