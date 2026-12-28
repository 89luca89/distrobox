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
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/89luca89/distrobox/internal/userenv"
	"github.com/89luca89/distrobox/pkg/containermanager"
	"github.com/89luca89/distrobox/pkg/ui"
)

type Podman struct {
	command       podmanCommand
	root          bool
	sudoCommand   string
	verbose       bool
	usernsNoLimit bool
}

// podmanCommand represents the executable name for the Podman provider.
type podmanCommand string

const (
	podmanCommandPodman   podmanCommand = "podman"
	podmanCommandLauncher podmanCommand = "podman-launcher"
)

var _ containermanager.ContainerManager = &Podman{}

func newPodman(command podmanCommand, root bool, sudoCommand string, verbose, usernsNoLimit bool) *Podman {
	return &Podman{
		command:       command,
		sudoCommand:   sudoCommand,
		root:          root,
		verbose:       verbose,
		usernsNoLimit: usernsNoLimit,
	}
}

func NewPodman(root bool, sudoCommand string, verbose, usernsNoLimit bool) *Podman {
	return newPodman(podmanCommandPodman, root, sudoCommand, verbose, usernsNoLimit)
}

func NewPodmanLauncher(root bool, sudoCommand string, verbose, usernsNoLimit bool) *Podman {
	return newPodman(podmanCommandLauncher, root, sudoCommand, verbose, usernsNoLimit)
}

func (p *Podman) CloneAsRoot() containermanager.ContainerManager {
	cp := *p
	cp.root = true
	return &cp
}

func (p *Podman) Name() string {
	return string(p.command)
}

// podmanContainer represents the JSON output from `podman ps --format json`.
type podmanContainer struct {
	ID     string            `json:"ID"`
	Image  string            `json:"Image"`
	Names  []string          `json:"Names"`
	Status string            `json:"Status"`
	Labels map[string]string `json:"Labels"`
}

func (p *Podman) ListContainers(ctx context.Context) ([]containermanager.Container, error) {
	return engineListContainers(ctx, p, []string{"ps", "-a", "--no-trunc", "--format", "json"}, parsePodmanContainerList)
}

func (p *Podman) Create(
	ctx context.Context,
	opts containermanager.CreateOptions,
) error {
	userEnv, initPath, exportPath, hostexecPath, err := prepareCreate(ctx, opts)
	if err != nil {
		return err
	}

	cmd := p.makeCreateCommand(
		ctx,
		opts.ContainerName,
		opts.ContainerImage,
		opts.AdditionalFlags,
		opts.ContainerHostname,
		opts.AdditionalPackages,
		opts.AdditionalVolumes,
		opts.ContainerUserCustomHome,
		opts.ContainerPlatform,
		opts.Nopasswd,
		opts.Init,
		opts.ContainerPreInitHook,
		opts.ContainerInitHook,
		opts.Nvidia,
		opts.UnshareDevsys,
		opts.UnshareGroups,
		opts.UnshareIPC,
		opts.UnshareNetNS,
		opts.UnshareProcess,
		opts.DryRun,
		userEnv,
		initPath,
		exportPath,
		hostexecPath,
	)

	_, err = p.run(ctx, cmd, runOptions{DryRun: opts.DryRun})
	if err != nil {
		return fmt.Errorf("failed to create container: %w", err)
	}
	return nil
}

