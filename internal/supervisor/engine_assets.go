package supervisor

import (
	"strings"
)

func pickLlamaAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns []string
	switch goos {
	case "darwin":
		if goarch == "arm64" {
			patterns = []string{"bin-macos-arm64.tar.gz", "bin-macos-arm64.zip"}
		} else {
			patterns = []string{"bin-macos-x64.tar.gz", "bin-macos-x64.zip"}
		}
	case "linux":
		if goarch == "arm64" {
			patterns = []string{"bin-ubuntu-arm64.tar.gz", "bin-ubuntu-arm64.zip"}
		} else {
			patterns = []string{"bin-ubuntu-x64.tar.gz", "bin-ubuntu-x64.zip"}
		}
	case "windows":
		if goarch == "arm64" {
			patterns = []string{"bin-win-vulkan-arm64.zip", "bin-win-cpu-arm64.zip"}
		} else {
			// Prefer CUDA builds for NVIDIA GPUs (e.g. RTX 4090), then Vulkan/CPU.
			for _, cuda := range []string{"-bin-win-cuda-12.", "-bin-win-cuda-13."} {
				for _, a := range assets {
					low := strings.ToLower(a.Name)
					if strings.HasPrefix(low, "llama-") && strings.Contains(low, cuda) && strings.HasSuffix(low, "-x64.zip") {
						return a.BrowserDownloadURL, a.Name
					}
				}
			}
			patterns = []string{"bin-win-vulkan-x64.zip", "bin-win-cpu-x64.zip"}
		}
	}
	for _, pat := range patterns {
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if strings.HasPrefix(low, "cudart-") {
				continue
			}
			if strings.HasSuffix(low, pat) {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

func pickLlamaCompanionAsset(assets []ghReleaseAsset, goos, goarch, primaryName string) (string, string) {
	if goos != "windows" {
		return "", ""
	}
	lowPrimary := strings.ToLower(primaryName)
	idx := strings.Index(lowPrimary, "-bin-win-cuda-")
	if idx < 0 {
		return "", ""
	}
	// e.g. llama-b13146-bin-win-cuda-12.4-x64.zip -> cudart-llama-bin-win-cuda-12.4-x64.zip
	wantSuffix := lowPrimary[idx:] // "-bin-win-cuda-12.4-x64.zip"
	for _, a := range assets {
		low := strings.ToLower(a.Name)
		if strings.HasPrefix(low, "cudart-llama") && strings.HasSuffix(low, wantSuffix) {
			return a.BrowserDownloadURL, a.Name
		}
	}
	return "", ""
}

func pickQwen4FastAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns [][]string
	switch goos {
	case "windows":
		patterns = [][]string{
			{"windows-x64", "cuda12.9-13.4", ".7z"},
			{"windows-x64", "cuda12", ".7z"},
			{"windows-x64", "cuda13", ".7z"},
			{"windows", ".zip"},
			{"win", ".7z"},
			{"win", ".zip"},
		}
	case "linux":
		patterns = [][]string{
			{"linux-x64", "cuda12.9-13.4", ".tar.gz"},
			{"linux-x64", "cuda12", ".tar.gz"},
			{"linux-x64", "cuda13", ".tar.gz"},
			{"linux", ".tar.gz"},
			{"linux", ".tgz"},
			{"linux", ".zip"},
		}
	}
	for _, parts := range patterns {
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if strings.HasPrefix(low, "sha256") || strings.HasSuffix(low, ".txt") || strings.HasSuffix(low, ".sig") {
				continue
			}
			ok := true
			for _, p := range parts {
				if !strings.Contains(low, p) {
					ok = false
					break
				}
			}
			if ok {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

func pickStrataAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns [][]string
	switch goos {
	case "darwin":
		if goarch == "arm64" {
			patterns = [][]string{{"strata-control", "macos-arm64"}}
		}
	case "windows":
		patterns = [][]string{{"strata-control", "windows-x86_64"}}
	case "linux":
		if goarch == "arm64" {
			patterns = [][]string{{"strata-control", "linux-aarch64"}}
		} else {
			patterns = [][]string{{"strata-control", "linux-x86_64"}}
		}
	}
	for _, parts := range patterns {
		var bestURL, bestName string
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if !strings.HasSuffix(low, ".zip") && !strings.HasSuffix(low, ".tar.gz") && !strings.HasSuffix(low, ".tgz") {
				continue
			}
			ok := true
			for _, p := range parts {
				if !strings.Contains(low, p) {
					ok = false
					break
				}
			}
			// Pick lexicographically highest version (e.g. strata-control-0.1.78 over 0.1.77).
			if ok && (bestName == "" || a.Name > bestName) {
				bestURL = a.BrowserDownloadURL
				bestName = a.Name
			}
		}
		if bestURL != "" {
			return bestURL, bestName
		}
	}
	return "", ""
}

func pickOllamaAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns []string
	switch goos {
	case "darwin":
		patterns = []string{"ollama-darwin.tgz"}
	case "windows":
		if goarch == "arm64" {
			patterns = []string{"ollama-windows-arm64.zip", "ollama-windows-amd64.zip"}
		} else {
			patterns = []string{"ollama-windows-amd64.zip"}
		}
	case "linux":
		if goarch == "arm64" {
			patterns = []string{"ollama-linux-arm64.tgz", "ollama-linux-arm64.tar.zst"}
		} else {
			patterns = []string{"ollama-linux-amd64.tgz", "ollama-linux-amd64.tar.zst"}
		}
	}
	for _, pat := range patterns {
		for _, a := range assets {
			if strings.EqualFold(a.Name, pat) {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}
