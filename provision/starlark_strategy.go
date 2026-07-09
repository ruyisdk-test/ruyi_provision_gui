package provision

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

const ruyiThreadPluginKey = "ruyi-plugin-name"

// StarlarkRuntime hosts the package-index device provision strategy plugins.
type StarlarkRuntime struct {
	repoRoot       string
	modules        map[string]starlark.StringDict
	loading        map[string]bool
	messages       RepoMessages
	messagesLoaded bool
}

func NewStarlarkRuntime(repoRoot string) *StarlarkRuntime {
	return &StarlarkRuntime{
		repoRoot: repoRoot,
		modules:  map[string]starlark.StringDict{},
		loading:  map[string]bool{},
	}
}

func (r *StarlarkRuntime) LoadStrategies() (Strategies, error) {
	pluginNames, err := r.strategyPluginNames()
	if err != nil {
		return nil, err
	}
	strategies := Strategies{}
	for _, pluginName := range pluginNames {
		globals, err := r.loadPlugin(pluginName)
		if err != nil {
			return nil, err
		}
		provided := globals["PROVIDED_DEVICE_PROVISION_STRATEGIES_V1"]
		if provided == nil {
			continue
		}
		decls, ok := provided.(*starlark.Dict)
		if !ok {
			return nil, fmt.Errorf("%s: PROVIDED_DEVICE_PROVISION_STRATEGIES_V1 is %s, want dict", pluginName, provided.Type())
		}
		for _, item := range decls.Items() {
			name, ok := starlark.AsString(item[0])
			if !ok {
				return nil, fmt.Errorf("%s: strategy name is %s, want string", pluginName, item[0].Type())
			}
			declDict, ok := item[1].(*starlark.Dict)
			if !ok {
				return nil, fmt.Errorf("%s: strategy %q is %s, want dict", pluginName, name, item[1].Type())
			}
			decl, err := r.strategyDeclFromDict(pluginName, name, declDict)
			if err != nil {
				return nil, err
			}
			strategies[name] = decl
		}
	}
	return strategies, nil
}

func (r *StarlarkRuntime) strategyPluginNames() ([]string, error) {
	pluginsDir := filepath.Join(r.repoRoot, "plugins")
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "ruyi-device-provision-strategy-") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r *StarlarkRuntime) strategyDeclFromDict(pluginName, name string, dict *starlark.Dict) (*StrategyDecl, error) {
	decl := &StrategyDecl{runtime: r}

	priority, err := dictGetRequired(dict, "priority")
	if err != nil {
		return nil, fmt.Errorf("%s: strategy %q: %w", pluginName, name, err)
	}
	priorityInt, err := starlark.AsInt32(priority)
	if err != nil {
		return nil, fmt.Errorf("%s: strategy %q: priority: %w", pluginName, name, err)
	}
	decl.Priority = priorityInt

	needCmd, err := dictGetRequired(dict, "need_cmd")
	if err != nil {
		return nil, fmt.Errorf("%s: strategy %q: %w", pluginName, name, err)
	}
	decl.NeedCmd, err = starlarkStringList(needCmd)
	if err != nil {
		return nil, fmt.Errorf("%s: strategy %q: need_cmd: %w", pluginName, name, err)
	}

	if v, found, err := dict.Get(starlark.String("need_host_blkdevs_fn")); err != nil {
		return nil, err
	} else if found {
		fn, ok := v.(starlark.Callable)
		if !ok {
			return nil, fmt.Errorf("%s: strategy %q: need_host_blkdevs_fn is %s, want callable", pluginName, name, v.Type())
		}
		decl.needHostFn = fn
	}

	if v, found, err := dict.Get(starlark.String("pretend_fn")); err != nil {
		return nil, err
	} else if found {
		fn, ok := v.(starlark.Callable)
		if !ok {
			return nil, fmt.Errorf("%s: strategy %q: pretend_fn is %s, want callable", pluginName, name, v.Type())
		}
		decl.pretendFn = fn
	}

	if v, found, err := dict.Get(starlark.String("flash_fn")); err != nil {
		return nil, err
	} else if found {
		fn, ok := v.(starlark.Callable)
		if !ok {
			return nil, fmt.Errorf("%s: strategy %q: flash_fn is %s, want callable", pluginName, name, v.Type())
		}
		decl.flashFn = fn
	}

	return decl, nil
}

