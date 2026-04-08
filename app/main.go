package main

import (
	"fmt"
	"os"
	"os/exec"
)

// Usage: your_docker.sh run <image> <command> <arg1> <arg2> ...
func main() {
	imageName := os.Args[2]
	command := os.Args[3]
	args := os.Args[4:]

	// Setup isolated filesystem
	rootFSDir, err := setupRootFS(imageName, command)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error setting up root filesystem: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(rootFSDir)

	container := &Container{
		Command: command,
		Args:    args,
		RootFS:  rootFSDir,
	}

	if err := container.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "Container execution failed: %v\n", err)
		os.Exit(1)
	}
}
