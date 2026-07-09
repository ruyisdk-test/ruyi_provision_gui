package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStarlarkRuntimeLoadsStrategies(t *testing.T) {
	root := writeStarlarkStrategyRepo(t)
	strategies, err := NewStarlarkRuntime(root).LoadStrategies()
	if err != nil {
		t.Fatalf("LoadStrategies() error = %v", err)
	}

	decl := strategies.GetStrategy("demo-fastboot-v1")
	if decl == nil {
		t.Fatalf("demo-fastboot-v1 not loaded")
	}
	if decl.Priority != 20 {
		t.Fatalf("Priority = %d, want 20", decl.Priority)
	}
	if got := strings.Join(decl.NeedCmd, ","); got != "sudo,fastboot" {
		t.Fatalf("NeedCmd = %q", got)
	}
	if got := decl.NeedHostBlkdevs([]string{"disk", "boot"}); len(got) != 0 {
		t.Fatalf("NeedHostBlkdevs() = %v, want empty", got)
	}
}

func TestStarlarkPretendUsesPluginMessages(t *testing.T) {
	root := writeStarlarkStrategyRepo(t)
	strategies, err := NewStarlarkRuntime(root).LoadStrategies()
	if err != nil {
		t.Fatalf("LoadStrategies() error = %v", err)
	}
	decl := strategies.GetStrategy("demo-fastboot-v1")
	if decl == nil {
		t.Fatalf("demo-fastboot-v1 not loaded")
	}

	steps := decl.Pretend(PartitionMapDecl{"boot": "/tmp/boot.img"}, nil)
	if len(steps) != 1 {
		t.Fatalf("Pretend() len = %d, want 1: %v", len(steps), steps)
	}
	if want := "flash [yellow]/tmp/boot.img[/] into [green]boot[/]"; steps[0] != want {
		t.Fatalf("Pretend()[0] = %q, want %q", steps[0], want)
	}
}

func TestStarlarkRuntimeLoadsPluginLocalTOML(t *testing.T) {
	root := writeStarlarkStrategyRepo(t)
	strategies, err := NewStarlarkRuntime(root).LoadStrategies()
	if err != nil {
		t.Fatalf("LoadStrategies() error = %v", err)
	}
	decl := strategies.GetStrategy("local-data-v1")
	if decl == nil {
		t.Fatalf("local-data-v1 not loaded")
	}

	steps := decl.Pretend(PartitionMapDecl{"root": "/tmp/root.img"}, nil)
	if len(steps) != 1 {
		t.Fatalf("Pretend() len = %d, want 1: %v", len(steps), steps)
	}
	if want := "loaded prefix /tmp/root.img"; steps[0] != want {
		t.Fatalf("Pretend()[0] = %q, want %q", steps[0], want)
	}
}

func writeStarlarkStrategyRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "plugins/internal-i18n-compat/mod.star", `
RUYI = ruyi_plugin_rev(1)

_msgs = RUYI.load_toml("messages.toml")

def msg(msgid):
    return _msgs[msgid]["en_US"]
`)
	writeFile(t, root, "plugins/internal-i18n-compat/data/messages.toml", `
ruyi-repo-messages = "v1"

["plugins/ruyi-device-provision-strategy-demo/pretend-flash"]
en_US = "flash [yellow]{img_path}[/] into [green]{part}[/]"
`)
	writeFile(t, root, "plugins/internal-device-provisioner-common/mod.star", `
RUYI = ruyi_plugin_rev(1)

def need_host_blkdevs_none(x):
    return []
`)
	writeFile(t, root, "plugins/ruyi-device-provision-strategy-demo/data/extra.toml", `
prefix = "loaded prefix"
`)
	writeFile(t, root, "plugins/ruyi-device-provision-strategy-demo/mod.star", `
RUYI = ruyi_plugin_rev(1)

load(
    "ruyi-plugin://internal-device-provisioner-common",
    _need_host_blkdevs_none="need_host_blkdevs_none",
)

load(
    "ruyi-plugin://internal-i18n-compat",
    _msg="msg",
)

_extra = RUYI.load_toml("extra.toml")

def _pretend_fastboot(img_paths, blkdev_paths):
    return [
        _msg("plugins/ruyi-device-provision-strategy-demo/pretend-flash").format(
            img_path=img_paths["boot"],
            part="boot",
        ),
    ]

def _pretend_local_data(img_paths, blkdev_paths):
    return [_extra["prefix"] + " " + img_paths["root"]]

def _flash(img_paths, blkdev_paths):
    return 0

PROVIDED_DEVICE_PROVISION_STRATEGIES_V1 = {
    "demo-fastboot-v1": {
        "priority": 20,
        "need_host_blkdevs_fn": _need_host_blkdevs_none,
        "need_cmd": ["sudo", "fastboot"],
        "pretend_fn": _pretend_fastboot,
        "flash_fn": _flash,
    },
    "local-data-v1": {
        "priority": 5,
        "need_host_blkdevs_fn": _need_host_blkdevs_none,
        "need_cmd": ["fastboot"],
        "pretend_fn": _pretend_local_data,
        "flash_fn": _flash,
    },
}
`)
	return root
}

func writeFile(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimSpace(contents)+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}
