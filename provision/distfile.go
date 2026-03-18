package provision

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// GetDistfileURLs returns the list of URLs for a distfile.
func GetDistfileURLs(cfg *RepoConfig, decl DistfileDecl) ([]string, error) {
	var urlsToExpand []string
	restrictMirror := false
	for _, r := range decl.Restrict {
		if r == "mirror" {
			restrictMirror = true
			break
		}
	}
	if !restrictMirror {
		urlsToExpand = append(urlsToExpand, "mirror://"+MirrorIDRuyiDist+"/"+decl.Name)
	}
	urlsToExpand = append(urlsToExpand, decl.URLs...)

	var out []string
	for _, u := range urlsToExpand {
		if strings.HasPrefix(u, "mirror://") {
			resolved, err := cfg.GetDistURLsForFile(u)
			if err != nil {
				continue
			}
			out = append(out, resolved...)
		} else if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			out = append(out, u)
		}
	}
	return out, nil
}

// Fetch downloads a distfile from urls.
func Fetch(urls []string, dest string, resume bool) error {
	for _, u := range urls {
		if err := fetchOne(u, dest, resume); err == nil {
			return nil
		}
	}
	return fmt.Errorf("failed to fetch %q: all source URLs have failed", dest)
}

func fetchOne(u, dest string, resume bool) error {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if resume {
		info, err := os.Stat(dest)
		if err == nil && info.Size() > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", info.Size()))
		}
	}
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	flags := os.O_CREATE | os.O_WRONLY
	if resume && resp.StatusCode == http.StatusPartialContent {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(dest, flags, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// EnsureIntegrity checks size and optional SHA256.
func EnsureIntegrity(dest string, expectedSize int64, checksums map[string]string) error {
	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	if info.Size() != expectedSize {
		return fmt.Errorf("size mismatch: got %d, want %d", info.Size(), expectedSize)
	}
	if sha, ok := checksums["sha256"]; ok && sha != "" {
		f, err := os.Open(dest)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		got := hex.EncodeToString(h.Sum(nil))
		if got != sha {
			return fmt.Errorf("sha256 mismatch: got %s, want %s", got, sha)
		}
	}
	return nil
}

// EnsureDistfile downloads (if needed) and verifies.
func EnsureDistfile(cfg *RepoConfig, decl DistfileDecl, cacheDir string) (string, error) {
	dest := filepath.Join(cacheDir, decl.Name)
	urls, err := GetDistfileURLs(cfg, decl)
	if err != nil || len(urls) == 0 {
		return "", fmt.Errorf("no URLs for %s", decl.Name)
	}
	if info, err := os.Stat(dest); err == nil && info.Size() == decl.Size {
		if EnsureIntegrity(dest, decl.Size, decl.Checksums) == nil {
			return dest, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return "", err
	}
	if err := Fetch(urls, dest, true); err != nil {
		return "", err
	}
	if err := EnsureIntegrity(dest, decl.Size, decl.Checksums); err != nil {
		os.Remove(dest)
		return "", err
	}
	return dest, nil
}
