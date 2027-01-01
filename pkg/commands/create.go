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

	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/containercreate"
	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/ui"
)

var ErrHostnameTooLong = containercreate.ErrHostnameTooLong

var ErrImagePullAbortedByUser = containercreate.ErrImagePullAbortedByUser

type ContainerAlreadyExistsError = containercreate.ContainerAlreadyExistsError

type CreateCommand struct {
	cfg              *config.Values
	containerManager containermanager.ContainerManager
	generateEntryCmd *GenerateEntryCommand
	progress         *ui.Progress
	prompter         *ui.Prompter
}

type CreateOptions struct {
	// ContainerClone name of the distrobox container to use as base for a new container
	ContainerClone string
	// ContainerImage image to use for the container
	ContainerImage string
	// ContainerName name of the distrobox
	ContainerName string
	// ContainerHostname hostname to set inside the container
	ContainerHostname string
	// ContainerPlatform platform to use for the container (e.g., linux/amd64, linux/arm64)
	ContainerPlatform string
	Nopasswd          bool

	// UnshareNetNs if true, do not share host network namespace
	UnshareNetNs bool
	// UnshareDevsys if true, do not share host devices and sysfs dirs from host
	UnshareDevsys bool
	// UnshareGroups if true, do not forward user's additional groups into the container
	UnshareGroups bool
	// UnshareIpc if true, do not share host IPC namespace
	UnshareIpc bool
	// UnshareProcess if true, do not share host process namespace
	UnshareProcess bool

	AdditionalFlags      []string
	AdditionalVolumes    []string
	AdditionalPackages   []string
	ContainerPreInitHook string
	ContainerInitHook    string

	ContainerUserCustomHome string
	ContainerHomePrefix     string
	Init                    bool

	Nvidia bool
	DryRun bool

	GenerateEntry bool
	Rootful       bool

	ContainerAlwaysPull bool
	NonInteractive      bool
}

type CreateResult struct {
	ContainerName     string
	ContainerImage    string
	ContainerHostname string
}

func NewCreateCommand(cfg *config.Values, cm containermanager.ContainerManager, progress *ui.Progress, prompter *ui.Prompter) *CreateCommand {
	return &CreateCommand{
		cfg:              cfg,
		containerManager: cm,
		generateEntryCmd: NewGenerateEntryCommand(cfg, NewListCommand(cfg, cm)),
		progress:         progress,
		prompter:         prompter,
	}
}

func (c *CreateCommand) Execute(ctx context.Context, opts CreateOptions) (*CreateResult, error) {
	result, err := containercreate.Create(
		ctx,
		c.cfg,
		c.containerManager,
		c.toSharedOptions(opts),
		c.progress,
		c.prompter,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create container: %w", err)
	}

	if opts.GenerateEntry && !opts.DryRun && !opts.Rootful {
		err := c.generateEntryCmd.Execute(
			ctx,
			&GenerateEntryOptions{
				ContainerName: result.ContainerName,
				// "auto" triggers distro icon detection; without it the entry
				// would get an empty Icon=.
				Icon: "auto",
			},
		)
		if err != nil {
			return nil, fmt.Errorf("failed to generate entry for container %s: %w", result.ContainerName, err)
		}
	}

	return &CreateResult{
		ContainerName:     result.ContainerName,
		ContainerImage:    result.ContainerImage,
		ContainerHostname: result.ContainerHostname,
	}, nil
}

func (c *CreateCommand) toSharedOptions(opts CreateOptions) containercreate.Options {
	return containercreate.Options{
		ContainerClone:          opts.ContainerClone,
		ContainerImage:          opts.ContainerImage,
		ContainerName:           opts.ContainerName,
		ContainerHostname:       opts.ContainerHostname,
		ContainerPlatform:       opts.ContainerPlatform,
		ContainerUserCustomHome: opts.ContainerUserCustomHome,
		ContainerHomePrefix:     opts.ContainerHomePrefix,
		Nopasswd:                opts.Nopasswd,
		UnshareNetNs:            opts.UnshareNetNs,
		UnshareDevsys:           opts.UnshareDevsys,
		UnshareGroups:           opts.UnshareGroups,
		UnshareIPC:              opts.UnshareIpc,
		UnshareProcess:          opts.UnshareProcess,
		AdditionalFlags:         opts.AdditionalFlags,
		AdditionalVolumes:       opts.AdditionalVolumes,
		AdditionalPackages:      opts.AdditionalPackages,
		ContainerPreInitHook:    opts.ContainerPreInitHook,
		ContainerInitHook:       opts.ContainerInitHook,
		Init:                    opts.Init,
		Nvidia:                  opts.Nvidia,
		DryRun:                  opts.DryRun,
		ContainerAlwaysPull:     opts.ContainerAlwaysPull,
		NonInteractive:          opts.NonInteractive,
	}
}
