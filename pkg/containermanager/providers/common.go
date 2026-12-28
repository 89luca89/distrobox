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

package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/89luca89/distrobox/internal/executable"
	insidedistrobox "github.com/89luca89/distrobox/internal/inside-distrobox"
	"github.com/89luca89/distrobox/internal/userenv"
	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/ui"
)

type runOptions struct {
	DryRun      bool
	Interactive bool
	TailLogs    bool
}

type inspectOutput struct {
	ID    string `json:"Id"`
	State struct {
		Status string `json:"Status"`
	} `json:"State"`
	Config struct {
		Image  string            `json:"Image"`
		Labels map[string]string `json:"Labels"`
		Env    []string          `json:"Env"`
		Cmd    []string          `json:"Cmd"`
	} `json:"Config"`
	ImageName string   `json:"ImageName"`
	Args      []string `json:"Args"`
	Mounts    []struct {
		Source      string   `json:"Source"`
		Destination string   `json:"Destination"`
		Type        string   `json:"Type"`
		Mode        string   `json:"Mode"`
		Options     []string `json:"Options"`
	} `json:"Mounts"`
	HostConfig struct {
		NetworkMode string `json:"NetworkMode"`
		IpcMode     string `json:"IpcMode"`
		PidMode     string `json:"PidMode"`
	} `json:"HostConfig"`
}

// engineConfig describes how to invoke a container engine command.
type engineConfig struct {
	// command is the container engine executable to invoke (for example
	// "docker", "podman" or "podman-launcher").
	command string
	// errorLabel is the provider name used to prefix engine errors.
	// Podman keeps "podman" even when command is "podman-launcher", matching
	// the error text of the previous per-provider implementations.
	errorLabel  string
	root        bool
	sudoCommand string
	verbose     bool
}

func (d *Docker) engineConfig() engineConfig {
	return engineConfig{
		command:     "docker",
		errorLabel:  "docker",
		root:        d.root,
		sudoCommand: d.sudoCommand,
		verbose:     d.verbose,
	}
}

func (p *Podman) engineConfig() engineConfig {
	return engineConfig{
		command:     string(p.command),
		errorLabel:  "podman",
		root:        p.root,
		sudoCommand: p.sudoCommand,
		verbose:     p.verbose,
	}
}

