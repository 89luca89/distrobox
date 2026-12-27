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

package providers

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/ui"
)

// A running container whose distrobox-init has not printed
// container_setup_done yet: enter waits for setup before exec.
func TestEnterRunningContainerWaitsForSetup(t *testing.T) {
	const startedAt = "2026-12-27T10:00:00.5+05:30"
	const since = "2026-12-27T04:30:00.5Z"

	tests := []struct {
		name    string
		install func(*testing.T)
		manager containermanager.ContainerManager
	}{
		{"podman", installFakePodmanRuntime, NewPodman(false, "sudo", false, false)},
		{"docker", installFakeDockerRuntime, NewDocker(false, "sudo", false)},
	}

	cases := []struct {
		name      string
		logs      string
		later     string
		wantCalls int
		wantErr   string
	}{
		{
			name:      "setup still running",
			logs:      "distrobox: Installing basic packages...\n",
			later:     "distrobox: Setting up sudo...\ncontainer_setup_done\n",
			wantCalls: 2,
			wantErr:   "exit status 7", // exec ran after the wait
		},
		{
			name:      "setup fails while waiting",
			logs:      "distrobox: Installing basic packages...\n",
			later:     "Error: could not install packages\n",
			wantCalls: 2,
			wantErr:   "container setup error",
		},
		{
			name:      "setup already done",
			logs:      "distrobox: Setting up sudo...\ncontainer_setup_done\n",
			wantCalls: 1,
			wantErr:   "exit status 7",
		},
		{
			name:      "logs show no distrobox steps",
			logs:      "",
			wantCalls: 1,
			wantErr:   "exit status 7",
		},
	}

	for _, tt := range tests {
		for _, tc := range cases {
			t.Run(tt.name+"/"+tc.name, func(t *testing.T) {
				tt.install(t)
				calls := filepath.Join(t.TempDir(), "logs-calls")
				t.Setenv("FAKE_INSPECT_STDOUT", strings.Replace(
					podmanFakeInspectJSON("running"),
					`"Status":"running"`,
					`"Status":"running","StartedAt":"`+startedAt+`"`, 1))
				t.Setenv("FAKE_LOGS_CALLS", calls)
				t.Setenv("FAKE_LOGS_STDOUT", tc.logs)
				t.Setenv("FAKE_LOGS_LATER", tc.later)
				t.Setenv("FAKE_EXEC_EXIT", "7")

				err := tt.manager.Enter(
					t.Context(),
					containermanager.EnterOptions{ContainerName: "box", NoTTY: true, NoWorkDir: true},
					ui.NewDevNullProgress(),
					ui.NewPrinter(io.Discard, false),
				)
				require.Error(t, err)
				require.ErrorContains(t, err, tc.wantErr)

				out, err := os.ReadFile(calls)
				require.NoError(t, err)
				lines := strings.Split(strings.TrimSpace(string(out)), "\n")
				assert.Len(t, lines, tc.wantCalls)
				for _, line := range lines {
					assert.Equal(t, "--since "+since+" box", line)
				}
			})
		}
	}
}

func TestEnterRunningContainerWithoutStartedAtDoesNotReadLogs(t *testing.T) {
	installFakePodmanRuntime(t)
	calls := filepath.Join(t.TempDir(), "logs-calls")
	t.Setenv("FAKE_INSPECT_STDOUT", podmanFakeInspectJSON("running"))
	t.Setenv("FAKE_LOGS_CALLS", calls)
	t.Setenv("FAKE_EXEC_EXIT", "7")

	err := NewPodman(false, "sudo", false, false).Enter(
		t.Context(),
		containermanager.EnterOptions{ContainerName: "box", NoTTY: true, NoWorkDir: true},
		ui.NewDevNullProgress(),
		ui.NewPrinter(io.Discard, false),
	)
	require.Error(t, err)
	require.ErrorContains(t, err, "exit status 7")
	assert.NoFileExists(t, calls)
}
