package openvr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A controller with a stick, as Touch and its like: A and B on the right
// hand, X and Y on the left.
const stickProfile = `{
	"controller_type": "stick_controller",
	"input_source": {
		"/input/joystick": {"type": "joystick", "click": true},
		"/input/trigger": {"type": "trigger", "value": true},
		"/input/grip": {"type": "trigger", "value": true},
		"/input/a": {"type": "button", "side": "right", "click": true},
		"/input/b": {"type": "button", "side": "right", "click": true},
		"/input/x": {"type": "button", "side": "left", "click": true},
		"/input/y": {"type": "button", "side": "left", "click": true},
		"/pose/raw": {"type": "pose"}
	}
}`

// A wand: a trackpad, and one button for a menu.
const wandProfile = `{
	"controller_type": "wand",
	"input_source": {
		"/input/trackpad": {"type": "trackpad", "click": true},
		"/input/trigger": {"type": "trigger", "click": true},
		"/input/grip": {"type": "button", "click": true},
		"/input/application_menu": {"type": "button", "click": true}
	}
}`

// An Index controller: a stick that clicks, and a pad that is only pressed.
const padProfile = `{
	"controller_type": "pad_and_stick",
	"input_source": {
		"/input/thumbstick": {"type": "joystick", "click": true},
		"/input/trackpad": {"type": "trackpad", "force": true, "touch": true},
		"/input/trigger": {"type": "trigger", "click": true},
		"/input/grip": {"type": "trigger", "force": true},
		"/input/a": {"type": "button", "click": true},
		"/input/b": {"type": "button", "click": true}
	}
}`

const headsetProfile = `{"controller_type": "headset", "input_source": {"/input/system": {"type": "button"}}}`