// runEngine runs a container engine command, applying root/sudo wrapping and
// the shared dry-run/stdio behavior.
func runEngine(ctx context.Context, cfg engineConfig, args []string, opts runOptions) (string, error) {
	executable := cfg.command
	if cfg.root {
		args = append([]string{executable}, args...)
		executable = cfg.sudoCommand
	}

	if opts.DryRun {
		//nolint:forbidigo // Print command in dry-run mode
		fmt.Println(executable, strings.Join(args, " "))
		return "", nil
	}

	cmdCtx := ctx
	if opts.Interactive {
		// Ctrl+C cancels ctx. Killing the engine then would end the whole session
		// and leave the terminal in raw mode, so the engine handles it itself.
		cmdCtx = context.WithoutCancel(ctx)
	}
	cmd := exec.CommandContext(cmdCtx, executable, args...)

	if opts.Interactive {
		cmd.Stdout = os.Stdout
		cmd.Stdin = os.Stdin
		cmd.Stderr = os.Stderr

		err := cmd.Run()
		if err != nil {
			return "", fmt.Errorf("error running the interactive command :%w", err)
		}
		return "", nil
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if opts.TailLogs {
		cmd.Stdout = io.MultiWriter(&stdout, os.Stdout)
		cmd.Stderr = io.MultiWriter(&stderr, os.Stderr)
	}

	err := cmd.Run()
	if err != nil {
		captured := strings.TrimSpace(stderr.String())
		if captured != "" {
			return "", fmt.Errorf("command execution failed: %s", captured)
		}
		return "", fmt.Errorf("command execution failed: %w", err)
	}
	return stdout.String(), nil
}

type engineRuntime interface {
	engineConfig() engineConfig
	run(ctx context.Context, args []string, opts runOptions) (string, error)
	InspectContainer(ctx context.Context, containerName string) (*containermanager.InspectResult, error)
}

func engineExists(ctx context.Context, rt engineRuntime, containerName string) bool {
	args := []string{"inspect", "--type", "container", containerName}
	_, err := rt.run(ctx, args, runOptions{})
	return err == nil
}

func engineListContainers(
	ctx context.Context,
	rt engineRuntime,
	args []string,
	parse func(string) ([]containermanager.Container, error),
) ([]containermanager.Container, error) {
	out, err := rt.run(ctx, args, runOptions{})
	if err != nil {
		return nil, err
	}
	return parse(out)
}

func prepareCreate(
	ctx context.Context,
	opts containermanager.CreateOptions,
) (*userenv.UserEnvironment, string, string, string, error) {
	userEnv := userenv.LoadUserEnvironment(ctx)

	scriptsDir, err := insidedistrobox.ProvisionScripts(opts.ScriptsDir)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("failed to provision scripts: %w", err)
	}

	// ensure custom home dir exists, if needed
	if !opts.DryRun && opts.ContainerUserCustomHome != "" && !containermanager.PathExists(opts.ContainerUserCustomHome) {
		//nolint:gosec // 0755 is the same as from distrobox v1, let's keep it for compatibility
		if err := os.MkdirAll(opts.ContainerUserCustomHome, 0755); err != nil {
			return nil, "", "", "", fmt.Errorf("failed to create custom home directory: %w", err)
		}
	}

	return userEnv,
		filepath.Join(scriptsDir, "distrobox-init"),
		filepath.Join(scriptsDir, "distrobox-export"),
		filepath.Join(scriptsDir, "distrobox-host-exec"),
		nil
}

func engineRemove(
	ctx context.Context,
	rt engineRuntime,
	containerName string,
	options containermanager.RmOptions,
) error {
	args := []string{"rm"}
	if options.Force {
		args = append(args, "--force")
	}
	args = append(args, "--volumes", containerName)

	_, err := rt.run(ctx, args, runOptions{})
	if err != nil {
		return fmt.Errorf("error removing the container: %w", err)
	}

	if options.RemoveHome {
		err = os.RemoveAll(options.ContainerHome)
		if err != nil {
			return fmt.Errorf("error removing home directory %s: %w", options.ContainerHome, err)
		}
	}
	return nil
}

func engineStop(ctx context.Context, rt engineRuntime, containerNames []string) error {
	args := append([]string{"stop"}, containerNames...)
	_, err := rt.run(ctx, args, runOptions{})
	if err != nil {
		return fmt.Errorf("error stopping containers: %w", err)
	}
	return nil
}

func engineCommit(ctx context.Context, rt engineRuntime, containerID, tag string) error {
	_, err := rt.run(ctx, []string{"container", "commit", containerID, tag}, runOptions{})
	return err
}

func enginePullImage(
	ctx context.Context,
	rt engineRuntime,
	imageName, platform string,
	dryRun bool,
) error {
	var args []string
	if platform != "" {
		args = []string{"pull", "--platform", platform, imageName}
	} else {
		args = []string{"pull", imageName}
	}
	_, err := rt.run(ctx, args, runOptions{DryRun: dryRun, TailLogs: true})
	return err
}

func engineImageExists(ctx context.Context, rt engineRuntime, args []string) bool {
	output, err := rt.run(ctx, args, runOptions{})
	if err != nil {
		return false
	}

	var inspects []inspectOutput
	if err := json.Unmarshal([]byte(output), &inspects); err != nil {
		return false
	}
	return len(inspects) > 0
}

func engineNeedsMigration(ctx context.Context, rt engineRuntime, containerName string) (bool, error) {
	inspect, err := rt.InspectContainer(ctx, containerName)
	if err != nil {
		return false, fmt.Errorf("failed to inspect container %s: %w", containerName, err)
	}
	return containermanager.NeedsMigrationFromLabels(inspect.Labels), nil
}

