package provision

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMessagesGetsPreferredLanguage(t *testing.T) {
	root := t.TempDir()
	data := `ruyi-repo-messages = "v1"

["provisioner/demo"]
en_US = "hello"
zh_CN = "你好"
`
	if err := os.WriteFile(filepath.Join(root, "messages.toml"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	messages, err := LoadMessages(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := messages.Get("provisioner/demo", "zh_CN"); got != "你好" {
		t.Fatalf("got %q", got)
	}
	if got := messages.Get("provisioner/demo", "fr_FR"); got != "hello" {
		t.Fatalf("got fallback %q", got)
	}
}