func TestManifest(t *testing.T) {
	drivers := t.TempDir()
	for name, content := range map[string]string{
		"a/resources/input/stick_profile.json":    stickProfile,
		"a/resources/input/stick_remapping.json":  `{"remapping": []}`,
		"b/resources/input/wand_profile.json":     wandProfile,
		"b/resources/input/pad_profile.json":      padProfile,
		"b/resources/input/zz_wand_again.json":    wandProfile,
		"b/resources/input/headset_profile.json":  headsetProfile,
		"b/resources/input/broken_profile.json":   `{`,
		"b/resources/other/ignored_profile.json":  stickProfile,
		"c/resources/input/not_a_profile_at.json": `[]`,
	} {
		file := filepath.Join(drivers, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	profs := profiles([]string{filepath.Join(drivers, "a"), filepath.Join(drivers, "b"), filepath.Join(drivers, "c")})
	if len(profs) != 4 {
		t.Fatalf("profiles: %d", len(profs))
	}

	dir := filepath.Join(t.TempDir(), "input")
	os.MkdirAll(dir, 0o755)
	stale := filepath.Join(dir, bindingPrefix+"gone.json")
	os.WriteFile(stale, []byte("{}"), 0o644)
	manifest, err := writeManifest(dir, profs, "headset")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the bindings of a run before are still there")
	}

	var m struct {
		Defaults []struct {
			Type string `json:"controller_type"`
			URL  string `json:"binding_url"`
		} `json:"default_bindings"`
		Actions []struct{ Name, Type string } `json:"actions"`
	}
	read := func(file string, v any) {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatal(err)
		}
	}
	read(manifest, &m)
	if len(m.Actions) != 7 || len(m.Defaults) != 4 {
		t.Fatalf("manifest: %+v", m)
	}

	type binding struct {
		Bindings map[string]struct {
			Sources []struct {
				Path, Mode string
				Inputs     map[string]struct{ Output string }
			}
			Haptics     []struct{ Output, Path string }
			EyeTracking []struct{ Output, Path string }
		}
	}
	// What each controller's inputs do, as "path mode" to the action.
	got := map[string]map[string]string{}
	for _, d := range m.Defaults {
		var b binding
		read(filepath.Join(dir, d.URL), &b)
		set := b.Bindings[actionSet]
		got[d.Type] = map[string]string{}
		for _, s := range set.Sources {
			got[d.Type][s.Path+" "+s.Mode] = s.Inputs["click"].Output
		}
		for _, e := range set.EyeTracking {
			got[d.Type][e.Path] = e.Output
		}
		if len(set.Sources) > 0 && len(set.Haptics) != 2 {
			t.Errorf("%s: haptics %+v", d.Type, set.Haptics)
		}
	}
	want := map[string]map[string]string{
		"stick_controller": {
			"/user/hand/left/input/joystick joystick":  actionSet + "/in/touchpad",
			"/user/hand/left/input/grip button":        actionSet + "/in/grip",
			"/user/hand/left/input/trigger button":     actionSet + "/in/trigger",
			"/user/hand/left/input/y button":           actionSet + "/in/upper",
			"/user/hand/left/input/x button":           actionSet + "/in/lower",
			"/user/hand/right/input/joystick joystick": actionSet + "/in/touchpad",
			"/user/hand/right/input/grip button":       actionSet + "/in/grip",
			"/user/hand/right/input/trigger button":    actionSet + "/in/trigger",
			"/user/hand/right/input/b button":          actionSet + "/in/upper",
			"/user/hand/right/input/a button":          actionSet + "/in/lower",
		},
		"wand": {
			"/user/hand/left/input/trackpad trackpad":        actionSet + "/in/touchpad",
			"/user/hand/left/input/grip button":              actionSet + "/in/grip",
			"/user/hand/left/input/trigger button":           actionSet + "/in/trigger",
			"/user/hand/left/input/application_menu button":  actionSet + "/in/upper",
			"/user/hand/right/input/trackpad trackpad":       actionSet + "/in/touchpad",
			"/user/hand/right/input/grip button":             actionSet + "/in/grip",
			"/user/hand/right/input/trigger button":          actionSet + "/in/trigger",
			"/user/hand/right/input/application_menu button": actionSet + "/in/upper",
		},
		"pad_and_stick": {
			"/user/hand/left/input/thumbstick joystick":  actionSet + "/in/touchpad",
			"/user/hand/left/input/trackpad trackpad":    actionSet + "/in/touchpad",
			"/user/hand/left/input/grip button":          actionSet + "/in/grip",
			"/user/hand/left/input/trigger button":       actionSet + "/in/trigger",
			"/user/hand/left/input/b button":             actionSet + "/in/upper",
			"/user/hand/left/input/a button":             actionSet + "/in/lower",
			"/user/hand/right/input/thumbstick joystick": actionSet + "/in/touchpad",
			"/user/hand/right/input/trackpad trackpad":   actionSet + "/in/touchpad",
			"/user/hand/right/input/grip button":         actionSet + "/in/grip",
			"/user/hand/right/input/trigger button":      actionSet + "/in/trigger",
			"/user/hand/right/input/b button":            actionSet + "/in/upper",
			"/user/hand/right/input/a button":            actionSet + "/in/lower",
		},
		"headset": {eyeSource: actionEyes},
	}
	for kind, w := range want {
		g := got[kind]
		if len(g) != len(w) {
			t.Errorf("%s: %d bindings, want %d: %v", kind, len(g), len(w), g)
		}
		for k, v := range w {
			if g[k] != v {
				t.Errorf("%s: %s is %q, want %q", kind, k, g[k], v)
			}
		}
	}

	// A headset no driver's profile names still gets its eyes, and one
	// that goes by two types gets them by both.
	if _, err := writeManifest(dir, profs, "headset", "unheard_of", "unheard_of"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"headset", "unheard_of"} {
		var b binding
		read(filepath.Join(dir, bindingPrefix+kind+".json"), &b)
		if e := b.Bindings[actionSet].EyeTracking; len(e) != 1 || e[0].Path != eyeSource {
			t.Errorf("eyes of the headset as %s: %+v", kind, e)
		}
	}
	read(manifest, &m)
	if len(m.Defaults) != 5 {
		t.Errorf("default bindings, with a headset of two types: %+v", m.Defaults)
	}
}