func enterContainer(
	ctx context.Context,
	rt engineRuntime,
	options containermanager.EnterOptions,
	progress *ui.Progress,
	printer *ui.Printer,
) error {
	userEnv := userenv.LoadUserEnvironment(ctx)
	user := userEnv.User

	command, config, err := generateEnterCommand(
		ctx,
		rt,
		options.ContainerName,
		options.AdditionalFlags,
		options.NoTTY,
		options.NoWorkDir,
		options.CleanPath,
		options.Verbose,
		options.DryRun,
	)
	if err != nil {
		return fmt.Errorf("err: %w", err)
	}

	commandArgs := containermanager.BuildCommandArgs(options.CustomCommand, user, options.NoTTY, config.UnshareGroups)

	if options.DryRun {
		command = append(command, commandArgs...)
		//nolint:forbidigo // Print command in dry-run mode
		fmt.Println(rt.engineConfig().command + " " + strings.Join(command, "\n"))
		return nil
	}

	inspectResult, err := rt.InspectContainer(ctx, options.ContainerName)
	if err != nil || inspectResult.ContainerStatus != containermanager.RunningStatus {
		logTimestamp := containermanager.TimestampNow()

		if err := startContainer(ctx, rt, options.ContainerName, progress); err != nil {
			return err
		}

		// Monitor logs for setup completion
		if err := waitForSetup(ctx, rt, options.ContainerName, logTimestamp, progress, printer); err != nil {
			return err
		}

		progress.Finalize("Container Setup Complete!")
	}

	if _, err := rt.run(ctx, append(command, commandArgs...), runOptions{Interactive: true}); err != nil {
		return err
	}
	return nil
}

func generateEnterCommand(
	ctx context.Context,
	rt engineRuntime,
	containerName string,
	additionalFlags string,
	noTTY bool,
	noWorkDir bool,
	cleanPath bool,
	verbose bool,
	dryRun bool,
) ([]string, *containermanager.InspectResult, error) {
	cmd := []string{}

	if verbose {
		cmd = append(cmd, "--log-level", "debug")
	}

	cmd = append(cmd, "exec")
	cmd = append(cmd, "--interactive")
	cmd = append(cmd, "--detach-keys=")

	containerConfig, err := rt.InspectContainer(ctx, containerName)
	if err != nil {
		if !dryRun {
			return nil, nil, err
		}
		// Dry-run without a live container: build the command from host state,
		// matching the shell (distrobox-enter:578-588).
		containerConfig = &containermanager.InspectResult{
			ContainerHome: userenv.LoadUserEnvironment(ctx).Home,
		}
	}
	// User selection
	if containerConfig.UnshareGroups {
		cmd = append(cmd, "--user=root")
	} else {
		userEnv := userenv.LoadUserEnvironment(ctx)
		username := userEnv.User
		cmd = append(cmd, fmt.Sprintf("--user=%s", username))
	}

	// TTY allocation — auto-detect headless mode like the shell version:
	// if stdin or stdout is not a terminal, skip --tty.
	if !noTTY && containermanager.IsTTY() {
		cmd = append(cmd, "--tty")
	}

	// Working directory
	workdir, err := containermanager.GetWorkDir(containerConfig.ContainerHome, noWorkDir)
	if err != nil {
		return nil, nil, fmt.Errorf("error getting the workdir: %w", err)
	}

	cmd = append(cmd, fmt.Sprintf("--workdir=%s", workdir))
	cmd = append(cmd, fmt.Sprintf("--env=PWD=%s", workdir))

	executablePath, err := executable.Path()
	if err != nil {
		return nil, nil, fmt.Errorf("error getting the executable path: %w", err)
	}

	// Environment variables
	cmd = append(cmd, fmt.Sprintf("--env=CONTAINER_ID=%s", containerName))
	cmd = append(cmd, fmt.Sprintf("--env=DISTROBOX_PATH=%s", executablePath))

	for _, env := range containermanager.FilterEnvVars() {
		cmd = append(cmd, fmt.Sprintf("--env=%s", env))
	}
	// PATH handling
	containerPaths := containermanager.BuildContainerPath(cleanPath, os.Getenv("PATH"), containerConfig.ContainerPath)
	cmd = append(cmd, fmt.Sprintf("--env=PATH=%s", containerPaths))

	// XDG_DATA_DIRS
	xdgDataDirs := containermanager.BuildXDGPaths("XDG_DATA_DIRS", []string{"/usr/local/share", "/usr/share"})
	cmd = append(cmd, fmt.Sprintf("--env=XDG_DATA_DIRS=%s", xdgDataDirs))

	// XDG_CONFIG_DIRS
	xdgConfigDirs := containermanager.BuildXDGPaths("XDG_CONFIG_DIRS", []string{"/etc/xdg"})
	cmd = append(cmd, fmt.Sprintf("--env=XDG_CONFIG_DIRS=%s", xdgConfigDirs))

	// XDG home directories
	cmd = append(cmd, fmt.Sprintf("--env=XDG_CACHE_HOME=%s/.cache", containerConfig.ContainerHome))
	cmd = append(cmd, fmt.Sprintf("--env=XDG_CONFIG_HOME=%s/.config", containerConfig.ContainerHome))
	cmd = append(cmd, fmt.Sprintf("--env=XDG_DATA_HOME=%s/.local/share", containerConfig.ContainerHome))
	cmd = append(cmd, fmt.Sprintf("--env=XDG_STATE_HOME=%s/.local/state", containerConfig.ContainerHome))

	// Additional flags
	if len(additionalFlags) > 0 {
		cmd = append(cmd, strings.Fields(additionalFlags)...)
	}

	// Container name
	cmd = append(cmd, containerName)

	return cmd, containerConfig, nil
}

