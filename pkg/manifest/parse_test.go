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

package manifest_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/manifest"
)

func TestParse_Simple(t *testing.T) {
	rawManifest := `
[distrodev]
 #comment line
image=ubuntu:24.04
pull=true #comment
init=false

start_now=true
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	assert.NotNil(t, parsed)

	assert.Len(t, parsed, 1)

	assert.Equal(t, "distrodev", parsed[0].Name)
	assert.Equal(t, "ubuntu:24.04", parsed[0].Image)
	assert.True(t, parsed[0].AlwaysPull)
	assert.False(t, parsed[0].Init)
	assert.True(t, parsed[0].StartNow)
}

func TestParse_SkipUnknownKeys(t *testing.T) {
	rawManifest := `
[distrodev]
image=ubuntu:24.04
unknown_key=true
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	assert.NotNil(t, parsed)

	assert.Len(t, parsed, 1)
}

func TestParse_EmptyManifest(t *testing.T) {
	rawManifest := ``

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	assert.NotNil(t, parsed)

	assert.Empty(t, parsed)
}

func TestParse_EmptyValuesAreNotSet(t *testing.T) {
	rawManifest := `
[plain]
image=ubuntu:24.04

[empty]
image=ubuntu:24.04
home=""
init_hooks=
exported_bins_path=""
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, 2)

	parsed[1].Name = parsed[0].Name
	assert.Equal(t, parsed[0], parsed[1])
}

func TestParse_InvalidManifest(t *testing.T) {
	rawManifest := `
[distrodev
image=ubuntu:24.04
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.Error(t, err)
	assert.Nil(t, parsed)
}

func TestParse_InvalidManifestValueOutsideSection(t *testing.T) {
	rawManifest := `
pull=true
[distrodev]
image=ubuntu:24.04
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.Error(t, err)
	assert.Nil(t, parsed)
}

func TestParse_WithInclude(t *testing.T) {
	rawManifest := `
[distrodev]
image=ubuntu:24.04
pull=true
init=false
start_now=true

# Install base packages from apt
additional_packages="shellcheck dash make curl wget python3-pip npm git"

# Install additional tools via init hooks
init_hooks="npm install -g markdownlint-cli"
init_hooks="pip3 install --break-system-packages bashate"
init_hooks="curl -L -o /usr/local/bin/shfmt https://github.com/mvdan/sh/releases/download/v3.8.0/shfmt_v3.8.0_linux_amd64 && chmod +x /usr/local/bin/shfmt"
init_hooks="curl -L -o /usr/local/bin/shell-funcheck https://github.com/89luca89/shell-funcheck/releases/download/v0.0.1/shell-funcheck-amd64 && chmod +x /usr/local/bin/shell-funcheck"

[ubuntu]
image=ubuntu:latest
additional_packages="git vim tmux nodejs"
additional_packages="htop iftop iotop"
additional_packages="zsh fish"

[ubuntu-nvidia]
include=ubuntu # test comments tripping, too
nvidia=true
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	assert.NotNil(t, parsed)

	assert.Len(t, parsed, 3)

	// check ubuntu-nvidia
	ubuntuNvidia := parsed[2]
	assert.Equal(t, "ubuntu-nvidia", ubuntuNvidia.Name)
	assert.Equal(t, "ubuntu:latest", ubuntuNvidia.Image)
	assert.True(t, ubuntuNvidia.Nvidia)

	expectedPackages := []string{
		"git", "vim", "tmux", "nodejs",
		"htop", "iftop", "iotop",
		"zsh", "fish",
	}
	assert.Equal(t, expectedPackages, ubuntuNvidia.AdditionalPackages)

	// check distrodev
	distrodev := parsed[0]
	assert.Equal(t, "distrodev", distrodev.Name)
	assert.Equal(t, "ubuntu:24.04", distrodev.Image)
	assert.True(t, distrodev.AlwaysPull)
	assert.False(t, distrodev.Init)
	assert.True(t, distrodev.StartNow)

	expectedDistrodevPackages := []string{
		"shellcheck", "dash", "make", "curl", "wget", "python3-pip", "npm", "git",
	}
	assert.Equal(t, expectedDistrodevPackages, distrodev.AdditionalPackages)

	expectedDistrodevHooks := []string{
		"npm install -g markdownlint-cli",
		"pip3 install --break-system-packages bashate",
		"curl -L -o /usr/local/bin/shfmt https://github.com/mvdan/sh/releases/download/v3.8.0/shfmt_v3.8.0_linux_amd64 && chmod +x /usr/local/bin/shfmt",
		"curl -L -o /usr/local/bin/shell-funcheck https://github.com/89luca89/shell-funcheck/releases/download/v0.0.1/shell-funcheck-amd64 && chmod +x /usr/local/bin/shell-funcheck",
	}
	assert.Equal(t, expectedDistrodevHooks, distrodev.InitHooks)
}

func TestParse_PreserveIncludeOrder(t *testing.T) {
	rawManifest := `
[ubuntu22]
image=ubuntu:22.04
pull=true
root=true

[ubuntu24]
pull=false # this will be overridden by the include
include=ubuntu22
image=ubuntu:24.04 # this will override the included image
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	assert.NotNil(t, parsed)

	assert.Len(t, parsed, 2)

	// Check ubuntu22
	ubuntu22 := parsed[0]
	assert.Equal(t, "ubuntu22", ubuntu22.Name)
	assert.Equal(t, "ubuntu:22.04", ubuntu22.Image)
	assert.True(t, ubuntu22.AlwaysPull)
	assert.True(t, ubuntu22.Root)

	// Check ubuntu24
	ubuntu24 := parsed[1]
	assert.Equal(t, "ubuntu24", ubuntu24.Name)
	assert.Equal(t, "ubuntu:24.04", ubuntu24.Image)
	assert.True(t, ubuntu24.AlwaysPull)
	assert.True(t, ubuntu24.Root)
}

func TestParse_ExpandIncludesInPlace(t *testing.T) {
	const base = `
[base]
image=ubuntu:24.04
home=/home/base
init_hooks="echo base"
`

	tests := []struct {
		name     string
		manifest string
		home     string
		hooks    []string
	}{
		{
			name: "values around an include",
			manifest: base + `
[child]
home=/home/first
init_hooks="echo before"
include=base
home=/home/final
init_hooks="echo after"
`,
			home:  "/home/final",
			hooks: []string{"echo before", "echo base", "echo after"},
		},
		{
			name: "value before an include",
			manifest: base + `
[child]
home=/home/first
include=base
`,
			home:  "/home/base",
			hooks: []string{"echo base"},
		},
		{
			name: "last of multiple includes wins",
			manifest: base + `
[second]
home=/home/second
init_hooks="echo second"

[child]
include=base
home=/home/child
init_hooks="echo child"
include=second
`,
			home:  "/home/second",
			hooks: []string{"echo base", "echo child", "echo second"},
		},
		{
			name: "same section included twice",
			manifest: base + `
[child]
include=base
home=/home/child
include=base
`,
			home:  "/home/base",
			hooks: []string{"echo base"},
		},
		{
			name: "included section repeating a value",
			manifest: base + `
[second]
home=/home/second
home=/home/other
home=/home/second

[child]
include=base
include=second
`,
			home:  "/home/second",
			hooks: []string{"echo base"},
		},
		{
			name: "sections sharing an ancestor",
			manifest: base + `
[left]
include=base
home=/home/left
init_hooks="echo left"

[right]
include=base
init_hooks="echo right"

[child]
include=left
include=right
`,
			home:  "/home/base",
			hooks: []string{"echo base", "echo left", "echo right"},
		},
		{
			name: "nested includes",
			manifest: base + `
[middle]
init_hooks="echo middle before"
include=base
home=/home/middle
init_hooks="echo middle after"

[child]
init_hooks="echo child before"
include=middle
home=/home/base
init_hooks="echo child after"
`,
			home: "/home/base",
			hooks: []string{
				"echo child before", "echo middle before", "echo base", "echo middle after", "echo child after",
			},
		},
		{
			name: "section included before it is defined",
			manifest: `
[child]
include=base
home=/home/child
` + base,
			home:  "/home/child",
			hooks: []string{"echo base"},
		},
		{
			name: "section declared in two parts",
			manifest: `
[child]
include=base
` + base + `
[child]
home=/home/child
`,
			home:  "/home/child",
			hooks: []string{"echo base"},
		},
		{
			name: "empty values are not set",
			manifest: base + `
[child]
include=base
include=
home=""
init_hooks=
`,
			home:  "/home/base",
			hooks: []string{"echo base"},
		},
		{
			name: "quotes, spaces and inline comments",
			manifest: base + `
[child]
  "include" = "base"  # comment
home : '/home/child' ; comment
init_hooks="echo child # not a comment"
`,
			home:  "/home/child",
			hooks: []string{"echo base", "echo child # not a comment"},
		},
		{
			name: "include inside multiline values",
			manifest: base + `
[child]
home=/home/first
init_hooks=echo \
include=base
init_hooks="""echo one
include=base
[base]

echo two \
"""
`,
			home:  "/home/first",
			hooks: []string{"echo include=base", "echo one\ninclude=base\n[base]\n\necho two \\\n"},
		},
		{
			name: "include name on a continuation line",
			manifest: base + `
[child]
home=/home/first
include=ba\
se
`,
			home:  "/home/base",
			hooks: []string{"echo base"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifestPath := t.TempDir() + "/manifest.ini"
			err := os.WriteFile(manifestPath, []byte(tt.manifest), 0o644)
			require.NoError(t, err)

			parsed, err := manifest.Parse(t.Context(), manifestPath)
			require.NoError(t, err)

			i := slices.IndexFunc(parsed, func(item manifest.Item) bool { return item.Name == "child" })
			require.NotEqual(t, -1, i)
			assert.Equal(t, tt.home, parsed[i].Home)
			assert.Equal(t, tt.hooks, parsed[i].InitHooks)
		})
	}
}

func TestParse_OverrideIncludedBool(t *testing.T) {
	rawManifest := `
[base]
root=true

[child]
include=base
root=false

[grandchild]
include=child
root=true
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, 3)

	assert.True(t, parsed[0].Root)
	assert.False(t, parsed[1].Root)
	assert.True(t, parsed[2].Root)
}

