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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/containermanager"
)

type rmTargetSpy struct {
	spyContainerManager

	removed []string
}

func (s *rmTargetSpy) ListContainers(context.Context) ([]containermanager.Container, error) {
	var boxes []containermanager.Container
	for _, name := range []string{"my-distrobox", "dev", "env", "other"} {
		boxes = append(boxes, containermanager.Container{
			Name: name, Status: "Exited", Labels: map[string]string{"manager": "distrobox"},
		})
	}
	return boxes, nil
}

func (s *rmTargetSpy) Remove(_ context.Context, name string, _ containermanager.RmOptions) error {
	s.removed = append(s.removed, name)
	// Stop before cleanup touches exported files on the test host.
	return errors.New("simulated removal failure")
}

func TestRmTargetSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  string
		args []string
		want []string
	}{
		{"configured default", "", nil, []string{"dev"}},
		{"environment override", "env", nil, []string{"env"}},
		{"explicit names", "env", []string{"dev", "other"}, []string{"dev", "other"}},
		{"all", "env", []string{"--all"}, []string{"my-distrobox", "dev", "env", "other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			t.Setenv("DBX_CONTAINER_NAME", tc.env)
			rc := filepath.Join(home, ".distroboxrc")
			require.NoError(t, os.WriteFile(rc, []byte(`container_name_default="dev"`), 0o600))
			cfg, err := config.LoadValues()
			require.NoError(t, err)

			spy := &rmTargetSpy{}
			cmd := newRmCommand(cfg)
			cmd.Before = func(ctx context.Context, _ *cli.Command) (context.Context, error) {
				return context.WithValue(ctx, containerManagerKey, spy), nil
			}
			root := &cli.Command{Commands: []*cli.Command{cmd}}
			args := append([]string{"distrobox", "rm", "--yes"}, tc.args...)
			require.NoError(t, root.Run(t.Context(), args))
			require.ElementsMatch(t, tc.want, spy.removed)
		})
	}
}