func startContainer(ctx context.Context, rt engineRuntime, containerName string, progress *ui.Progress) error {
	// Start the container
	_, err := rt.run(ctx, []string{"start", containerName}, runOptions{Interactive: true})
	if err != nil {
		return fmt.Errorf("failed to start container: %w", err)
	}

	// Check if container is running after start
	inspectResult, err := rt.InspectContainer(ctx, containerName)
	if err != nil || inspectResult.ContainerStatus != containermanager.RunningStatus {
		logs, err := rt.run(ctx, []string{"logs", containerName}, runOptions{})
		if err != nil {
			return fmt.Errorf("could not inspect container logs: %w", err)
		}
		return fmt.Errorf("could not start entrypoint.\n%s", logs)
	}

	progress.Next("Starting container...")

	userEnv := userenv.LoadUserEnvironment(ctx)

	cacheDir := os.Getenv("XDG_CACHE_HOME")
	if cacheDir == "" {
		cacheDir = filepath.Join(userEnv.Home, ".cache")
	}
	cacheDir = filepath.Join(cacheDir, "distrobox")

	// Create cache directory
	if err := os.MkdirAll(cacheDir, 0755); err != nil { //nolint:gosec // we need this writable by everybody
		return fmt.Errorf("failed to create cache directory: %w", err)
	}
	return nil
}

