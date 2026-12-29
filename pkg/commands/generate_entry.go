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

package commands

import (
	"context"
	"fmt"

	"github.com/89luca89/distrobox/internal/executable"
	"github.com/89luca89/distrobox/internal/userenv"
	pkgconfig "github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/desktopentry"
)

const defaultContainerName = "my-distrobox"

type GenerateEntryOptions struct {
	Verbose             bool
	Delete              bool
	Root                bool
	DesktopEntryBaseDir string
	DistroboxPath       string
	All                 bool
	Icon                string // ignored when All=true
	ContainerName       string // ignored when All=true
}

type GenerateEntryCommand struct {
	cfg         *pkgconfig.Values
	listCommand *ListCommand
	// fetchIcon downloads url into destPath. It is a field so tests can inject
	// a fake that writes bytes without touching the network.
	fetchIcon func(ctx context.Context, url, destPath string) error
}

func NewGenerateEntryCommand(cfg *pkgconfig.Values, listCommand *ListCommand) *GenerateEntryCommand {
	return &GenerateEntryCommand{
		cfg:         cfg,
		listCommand: listCommand,
		fetchIcon:   desktopentry.DownloadIcon,
	}
}

func (c *GenerateEntryCommand) Execute(
	ctx context.Context,
	opts *GenerateEntryOptions,
) error {
	// containerImages maps a container name to its image; it is consulted
	// when icon == "auto" to pick the matching distro logo. The map may be
	// missing entries when the container manager can't be reached (e.g. in
	// tests), in which case the container name itself is used as the
	// distro hint.
	containerNames, containerImages, icon, err := c.resolveTargets(ctx, opts)
	if err != nil {
		return err
	}

	// Determine the desktop entry base dir
	desktopEntryBaseDir := opts.DesktopEntryBaseDir
	if desktopEntryBaseDir == "" {
		userEnv := userenv.LoadUserEnvironment(ctx)
		desktopEntryBaseDir = userEnv.DesktopEntryBaseDir
	}

	if opts.Delete {
		// Delete the desktop entries for all the containers
		for _, containerName := range containerNames {
			if err := desktopentry.Delete(ctx, containerName, desktopEntryBaseDir); err != nil {
				return fmt.Errorf("failed to delete desktop entry for container %s: %w", containerName, err)
			}
		}

		return nil
	}

	// Determine DistroboxPath
	distroboxPath := opts.DistroboxPath
	if distroboxPath == "" {
		p, err := executable.Path()
		if err != nil {
			return fmt.Errorf("cannot read distrobox path, %w", err)
		}
		distroboxPath = p
	}

	// Create the desktop entries for all the containers
	for _, containerName := range containerNames {
		// Prefer the container's image as the distro hint when known;
		// fall back to the container name so auto-detection still has
		// something to match against.
		distroHint := containerName
		if image, ok := containerImages[containerName]; ok && image != "" {
			distroHint = image
		}
		if err := desktopentry.Generate(ctx, desktopentry.Options{
			ContainerName:       containerName,
			ContainerImage:      distroHint,
			Icon:                icon,
			DesktopEntryBaseDir: desktopEntryBaseDir,
			ExecutablePath:      distroboxPath,
			Root:                opts.Root,
			FetchIcon:           c.fetchIcon,
		}); err != nil {
			return fmt.Errorf("failed to create desktop entry for container %s: %w", containerName, err)
		}
	}

	return nil
}

// resolveTargets determines which containers need entries written, which
// images back them (if known), and which icon string to use.
//
// When All is set the container manager is queried so the resulting images
// can later feed distro auto-detection. For single-container modes the icon
// comes from the user.
func (c *GenerateEntryCommand) resolveTargets(
	ctx context.Context,
	opts *GenerateEntryOptions,
) ([]string, map[string]string, string, error) {
	switch {
	case opts.All:
		listResult, err := c.listCommand.Execute(ctx)
		if err != nil {
			return nil, nil, "", fmt.Errorf("failed to list containers: %w", err)
		}
		names := make([]string, 0, len(listResult.Containers))
		images := make(map[string]string, len(listResult.Containers))
		for _, container := range listResult.Containers {
			names = append(names, container.Name)
			images[container.Name] = container.Image
		}
		return names, images, "auto", nil
	case opts.ContainerName != "":
		// Look up the container's image so auto-detection keys off the distro
		// (image) rather than the box name: a box named "dev" running
		// Ubuntu should still get the Ubuntu icon. Non-fatal if the manager
		// can't be reached — we fall back to the name in Execute.
		images := map[string]string{}
		if listResult, err := c.listCommand.Execute(ctx); err == nil {
			found := false
			for _, container := range listResult.Containers {
				if container.Name == opts.ContainerName {
					images[opts.ContainerName] = container.Image
					found = true
					break
				}
			}
			if !found && !opts.Delete {
				return nil, nil, "", fmt.Errorf("cannot find container %s, please create it first", opts.ContainerName)
			}
		}
		return []string{opts.ContainerName}, images, opts.Icon, nil
	default:
		return []string{defaultContainerName}, nil, opts.Icon, nil
	}
}
