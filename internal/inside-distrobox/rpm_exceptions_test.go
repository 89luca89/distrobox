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

// TestInitRPMExceptionsCoverNetworkFiles runs setup_rpm_exceptions from
// distrobox-init through dash and checks that the network files bind mounted
// by the container manager are excluded from rpm transactions.
func TestInitRPMExceptionsCoverNetworkFiles(t *testing.T) {
	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)

	// Extract the function: from its name up to the first top-level "}".
	const startMarker = "\nsetup_rpm_exceptions()\n"
	start := strings.Index(string(initScript), startMarker)
	require.NotEqual(t, -1, start, "setup_rpm_exceptions not found in distrobox-init")
	endRel := strings.Index(string(initScript)[start:], "\n}\n")
	require.NotEqual(t, -1, endRel, "end of setup_rpm_exceptions not found in distrobox-init")
	function := string(initScript)[start : start+endRel+len("\n}\n")]

	macrosDir := filepath.Join(t.TempDir(), "macros.d")
	script := "init=0\n" +
		"HOST_MOUNTS=\n" +
		"HOST_MOUNTS_RO=\n" +
		strings.ReplaceAll(function, "/usr/lib/rpm/macros.d", macrosDir) +
		"setup_rpm_exceptions\n"

	output, err := exec.Command(dashPath, "-c", script).CombinedOutput()
	require.NoError(t, err, string(output))

	macros, err := os.ReadFile(filepath.Join(macrosDir, "macros.distrobox"))
	require.NoError(t, err)
	paths, found := strings.CutPrefix(strings.TrimSpace(string(macros)), "%_netsharedpath ")
	require.True(t, found, string(macros))

	netSharedPaths := strings.Split(paths, ":")
	for _, path := range []string{"/etc/hostname", "/etc/hosts", "/etc/resolv.conf"} {
		assert.Contains(t, netSharedPaths, path)
	}
}
