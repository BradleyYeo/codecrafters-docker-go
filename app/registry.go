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
)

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
