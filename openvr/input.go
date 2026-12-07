package openvr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// The actions of the app, in SteamVR's input system. Which button of which
// controller does each is a binding, which SteamVR's settings can change;
// the app comes with bindings for the controllers whose drivers are
// installed, made from what each driver says its controller has.
const (
	actionSet     = "/actions/main"
	actionEyes    = actionSet + "/in/eyes"
	actionHaptic  = actionSet + "/out/haptic"
	manifestName  = "actions.json"
	bindingPrefix = "bindings_"
	// eyeSource is where a headset's driver puts its eye tracker: the
	// component "/eyetracking" of the headset.
	eyeSource = "/user/head/eyetracking"
)

// Buttons is which of the buttons the app knows are held on one controller.
type Buttons struct {
	// Touchpad is a click of the trackpad, or of the thumbstick.
	Touchpad bool
	Grip     bool
	Trigger  bool
	// Upper is B or Y, Lower A or X.
	Upper, Lower bool
}

// buttonActions are the actions of the buttons, in the order of Buttons'
// fields, with what SteamVR's binding screen calls each.
var buttonActions = [5]struct{ name, label string }{
	{actionSet + "/in/touchpad", "スティック / タッチパッドのクリック"},
	{actionSet + "/in/grip", "グリップ"},
	{actionSet + "/in/trigger", "トリガー"},
	{actionSet + "/in/upper", "上のボタン (B / Y)"},
	{actionSet + "/in/lower", "下のボタン (A / X)"},
}

var handPaths = [2]string{"/user/hand/left", "/user/hand/right"}

// EyeSample is what the headset's eye tracker says of the eyes at a moment.
type EyeSample struct {
	// Active says the headset has an eye tracker that SteamVR's input
	// reads: the rest means nothing without it.
	Active bool
	// Tracked says the tracker follows where the eyes look.
	Tracked bool
	// OpenValid says Open holds how far the eyelids are open: left, then
	// right, 0 shut and 1 wide open. Not every driver tells.
	OpenValid bool
	Open      [2]float32
}

// input is the session's side of SteamVR's input system.
type input struct {
	in      *vr.IVRInput
	sets    []vr.VRActiveActionSet
	buttons [5]vr.VRActionHandle
	eyes    vr.VRActionHandle
	haptic  vr.VRActionHandle
	hands   [2]vr.VRInputValueHandle
}

type obj = map[string]any

// profile is the part of a driver's input profile the bindings are made of.
type profile struct {
	ControllerType string `json:"controller_type"`
	InputSource    map[string]struct {
		Type  string `json:"type"`
		Side  string `json:"side"`
		Click bool   `json:"click"`
		Force bool   `json:"force"`
	} `json:"input_source"`
}

// has reports whether the controller has the input at path on a hand:
// some, as A and X, are on one side only.
func (p *profile) has(path string, hand int) bool {
	src, ok := p.InputSource[path]
	if !ok {
		return false
	}
	return src.Side == "" || src.Side == [2]string{"left", "right"}[hand]
}

// bindings returns the app's bindings for the controller of a profile: nil
// when it has none of the buttons the app knows.
func (p *profile) bindings() obj {
	var sources []obj
	bind := func(hand int, action int, path string) {
		mode := "button"
		// A stick or a pad gives its click in its own mode.
		if t := p.InputSource[path].Type; t == "joystick" || t == "trackpad" {
			mode = t
		}
		sources = append(sources, obj{
			"path":   handPaths[hand] + path,
			"mode":   mode,
			"inputs": obj{"click": obj{"output": buttonActions[action].name}},
		})
	}
	first := func(hand int, paths ...string) string {
		for _, path := range paths {
			if p.has(path, hand) {
				return path
			}
		}
		return ""
	}
	for hand := range handPaths {
		for _, path := range []string{"/input/thumbstick", "/input/joystick", "/input/trackpad"} {
			// A pad that does not click, as an Index controller's, is
			// pressed all the same: SteamVR makes the click of how hard.
			if src := p.InputSource[path]; p.has(path, hand) && (src.Click || src.Force) {
				bind(hand, 0, path)
			}
		}
		if p.has("/input/grip", hand) {
			bind(hand, 1, "/input/grip")
		}
		if p.has("/input/trigger", hand) {
			bind(hand, 2, "/input/trigger")
		}
		// The left hand's buttons are named X and Y where the two hands'
		// differ, and a controller with a single button has it for a menu.
		upper, lower := []string{"/input/b", "/input/application_menu"}, []string{"/input/a"}
		if hand == 0 {
			upper, lower = append([]string{"/input/y"}, upper...), append([]string{"/input/x"}, lower...)
		}
		if path := first(hand, upper...); path != "" {
			bind(hand, 3, path)
		}
		if path := first(hand, lower...); path != "" {
			bind(hand, 4, path)
		}
	}
	// Held in a hand, it has a trigger or a grip: a gamepad's buttons are
	// not a hand's.
	if len(sources) == 0 || !(p.has("/input/trigger", 0) || p.has("/input/grip", 0) || p.has("/input/trigger", 1) || p.has("/input/grip", 1)) {
		return nil
	}
	return obj{
		"sources": sources,
		"haptics": []obj{
			{"output": actionHaptic, "path": handPaths[0] + "/output/haptic"},
			{"output": actionHaptic, "path": handPaths[1] + "/output/haptic"},
		},
	}
}

