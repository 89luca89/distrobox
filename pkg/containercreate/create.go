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

// Package containercreate contains the policy-neutral container creation
// orchestration shared by distrobox and downstream tools.
package containercreate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/89luca89/distrobox/pkg/config"
	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/ui"
)

const maxHostnameLength = 64

var ErrHostnameTooLong = fmt.Errorf("hostname too long, must be less than %d characters", maxHostnameLength)

var ErrImagePullAbortedByUser = errors.New("image pull operation aborted by user")

type ContainerAlreadyExistsError struct {
	ContainerName string
}

func (e *ContainerAlreadyExistsError) Error() string {
	return fmt.Sprintf("container named '%s' already exists", e.ContainerName)
}

// Options describes a container to create. It mirrors
// containermanager.CreateOptions plus the create-time policy knobs.
type Options struct {
	ContainerClone          string
	ContainerImage          string
	ContainerName           string
	ContainerHostname       string
	ContainerPlatform       string
	ContainerUserCustomHome string
	ContainerHomePrefix     string
	Nopasswd                bool
	UnshareNetNs            bool
	UnshareDevsys           bool
	UnshareGroups           bool
	UnshareIPC              bool
	UnshareProcess          bool
	AdditionalFlags         []string
	AdditionalVolumes       []string
	AdditionalPackages      []string
	ContainerPreInitHook    string
	ContainerInitHook       string
	Init                    bool
	Nvidia                  bool
	DryRun                  bool
	ContainerAlwaysPull     bool
	NonInteractive          bool
}

type Result struct {
	ContainerName     string
	ContainerImage    string
	ContainerHostname string
}

// ResolveImage picks the image to use, applying the default image and clone
// dry-run rules.
func ResolveImage(opts Options, cfg *config.Values) string {
	containerImage := opts.ContainerImage
	if opts.ContainerClone == "" && containerImage == "" {
		containerImage = cfg.DefaultContainerImage
	}
	if opts.DryRun && opts.ContainerClone != "" {
		containerImage = opts.ContainerClone
	}
	return containerImage
}

// ResolveContainerName picks the container name, deriving a slug from the
// image when no explicit name is set.
//
// The slug is the last path component of the image with ':' and '.'
// replaced by '-':
//
//	alpine -> alpine
//	ubuntu:20.04 -> ubuntu-20-04
//	registry.fedoraproject.org/fedora-toolbox:39 -> fedora-toolbox-39
//	ghcr.io/void-linux/void-linux:latest-full-x86_64 -> void-linux-latest-full-x86_64
func ResolveContainerName(opts Options, cfg *config.Values, containerImage string) string {
	containerName := opts.ContainerName
	if containerName == "" && opts.ContainerClone == "" && containerImage == cfg.DefaultContainerImage {
		containerName = cfg.DefaultContainerName
	}
	if containerName == "" && containerImage != "" {
		base := path.Base(containerImage)
		base = strings.ReplaceAll(base, ":", "-")
		base = strings.ReplaceAll(base, ".", "-")
		containerName = base
	}
	return containerName
}

// ResolveHostname applies the default hostname and validates its length.
func ResolveHostname(opts Options, containerName string) (string, error) {
	containerHostname := opts.ContainerHostname
	if containerHostname == "" {
		hostname, err := os.Hostname()
		if err != nil {
			return "", fmt.Errorf("unable to get hostname: %w", err)
		}
		containerHostname = hostname
		if opts.UnshareNetNs {
			containerHostname = fmt.Sprintf("%s.%s", containerName, hostname)
			// An automatically chosen name shouldn't make an otherwise valid hostname too long.
			if opts.ContainerName == "" && len(containerHostname) > maxHostnameLength {
				containerHostname = hostname
			}
		}
	}
	if len(containerHostname) > maxHostnameLength {
		return "", ErrHostnameTooLong
	}
	return containerHostname, nil
}

// ResolveCustomHome trims the custom home and applies the configured home
// prefix when no explicit custom home was requested.
func ResolveCustomHome(opts Options, containerName string) string {
	containerUserCustomHome := strings.TrimRight(opts.ContainerUserCustomHome, "/")
	if opts.ContainerHomePrefix != "" && containerUserCustomHome == "" {
		containerUserCustomHome = filepath.Join(opts.ContainerHomePrefix, containerName)
	}
	return containerUserCustomHome
}

