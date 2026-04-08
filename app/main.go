package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// Usage: your_docker.sh run <image> <command> <arg1> <arg2> ...
func main() {
	command := os.Args[3]
	args := os.Args[4:len(os.Args)]

	// Setup isolated filesystem
	dir := createChroot(command)
	defer os.RemoveAll(dir)

	cmd := exec.Command(command, args...)

	// Map standard streams
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Chroot:     dir,
		Cloneflags: syscall.CLONE_NEWPID | syscall.CLONE_NEWNS | syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getuid(), Size: 1},
		},
		GidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getegid(), Size: 1},
		},
	}

	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		panic(err)
	}
}

func createChroot(src string) string {
	dir, err := os.MkdirTemp("", "chroot")
	if err != nil {
		panic(err)
	}

	dest := filepath.Join(dir, src)

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		panic(err)
	}
	srcBytes, err := os.ReadFile(src)
	if err != nil {
		panic(err)
	}

	if err := os.WriteFile(dest, srcBytes, 0755); err != nil {
		panic(err)
	}

	devDir := filepath.Join(dir, "dev")
	if err := os.MkdirAll(devDir, 0755); err != nil {
		panic(err)
	}

	devNull := filepath.Join(devDir, "null")
	if err := os.WriteFile(devNull, []byte{}, 0644); err != nil {
		panic(err)
	}

	return dir
}
