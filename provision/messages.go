package provision

import (
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

type RepoMessages map[string]map[string]string

func LoadMessages(repoRoot string) (RepoMessages, error) {
	return loadMessagesFile(filepath.Join(repoRoot, "messages.toml"))
}

func loadMessagesFile(path string) (RepoMessages, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return RepoMessages{}, nil
		}
		return nil, err
	}
	var raw map[string]interface{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := RepoMessages{}
	for msgid, value := range raw {
		langs, ok := value.(map[string]interface{})
		if !ok {
			continue
		}
		out[msgid] = map[string]string{}
		for lang, text := range langs {
			if s, ok := text.(string); ok {
				out[msgid][lang] = s
			}
		}
	}
	return out, nil
}

func (m RepoMessages) Get(msgid, lang string) string {
	if m == nil || msgid == "" {
		return ""
	}
	langs := m[msgid]
	if len(langs) == 0 {
		return ""
	}
	if lang != "" {
		if s := langs[lang]; s != "" {
			return s
		}
	}
	if s := langs["en_US"]; s != "" {
		return s
	}
	for _, s := range langs {
		return s
	}
	return ""
}