// makeCreateCommand builds the podman create command with all necessary options.
//
//nolint:gocognit,funlen // ignore complexity here, the function is mostly imperative option appending
func (p *Podman) makeCreateCommand(
	ctx context.Context,
	containerName string,
	containerImage string,
	containerAdditionalFlags []string,
	containerHostname string,
	containerAdditionalPackages []string,
	containerAdditionalVolumes []string,
	containerUserCustomHome string,
	containerPlatform string,
	nopasswd bool,
	init bool,
	containerPreInitHook string,
	containerInitHook string,
	nvidia bool,
	unshareDevsys bool,
	unshareGroups bool,
	unshareIPC bool,
	unshareNetNS bool,
	unshareProcess bool,
	dryRun bool,
	userEnv *userenv.UserEnvironment,
	distroboxInitPath string,
	distroboxExportPath string,
	distroboxHostexecPath string,
) []string {
	containerUserHome := userEnv.Home
	containerUserName := userEnv.User
	containerUserUID := userEnv.UserID
	containerUserGID := userEnv.GroupID
	shellFilepath := filepath.Base(userEnv.Shell)

	var options []string

	if containerPlatform != "" {
		options = append(options, "--platform="+containerPlatform)
	}
	options = append(options, "--hostname", containerHostname)
	options = append(options, "--name", containerName)
	options = append(options, "--privileged")
	options = append(options, "--security-opt", "label=disable")
	options = append(options, "--security-opt", "apparmor=unconfined")
	options = append(options, "--pids-limit=-1")
	options = append(options, "--user", "root:root")

	if !unshareIPC {
		options = append(options, "--ipc", "host")
	}

	if !unshareNetNS {
		options = append(options, "--network", "host")
	}

	if !unshareProcess {
		options = append(options, "--pid", "host")
	}

	// Mount useful stuff inside the container.
	// We also mount host's root filesystem to /run/host, to be able to syphon
	// dynamic configurations from the host.
	//
	// Mount user home, dev and host's root inside container.
	// This grants access to external devices like usb webcams, disks and so on.
	//
	// Mount also the distrobox-init utility as the container entrypoint.
	// Also mount in the container the distrobox-export and distrobox-host-exec
	// utilities.

	options = append(options, "--label", "manager=distrobox")
	options = append(
		options,
		"--label",
		fmt.Sprintf("distrobox.unshare_groups=%d", containermanager.Btoi(unshareGroups)),
	)
	options = append(
		options,
		"--label",
		fmt.Sprintf("%s=%d", containermanager.VersionLabelKey, containermanager.SchemaVersion),
	)
	options = append(options, "--env", fmt.Sprintf("SHELL=%s", shellFilepath))
	options = append(options, "--env", fmt.Sprintf("HOME=%s", containerUserHome))
	options = append(options, "--env", "container=podman")
	options = append(
		options,
		"--env",
		"TERMINFO_DIRS=/usr/share/terminfo:/run/host/usr/share/terminfo",
	)
	options = append(options, "--env", fmt.Sprintf("CONTAINER_ID=%s", containerName))
	options = append(options, "--volume", "/tmp:/tmp"+containermanager.BindPropagation())
	options = append(options, "--volume", fmt.Sprintf("%s:%s", distroboxExportPath, "/usr/bin/distrobox-export:ro"))
	options = append(
		options,
		"--volume",
		fmt.Sprintf("%s:%s", distroboxHostexecPath, "/usr/bin/distrobox-host-exec:ro"),
	)
	options = append(options, "--volume", fmt.Sprintf("%s:%s%s", containerUserHome, containerUserHome, containermanager.BindPropagation()))

	// Due to breaking change in https://github.com/opencontainers/runc/commit/d4b670fca6d0ac606777376440ffe49686ce15f4
	// now we cannot mount /:/run/host as before, as it will try to mount RO partitions as RW thus breaking things.
	// This will ensure we will mount directories one-by-one thus avoiding this problem.
	//
	// This happens ONLY with podman+runc, docker and lilipod are unaffected,
	// so let's do this only if we have podman AND runc.
	if !dryRun && p.usesRunc(ctx) {
		options = append(options, hostRootMountsForRunc(ctx)...)
	} else {
		options = append(options, "--volume", "/:/run/host/"+containermanager.BindPropagation())
	}

	if !unshareDevsys {
		options = append(options, "--volume", "/dev:/dev"+containermanager.BindPropagation())
		options = append(options, "--volume", "/sys:/sys"+containermanager.BindPropagation())
	}

	// This fix is needed so that the container can have a separate devpts instance
	// inside
	// This will mount an empty /dev/pts, and the init will take care of mounting
	// a new devpts with the proper flags set
	// Mounting an empty volume there, is needed in order to ensure that no package
	// manager tries to fiddle with /dev/pts/X that would not be writable by them
	//
	// This implementation is done this way in order to be compatible with both
	// docker and podman
	if !unshareDevsys {
		options = append(options, "--volume", "/dev/pts")
		options = append(options, "--volume", "/dev/null:/dev/ptmx")
	}

	// This fix is needed as on Selinux systems, the host's selinux sysfs directory
	// will be mounted inside the rootless container.
	//
	// This works around this and allows the rootless container to work when selinux
	// policies are installed inside it.
	//
	// Ref. Podman issue 4452:
	//    https://github.com/containers/podman/issues/4452
	if containermanager.PathExists("/sys/fs/selinux") {
		options = append(options, "--volume", "/sys/fs/selinux")
	}

	// This fix is needed as systemd (or journald) will try to set ACLs on this
	// path. For now overlayfs and fuse.overlayfs are not compatible with ACLs
	//
	// This works around this using an unnamed volume so that this path will be
	// mounted with a normal non-overlay FS, allowing ACLs and preventing errors.
	//
	// This work around works in conjunction with distrobox-init's package manager
	// setups.
	// So that we can use pre/post hooks for package managers to present to the
	// systemd install script a blank path to work with, and mount the host's
	// journal path afterwards.
	options = append(options, "--volume", "/var/log/journal")

	// In some systems, for example using sysvinit, /dev/shm is a symlink
	// to /run/shm, instead of the other way around.
	// Resolve this detecting if /dev/shm is a symlink and mount original
	// source also in the container.
	if containermanager.IsSymlink("/dev/shm") && !unshareIPC {
		realPath, err := filepath.EvalSymlinks("/dev/shm")
		if err == nil {
			options = append(options, "--volume", fmt.Sprintf("%s:%s", realPath, realPath))
		}
	}

	// Ensure support forwarding of RedHat subscription-manager
	// This is needed in order to have a working subscription forwarded into the container,
	// this will ensure that rhel-9-for-x86_64-appstream-rpms and rhel-9-for-x86_64-baseos-rpms repos
	// will be available in the container, so that distrobox-init will be able to
	// install properly all the dependencies like mesa drivers.
	//
	// /run/secrets is a standard location for RHEL containers, that is being pointed by
	// /etc/rhsm-host by default.
	rhelSubscriptionFiles := []string{
		"/etc/pki/entitlement/:/run/secrets/etc-pki-entitlement:ro",
		"/etc/rhsm/:/run/secrets/rhsm:ro",
		"/etc/yum.repos.d/redhat.repo:/run/secrets/redhat.repo:ro",
	}
	for _, rhelFile := range rhelSubscriptionFiles {
		parts := strings.Split(rhelFile, ":")
		if containermanager.PathExists(parts[0]) {
			options = append(options, "--volume", rhelFile)
		}
	}

	// If we have a custom home to use,
	//	1- override the HOME env variable
	//	2- export the DISTROBOX_HOST_HOME env variable pointing to original HOME
	// 	3- mount the custom home inside the container.
	if containerUserCustomHome != "" {
		options = append(options, "--env", fmt.Sprintf("HOME=%s", containerUserCustomHome))
		options = append(options, "--env", fmt.Sprintf("DISTROBOX_HOST_HOME=%s", containerUserHome))
		options = append(
			options,
			"--volume",
			fmt.Sprintf("%s:%s%s", containerUserCustomHome, containerUserCustomHome, containermanager.BindPropagation()),
		)
	}

	// Mount also the /var/home dir on ostree based systems
	// do this only if $HOME was not already set to /var/home/username
	homePath := fmt.Sprintf("/var/home/%s", containerUserName)
	if containerUserHome != homePath && containermanager.PathExists(homePath) {
		options = append(options, "--volume", fmt.Sprintf("%s:%s%s", homePath, homePath, containermanager.BindPropagation()))
	}

	// Mount also the XDG_RUNTIME_DIR to ensure functionality of the apps.
	// This is skipped in case of initful containers, so that a dedicated
	// systemd user session can be used.
	xdgRuntimeDir := fmt.Sprintf("/run/user/%s", containerUserUID)
	if containermanager.PathExists(xdgRuntimeDir) && !init {
		options = append(options, "--volume", fmt.Sprintf("%s:%s%s", xdgRuntimeDir, xdgRuntimeDir, containermanager.BindPropagation()))
	}

	// These are dynamic configs needed by the container to function properly
	// and integrate with the host
	//
	// We're doing this now instead of inside the init because some distros will
	// have symlinks places for these files that use absolute paths instead of
	// relative paths.
	// This is the bare minimum to ensure connectivity inside the container.
	// These files, will then be kept updated by the main loop every 15 seconds.
	if !unshareNetNS {
		netFiles := []string{
			"/etc/hosts",
			"/etc/resolv.conf",
		}

		// If container_hostname is custom, we skip mounting /etc/hostname, else
		// we want to keep it in sync
		hostname, _ := os.Hostname()
		if containerHostname == hostname {
			netFiles = append(netFiles, "/etc/hostname")
		}

		for _, netFile := range netFiles {
			if containermanager.PathExists(netFile) {
				options = append(options, "--volume", fmt.Sprintf("%s:%s:ro", netFile, netFile))
			}
		}
	}

	// if nopasswd, then let the init know via a mountpoint
	if nopasswd {
		options = append(options, "--volume", "/dev/null:/run/.nopasswd:ro")
	}

	// Signal rootless mode explicitly so distrobox-init does not rely solely on
	// the /etc/shadow heuristic, which gives false positives on Docker Desktop /
	// macOS where the container always has root over the VM filesystem.
	if !p.root {
		options = append(options, "--volume", "/dev/null:/run/.distrobox.rootless:ro")
	}

	// Add additional flags
	options = append(options, containerAdditionalFlags...)

	// Add additional volumes
	for _, vol := range containerAdditionalVolumes {
		options = append(options, "--volume", vol)
	}

	// Podman-specific flags
	// If possible, always prefer crun, as it allows keeping original groups.
	// useful for rootless containers.
	if commandExists("crun") {
		options = append(options, "--runtime=crun")
	}
	options = append(options, "--annotation", "run.oci.keep_original_groups=1")
	options = append(options, "--ulimit", "host")

	// For init containers, use podman's systemd support
	if init {
		options = append(options, "--systemd=always")
	}

	// Use keep-id only if going rootless. The usernsNoLimit struct field
	// (resolved from cfg.UsernsNoLimit / DBX_USERNS_NOLIMIT in the config
	// layer) drops the :size cap, matching the shell (distrobox-create:962-977).
	if !p.root {
		if !p.usernsNoLimit && (dryRun || p.supportsKeepIDSize(ctx, containerImage)) {
			options = append(options, "--userns", "keep-id:size=65536")
		} else {
			options = append(options, "--userns", "keep-id")
		}
	}

	// Now execute the entrypoint, refer to `distrobox-init -h` for instructions
	// containerManager
	// Be aware that entrypoint corresponds to distrobox-init, the copying of it
	// inside the container is moved to distrobox-enter, in the start phase.
	// This is done to make init, export and host-exec location independent from
	// the host, and easier to upgrade.
	//
	// We set the entrypoint _before_ running the container image so that
	// we can override any user provided entrypoint if need be
	options = append(options, "--volume", fmt.Sprintf("%s:%s", distroboxInitPath, "/usr/bin/entrypoint:ro"))
	options = append(options, "--entrypoint", "/usr/bin/entrypoint")

	// Build the rest of the arguments for distrobox-init
	//
	// The arguments will be passed to distrobox-init as the entrypoint
	homeToUse := containerUserHome
	if containerUserCustomHome != "" {
		homeToUse = containerUserCustomHome
	}
	args := []string{
		"--verbose",
		"--name", containerUserName,
		"--user", containerUserUID,
		"--group", containerUserGID,
		"--home", homeToUse,
		"--init", strconv.Itoa(containermanager.Btoi(init)),
		"--nvidia", strconv.Itoa(containermanager.Btoi(nvidia)),
		"--pre-init-hooks", containerPreInitHook,
		"--additional-packages", strings.Join(containerAdditionalPackages, " "),
		"--", containerInitHook,
	}

	// Final assembly of the command
	// podman create [options] image [args...]
	//nolint:mnd // 2 is fine here, it's "create" and image
	cmd := make([]string, 0, len(options)+len(args)+2)
	cmd = append(cmd, "create")
	cmd = append(cmd, options...)
	cmd = append(cmd, containerImage)
	cmd = append(cmd, args...)

	return cmd
}