// CloneContainer commits a stopped container to an image for cloning.
func CloneContainer(
	ctx context.Context,
	cm containermanager.ContainerManager,
	containerName string,
) (string, error) {
	inspect, err := cm.InspectContainer(ctx, containerName)
	if err != nil {
		return "", fmt.Errorf("failed to inspect container status: %w", err)
	}
	if inspect.ContainerStatus == "running" {
		return "", errors.New("cannot clone running container, name: " + containerName)
	}
	commitTag := fmt.Sprintf("%s:%s", strings.ToLower(containerName), time.Now().Format("2006-01-02"))
	if err := cm.Commit(ctx, inspect.ContainerID, commitTag); err != nil {
		return "", fmt.Errorf("failed to commit container '%s:%s': %w", inspect.ContainerID, commitTag, err)
	}
	return commitTag, nil
}

// EnsureImage pulls the image when missing or when alwaysPull is set, asking
// for confirmation unless non-interactive/dry-run.
func EnsureImage(
	ctx context.Context,
	cm containermanager.ContainerManager,
	prompter *ui.Prompter,
	containerImage, platform string,
	alwaysPull, nonInteractive, dryRun bool,
) error {
	if !alwaysPull && cm.ImageExists(ctx, containerImage) {
		return nil
	}
	if !nonInteractive && !alwaysPull && !dryRun {
		prompt := fmt.Sprintf("Image '%s' not found.\n. Do you want to pull the image now?", containerImage)
		if !prompter.Prompt(prompt, true) {
			return ErrImagePullAbortedByUser
		}
	}
	if err := cm.PullImage(ctx, containerImage, platform, dryRun); err != nil {
		return fmt.Errorf("failed to pull image '%s': %w", containerImage, err)
	}
	return nil
}

// Create resolves the image/name/hostname/home, handles clone and pull, and
// creates the container through the container manager.
func Create(
	ctx context.Context,
	cfg *config.Values,
	cm containermanager.ContainerManager,
	opts Options,
	progress *ui.Progress,
	prompter *ui.Prompter,
) (*Result, error) {
	containerImage := ResolveImage(opts, cfg)
	containerName := ResolveContainerName(opts, cfg, containerImage)
	containerHostname, err := ResolveHostname(opts, containerName)
	if err != nil {
		return nil, err
	}
	containerUserCustomHome := ResolveCustomHome(opts, containerName)

	if !opts.DryRun && cm.Exists(ctx, containerName) {
		return nil, &ContainerAlreadyExistsError{ContainerName: containerName}
	}

	if opts.ContainerClone != "" && !opts.DryRun {
		cloneImage, err := CloneContainer(ctx, cm, opts.ContainerClone)
		if err != nil {
			return nil, fmt.Errorf("failed to clone container %s: %w", opts.ContainerClone, err)
		}
		containerImage = cloneImage
	}

	if err := EnsureImage(
		ctx,
		cm,
		prompter,
		containerImage,
		opts.ContainerPlatform,
		opts.ContainerAlwaysPull,
		opts.NonInteractive,
		opts.DryRun,
	); err != nil {
		return nil, err
	}

	progress.Next("Creating '%s' using image %s", containerName, containerImage)

	err = cm.Create(ctx, containermanager.CreateOptions{
		ContainerName:           containerName,
		ContainerImage:          containerImage,
		ContainerClone:          opts.ContainerClone,
		ContainerUserCustomHome: containerUserCustomHome,
		ContainerHostname:       containerHostname,
		ContainerPlatform:       opts.ContainerPlatform,
		Nopasswd:                opts.Nopasswd,
		UnshareDevsys:           opts.UnshareDevsys,
		UnshareGroups:           opts.UnshareGroups,
		UnshareIPC:              opts.UnshareIPC,
		UnshareNetNS:            opts.UnshareNetNs,
		UnshareProcess:          opts.UnshareProcess,
		AdditionalFlags:         splitFields(opts.AdditionalFlags),
		AdditionalVolumes:       splitFields(opts.AdditionalVolumes),
		AdditionalPackages:      opts.AdditionalPackages,
		ContainerPreInitHook:    opts.ContainerPreInitHook,
		ContainerInitHook:       opts.ContainerInitHook,
		Init:                    opts.Init,
		Nvidia:                  opts.Nvidia,
		DryRun:                  opts.DryRun,
		ScriptsDir:              cfg.ScriptsDir,
	})
	if err != nil {
		progress.Fail()
		return nil, fmt.Errorf("failed to create container: %w", err)
	}
	progress.Done()

	return &Result{
		ContainerName:     containerName,
		ContainerImage:    containerImage,
		ContainerHostname: containerHostname,
	}, nil
}

func splitFields(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		out = append(out, strings.Fields(v)...)
	}
	return out
}
