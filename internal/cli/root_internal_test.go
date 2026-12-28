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

package cli

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/containermanager"
)

func TestResolveArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "empty",
			in:   nil,
			want: nil,
		},
		{
			name: "plain distrobox is untouched",
			in:   []string{"distrobox"},
			want: []string{"distrobox"},
		},
		{
			name: "plain distrobox with subcommand is untouched",
			in:   []string{"distrobox", "enter", "foo"},
			want: []string{"distrobox", "enter", "foo"},
		},
		{
			name: "distrobox-enter dispatches to enter",
			in:   []string{"distrobox-enter", "foo"},
			want: []string{"distrobox", "enter", "foo"},
		},
		{
			name: "absolute path is stripped to basename for dispatch",
			in:   []string{"/usr/local/bin/distrobox-enter", "--name", "foo"},
			want: []string{"distrobox", "enter", "--name", "foo"},
		},
		{
			name: "two-word subcommand survives intact",
			in:   []string{"distrobox-generate-entry", "foo"},
			want: []string{"distrobox", "generate-entry", "foo"},
		},
		{
			name: "distrobox- with empty suffix is left alone",
			in:   []string{"distrobox-"},
			want: []string{"distrobox-"},
		},
		{
			name: "unrelated names are left alone",
			in:   []string{"something-else", "arg"},
			want: []string{"something-else", "arg"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, ResolveArgs(tc.in))
		})
	}
}

// TestSubcommandsExitWithCommandStatus runs the composed root command against
// a spy container manager whose Enter fails. enter and ephemeral exit with the
// status of the command they ran in the container and print nothing more, as
// distrobox-enter did by exec'ing the container manager. Other errors, and the
// other subcommands that enter a container, keep their error message.
func TestSubcommandsExitWithCommandStatus(t *testing.T) {
	var execErr *exec.ExitError
	require.ErrorAs(t, exec.CommandContext(t.Context(), "sh", "-c", "exit 42").Run(), &execErr)
	commandFailed := &containermanager.ExitError{Err: execErr}

	tests := []struct {
		name     string
		argv     []string
		exists   bool // ephemeral needs a free name, enter and upgrade an existing box
		enterErr error
		wantCode int    // status distrobox exits with, when the error is an exit status
		wantErr  string // otherwise, the error main reports
	}{
		{
			name:     "enter exits with the command's status",
			argv:     []string{"enter", "box", "--", "sh", "-c", "exit 42"},
			exists:   true,
			enterErr: commandFailed,
			wantCode: 42,
		},
		{
			name:     "ephemeral exits with the command's status",
			argv:     []string{"ephemeral", "--image", "alpine", "--", "sh", "-c", "exit 42"},
			enterErr: commandFailed,
			wantCode: 42,
		},
		{
			name:     "enter keeps other errors",
			argv:     []string{"enter", "box"},
			exists:   true,
			enterErr: errors.New("boom"),
			wantErr:  "failed to execute enter command: failed to enter the container: boom",
		},
		{
			name:     "upgrade keeps its error",
			argv:     []string{"upgrade", "box"},
			exists:   true,
			enterErr: commandFailed,
			wantErr:  "failed to upgrade containers: failed to upgrade container box: failed to enter the container: exit status 42",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spy := &spyContainerManager{existsResult: tc.exists, enterErr: tc.enterErr}

			root := NewRootCommand(config.DefaultValues())
			sub := root.Command(tc.argv[0])
			require.NotNil(t, sub)
			// Plant the spy instead of the production Before hooks, which
			// detect a real container manager. The Action stays as composed.
			sub.Before = func(ctx context.Context, _ *cli.Command) (context.Context, error) {
				return context.WithValue(ctx, containerManagerKey, spy), nil
			}
			// Keep urfave/cli from calling os.Exit.
			root.ExitErrHandler = func(context.Context, *cli.Command, error) {}

			err := root.Run(t.Context(), PrepareArgs(root, append([]string{"distrobox"}, tc.argv...)))

			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				assert.NotImplements(t, (*cli.ExitCoder)(nil), err)
				return
			}

			// urfave/cli exits with the status of the error it gets, and
			// prints its message unless it is empty.
			require.Implements(t, (*cli.ExitCoder)(nil), err)
			require.EqualError(t, err, "", "nothing more is printed")
			var coder cli.ExitCoder
			require.ErrorAs(t, err, &coder)
			assert.Equal(t, tc.wantCode, coder.ExitCode())
		})
	}
}