func waitForSetup(
	ctx context.Context,
	rt engineRuntime,
	containerName string,
	since string,
	progress *ui.Progress,
	printer *ui.Printer,
) error {
	errorLabel := rt.engineConfig().errorLabel
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s: %w", errorLabel, err)
		}

		// Check container is still running
		inspectResult, err := rt.InspectContainer(ctx, containerName)
		if err != nil {
			printer.PrintError("\nContainer Setup Failure!")
			return fmt.Errorf("container stopped during setup: %w", err)
		}
		if inspectResult.ContainerStatus != containermanager.RunningStatus {
			printer.PrintError("\nContainer Setup Failure!")
			return fmt.Errorf(
				"container stopped during setup: status=%s",
				inspectResult.ContainerStatus,
			)
		}

		// Get logs
		nextSince := containermanager.TimestampNow()
		output, err := rt.run(ctx, []string{"logs", "--since", since, containerName}, runOptions{})
		if err != nil {
			time.Sleep(logsRetryInterval)
			continue
		}
		since = nextSince

		lines := strings.Split(output, "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)

			switch {
			case strings.HasPrefix(line, "+"):
				// Ignore logging commands
				continue

			case strings.HasPrefix(line, "Error:"):
				progress.Fail()
				printer.PrintError(line)
				return fmt.Errorf("container setup error: %s", line)

			case strings.HasPrefix(line, "Warning:"):
				printer.PrintWarning(line)

			case strings.HasPrefix(line, "distrobox:"):
				parts := strings.SplitN(line, " ", 2)
				if len(parts) > 1 {
					progress.Done()
					progress.Next("%s", parts[1])
				}

			case strings.HasPrefix(line, "container_setup_done"):
				return nil
			}
		}

		time.Sleep(setupPollInterval)
	}
}

type inspectRunner interface {
	run(ctx context.Context, args []string, opts runOptions) (string, error)
}

func inspectContainer(
	ctx context.Context,
	rt inspectRunner,
	args []string,
	cmdFor func(inspectOutput) []string,
) (*containermanager.InspectResult, error) {
	output, err := rt.run(ctx, args, runOptions{})
	if err != nil {
		return nil, err
	}

	var inspects []inspectOutput
	if err := json.Unmarshal([]byte(output), &inspects); err != nil {
		return nil, fmt.Errorf("error unmarshaling json into containerInspect: %w", err)
	}
	if len(inspects) == 0 {
		return nil, errors.New("container not found")
	}

	inspect := inspects[0]
	return parseInspectResult(inspect, cmdFor(inspect)), nil
}

func parseInspectResult(inspect inspectOutput, cmd []string) *containermanager.InspectResult {
	config := containermanager.InspectResult{}
	config.ContainerID = inspect.ID
	config.ContainerStatus = inspect.State.Status
	// Podman inspect exposes the image name as top-level ImageName; Docker
	// inspect does not (it only carries it in Config.Image), so fall back.
	config.ContainerImage = inspect.ImageName
	if config.ContainerImage == "" {
		config.ContainerImage = inspect.Config.Image
	}
	config.NetworkMode = inspect.HostConfig.NetworkMode
	config.IpcMode = inspect.HostConfig.IpcMode
	config.PidMode = inspect.HostConfig.PidMode
	config.Env = inspect.Config.Env
	config.Cmd = cmd

	// Populate mount info
	config.Mounts = make([]containermanager.MountInfo, 0, len(inspect.Mounts))
	for _, m := range inspect.Mounts {
		// Podman lists mount options in Options; Docker carries them in Mode.
		mountOptions := strings.Join(m.Options, ",")
		if mountOptions == "" {
			mountOptions = m.Mode
		}
		config.Mounts = append(config.Mounts, containermanager.MountInfo{
			Source:      m.Source,
			Destination: m.Destination,
			Options:     mountOptions,
		})
	}

	// Check for unshare_groups label
	if v, ok := inspect.Config.Labels["distrobox.unshare_groups"]; ok && v == "1" {
		config.UnshareGroups = true
	}

	// Expose the full label set so callers (e.g. migrate) can read
	// distrobox.version and other distrobox-managed labels.
	config.Labels = inspect.Config.Labels

	// Extract HOME and PATH from container env
	for _, env := range inspect.Config.Env {
		if strings.HasPrefix(env, "HOME=") {
			config.ContainerHome = strings.TrimPrefix(env, "HOME=")
		} else if strings.HasPrefix(env, "PATH=") {
			config.ContainerPath = strings.TrimPrefix(env, "PATH=")
		}
	}

	return &config
}
