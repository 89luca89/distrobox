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
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	insidedistrobox "github.com/89luca89/distrobox/internal/inside-distrobox"
)

// expectedScripts is the canonical triad of in-container helper scripts.
// ProvisionScripts must always end with all three present in the returned
// directory, regardless of which resolution branch produced it.
//
//nolint:gochecknoglobals // shared fixture across the suite, behaves like a constant
var expectedScripts = []string{
	"distrobox-host-exec",
	"distrobox-init",
	"distrobox-export",
}

func assertAllScripts(t *testing.T, dir string) {
	t.Helper()
	for _, name := range expectedScripts {
		assert.FileExists(t, filepath.Join(dir, name), "expected %s in %s", name, dir)
	}
}

// writes the scripts into a writable dir and returns it unchanged.
func TestProvisionScripts_CustomDir(t *testing.T) {
	tmpDir := t.TempDir()

	dir, err := insidedistrobox.ProvisionScripts(tmpDir)
	require.NoError(t, err)
	require.Equal(t, tmpDir, dir)
	assertAllScripts(t, dir)
}

// scripts already in the target dir are reused byte-for-byte, not overwritten.
func TestProvisionScripts_ReusesPresent(t *testing.T) {
	dir := t.TempDir()
	marker := "#!/bin/sh\n# pre-existing-marker\n"
	for _, name := range expectedScripts {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(marker), 0755))
	}

	got, err := insidedistrobox.ProvisionScripts(dir)
	require.NoError(t, err)
	require.Equal(t, dir, got)

	for _, name := range expectedScripts {
		b, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.Equal(t, marker, string(b), "%s was overwritten despite already being present", name)
	}
}

// TestExportBinaryProtectsExistingFiles runs the POSIX distrobox-export script
// through dash to ensure an existing host file is never replaced unless it is
// an export created by distrobox itself.
func TestExportBinaryProtectsExistingFiles(t *testing.T) {
	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)

	scriptsDir := t.TempDir()
	_, err = insidedistrobox.ProvisionScripts(scriptsDir)
	require.NoError(t, err)

	tmpDir := t.TempDir()
	guestBin := filepath.Join(tmpDir, "guest", "demo-tool")
	existingPath := filepath.Join(tmpDir, "existing")
	wrapperPath := filepath.Join(tmpDir, "wrapper")
	require.NoError(t, os.MkdirAll(filepath.Dir(guestBin), 0755))
	require.NoError(t, os.WriteFile(guestBin, []byte("#!/bin/sh\necho guest binary\n"), 0755))
	require.NoError(t, os.MkdirAll(existingPath, 0755))
	existingFile := filepath.Join(existingPath, "demo-tool")
	original := []byte("#!/bin/sh\necho host original\n")
	require.NoError(t, os.WriteFile(existingFile, original, 0755))

	t.Setenv("CONTAINER_ID", "first")
	t.Setenv("container", "1")
	t.Setenv("HOME", tmpDir)
	t.Setenv("DISTROBOX_HOST_HOME", tmpDir)
	t.Setenv("DISTROBOX_PATH", "distrobox")

	runExport := func(containerName, exportPath string, force bool) ([]byte, error) {
		t.Setenv("CONTAINER_ID", containerName)
		t.Setenv("DISTROBOX_EXPORT_PATH", exportPath)
		args := []string{"--bin", guestBin}
		if force {
			args = append(args, "--force")
		}
		cmd := exec.Command(dashPath, append([]string{filepath.Join(scriptsDir, "distrobox-export")}, args...)...)
		return cmd.CombinedOutput()
	}

	output, err := runExport("first", existingPath, false)
	require.Error(t, err)
	assert.Contains(t, string(output), "already exists")
	got, err := os.ReadFile(existingFile)
	require.NoError(t, err)
	assert.Equal(t, original, got)

	output, err = runExport("forced", existingPath, true)
	require.NoError(t, err, string(output))
	forced, err := os.ReadFile(existingFile)
	require.NoError(t, err)
	assert.Contains(t, string(forced), "# distrobox_binary")
	assert.Contains(t, string(forced), "# name: forced")

	output, err = runExport("first", wrapperPath, false)
	require.NoError(t, err, string(output))
	wrapperFile := filepath.Join(wrapperPath, "demo-tool")
	wrapper, err := os.ReadFile(wrapperFile)
	require.NoError(t, err)
	assert.Contains(t, string(wrapper), "# distrobox_binary")

	output, err = runExport("updated", wrapperPath, false)
	require.NoError(t, err, string(output))
	updated, err := os.ReadFile(wrapperFile)
	require.NoError(t, err)
	assert.Contains(t, string(updated), "# distrobox_binary")
	assert.Contains(t, string(updated), "# name: updated")
}

