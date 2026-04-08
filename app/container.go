package main

import (
	"os"
	"os/exec"
	"syscall"
)

type Container struct {
	Command string
	Args    []string
	RootFS  string
}

func (c *Container) Run() error {
	cmd := exec.Command(c.Command, c.Args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Chroot:     c.RootFS,
		Cloneflags: syscall.CLONE_NEWPID | syscall.CLONE_NEWNS | syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getuid(), Size: 1},
		},
		GidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getegid(), Size: 1},
		},
	}

	return cmd.Run()
}