// driverDirs lists where SteamVR's drivers are: its own, and those others
// registered with it.
func driverDirs() []string {
	var dirs []string
	if rt, err := vr.RuntimePath(); err == nil && rt != "" {
		if own, err := filepath.Glob(filepath.Join(rt, "drivers", "*")); err == nil {
			dirs = append(dirs, own...)
		}
	}
	for _, dir := range configDirs() {
		data, err := os.ReadFile(filepath.Join(dir, "openvrpaths.vrpath"))
		if err != nil {
			continue
		}
		var paths struct {
			External []string `json:"external_drivers"`
		}
		if json.Unmarshal(data, &paths) == nil {
			dirs = append(dirs, paths.External...)
		}
	}
	return dirs
}

// profiles reads the input profiles of the drivers in dirs: one for each
// type of controller, the first found.
func profiles(dirs []string) []*profile {
	var out []*profile
	seen := map[string]bool{}
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "resources", "input", "*.json"))
		sort.Strings(files)
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			var p profile
			if json.Unmarshal(data, &p) != nil || p.ControllerType == "" || len(p.InputSource) == 0 || seen[p.ControllerType] {
				continue
			}
			seen[p.ControllerType] = true
			out = append(out, &p)
		}
	}
	return out
}

// headsetTypes returns the controller types the headset may go by in
// SteamVR's input: the one of its input profile, which is the one the
// bindings are looked up by, and the one its driver says. The two differ
// for a headset whose driver borrows another's profile, as Steam Link does
// for a Pico: "rift" by the profile, "pico" by the driver.
func (s *Session) headsetTypes() []string {
	var types []string
	if path := s.stringProp(HMD, vr.PropInputProfilePathString); path != "" {
		if res := vr.VRResources(); res != nil {
			if full := res.GetResourceFullPath(path, ""); full != "" {
				path = full
			}
		}
		var p profile
		if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &p) == nil && p.ControllerType != "" {
			types = append(types, p.ControllerType)
		}
	}
	if t := s.stringProp(HMD, vr.PropControllerTypeString); t != "" && (len(types) == 0 || types[0] != t) {
		types = append(types, t)
	}
	return types
}