func TestParse_UnsetAndZeroValuesWithInclude(t *testing.T) {
	const values = `
[set]
root=true
home=/home/set

[unset]
image=ubuntu:24.04

[empty]
root=
home=""

[zero]
root=false
`

	tests := []struct {
		name     string
		includes string
		root     bool
		home     string
	}{
		{"unset after set", "include=set\ninclude=unset", true, "/home/set"},
		{"unset after own values", "root=true\nhome=/home/own\ninclude=unset", true, "/home/own"},
		{"empty after set", "include=set\ninclude=empty", true, "/home/set"},
		{"own empty values after set", "include=set\nroot=\nhome=\"\"", true, "/home/set"},
		{"zero after set", "include=set\ninclude=zero", false, "/home/set"},
		{"zero after own values", "root=true\ninclude=zero", false, ""},
		{"set after zero", "include=zero\ninclude=set", true, "/home/set"},
		{"unset after zero", "include=set\ninclude=zero\ninclude=unset", false, "/home/set"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifestPath := t.TempDir() + "/manifest.ini"
			err := os.WriteFile(manifestPath, []byte(values+"\n[child]\n"+tt.includes+"\n"), 0o644)
			require.NoError(t, err)

			parsed, err := manifest.Parse(t.Context(), manifestPath)
			require.NoError(t, err)
			require.Len(t, parsed, 5)

			assert.Equal(t, tt.root, parsed[4].Root)
			assert.Equal(t, tt.home, parsed[4].Home)
		})
	}
}

