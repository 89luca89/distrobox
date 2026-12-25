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
	"errors"
	"fmt"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/containermanager"
)

func TestNewExitErrorKeepsStatus(t *testing.T) {
	runErr := exec.CommandContext(t.Context(), "sh", "-c", "exit 42").Run()
	require.Error(t, runErr)

	err := fmt.Errorf("failed to enter the container: %w", containermanager.NewExitError(runErr))

	var exitErr *containermanager.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 42, exitErr.Code)

	// The original error stays reachable.
	var execErr *exec.ExitError
	require.ErrorAs(t, err, &execErr)
	assert.ErrorContains(t, err, "exit status 42")
}

func TestNewExitErrorSignal(t *testing.T) {
	runErr := exec.CommandContext(t.Context(), "sh", "-c", "kill -TERM $$").Run()
	require.Error(t, runErr)

	var exitErr *containermanager.ExitError
	require.ErrorAs(t, containermanager.NewExitError(runErr), &exitErr)
	assert.Equal(t, 128+15, exitErr.Code)
}

func TestNewExitErrorOtherErrors(t *testing.T) {
	notFound := exec.CommandContext(t.Context(), "distrobox-no-such-command").Run()
	require.Error(t, notFound)

	var exitErr *containermanager.ExitError
	assert.NotErrorAs(t, containermanager.NewExitError(notFound), &exitErr)

	plain := errors.New("plain")
	require.ErrorIs(t, containermanager.NewExitError(plain), plain)
	assert.NotErrorAs(t, containermanager.NewExitError(plain), &exitErr)
}
