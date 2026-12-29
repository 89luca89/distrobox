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

package commands_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/commands"
	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/internal/testutil"
	"github.com/89luca89/distrobox/pkg/ui"
)

// upgrade prints a per-container banner before each box. it runs
// without any prompt, entering each container to run the upgrade script.
func TestUpgradeCommand_PrintsBannerNoPrompt(t *testing.T) {
	mock := &testutil.MockContainerManager{
		ListContainersResult: []containermanager.Container{
			{Name: "box1", Status: "Up", Labels: map[string]string{"manager": "distrobox"}},
			{Name: "box2", Status: "Exited", Labels: map[string]string{"manager": "distrobox"}},
		},
	}
	var buf strings.Builder
	cmd := commands.NewUpgradeCommand(&config.Values{}, mock, ui.NewDevNullProgress(), ui.NewPrinter(&buf, false))

	err := cmd.Execute(context.Background(), &commands.UpgradeOptions{All: true})
	require.NoError(t, err)

	out := buf.String()
	assert.Contains(t, out, "Upgrading box1...")
	assert.Contains(t, out, "Upgrading box2...")
	assert.Len(t, mock.Spy.Enter, 2, "each container is entered to run the upgrade")
}

func TestUpgradeCommand_Targets(t *testing.T) {
	names := []string{"box2", "box1"}
	for _, tc := range []struct {
		name    string
		opts    commands.UpgradeOptions
		want    []string
		wantErr string
	}{
		{"no target", commands.UpgradeOptions{}, nil, "specify the name"},
		{"named", commands.UpgradeOptions{ContainerNames: []string{"box2"}}, []string{"box2"}, ""},
		{"multiple names", commands.UpgradeOptions{ContainerNames: names}, []string{"box2", "box1"}, ""},
		{"all", commands.UpgradeOptions{All: true}, []string{"box1", "box2"}, ""},
		{"all running", commands.UpgradeOptions{All: true, Running: true}, []string{"box1"}, ""},
		{"running alone", commands.UpgradeOptions{Running: true}, nil, "requires --all"},
		{"running with name", commands.UpgradeOptions{Running: true, ContainerNames: []string{"box1"}}, nil, "--running"},
		{
			"all running with names",
			commands.UpgradeOptions{All: true, Running: true, ContainerNames: names},
			nil,
			"container names",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := &testutil.MockContainerManager{
				ListContainersResult: []containermanager.Container{
					{Name: "box1", Status: "Up", Labels: map[string]string{"manager": "distrobox"}},
					{Name: "box2", Status: "Exited", Labels: map[string]string{"manager": "distrobox"}},
				},
			}
			printer := ui.NewPrinter(io.Discard, false)
			cmd := commands.NewUpgradeCommand(&config.Values{}, mock, ui.NewDevNullProgress(), printer)

			err := cmd.Execute(t.Context(), &tc.opts)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				assert.Empty(t, mock.Spy.ListContainers)
			} else {
				require.NoError(t, err)
			}

			var got []string
			for _, call := range mock.Spy.Enter {
				got = append(got, call[0].(containermanager.EnterOptions).ContainerName)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