func TestParse_LastSingleValueWins(t *testing.T) {
	rawManifest := `
[base]
image=ubuntu:24.04
root=true

[child]
include=base
root=false
root=true
root=false

[alone]
home=/home/a
home=/home/b
home=/home/a
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, 3)

	assert.True(t, parsed[0].Root)
	assert.False(t, parsed[1].Root)
	assert.Equal(t, "/home/a", parsed[2].Home)
}

func TestParse_VolumeOrder(t *testing.T) {
	rawManifest := `
[base]
volumes="/c:/c"
volume="/d:/d"

[child]
volume="/a:/a"
volumes="/b:/b"
volume="/a:/a"
include=base
volumes="/a:/a"
volume="/e:/e /f:/f"
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, 2)

	assert.Equal(t, []string{"/c:/c", "/d:/d"}, parsed[0].Volumes)
	assert.Equal(t, []string{"/a:/a", "/b:/b", "/c:/c", "/d:/d", "/e:/e", "/f:/f"}, parsed[1].Volumes)
}

func TestParse_SharedAncestorsDoNotGrow(t *testing.T) {
	const sections = 60

	var rawManifest strings.Builder
	rawManifest.WriteString("[s0]\nhome=/home/s0\ninit_hooks=echo s0\n")
	hooks := []string{"echo s0"}
	for i := 1; i < sections; i++ {
		fmt.Fprintf(&rawManifest, "[s%d]\ninclude=s%d\ninit_hooks=echo s%d\ninclude=s%d\n", i, i-1, i, i-1)
		hooks = append(hooks, fmt.Sprintf("echo s%d", i))
	}

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest.String()), 0o644)
	require.NoError(t, err)

	// Without resolving each section once, this would copy the first one 2^59 times.
	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, sections)

	assert.Equal(t, "/home/s0", parsed[sections-1].Home)
	assert.Equal(t, hooks, parsed[sections-1].InitHooks)
}