// TestProvisionScripts_ExtractsAdjacentToBinary verifies that ProvisionScripts
// writes to the given directory.
func TestProvisionScripts_ExtractsAdjacentToBinary(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	exeDir := filepath.Dir(exe)
	if !isDirWritable(exeDir) {
		t.Skipf("binary-adjacent dir %s is not writable; cannot exercise this branch here", exeDir)
	}
	t.Cleanup(func() {
		for _, name := range expectedScripts {
			_ = os.Remove(filepath.Join(exeDir, name))
		}
	})

	dir, err := insidedistrobox.ProvisionScripts(exeDir)
	require.NoError(t, err)
	require.Equal(t, exeDir, dir)
	assertAllScripts(t, dir)
}

// an unwritable target dir falls back to the per-user data dir.
func TestProvisionScripts_FallsBackWhenUnwritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write into any directory; cannot exercise the fallback")
	}
	roDir := filepath.Join(t.TempDir(), "install")
	require.NoError(t, os.Mkdir(roDir, 0o500))

	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", home)

	dir, err := insidedistrobox.ProvisionScripts(roDir)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, ".local", "share", "distrobox"), dir)
	assertAllScripts(t, dir)
}

// initHomeBindCondition returns the /var/home bind-mount "if" statement from
// the embedded distrobox-init, from its opening line through the line that
// ends with "then". It matches on the statement's content, not on its layout,
// so the condition may be wrapped across several lines.
func initHomeBindCondition(t *testing.T, src string) string {
	t.Helper()
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "if ") || !strings.Contains(line, `"/var/home/${container_user_name}"`) {
			continue
		}
		var b strings.Builder
		for _, l := range lines[i:] {
			b.WriteString(l + "\n")
			if strings.HasSuffix(strings.TrimSpace(l), "then") {
				return b.String()
			}
		}
	}
	t.Fatal("ostree /var/home bind condition not found in distrobox-init")
	return ""
}

// TestInitHomeBindCondition runs the /var/home bind condition from the embedded
// distrobox-init through each available shell, with a temporary root standing
// in for /. The bind must be skipped only when the user's home in /home is the
// same directory as /var/home/USER.
func TestInitHomeBindCondition(t *testing.T) {
	scriptsDir := t.TempDir()
	_, err := insidedistrobox.ProvisionScripts(scriptsDir)
	require.NoError(t, err)
	src, err := os.ReadFile(filepath.Join(scriptsDir, "distrobox-init"))
	require.NoError(t, err)
	cond := initHomeBindCondition(t, string(src))

	// Absolute paths in the condition are rebased onto root. The lookbehind
	// class excludes word characters, dots, slashes and dashes, so "/home" is
	// rebased only when it is an absolute path of its own, never a suffix of
	// "/var/home" or part of a longer path.
	absPath := regexp.MustCompile(`(?m)(^|[^\w./-])(/var)?/home`)

	shells := []string{"dash", "bash"}
	cases := []struct {
		name  string
		setup func(t *testing.T, root string)
		bind  bool // whether the bind branch must be taken
	}{
		{
			name: "home is a plain directory",
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.Mkdir(filepath.Join(root, "home"), 0755))
			},
			bind: true,
		},
		{
			name: "home is a symlink to var/home",
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.Symlink(filepath.Join(root, "var", "home"), filepath.Join(root, "home")))
			},
			bind: false,
		},
		{
			name: "home is a symlink to an unrelated directory",
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.MkdirAll(filepath.Join(root, "data", "home", "alice"), 0755))
				require.NoError(t, os.Symlink(filepath.Join(root, "data", "home"), filepath.Join(root, "home")))
			},
			bind: true,
		},
		{
			name: "home is a directory whose user entry is a symlink to var/home",
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.Mkdir(filepath.Join(root, "home"), 0755))
				require.NoError(t, os.Symlink(filepath.Join(root, "var", "home", "alice"), filepath.Join(root, "home", "alice")))
			},
			bind: false,
		},
		{
			name: "home is a directory whose user entry is a symlink to an unrelated directory",
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.Mkdir(filepath.Join(root, "home"), 0755))
				require.NoError(t, os.MkdirAll(filepath.Join(root, "data", "alice"), 0755))
				require.NoError(t, os.Symlink(filepath.Join(root, "data", "alice"), filepath.Join(root, "home", "alice")))
			},
			bind: true,
		},
	}

	for _, shell := range shells {
		shPath, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("skipping %s: not installed", shell)
			continue
		}
		for _, tc := range cases {
			t.Run(shell+"/"+tc.name, func(t *testing.T) {
				root := t.TempDir()
				require.NoError(t, os.MkdirAll(filepath.Join(root, "var", "home", "alice"), 0755))
				tc.setup(t, root)

				body := absPath.ReplaceAllString(cond, "${1}"+root+"${2}/home")
				script := "container_user_name=alice\n" + body + "\tprintf 'bind attempted'\nfi\n"
				out, err := exec.Command(shPath, "-c", script).CombinedOutput()
				require.NoError(t, err, string(out))
				if tc.bind {
					assert.Equal(t, "bind attempted", string(out))
				} else {
					assert.Empty(t, string(out))
				}
			})
		}
	}
}