func (p *Podman) Exists(ctx context.Context, containerName string) bool {
	return engineExists(ctx, p, containerName)
}

func (p *Podman) run(ctx context.Context, args []string, opts runOptions) (string, error) {
	return runEngine(ctx, p.engineConfig(), args, opts)
}

func (p *Podman) Enter(
	ctx context.Context,
	options containermanager.EnterOptions,
	progress *ui.Progress,
	printer *ui.Printer,
) error {
	return enterContainer(ctx, p, options, progress, printer)
}

func (p *Podman) ImageExists(ctx context.Context, imageName string) bool {
	return engineImageExists(ctx, p, []string{"inspect", "--type", "image", "--format", "json", imageName})
}

func (p *Podman) PullImage(ctx context.Context, imageName string, platform string, dryRun bool) error {
	return enginePullImage(ctx, p, imageName, platform, dryRun)
}

func (p *Podman) Remove(
	ctx context.Context,
	containerName string,
	options containermanager.RmOptions,
) error {
	return engineRemove(ctx, p, containerName, options)
}

func (p *Podman) Stop(ctx context.Context, containerNames []string) error {
	return engineStop(ctx, p, containerNames)
}

func parsePodmanContainerList(output string) ([]containermanager.Container, error) {
	output = strings.TrimSpace(output)
	if output == "" {
		return nil, nil
	}

	var containers []containermanager.Container

	var pc []podmanContainer
	if err := json.Unmarshal([]byte(output), &pc); err != nil {
		return nil, fmt.Errorf("failed to parse container JSON: %w", err)
	}

	const containerIDMaxLength = 12

	for _, c := range pc {
		id := c.ID
		if len(id) > containerIDMaxLength {
			id = id[:containerIDMaxLength]
		}

		name := ""
		if len(c.Names) > 0 {
			name = c.Names[0]
		}

		containers = append(containers, containermanager.Container{
			ID:     id,
			Image:  c.Image,
			Name:   name,
			Status: c.Status,
			Labels: c.Labels,
		})
	}
	return containers, nil
}

