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

package desktopentry_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/desktopentry"
)

type fetchFunc func(context.Context, string, string) error

func (f fetchFunc) resolve(ctx context.Context, icon, hint, dir string) string {
	return desktopentry.ResolveIcon(ctx, icon, hint, dir, f)
}

// fakeIconWriter simulates a successful download by writing bytes to dest.
func fakeIconWriter(t *testing.T) fetchFunc {
	t.Helper()
	return func(_ context.Context, _ string, dest string) error {
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			return err
		}
		return os.WriteFile(dest, []byte("png"), 0o644)
	}
}

func TestResolveIcon_ExplicitIconPassthrough(t *testing.T) {
	var fetch fetchFunc = func(_ context.Context, _ string, _ string) error {
		t.Fatal("must not download for an explicit icon")
		return nil
	}
	got := fetch.resolve(context.Background(), "custom-url", "fedora", t.TempDir())
	assert.Equal(t, "custom-url", got)
}

func TestResolveIcon_AutoDownloadsDistroIconOnce(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	fetch := fetchFunc(func(_ context.Context, _ string, dest string) error {
		calls++
		require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0o750))
		return os.WriteFile(dest, []byte("png"), 0o644)
	})

	want := filepath.Join(dir, "distrobox", "fedora-distrobox.png")

	got := fetch.resolve(context.Background(), "auto", "fedora-39", dir)
	assert.Equal(t, want, got)
	assert.FileExists(t, want)
	assert.Equal(t, 1, calls)

	// Second resolution is a cache hit: no second download.
	got2 := fetch.resolve(context.Background(), "auto", "fedora-39", dir)
	assert.Equal(t, want, got2)
	assert.Equal(t, 1, calls, "cached icon must not be re-downloaded")
}

func TestResolveIcon_DownloadFailureFallsBackWithoutClobber(t *testing.T) {
	dir := t.TempDir()
	fetch := fetchFunc(func(_ context.Context, _ string, _ string) error {
		return errors.New("offline")
	})

	got := fetch.resolve(context.Background(), "auto", "ubuntu-22", dir)
	assert.Equal(t, desktopentry.FallbackIconName, got)
	assert.NoFileExists(t, filepath.Join(dir, "distrobox", "ubuntu-distrobox.png"))
}

func TestResolveIcon_CacheHitReusedOffline(t *testing.T) {
	dir := t.TempDir()
	cached := filepath.Join(dir, "distrobox", "arch-distrobox.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(cached), 0o750))
	require.NoError(t, os.WriteFile(cached, []byte("png"), 0o644))

	fetch := fetchFunc(func(_ context.Context, _ string, _ string) error {
		t.Fatal("must not download when a cached icon exists")
		return nil
	})

	got := fetch.resolve(context.Background(), "auto", "docker.io/library/archlinux:latest", dir)
	assert.Equal(t, cached, got)
}

func TestResolveIcon_UnknownDistroUsesFallback(t *testing.T) {
	fetch := fetchFunc(func(_ context.Context, _ string, _ string) error {
		t.Fatal("must not download for an unknown distro")
		return nil
	})

	assert.Equal(t, desktopentry.FallbackIconName,
		fetch.resolve(context.Background(), "auto", "unknown-distro", t.TempDir()))
	assert.Equal(t, desktopentry.FallbackIconName,
		fetch.resolve(context.Background(), "auto", "", t.TempDir()))
}

func TestResolveIcon_AutoDetectsCaseInsensitiveAndSpecific(t *testing.T) {
	dir := t.TempDir()
	fetch := fakeIconWriter(t)

	assert.Equal(t, filepath.Join(dir, "distrobox", "fedora-distrobox.png"),
		fetch.resolve(context.Background(), "auto", "Fedora-Toolbox", dir))
	// opensuse-tumbleweed must match the specific variant, not a generic miss.
	assert.Equal(t, filepath.Join(dir, "distrobox", "opensuse-distrobox.png"),
		fetch.resolve(context.Background(), "auto", "registry.opensuse.org/opensuse/tumbleweed:latest", dir))
}

func TestResolveIcon_NilFetcherFallsBackOnNetworkError(t *testing.T) {
	// A nil fetcher defaults to DownloadIcon; an unresolvable host must fail
	// gracefully and return the fallback rather than panicking.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got := desktopentry.ResolveIcon(ctx, "auto", "fedora", t.TempDir(), nil)
	assert.Equal(t, desktopentry.FallbackIconName, got)
}
