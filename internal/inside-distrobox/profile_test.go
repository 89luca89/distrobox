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

func materializeInitHeredoc(t *testing.T, initSrc, marker string) string {
	t.Helper()

	start := strings.Index(initSrc, marker)
	require.NotEqual(t, -1, start, "heredoc %q not found in distrobox-init", marker)
	bodyStart := start + len(marker)
	endRel := strings.Index(initSrc[bodyStart:], "\nEOF\n")
	require.NotEqual(t, -1, endRel, "end of heredoc %q not found in distrobox-init", marker)
	body := initSrc[bodyStart : bodyStart+endRel+1]

	shPath, err := exec.LookPath("sh")
	require.NoError(t, err)

	tmpDir := t.TempDir()
	scriptPath := filepath.Join(tmpDir, "generate.sh")
	outPath := filepath.Join(tmpDir, "generated")
	script := "cat << EOF > \"$OUT\"\n" + body + "EOF\n"
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0755))

	cmd := exec.Command(shPath, scriptPath)
	cmd.Env = append(os.Environ(), "OUT="+outPath)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))

	generated, err := os.ReadFile(outPath)
	require.NoError(t, err)
	return string(generated)
}

func TestInitProfilePreservesStdinForShell(t *testing.T) {
	initSrc, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)
	profile := materializeInitHeredoc(
		t,
		string(initSrc),
		"cat << EOF > /etc/profile.d/distrobox_profile.sh\n",
	)

	fakeBin := t.TempDir()
	fakeHostSpawn := "#!/bin/sh\ncat > /dev/null\n"
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "host-spawn"), []byte(fakeHostSpawn), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "id"), []byte("#!/bin/sh\necho 1000\n"), 0755))
	require.NoError(
		t,
		os.WriteFile(
			filepath.Join(fakeBin, "getent"),
			[]byte("#!/bin/sh\necho 'user:x:1000:1000::/home/user:/bin/sh'\n"),
			0755,
		),
	)

	profilePath := filepath.Join(t.TempDir(), "distrobox_profile.sh")
	require.NoError(t, os.WriteFile(profilePath, []byte(profile), 0644))

	const sentinel = "sentinel-stdin"
	script := `
unset XAUTHORITY XAUTHLOCALHOSTNAME WAYLAND_DISPLAY DISPLAY
unset XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS
. "$PROFILE"
IFS= read -r line || exit 1
printf '%s' "$line"
`

	for _, shell := range []string{"bash", "dash"} {
		shellPath, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("skipping %s: not installed", shell)
			continue
		}
		t.Run(shell, func(t *testing.T) {
			cmd := exec.Command(shellPath, "-c", script)
			cmd.Env = []string{
				"HOME=" + t.TempDir(),
				"PATH=" + fakeBin + ":/usr/bin:/bin",
				"PROFILE=" + profilePath,
				"USER=distrobox-test",
			}
			cmd.Stdin = strings.NewReader(sentinel + "\n")
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
			assert.Equal(t, sentinel, string(output))
		})
	}
}

func TestInitFishConfigPreservesStdinForShell(t *testing.T) {
	initSrc, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)
	config := materializeInitHeredoc(
		t,
		string(initSrc),
		"cat << EOF > /etc/fish/conf.d/distrobox_config.fish\n",
	)

	calls := 0
	for _, line := range strings.Split(config, "\n") {
		if !strings.Contains(line, "host-spawn") {
			continue
		}
		calls++
		assert.Contains(t, line, "< /dev/null", "host-spawn call may consume stdin: %s", strings.TrimSpace(line))
	}
	assert.Equal(t, 4, calls, "expected four host-spawn calls in fish profile")
}