func dictGetRequired(dict *starlark.Dict, key string) (starlark.Value, error) {
	v, found, err := dict.Get(starlark.String(key))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("missing %q", key)
	}
	return v, nil
}

func (r *StarlarkRuntime) loadPlugin(pluginName string) (starlark.StringDict, error) {
	if cached, ok := r.modules[pluginName]; ok {
		return cached, nil
	}
	if r.loading[pluginName] {
		return nil, fmt.Errorf("cycle in Starlark plugin loads at %q", pluginName)
	}
	modPath := filepath.Join(r.repoRoot, "plugins", pluginName, "mod.star")
	if _, err := os.Stat(modPath); err != nil {
		return nil, err
	}

	r.loading[pluginName] = true
	defer delete(r.loading, pluginName)

	thread := r.newThread(pluginName)
	globals, err := starlark.ExecFile(thread, modPath, nil, starlark.StringDict{
		"ruyi_plugin_rev": starlark.NewBuiltin("ruyi_plugin_rev", r.ruyiPluginRev),
	})
	if err != nil {
		return nil, err
	}
	r.modules[pluginName] = globals
	return globals, nil
}

func (r *StarlarkRuntime) newThread(pluginName string) *starlark.Thread {
	thread := &starlark.Thread{
		Name: "ruyi-plugin:" + pluginName,
		Load: r.loadModule,
		Print: func(_ *starlark.Thread, msg string) {
			log.Print(msg)
		},
	}
	thread.SetLocal(ruyiThreadPluginKey, pluginName)
	return thread
}

func (r *StarlarkRuntime) loadModule(thread *starlark.Thread, module string) (starlark.StringDict, error) {
	const prefix = "ruyi-plugin://"
	if !strings.HasPrefix(module, prefix) {
		return nil, fmt.Errorf("unsupported Starlark module %q", module)
	}
	pluginName := strings.TrimPrefix(module, prefix)
	if pluginName == "" || strings.Contains(pluginName, "/") || strings.Contains(pluginName, string(filepath.Separator)) {
		return nil, fmt.Errorf("invalid Starlark plugin module %q", module)
	}
	return r.loadPlugin(pluginName)
}

func (r *StarlarkRuntime) ruyiPluginRev(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var rev int
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "rev", &rev); err != nil {
		return nil, err
	}
	if rev != 1 {
		return nil, fmt.Errorf("unsupported ruyi plugin revision %d", rev)
	}
	pluginName, _ := thread.Local(ruyiThreadPluginKey).(string)
	return &starlarkstruct.Module{Name: "RUYI", Members: starlark.StringDict{
		"log":                            r.logModule(),
		"has_feature":                    starlark.NewBuiltin("RUYI.has_feature", r.hasFeature),
		"i18n":                           r.i18nModule(),
		"load_toml":                      starlark.NewBuiltin("RUYI.load_toml", r.loadTOMLForPlugin(pluginName)),
		"call_subprocess_argv":           starlark.NewBuiltin("RUYI.call_subprocess_argv", r.callSubprocessArgv),
		"cli_ask_for_yesno_confirmation": starlark.NewBuiltin("RUYI.cli_ask_for_yesno_confirmation", r.askForYesNoConfirmation),
		"sleep":                          starlark.NewBuiltin("RUYI.sleep", r.sleep),
	}}, nil
}

func (r *StarlarkRuntime) logModule() starlark.Value {
	return &starlarkstruct.Module{Name: "RUYI.log", Members: starlark.StringDict{
		"D": starlark.NewBuiltin("RUYI.log.D", r.logAt("D")),
		"I": starlark.NewBuiltin("RUYI.log.I", r.logAt("I")),
		"W": starlark.NewBuiltin("RUYI.log.W", r.logAt("W")),
		"F": starlark.NewBuiltin("RUYI.log.F", r.logAt("F")),
	}}
}