func TestParse_FailMissingInclude(t *testing.T) {
	rawManifest := `
[child]
include=missing
image=ubuntu:24.04
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.ErrorContains(t, err, "included section [missing] not found")
	assert.Nil(t, parsed)
}

func TestParse_FailSelfInclude(t *testing.T) {
	rawManifest := `
[a]
include=a
image=img_a
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.ErrorContains(t, err, "circular include detected: a")
	assert.Nil(t, parsed)
}

func TestManifest_ParseFromUrl(t *testing.T) {
	rawManifest := `
[distrodev]
 #comment line
image=ubuntu:24.04
pull=true #comment
init=false

start_now=true
`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(rawManifest))
	}))
	defer server.Close()
	fileURL := server.URL + "/manifest.ini" // any file name will do

	parsed, err := manifest.Parse(t.Context(), fileURL)
	require.NoError(t, err)
	assert.NotNil(t, parsed)

	assert.Len(t, parsed, 1)

	assert.Equal(t, "distrodev", parsed[0].Name)
	assert.Equal(t, "ubuntu:24.04", parsed[0].Image)
	assert.True(t, parsed[0].AlwaysPull)
	assert.False(t, parsed[0].Init)
	assert.True(t, parsed[0].StartNow)
}

func TestParse_FromUrlServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	fileURL := server.URL + "/manifest.ini" // any file name will do

	_, err := manifest.Parse(t.Context(), fileURL)
	require.Error(t, err)
}