// writeManifest writes the app's action manifest into dir, with bindings
// for the controllers of profs and, for the eye tracker, the headset of
// the controller types hmds. It returns the manifest's path.
func writeManifest(dir string, profs []*profile, hmds ...string) (string, error) {
	files := map[string]obj{}
	var defaults []obj
	add := func(kind string, bindings obj) {
		name := bindingPrefix + kind + ".json"
		files[name] = obj{
			"controller_type": kind,
			"name":            "OVR-Utils",
			"description":     "",
			"bindings":        obj{actionSet: bindings},
		}
		defaults = append(defaults, obj{"controller_type": kind, "binding_url": name})
	}
	eyes := []obj{{"output": actionEyes, "path": eyeSource}}
	rest := map[string]bool{}
	for _, hmd := range hmds {
		rest[hmd] = hmd != ""
	}
	for _, p := range profs {
		b := p.bindings()
		if rest[p.ControllerType] {
			if b == nil {
				b = obj{}
			}
			b["eyetracking"] = eyes
			rest[p.ControllerType] = false
		}
		if b != nil {
			add(p.ControllerType, b)
		}
	}
	for _, hmd := range hmds {
		if rest[hmd] {
			add(hmd, obj{"eyetracking": eyes})
			rest[hmd] = false
		}
	}

	actions := []obj{
		{"name": actionEyes, "type": "eyetracking", "requirement": "optional"},
		{"name": actionHaptic, "type": "vibration"},
	}
	names := obj{"language_tag": "ja_JP", actionSet: "OVR-Utils", actionEyes: "視線", actionHaptic: "振動"}
	for _, a := range buttonActions {
		actions = append(actions, obj{"name": a.name, "type": "boolean", "requirement": "optional"})
		names[a.name] = a.label
	}
	files[manifestName] = obj{
		"default_bindings": defaults,
		"actions":          actions,
		"action_sets":      []obj{{"name": actionSet, "usage": "leftright"}},
		"localization":     []obj{names},
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// Bindings of a run before, for controllers no longer there.
	old, _ := filepath.Glob(filepath.Join(dir, bindingPrefix+"*.json"))
	for _, file := range old {
		if _, ok := files[filepath.Base(file)]; !ok {
			os.Remove(file)
		}
	}
	for name, content := range files {
		data, err := json.MarshalIndent(content, "", "  ")
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, manifestName), nil
}

// InitInput gives SteamVR the app's actions and their bindings, kept in
// dir. Until it has, no button is held and no eye is seen.
//
// The app reads the controllers by actions and not by their state as such:
// how far the eyes are open is only told through an action, and SteamVR
// gives an application one way or the other.
func (s *Session) InitInput(dir string) error {
	in := vr.VRInput()
	if in == nil {
		return errors.New("openvr: SteamVR has no " + vr.IVRInputVersion)
	}
	manifest, err := writeManifest(dir, profiles(driverDirs()), s.headsetTypes()...)
	if err != nil {
		return err
	}
	if err := in.SetActionManifestPath(manifest).Err(); err != nil {
		return fmt.Errorf("openvr: SetActionManifestPath: %w", err)
	}

	i := &input{in: in}
	var set vr.VRActionSetHandle
	var errs []error
	check := func(what string, code vr.EVRInputError) {
		if err := code.Err(); err != nil {
			errs = append(errs, fmt.Errorf("openvr: %s: %w", what, err))
		}
	}
	check(actionSet, in.GetActionSetHandle(actionSet, &set))
	for n, a := range buttonActions {
		check(a.name, in.GetActionHandle(a.name, &i.buttons[n]))
	}
	check(actionEyes, in.GetActionHandle(actionEyes, &i.eyes))
	check(actionHaptic, in.GetActionHandle(actionHaptic, &i.haptic))
	for n, path := range handPaths {
		check(path, in.GetInputSourceHandle(path, &i.hands[n]))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	// At the priority of any application, not an overlay's: an overlay's
	// takes the buttons it reads from the game.
	i.sets = []vr.VRActiveActionSet{{ActionSet: set}}
	s.input = i
	return nil
}

// UpdateInput reads the actions anew: once a turn, before the buttons and
// the eyes are asked for.
func (s *Session) UpdateInput() {
	if s.input != nil {
		s.input.in.UpdateActionState(s.input.sets)
	}
}

// Buttons returns which buttons are held on the controller of a hand, 0
// the left and 1 the right.
func (s *Session) Buttons(hand int) Buttons {
	i := s.input
	if i == nil || hand < 0 || hand >= len(i.hands) {
		return Buttons{}
	}
	var held [5]bool
	for n, action := range i.buttons {
		var data vr.InputDigitalActionData
		if i.in.GetDigitalActionData(action, &data, i.hands[hand]) == vr.VRInputErrorNone {
			held[n] = data.Active && data.State
		}
	}
	return Buttons{Touchpad: held[0], Grip: held[1], Trigger: held[2], Upper: held[3], Lower: held[4]}
}

// Haptic buzzes the controller of a hand for d.
func (s *Session) Haptic(hand int, d time.Duration) {
	i := s.input
	if i == nil || hand < 0 || hand >= len(i.hands) {
		return
	}
	i.in.TriggerHapticVibrationAction(i.haptic, 0, float32(d.Seconds()), 160, 1, i.hands[hand])
}

// Eyes reads the headset's eye tracker.
func (s *Session) Eyes() EyeSample {
	i := s.input
	if i == nil {
		return EyeSample{}
	}
	var data vr.VREyeTrackingData
	if i.in.GetEyeTrackingDataRelativeToNow(i.eyes, vr.TrackingUniverseStanding, 0, &data) != vr.VRInputErrorNone {
		return EyeSample{}
	}
	return EyeSample{
		Active:    data.Active,
		Tracked:   data.Valid && data.Tracked,
		OpenValid: data.EyeOpennessValid,
		Open:      data.EyeOpenness,
	}
}
