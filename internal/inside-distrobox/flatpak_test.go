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

package insidedistrobox_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInitLinksFlatpakOnlyIfHostHasIt runs the flatpak block of distrobox-init
// through dash and checks that /usr/bin/flatpak is linked to the host only when
// the host has flatpak and the container has nothing at that path.
func TestInitLinksFlatpakOnlyIfHostHasIt(t *testing.T) {
	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)
	lnPath, err := exec.LookPath("ln")
	require.NoError(t, err)

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)

	// Extract the flatpak block: from its "if" line up to the first top-level "fi".
	const startMarker = `if [ -x /run/host/usr/bin/flatpak ]`
	start := strings.Index(string(initScript), startMarker)
	require.NotEqual(t, -1, start, "flatpak block not found in distrobox-init")
	endRel := strings.Index(string(initScript)[start:], "\nfi\n")
	require.NotEqual(t, -1, endRel, "end of flatpak block not found in distrobox-init")
	block := string(initScript)[start : start+endRel+len("\nfi\n")]

	const hostExec = "/usr/bin/distrobox-host-exec"
	tests := []struct {
		name          string
		hostFlatpak   bool
		guestFlatpak  bool
		otherFlatpak  bool
		guestLink     string
		expectedLink  string
		expectedGuest bool
	}{
		{name: "host has flatpak", hostFlatpak: true, expectedLink: hostExec, expectedGuest: true},
		{name: "host has no flatpak"},
		{name: "container has flatpak", hostFlatpak: true, guestFlatpak: true, expectedGuest: true},
		{name: "container has flatpak elsewhere in PATH", hostFlatpak: true, otherFlatpak: true},
		{
			name: "container has a dangling link", hostFlatpak: true,
			guestLink: "/nonexistent/flatpak", expectedLink: "/nonexistent/flatpak", expectedGuest: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			host := filepath.Join(tmpDir, "host-flatpak")
			guestBin := filepath.Join(tmpDir, "bin")
			guest := filepath.Join(guestBin, "flatpak")
			otherBin := filepath.Join(tmpDir, "other-bin")
			require.NoError(t, os.MkdirAll(guestBin, 0755))
			require.NoError(t, os.MkdirAll(otherBin, 0755))
			require.NoError(t, os.Symlink(lnPath, filepath.Join(guestBin, "ln")))
			if tt.hostFlatpak {
				require.NoError(t, os.WriteFile(host, []byte("#!/bin/sh\n"), 0755))
			}
			if tt.guestFlatpak {
				require.NoError(t, os.WriteFile(guest, []byte("#!/bin/sh\n"), 0755))
			}
			if tt.otherFlatpak {
				require.NoError(t, os.WriteFile(filepath.Join(otherBin, "flatpak"), []byte("#!/bin/sh\n"), 0755))
			}
			if tt.guestLink != "" {
				require.NoError(t, os.Symlink(tt.guestLink, guest))
			}

			script := strings.ReplaceAll(block, "/run/host/usr/bin/flatpak", host)
			script = strings.ReplaceAll(script, "/usr/bin/flatpak", guest)
			cmd := exec.Command(dashPath, "-e", "-c", script)
			cmd.Env = []string{"PATH=" + guestBin + ":" + otherBin}
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			assert.Empty(t, string(out))

			info, err := os.Lstat(guest)
			if !tt.expectedGuest {
				require.ErrorIs(t, err, os.ErrNotExist)
				return
			}
			require.NoError(t, err)
			if tt.expectedLink == "" {
				assert.True(t, info.Mode().IsRegular())
				return
			}
			link, err := os.Readlink(guest)
			require.NoError(t, err)
			assert.Equal(t, tt.expectedLink, link)
		})
	}
}