func TestParse_TrimsSectionNameWhitespace(t *testing.T) {
	rawManifest := `
[ leading]
image=ubuntu:24.04

[trailing ]
image=ubuntu:24.04

[ both ]
image=ubuntu:24.04

[none]
image=ubuntu:24.04
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, 4)

	assert.Equal(t, "leading", parsed[0].Name)
	assert.Equal(t, "trailing", parsed[1].Name)
	assert.Equal(t, "both", parsed[2].Name)
	assert.Equal(t, "none", parsed[3].Name)
}

func TestParse_ExampleManifest(t *testing.T) {
	parsed, err := manifest.Parse(t.Context(), "../../extras/distrobox-example-manifest.ini")
	require.NoError(t, err)
	require.Len(t, parsed, 5)

	names := make([]string, len(parsed))
	for i, item := range parsed {
		names[i] = item.Name
	}
	assert.Equal(t,
		[]string{"generic1", "generic2", "generic3", "arch", "tumbleweed_distrobox"},
		names,
	)

	generic1 := parsed[0]
	assert.True(t, generic1.UnshareNetns)
	assert.True(t, generic1.UnshareIPC)
	assert.Empty(t, generic1.Image)

	generic2 := parsed[1]
	assert.True(t, generic2.Nvidia)
	assert.Equal(t, []string{"git", "vim", "tmux"}, generic2.AdditionalPackages)

	generic3 := parsed[2]
	assert.Equal(t, "/tmp/home", generic3.Home)
	assert.Equal(t, []string{"git", "vim", "tmux"}, generic3.AdditionalPackages)

	arch := parsed[3]
	assert.Equal(t, "archlinux:latest", arch.Image)
	assert.True(t, arch.AlwaysPull)
	assert.True(t, arch.StartNow)
	assert.True(t, arch.UnshareNetns)
	assert.Equal(t, "/tmp/home", arch.Home)
	assert.Equal(t, []string{"touch /pre-init"}, arch.PreInitHooks)
	assert.Equal(t, []string{"touch /init-normal"}, arch.InitHooks)

	tw := parsed[4]
	assert.Equal(t, "registry.opensuse.org/opensuse/distrobox", tw.Image)
	assert.True(t, tw.AlwaysPull)
	assert.Equal(t, []string{"htop"}, tw.ExportedApps)
	assert.Equal(t, []string{"/usr/bin/htop", "/usr/bin/git"}, tw.ExportedBins)
}

func TestParse_FailCircularInclude(t *testing.T) {
	rawManifest := `
[a]
include=b
image=img_a

[b]
include=a
image=img_b
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.ErrorContains(t, err, "circular include detected: a")
	assert.Nil(t, parsed)
}

func TestParse_FailIndirectCircularInclude(t *testing.T) {
	rawManifest := `
[a]
include=b
image=img_a

[b]
include=c
image=img_b

[c]
include=a
image=img_c
`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.ErrorContains(t, err, "circular include detected: a")
	assert.Nil(t, parsed)
}

func TestParse_ExportedBinsPathExpandsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// The example from the docs, followed by trailing blank lines (issue #2237).
	rawManifest := `
[tilde]
image=archlinux:latest
exported_bins="/usr/bin/rsync"
exported_bins_path="~/.local/bin"

[bare]
image=archlinux:latest
exported_bins_path=~

[absolute]
image=archlinux:latest
exported_bins_path=/opt/bin

[other-user]
image=archlinux:latest
exported_bins_path=~bob/bin

[default]
image=archlinux:latest


`

	manifestPath := t.TempDir() + "/manifest.ini"
	err := os.WriteFile(manifestPath, []byte(rawManifest), 0o644)
	require.NoError(t, err)

	parsed, err := manifest.Parse(t.Context(), manifestPath)
	require.NoError(t, err)
	require.Len(t, parsed, 5)

	assert.Equal(t, home+"/.local/bin", parsed[0].ExportedBinsPath)
	assert.Equal(t, home, parsed[1].ExportedBinsPath)
	assert.Equal(t, "/opt/bin", parsed[2].ExportedBinsPath)
	// only the current user's ~ is expanded, as in a shell without a user database lookup
	assert.Equal(t, "~bob/bin", parsed[3].ExportedBinsPath)
	assert.Equal(t, home+"/.local/bin", parsed[4].ExportedBinsPath)
}
