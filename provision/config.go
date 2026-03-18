package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const MirrorIDRuyiDist = "ruyi-dist"

// RepoConfig is §3 RepoConfig: mirrors, repo, telemetry.
type RepoConfig struct {
	RuyiRepo  string           `toml:"ruyi-repo"`
	Repo      *RepoBlock       `toml:"repo"`
	Mirrors   []MirrorBlock    `toml:"mirrors"`
	Telemetry []TelemetryBlock `toml:"telemetry"`
	Dist      string           `toml:"dist"`
}

type RepoBlock struct {
	DocURI string `toml:"doc_uri"`
}

type MirrorBlock struct {
	ID  string   `toml:"id"`
	URLs []string `toml:"urls"`
}

type TelemetryBlock struct {
	ID    string `toml:"id"`
	Scope string `toml:"scope"`
	URL   string `toml:"url"`
}

func (c *RepoConfig) MirrorsMap() map[string][]string {
	m := make(map[string][]string)
	for _, x := range c.Mirrors {
		m[x.ID] = x.URLs
	}
	return m
}

func (c *RepoConfig) GetTelemetryAPIURL(scope string) string {
	for _, t := range c.Telemetry {
		if t.Scope == scope {
			return t.URL
		}
	}
	return ""
}

func (c *RepoConfig) GetDistURLsForFile(url string) ([]string, error) {
	if len(url) >= 9 && url[:9] == "mirror://" {
		rest := url[9:]
		var id, path string
		for i, ch := range rest {
			if ch == '/' {
				id = rest[:i]
				path = rest[i+1:]
				break
			}
		}
		if id == "" {
			return nil, fmt.Errorf("invalid mirror URL: %s", url)
		}
		return c.GetMirrorURLsForFile(id, path), nil
	}
	if len(url) >= 8 && (url[:7] == "http://" || url[:8] == "https://") {
		return []string{url}, nil
	}
	return nil, fmt.Errorf("unrecognized dist URL scheme: %s", url)
}

func (c *RepoConfig) GetMirrorURLsForFile(mirrorID, path string) []string {
	m := c.MirrorsMap()
	bases := m[mirrorID]
	out := make([]string, 0, len(bases))
	for _, base := range bases {
		out = append(out, joinURL(base, path))
	}
	return out
}

func joinURL(base, path string) string {
	if len(base) > 0 && base[len(base)-1] == '/' {
		return base + path
	}
	return base + "/" + path
}

// LoadConfig reads {repoRoot}/config.toml and returns RepoConfig.
func LoadConfig(repoRoot string) (*RepoConfig, error) {
	p := filepath.Join(repoRoot, "config.toml")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var cfg RepoConfig
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg.RuyiRepo == "" && cfg.Dist != "" {
		cfg.Mirrors = []MirrorBlock{{
			ID:   MirrorIDRuyiDist,
			URLs: []string{joinURL(strings.TrimSuffix(cfg.Dist, "/"), "dist/")},
		}}
	}
	return &cfg, nil
}
