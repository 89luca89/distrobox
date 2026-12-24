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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/containermanager"
)

type createSpy struct {
	spyContainerManager

	created containermanager.CreateOptions
}

func (s *createSpy) Create(_ context.Context, opts containermanager.CreateOptions) error {
	s.created = opts
	return nil
}

func TestCreateFlags_KeepCommas(t *testing.T) {
	cfg := config.DefaultValues()
	cfg.GenerateEntry = false
	commands := map[string]*cli.Command{
		"create":    newCreateCommand(cfg),
		"ephemeral": newEphemeralCommand(cfg),
	}

	for name, cmd := range commands {
		t.Run(name, func(t *testing.T) {
			spy := &createSpy{}
			cmd.Before = func(ctx context.Context, _ *cli.Command) (context.Context, error) {
				return context.WithValue(ctx, containerManagerKey, spy), nil
			}
			root := &cli.Command{Commands: []*cli.Command{cmd}}

			require.NoError(t, root.Run(context.Background(), []string{
				"distrobox", name, "--image", "alpine", "--name", "test",
				"--volume", "/a:/b:ro,z", "--volume", "/c:/d",
				"--additional-flags", "--mount type=bind,source=/e,target=/f",
			}))

			assert.Equal(t, []string{"/a:/b:ro,z", "/c:/d"}, spy.created.AdditionalVolumes)
			assert.Equal(t, []string{"--mount", "type=bind,source=/e,target=/f"}, spy.created.AdditionalFlags)
		})
	}
}