func (r *StarlarkRuntime) logAt(level string) func(*starlark.Thread, *starlark.Builtin, starlark.Tuple, []starlark.Tuple) (starlark.Value, error) {
	return func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var msg string
		if err := starlark.UnpackArgs(b.Name(), args, kwargs, "msg", &msg); err != nil {
			return nil, err
		}
		log.Printf("ruyi plugin %s: %s", level, msg)
		return starlark.None, nil
	}
}

func (r *StarlarkRuntime) hasFeature(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var feature string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "feature", &feature); err != nil {
		return nil, err
	}
	return starlark.Bool(feature == "i18n-v1"), nil
}

func (r *StarlarkRuntime) i18nModule() starlark.Value {
	return &starlarkstruct.Module{Name: "RUYI.i18n", Members: starlark.StringDict{
		"msg": starlark.NewBuiltin("RUYI.i18n.msg", r.i18nMsg),
	}}
}

func (r *StarlarkRuntime) i18nMsg(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var msgid string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "msgid", &msgid); err != nil {
		return nil, err
	}
	msg, err := r.messageText(msgid)
	if err != nil {
		return nil, err
	}
	return starlark.String(msg), nil
}

func (r *StarlarkRuntime) messageText(msgid string) (string, error) {
	if !r.messagesLoaded {
		messages, err := loadMessagesFile(filepath.Join(r.repoRoot, "plugins", "internal-i18n-compat", "data", "messages.toml"))
		if err != nil {
			return "", err
		}
		r.messages = messages
		r.messagesLoaded = true
	}
	return r.messages.Get(msgid, r.langCode()), nil
}

func (r *StarlarkRuntime) langCode() string {
	lang := os.Getenv("LANG")
	if strings.HasPrefix(lang, "zh_CN") {
		return "zh_CN"
	}
	return "en_US"
}

func (r *StarlarkRuntime) loadTOMLForPlugin(pluginName string) func(*starlark.Thread, *starlark.Builtin, starlark.Tuple, []starlark.Tuple) (starlark.Value, error) {
	return func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var name string
		if err := starlark.UnpackArgs(b.Name(), args, kwargs, "name", &name); err != nil {
			return nil, err
		}
		if filepath.IsAbs(name) || strings.Contains(name, "..") {
			return nil, fmt.Errorf("unsupported TOML path %q", name)
		}
		if pluginName == "" {
			return nil, fmt.Errorf("cannot determine calling plugin for %s", b.Name())
		}
		path := filepath.Join(r.repoRoot, "plugins", pluginName, "data", filepath.FromSlash(name))
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var raw map[string]interface{}
		if err := toml.Unmarshal(data, &raw); err != nil {
			return nil, err
		}
		return goToStarlark(raw)
	}
}

func (r *StarlarkRuntime) callSubprocessArgv(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var argvVal starlark.Value
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "argv", &argvVal); err != nil {
		return nil, err
	}
	argv, err := starlarkStringList(argvVal)
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, fmt.Errorf("empty argv")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if err == nil {
		return starlark.MakeInt(0), nil
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return starlark.MakeInt(exit.ExitCode()), nil
	}
	return nil, err
}

func (r *StarlarkRuntime) askForYesNoConfirmation(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var msg string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "msg", &msg); err != nil {
		return nil, err
	}
	log.Printf("ruyi plugin confirmation defaulted to no: %s", msg)
	return starlark.False, nil
}

func (r *StarlarkRuntime) sleep(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var secondsVal starlark.Value
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "seconds", &secondsVal); err != nil {
		return nil, err
	}
	seconds, err := starlarkFloat(secondsVal)
	if err != nil {
		return nil, err
	}
	time.Sleep(time.Duration(seconds * float64(time.Second)))
	return starlark.None, nil
}

