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

package containercreate

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/internal/testutil"
	"github.com/89luca89/distrobox/pkg/ui"
)

// TestResolveContainerName_Slug pins the image->name slug logic documented on
// ResolveContainerName, including replacing both ':' and '.' with '-'.
func TestResolveContainerName_Slug(t *testing.T) {
	cfg := &config.Values{
		DefaultContainerImage: "registry.fedoraproject.org/fedora-toolbox:latest",
		DefaultContainerName:  "my-distrobox",
	}

	for _, tc := range []struct {
		image string
		want  string
	}{
		{"alpine", "alpine"},
		{"registry.fedoraproject.org/fedora-toolbox:39", "fedora-toolbox-39"},
		{"ghcr.io/void-linux/void-linux:latest-full-x86_64", "void-linux-latest-full-x86_64"},
		{"ubuntu:20.04", "ubuntu-20-04"},
		{"", ""},
	} {
		assert.Equal(t, tc.want, ResolveContainerName(Options{}, cfg, tc.image), tc.image)
	}

	// A clone with no explicit name has no image yet (ResolveImage returns ""
	// until the clone is committed), so it must not derive a "." name.
	assert.Empty(t, ResolveContainerName(Options{ContainerClone: "base"}, cfg, ""))
}

func TestResolveImage(t *testing.T) {
	cfg := &config.Values{DefaultContainerImage: "fedora:latest"}

	for _, tc := range []struct {
		name string
		opts Options
		want string
	}{
		{"explicit image", Options{ContainerImage: "alpine:3.22"}, "alpine:3.22"},
		{"default image", Options{}, "fedora:latest"},
		{"clone non-dry-run defers to clone image", Options{ContainerClone: "base"}, ""},
		{"clone dry-run uses clone name", Options{ContainerClone: "base", DryRun: true}, "base"},
		{
			"clone dry-run overrides explicit image",
			Options{ContainerImage: "alpine:3.22", ContainerClone: "base", DryRun: true},
			"base",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ResolveImage(tc.opts, cfg))
		})
	}
}

