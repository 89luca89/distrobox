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

// Package desktopentry creates and removes freedesktop desktop entries for
// distrobox containers. It is shared by distrobox and downstream consumers.
package desktopentry

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"github.com/89luca89/distrobox/internal/executable"
	"github.com/89luca89/distrobox/internal/userenv"
)

//go:embed assets/desktop_entry.toml.tmpl
var desktopEntryTmpl string

// Options describes one desktop entry to create.
type Options struct {
	// ContainerName is the container whose entry is written.
	ContainerName string
	// ContainerImage is used as the distro hint when Icon is "auto". When
	// empty, ContainerName is used instead.
	ContainerImage string
	// Icon is an explicit icon, "auto" (or empty) to detect from the distro hint.
	Icon string
	// DesktopEntryBaseDir defaults to the user's XDG data directory.
	DesktopEntryBaseDir string
	// ExecutablePath defaults to the running executable.
	ExecutablePath string
	// Root adds --root to the generated enter/rm actions.
	Root bool
	// FetchIcon overrides the icon downloader (mainly for tests).
	FetchIcon func(context.Context, string, string) error
}

// Generate writes the desktop entry and ensures its directories exist.
func Generate(ctx context.Context, opts Options) error {
	if opts.ContainerName == "" {
		return errors.New("missing container name")
	}

	base := opts.DesktopEntryBaseDir
	if base == "" {
		base = userenv.LoadUserEnvironment(ctx).DesktopEntryBaseDir
	}

	_, iconsDir, err := ensureDesktopEntryDirExists(base)
	if err != nil {
		return fmt.Errorf("failed to ensure desktop entry directories exist: %w", err)
	}

	exe := opts.ExecutablePath
	if exe == "" {
		exe, err = executable.Path()
		if err != nil {
			return fmt.Errorf("cannot read distrobox path, %w", err)
		}
	}

	distroHint := opts.ContainerImage
	if distroHint == "" {
		distroHint = opts.ContainerName
	}
	icon := ResolveIcon(ctx, opts.Icon, distroHint, iconsDir, opts.FetchIcon)

	entryName := entryName(opts.ContainerName)
	data := map[string]string{
		"entry_name":     entryName,
		"container_name": opts.ContainerName,
		"distrobox_path": exe,
		"icon":           icon,
		"extra_flags":    extraFlags(opts.Root),
	}

	entryPath := EntryPath(base, opts.ContainerName)
	if err := writeDesktopEntryFile(entryPath, data); err != nil {
		return fmt.Errorf("failed to write desktop entry file for container %s: %w", opts.ContainerName, err)
	}
	return nil
}

// Delete removes a container's desktop entry, ignoring a missing file.
// When desktopEntryBaseDir is empty it defaults to the user's XDG data
// directory, matching Generate.
func Delete(ctx context.Context, containerName, desktopEntryBaseDir string) error {
	if desktopEntryBaseDir == "" {
		desktopEntryBaseDir = userenv.LoadUserEnvironment(ctx).DesktopEntryBaseDir
	}
	entryFilePath := EntryPath(desktopEntryBaseDir, containerName)
	if err := os.Remove(entryFilePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to delete desktop entry for container %s: %w", containerName, err)
	}
	return nil
}

// EntryPath returns the desktop entry file path for containerName. The
// desktopEntryBaseDir argument is the user's data directory (the parent of
// applications/ and icons/), not the applications directory itself.
func EntryPath(desktopEntryBaseDir, containerName string) string {
	return filepath.Join(desktopEntryBaseDir, "applications", containerName+".desktop")
}

func ensureDesktopEntryDirExists(desktopEntryBaseDir string) (string, string, error) {
	desktopEntryAppsDir := filepath.Join(desktopEntryBaseDir, "applications")
	if err := os.MkdirAll(desktopEntryAppsDir, 0o750); err != nil {
		return "", "", fmt.Errorf("failed to create desktop entry applications directory: %w", err)
	}
	desktopEntryIconsDir := filepath.Join(desktopEntryBaseDir, "icons")
	if err := os.MkdirAll(desktopEntryIconsDir, 0o750); err != nil {
		return "", "", fmt.Errorf("failed to create desktop entry icons directory: %w", err)
	}
	return desktopEntryAppsDir, desktopEntryIconsDir, nil
}

func entryName(containerName string) string {
	if containerName == "" {
		return ""
	}
	first := strings.ToUpper(containerName[:1])
	if len(containerName) > 1 {
		return first + containerName[1:]
	}
	return first
}

func extraFlags(root bool) string {
	if root {
		return "--root"
	}
	return ""
}

func writeDesktopEntryFile(entryFilePath string, data map[string]string) error {
	//nolint:gosec // 644 is common permission for desktop entry files
	destFileWriter, err := os.OpenFile(entryFilePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("failed to create desktop entry file: %w", err)
	}
	defer destFileWriter.Close()

	t, err := template.New("desktopEntry").Parse(desktopEntryTmpl)
	if err != nil {
		return fmt.Errorf("failed to parse desktop entry template: %w", err)
	}
	if err := t.Execute(destFileWriter, data); err != nil {
		return fmt.Errorf("failed to execute desktop entry template: %w", err)
	}
	return nil
}