func (r *StarlarkRuntime) CallStringList(fn starlark.Callable, args ...interface{}) ([]string, error) {
	v, err := r.call(fn, args...)
	if err != nil {
		return nil, err
	}
	return starlarkStringList(v)
}

func (r *StarlarkRuntime) CallInt(fn starlark.Callable, args ...interface{}) (int, error) {
	v, err := r.call(fn, args...)
	if err != nil {
		return 1, err
	}
	i, err := starlark.AsInt32(v)
	if err != nil {
		return 1, err
	}
	return i, nil
}

func (r *StarlarkRuntime) call(fn starlark.Callable, args ...interface{}) (starlark.Value, error) {
	starlarkArgs := make(starlark.Tuple, 0, len(args))
	for _, arg := range args {
		v, err := goToStarlark(arg)
		if err != nil {
			return nil, err
		}
		starlarkArgs = append(starlarkArgs, v)
	}
	return starlark.Call(r.newThread("call"), fn, starlarkArgs, nil)
}

func goToStarlark(v interface{}) (starlark.Value, error) {
	switch x := v.(type) {
	case nil:
		return starlark.None, nil
	case starlark.Value:
		return x, nil
	case string:
		return starlark.String(x), nil
	case bool:
		return starlark.Bool(x), nil
	case int:
		return starlark.MakeInt(x), nil
	case int64:
		return starlark.MakeInt64(x), nil
	case float64:
		return starlark.Float(x), nil
	case []string:
		items := make([]starlark.Value, 0, len(x))
		for _, item := range x {
			items = append(items, starlark.String(item))
		}
		return starlark.NewList(items), nil
	case []interface{}:
		items := make([]starlark.Value, 0, len(x))
		for _, item := range x {
			v, err := goToStarlark(item)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return starlark.NewList(items), nil
	case map[string]string:
		dict := starlark.NewDict(len(x))
		keys := make([]string, 0, len(x))
		for key := range x {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err := dict.SetKey(starlark.String(key), starlark.String(x[key])); err != nil {
				return nil, err
			}
		}
		return dict, nil
	case PartitionMapDecl:
		dict := starlark.NewDict(len(x))
		keys := make([]string, 0, len(x))
		for key := range x {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err := dict.SetKey(starlark.String(key), starlark.String(x[key])); err != nil {
				return nil, err
			}
		}
		return dict, nil
	case map[string]interface{}:
		dict := starlark.NewDict(len(x))
		keys := make([]string, 0, len(x))
		for key := range x {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			v, err := goToStarlark(x[key])
			if err != nil {
				return nil, err
			}
			if err := dict.SetKey(starlark.String(key), v); err != nil {
				return nil, err
			}
		}
		return dict, nil
	default:
		return nil, fmt.Errorf("unsupported Starlark conversion for %T", v)
	}
}

func starlarkStringList(v starlark.Value) ([]string, error) {
	var values []starlark.Value
	switch x := v.(type) {
	case *starlark.List:
		values = make([]starlark.Value, 0, x.Len())
		iter := x.Iterate()
		defer iter.Done()
		var item starlark.Value
		for iter.Next(&item) {
			values = append(values, item)
		}
	case starlark.Tuple:
		values = make([]starlark.Value, 0, len(x))
		values = append(values, x...)
	default:
		return nil, fmt.Errorf("got %s, want list or tuple", v.Type())
	}

	out := make([]string, 0, len(values))
	for _, item := range values {
		s, ok := starlark.AsString(item)
		if !ok {
			return nil, fmt.Errorf("got %s item, want string", item.Type())
		}
		out = append(out, s)
	}
	return out, nil
}

func starlarkFloat(v starlark.Value) (float64, error) {
	switch x := v.(type) {
	case starlark.Float:
		return float64(x), nil
	case starlark.Int:
		if i, ok := x.Int64(); ok {
			return float64(i), nil
		}
	}
	return 0, fmt.Errorf("got %s, want number", v.Type())
}