func TestResolveHostname(t *testing.T) {
	hostname, err := os.Hostname()
	require.NoError(t, err)

	t.Run("explicit hostname is kept", func(t *testing.T) {
		got, err := ResolveHostname(Options{ContainerHostname: "custom", UnshareNetNs: true}, "box")
		require.NoError(t, err)
		assert.Equal(t, "custom", got)
	})

	t.Run("explicit hostname at max length is allowed", func(t *testing.T) {
		maxHostname := strings.Repeat("h", maxHostnameLength)
		got, err := ResolveHostname(Options{ContainerHostname: maxHostname}, "box")
		require.NoError(t, err)
		assert.Equal(t, maxHostname, got)
	})

	t.Run("explicit hostname over max length is rejected", func(t *testing.T) {
		_, err := ResolveHostname(Options{ContainerHostname: strings.Repeat("h", maxHostnameLength+1)}, "box")
		require.ErrorIs(t, err, ErrHostnameTooLong)
	})

	t.Run("defaults to host hostname", func(t *testing.T) {
		got, err := ResolveHostname(Options{}, "box")
		require.NoError(t, err)
		assert.Equal(t, hostname, got)
	})

	t.Run("unshare netns prefixes container name", func(t *testing.T) {
		got, err := ResolveHostname(Options{ContainerName: "box", UnshareNetNs: true}, "box")
		want := "box." + hostname
		if len(want) > maxHostnameLength {
			require.ErrorIs(t, err, ErrHostnameTooLong)
			return
		}
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("unshare netns falls back for generated long name", func(t *testing.T) {
		got, err := ResolveHostname(Options{UnshareNetNs: true}, strings.Repeat("a", maxHostnameLength))
		require.NoError(t, err)
		assert.Equal(t, hostname, got)
	})

	t.Run("unshare netns rejects explicit long name", func(t *testing.T) {
		longName := strings.Repeat("a", maxHostnameLength)
		_, err := ResolveHostname(Options{ContainerName: longName, UnshareNetNs: true}, longName)
		require.ErrorIs(t, err, ErrHostnameTooLong)
	})
}

func TestResolveCustomHome(t *testing.T) {
	assert.Equal(t, "/home/me", ResolveCustomHome(Options{ContainerUserCustomHome: "/home/me///"}, "box"))
	assert.Equal(
		t,
		filepath.Join("/data/boxes", "box"),
		ResolveCustomHome(Options{ContainerHomePrefix: "/data/boxes"}, "box"),
	)
	assert.Equal(
		t,
		"/custom",
		ResolveCustomHome(Options{
			ContainerUserCustomHome: "/custom/",
			ContainerHomePrefix:     "/data/boxes",
		}, "box"),
	)
	assert.Empty(t, ResolveCustomHome(Options{}, "box"))
}

func newTestPrompter(input string) (*ui.Prompter, *bytes.Buffer) {
	var out bytes.Buffer
	prompter := ui.NewPrompter(*bufio.NewReader(strings.NewReader(input)), &out)
	return prompter, &out
}

func TestEnsureImage(t *testing.T) {
	const image = "alpine:3.22"
	const platform = "linux/arm64"

	t.Run("existing image skips pull and prompt", func(t *testing.T) {
		mock := &testutil.MockContainerManager{
			ImageExistsFn: func(string) bool { return true },
		}
		prompter, out := newTestPrompter("n\n")

		err := EnsureImage(t.Context(), mock, prompter, image, platform, false, false, false)
		require.NoError(t, err)
		assert.Empty(t, mock.Spy.PullImage)
		assert.Empty(t, out.String())
	})

	t.Run("always pull pulls existing image without prompt or existence check", func(t *testing.T) {
		mock := &testutil.MockContainerManager{
			ImageExistsFn: func(string) bool { return true },
		}
		prompter, out := newTestPrompter("n\n")

		err := EnsureImage(t.Context(), mock, prompter, image, platform, true, false, false)
		require.NoError(t, err)
		assert.Empty(t, mock.Spy.ImageExists)
		assert.Empty(t, out.String())
		require.Len(t, mock.Spy.PullImage, 1)
		assert.Equal(t, image, mock.Spy.PullImage[0][0])
		assert.Equal(t, platform, mock.Spy.PullImage[0][1])
		assert.Equal(t, false, mock.Spy.PullImage[0][2])
	})

	t.Run("missing image in non-interactive mode pulls without prompt", func(t *testing.T) {
		mock := &testutil.MockContainerManager{}
		prompter, out := newTestPrompter("n\n")

		err := EnsureImage(t.Context(), mock, prompter, image, platform, false, true, false)
		require.NoError(t, err)
		assert.Empty(t, out.String())
		require.Len(t, mock.Spy.PullImage, 1)
		assert.Equal(t, image, mock.Spy.PullImage[0][0])
		assert.Equal(t, platform, mock.Spy.PullImage[0][1])
		assert.Equal(t, false, mock.Spy.PullImage[0][2])
	})

	t.Run("missing image in dry-run mode skips prompt and forwards dry-run", func(t *testing.T) {
		mock := &testutil.MockContainerManager{}
		prompter, out := newTestPrompter("n\n")

		err := EnsureImage(t.Context(), mock, prompter, image, platform, false, false, true)
		require.NoError(t, err)
		assert.Empty(t, out.String())
		require.Len(t, mock.Spy.PullImage, 1)
		assert.Equal(t, image, mock.Spy.PullImage[0][0])
		assert.Equal(t, platform, mock.Spy.PullImage[0][1])
		assert.Equal(t, true, mock.Spy.PullImage[0][2])
	})

	t.Run("missing image confirmed by user pulls", func(t *testing.T) {
		mock := &testutil.MockContainerManager{}
		prompter, out := newTestPrompter("y\n")

		err := EnsureImage(t.Context(), mock, prompter, image, platform, false, false, false)
		require.NoError(t, err)
		assert.Contains(t, out.String(), image)
		require.Len(t, mock.Spy.PullImage, 1)
	})

	t.Run("missing image declined by user aborts", func(t *testing.T) {
		mock := &testutil.MockContainerManager{}
		prompter, out := newTestPrompter("n\n")

		err := EnsureImage(t.Context(), mock, prompter, image, platform, false, false, false)
		require.ErrorIs(t, err, ErrImagePullAbortedByUser)
		assert.Contains(t, out.String(), image)
		assert.Empty(t, mock.Spy.PullImage)
	})
}