// isDirWritable does a probing-write into dir to determine whether a
// non-root user can create files there. Used by the extraction-adjacent
// test as a defensive skip when the binary's directory isn't writable
// (e.g. read-only test harness, distros with hardened tmpfs).
func isDirWritable(dir string) bool {
	probe, err := os.CreateTemp(dir, ".dbx-write-probe-")
	if err != nil {
		return false
	}
	defer os.Remove(probe.Name())
	defer probe.Close()
	return true
}

// TestHostExecReportsMissingFlatpak checks that a silent host-spawn failure is
// explained when the host has no org.freedesktop.Flatpak D-Bus service.
func TestHostExecReportsMissingFlatpak(t *testing.T) {
	const service = "/run/host/usr/share/dbus-1/services/org.freedesktop.Flatpak.service"
	if _, err := os.Stat(service); err == nil {
		t.Skip("the host has Flatpak installed")
	}

	dir := t.TempDir()
	_, err := insidedistrobox.ProvisionScripts(dir)
	require.NoError(t, err)

	fakeHostSpawn := `#!/bin/sh
[ "$1" = "--version" ] && echo v99.0.0 && exit 0
exit "${FAKE_STATUS}"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "host-spawn"), []byte(fakeHostSpawn), 0755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("container", "1")

	for _, tc := range []struct {
		status   string
		code     int
		reported bool
	}{
		{status: "127", code: 127, reported: true},
		{status: "3", code: 3, reported: false},
		{status: "0", code: 0, reported: false},
	} {
		t.Run("exit "+tc.status, func(t *testing.T) {
			t.Setenv("FAKE_STATUS", tc.status)

			cmd := exec.Command("sh", filepath.Join(dir, "distrobox-host-exec"), "true")
			out, _ := cmd.CombinedOutput()

			assert.Equal(t, tc.code, cmd.ProcessState.ExitCode())
			if tc.reported {
				assert.Contains(t, string(out), "org.freedesktop.Flatpak")
			} else {
				assert.Empty(t, string(out))
			}
		})
	}
}

// TestHostExecOnHostExplainsSharedSymlink checks that the refusal to run on the
// host names its usual cause: a symlink in a directory shared with the host.
func TestHostExecOnHostExplainsSharedSymlink(t *testing.T) {
	for _, marker := range []string{"/run/.containerenv", "/.dockerenv"} {
		if _, err := os.Stat(marker); err == nil {
			t.Skip("the tests run inside a container")
		}
	}

	dir := t.TempDir()
	_, err := insidedistrobox.ProvisionScripts(dir)
	require.NoError(t, err)

	link := filepath.Join(dir, "git")
	require.NoError(t, os.Symlink(filepath.Join(dir, "distrobox-host-exec"), link))
	t.Setenv("container", "")

	cmd := exec.Command("sh", link, "version")
	out, _ := cmd.CombinedOutput()

	assert.Equal(t, 126, cmd.ProcessState.ExitCode())
	assert.Contains(t, string(out), "You must run  git inside a container!")
	assert.Contains(t, string(out), "the host found the same symlink or wrapper in its PATH")
	assert.Contains(t, string(out), "/usr/local/bin")
}
