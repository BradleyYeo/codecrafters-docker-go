package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func setupRootFS(image string, src string) (string, error) {
	dir, err := os.MkdirTemp("", "chroot")
	if err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}

	if err := pullImage(image, dir); err != nil {
		return dir, fmt.Errorf("failed to pull image layers: %w", err)
	}

	dest := filepath.Join(dir, src)
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return dir, fmt.Errorf("failed to create app directories: %w", err)
		}
		srcBytes, err := os.ReadFile(src)
		if err == nil {
			if err := os.WriteFile(dest, srcBytes, 0755); err != nil {
				return dir, fmt.Errorf("failed to copy executable to rootfs: %w", err)
			}
		}
	}

	devDir := filepath.Join(dir, "dev")
	if err := os.MkdirAll(devDir, 0755); err != nil {
		return dir, fmt.Errorf("failed to create /dev directory: %w", err)
	}

	devNull := filepath.Join(devDir, "null")
	if _, err := os.Stat(devNull); os.IsNotExist(err) {
		if err := os.WriteFile(devNull, []byte{}, 0644); err != nil {
			return dir, fmt.Errorf("failed to create /dev/null: %w", err)
		}
	}

	return dir, nil
}

type TokenResponse struct {
	Token string `json:"token"`
}

type ManifestResponse struct {
	FsLayers []struct {
		BlobSum string `json:"blobSum"`
	} `json:"fsLayers"`
	Layers []struct {
		Digest string `json:"digest"`
	} `json:"layers"`
	Manifests []struct {
		Digest   string `json:"digest"`
		Platform struct {
			Architecture string `json:"architecture"`
			OS           string `json:"os"`
		} `json:"platform"`
	} `json:"manifests"`
}

func pullImage(image string, rootFSDir string) error {
	tag := "latest"
	if strings.Contains(image, ":") {
		parts := strings.SplitN(image, ":", 2)
		image = parts[0]
		tag = parts[1]
	}

	authUrl := fmt.Sprintf("https://auth.docker.io/token?service=registry.docker.io&scope=repository:library/%s:pull", image)
	resp, err := http.Get(authUrl)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var tr TokenResponse
	json.NewDecoder(resp.Body).Decode(&tr)
	token := tr.Token

	client := &http.Client{}
	req, _ := http.NewRequest("GET", fmt.Sprintf("https://registry.hub.docker.com/v2/library/%s/manifests/%s", image, tag), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Add("Accept", "application/vnd.docker.distribution.manifest.v2+json")
	req.Header.Add("Accept", "application/vnd.docker.distribution.manifest.list.v2+json")
	req.Header.Add("Accept", "application/vnd.oci.image.index.v1+json")
	req.Header.Add("Accept", "application/vnd.oci.image.manifest.v1+json")

	resp, err = client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var manifest ManifestResponse
	json.NewDecoder(resp.Body).Decode(&manifest)

	fetchDigest := ""
	for _, m := range manifest.Manifests {
		if m.Platform.Architecture == "amd64" && m.Platform.OS == "linux" {
			fetchDigest = m.Digest
			break
		}
	}

	if fetchDigest != "" {
		req, _ = http.NewRequest("GET", fmt.Sprintf("https://registry.hub.docker.com/v2/library/%s/manifests/%s", image, fetchDigest), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Add("Accept", "application/vnd.docker.distribution.manifest.v2+json")
		req.Header.Add("Accept", "application/vnd.oci.image.manifest.v1+json")
		resp, _ = client.Do(req)
		defer resp.Body.Close()
		manifest = ManifestResponse{}
		json.NewDecoder(resp.Body).Decode(&manifest)
	}

	for _, l := range manifest.Layers {
		digest := l.Digest
		if digest == "" {
			continue
		}
		if err := fetchAndExtractLayer(image, digest, token, rootFSDir); err != nil {
			return err
		}
	}
	for _, l := range manifest.FsLayers {
		digest := l.BlobSum
		if digest == "" {
			continue
		}
		if err := fetchAndExtractLayer(image, digest, token, rootFSDir); err != nil {
			return err
		}
	}

	return nil
}

func fetchAndExtractLayer(image, digest, token, rootFSDir string) error {
	client := &http.Client{}
	req, _ := http.NewRequest("GET", fmt.Sprintf("https://registry.hub.docker.com/v2/library/%s/blobs/%s", image, digest), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to fetch layer %s: status %d", digest, resp.StatusCode)
	}

	tarFile := filepath.Join(rootFSDir, digest+".tar.gz")
	out, err := os.Create(tarFile)
	if err != nil {
		return err
	}
	io.Copy(out, resp.Body)
	out.Close()

	cmd := exec.Command("tar", "-xzf", tarFile, "-C", rootFSDir)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tar failed for layer %s: %v", digest, err)
	}
	os.Remove(tarFile)
	return nil
}
