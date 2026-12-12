// Command releasebuild builds the single-file downloads with the compiler
// used to produce the embedded SBOM. Run from the root of the Git checkout.
package main

import (
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

var supported = []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"}

func main() {
	data, err := os.ReadFile("scripts/release-versions.json")
	if err != nil {
		log.Fatal(err)
	}
	var versions struct{ Go string }
	if json.Unmarshal(data, &versions) != nil || !strings.HasPrefix(versions.Go, "go1.") {
		log.Fatal("invalid compiler pin")
	}
	targets := os.Args[1:]
	if len(targets) == 0 {
		targets = supported
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		log.Fatal(err)
	}
	var sums strings.Builder
	for _, target := range targets {
		if !slices.Contains(supported, target) {
			log.Fatalf("unsupported target %q", target)
		}
		name, digest, err := build(target, versions.Go)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s  %s  %s\n", versions.Go, digest, name)
		fmt.Fprintf(&sums, "%s  %s\n", digest, name)
	}
	if err := os.WriteFile(filepath.Join("dist", "SHA256SUMS"), []byte(sums.String()), 0644); err != nil {
		log.Fatal(err)
	}
}

func build(target, compiler string) (string, string, error) {
	system, arch, _ := strings.Cut(target, "/")
	name := "multistream-" + system + "-" + arch
	if system == "windows" {
		name += ".exe"
	}
	file := filepath.Join("dist", name)
	cmd := exec.Command("go", "build", "-mod=readonly", "-trimpath", "-buildvcs=true", "-ldflags=-s -w", "-o", file, "./cmd/multistream")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "GOOS="+system, "GOARCH="+arch, "CGO_ENABLED=0", "GOAMD64=v1", "GOTOOLCHAIN="+compiler)
	if err := cmd.Run(); err != nil {
		return "", "", err
	}
	info, err := buildinfo.ReadFile(file)
	if err != nil {
		return "", "", err
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	rev := settings["vcs.revision"]
	if info.GoVersion != compiler || settings["GOOS"] != system || settings["GOARCH"] != arch || settings["CGO_ENABLED"] != "0" || len(rev) != 40 || settings["vcs.modified"] == "" || settings["vcs.time"] == "" {
		return "", "", fmt.Errorf("unexpected build metadata for %s, check compiler pin and Git checkout", target)
	}
	if system == "linux" {
		f, err := elf.Open(file)
		if err != nil {
			return "", "", err
		}
		defer f.Close()
		for _, seg := range f.Progs {
			if seg.Type == elf.PT_INTERP {
				return "", "", fmt.Errorf("unexpected dynamic loader in %s", name)
			}
		}
	}
	binary, err := os.ReadFile(file)
	if err != nil {
		return "", "", err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(binary))
	metadata, err := json.MarshalIndent(map[string]any{
		"schema": "multistream.release/v1", "service": "multistream", "version": info.Main.Version,
		"commit": rev, "dirty": settings["vcs.modified"] == "true", "source_date": settings["vcs.time"],
		"target":   map[string]string{"os": system, "arch": arch},
		"artifact": map[string]any{"name": name, "sha256": hash, "bytes": len(binary), "kind": "file", "files": 1},
		"builder":  map[string]string{"tool": "go build", "go_version": info.GoVersion},
	}, "", "  ")
	if err != nil {
		return "", "", err
	}
	return name, hash, os.WriteFile(file+".release.json", append(metadata, '\n'), 0644)
}
