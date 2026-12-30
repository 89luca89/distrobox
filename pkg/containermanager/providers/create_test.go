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

package providers_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/containermanager/providers"
)

func TestCreate_DryRunDoesNotCreateCustomHome(t *testing.T) {
	for _, cm := range []containermanager.ContainerManager{
		providers.NewDocker(false, "sudo", false),
		providers.NewPodman(false, "sudo", false, false),
	} {
		t.Run(cm.Name(), func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "dev")
			err := cm.Create(t.Context(), containermanager.CreateOptions{
				ContainerName:           "dev",
				ContainerImage:          "alpine",
				ContainerUserCustomHome: home,
				ScriptsDir:              t.TempDir(),
				DryRun:                  true,
			})
			require.NoError(t, err)
			assert.NoDirExists(t, home)
		})
	}
}