func commandExists(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

// supportsKeepIDSize tests whether podman supports the keep-id:size= userns option
// by attempting a quick container run. Older podman versions do not support the size suboption.
func (p *Podman) supportsKeepIDSize(ctx context.Context, image string) bool {
	_, err := p.run(ctx, []string{"run", "--rm", "--userns=keep-id:size=65536", image, "/bin/true"}, runOptions{})
	if err == nil {
		return true
	}
	// If the error mentions "size" as unknown option, the feature is not supported.
	// Other errors (e.g., /bin/true not found exit 127) mean the option itself was accepted.
	return !strings.Contains(err.Error(), "unknown option specified: \"size\"")
}

// usesRunc detects whether podman is configured to use runc as the OCI runtime.
// Only the runtime name is checked: since Podman 6.2 the full info output
// embeds crun's features, which mention "org.opencontainers.runc...".
func (p *Podman) usesRunc(ctx context.Context) bool {
	out, err := p.run(ctx, []string{"info", "--format", "{{.Host.OCIRuntime.Name}}"}, runOptions{})
	if err != nil {
		return false
	}

	return strings.Contains(out, "runc")
}

// hostRootMountsForRunc returns per-directory volume mounts for /run/host,
// working around a runc breaking change that prevents mounting / as a whole.
func hostRootMountsForRunc(ctx context.Context) []string {
	var mounts []string

	entries, err := os.ReadDir("/")
	if err != nil {
		return mounts
	}

	for _, entry := range entries {
		// Skip hidden directories (shell glob /* doesn't match dotfiles)
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		rootdir := "/" + entry.Name()

		// Skip symlinks
		info, err := os.Lstat(rootdir)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}

		target := fmt.Sprintf("%s:/run/host%s", rootdir, rootdir)
		if isMountReadOnly(ctx, rootdir) {
			mounts = append(mounts, "--volume", target+containermanager.ReadOnlyBindPropagation())
		} else {
			mounts = append(mounts, "--volume", target+containermanager.BindPropagation())
		}
	}

	return mounts
}

