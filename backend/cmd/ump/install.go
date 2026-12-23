package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Paths and ids of the sandbox layout, which must match internal/sandbox; ump keeps its own copy since it stays on the standard library
const (
	umpBinaryPath = "/usr/local/bin/ump"
	workspaceDir  = "/workspace"
	umpDir        = "/ump"
	foldersDir    = "/ump/folders"
	// runDir holds the exec shim's pid files; it lives outside /ump so the agent user cannot swap it out
	runDir        = "/run/ump"
	agentUID      = 1000
	mcpUID        = 1001
	sshConfigPath = "/etc/ssh/ssh_config.d/ump.conf"
	sshConfig     = "# Written by Umpteenth: SSH connections leave the sandbox through the egress proxy\nHost *\n  ProxyCommand " + umpBinaryPath + " connect %h %p\n"
)

// layoutRoot prefixes every layout path; tests point it at a temporary directory
var layoutRoot = "/"

func init() {
	register("install", command{
		Summary:  "Copy the ump binary to a path, e.g. into a volume a sandbox shares with its init container",
		Internal: true,
		Run:      runInstall,
	})
	register("check-dirs", command{
		Summary:  "Fail if the image has a link on the way to a directory something gets mounted at",
		Internal: true,
		Run:      runCheckDirs,
	})
	register("check-self", command{
		Summary:  "Fail if the image lets the agent replace the ump binary",
		Internal: true,
		Run:      runCheckSelf,
	})
}

// runInstall copies the running binary, which lets an init container hand ump to a sandbox whose image doesn't have it
func runInstall(args []string) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(os.Stderr, "Usage: ump install <path>")
		return 2
	}
	if err := copySelf(args[0]); err != nil {
		errorf("install", "%v", err)
		return 1
	}
	return 0
}

// runCheckDirs makes sure mounts land where the adapter wants them, which it has to know before anything is mounted
// A link could otherwise lead a host folder over the sandbox's own directories, such as the one root runs ump from
func runCheckDirs(dirs []string) int {
	for _, dir := range dirs {
		// Creating the missing directories does no harm, since the container that runs this is thrown away
		if err := makeDirs(layoutRoot, dir, os.Getuid(), os.Getgid()); err != nil {
			errorf("check-dirs", "%v", err)
			return 1
		}
	}
	return 0
}

// runCheckSelf makes sure the agent can't put a binary of its own in this one's place, which gets the credentials of the stdio MCP servers it starts
func runCheckSelf([]string) int {
	if path := agentControls(os.Args[0]); path != "" {
		errorf("check-self", "the image lets the agent replace %s, because %s is a link or uid %d can write to it; make it a plain directory that only root can write to", os.Args[0], path, agentUID)
		return 1
	}
	return 0
}

// pinOwnPath makes sure the path this binary was started from keeps leading to this binary, since the adapter goes on to run it from there as root
// An image could otherwise have a link on the way that belongs to the agent, or let the agent rename a folder in the root directory
func pinOwnPath() error {
	self := os.Args[0]
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		return err
	}
	if real != self {
		return fmt.Errorf("the image has a link on the way to %s, which has to be made of plain directories", filepath.Dir(self))
	}
	if err := os.Lchown("/", 0, 0); err != nil {
		return err
	}
	return os.Chmod("/", 0o755) // #nosec G302 -- every user has to get into the root directory
}

// makeDirs creates a directory below root and its missing parents with the given owner, leaving existing ones unchanged
// It refuses a link on the way, since an image could lead root into a host folder or another user's directory with one
func makeDirs(root, dir string, uid, gid int) error {
	path := root
	for name := range strings.SplitSeq(strings.Trim(dir, "/"), "/") {
		path = filepath.Join(path, name)
		info, err := os.Lstat(path)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("the image has a link or a file at %s, which has to be a plain directory", path)
			}
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Mkdir(path, 0o755); err != nil { // #nosec G301 -- the mode the Docker adapter gives new directories
			return err
		}
		if err := os.Chown(path, uid, gid); err != nil {
			return err
		}
		if err := os.Chmod(path, 0o755); err != nil { // #nosec G302 -- the same mode, whatever the umask is
			return err
		}
	}
	return nil
}

// installLayout creates what the Docker adapter copies into a sandbox before it starts: the ump CLI, the agent's directories and the shim's run directory
// Adapters that can only start a sandbox from its image, such as Kubernetes, have ump init do it instead, before any command can run
func installLayout(proxied bool) error {
	// The directories come first, and existing ones get the owner and mode the adapters promise too
	dirs := []struct {
		path string
		mode os.FileMode
		uid  int
	}{
		{workspaceDir, 0o755, agentUID},
		{umpDir, 0o755, agentUID},
		// World-writable and sticky like /tmp, since every user's shim writes its pid files here
		{runDir, 0o777 | os.ModeSticky, 0},
	}
	for _, dir := range dirs {
		if err := makeDirs(layoutRoot, dir.path, 0, 0); err != nil {
			return err
		}
		path := filepath.Join(layoutRoot, dir.path)
		if err := os.Lchown(path, dir.uid, dir.uid); err != nil {
			return err
		}
		if err := os.Chmod(path, dir.mode); err != nil {
			return err
		}
	}

	// Proxied sandboxes send SSH through the egress proxy, so git over SSH works without a route of their own
	if proxied {
		if err := makeDirs(layoutRoot, filepath.Dir(sshConfigPath), 0, 0); err != nil {
			return err
		}

		// Whatever the image has there is removed rather than written to, since writing would follow a link and wait forever on a pipe
		path := filepath.Join(layoutRoot, sshConfigPath)
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(sshConfig), 0o644); err != nil { // #nosec G306 -- every user's ssh reads it
			return err
		}
	}

	if err := makeDirs(layoutRoot, filepath.Dir(umpBinaryPath), 0, 0); err != nil {
		return err
	}
	return copySelf(filepath.Join(layoutRoot, umpBinaryPath))
}

// copySelf writes the running binary to path through a temporary file, so nobody ever runs a half-written copy
func copySelf(path string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to locate the ump binary: %w", err)
	}
	src, err := os.Open(self) // #nosec G304 -- the running executable
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // #nosec G301 G703 -- the directory of an executable every user runs
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ump-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // #nosec G703 -- the temporary file this function created
	_, copyErr := io.Copy(tmp, src)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return fmt.Errorf("failed to copy ump to %s: %w", path, err)
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil { // #nosec G302 G703 -- an executable every user runs
		return err
	}
	return os.Rename(tmp.Name(), path) // #nosec G703 -- the adapter names where ump goes
}