// isMountReadOnly checks if the given path resides on a read-only mount
// by parsing findmnt output. Equivalent to shell:
// findmnt --notruncate --noheadings --list --output OPTIONS --target "$path" | tr ',' '\n' | grep -q "^ro$".
func isMountReadOnly(ctx context.Context, path string) bool {
	out, err := exec.CommandContext(
		ctx,
		"findmnt", "--notruncate", "--noheadings", "--list",
		"--output", "OPTIONS", "--target", path,
	).Output()
	if err != nil {
		return false
	}

	for _, opt := range strings.Split(string(out), ",") {
		if strings.TrimSpace(opt) == "ro" {
			return true
		}
	}

	return false
}

func (p *Podman) Commit(ctx context.Context, containerID string, tag string) error {
	return engineCommit(ctx, p, containerID, tag)
}

// NeedsMigration reports whether the named container was created with a
// distrobox schema version older than the one this binary supports. A
// container with no distrobox.version label (or with an unparsable one)
// is treated as schema version 0, so it always needs migration.
func (p *Podman) NeedsMigration(ctx context.Context, containerName string) (bool, error) {
	return engineNeedsMigration(ctx, p, containerName)
}

func (p *Podman) InspectContainer(ctx context.Context, containerName string) (*containermanager.InspectResult, error) {
	return inspectContainer(
		ctx,
		p,
		[]string{"inspect", "--type", "container", "--format", "json", containerName},
		func(inspect inspectOutput) []string {
			if len(inspect.Args) > 0 {
				return inspect.Args
			}
			return inspect.Config.Cmd
		},
	)
}
