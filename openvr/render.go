package openvr

import (
	"errors"
	"fmt"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// ErrNoSettings says SteamVR has no settings interface: how it renders
// cannot be read or set.
var ErrNoSettings = errors.New("openvr: SteamVR has no " + vr.IVRSettingsVersion)

// RenderSettings is the part of SteamVR's video settings that decides how
// large the application draws.
type RenderSettings struct {
	// ManualScale says Scale is used, in place of the resolution SteamVR
	// picks for the GPU.
	ManualScale bool
	// Scale is the render resolution, as a part of the headset's own: 1 is
	// what SteamVR's settings show as 100%.
	Scale float32
}

func settingsError(op, key string, serr vr.EVRSettingsError) error {
	return fmt.Errorf("openvr: %s %s: %w", op, key, serr.Err())
}

// RenderSettings reads how large SteamVR has the application render. A
// setting SteamVR has no value for reads as its default: 100%.
func (s *Session) RenderSettings() (RenderSettings, error) {
	if s.set == nil {
		return RenderSettings{}, ErrNoSettings
	}
	r := RenderSettings{Scale: 1}
	var serr vr.EVRSettingsError
	if v := s.set.GetBool(vr.SteamVRSection, vr.SteamVRSupersampleManualOverrideBool, &serr); serr == vr.VRSettingsErrorNone {
		r.ManualScale = v
	} else if serr != vr.VRSettingsErrorUnsetSettingHasNoDefault {
		return RenderSettings{}, settingsError("read", vr.SteamVRSupersampleManualOverrideBool, serr)
	}
	if v := s.set.GetFloat(vr.SteamVRSection, vr.SteamVRSupersampleScaleFloat, &serr); serr == vr.VRSettingsErrorNone && v > 0 {
		r.Scale = v
	} else if serr != vr.VRSettingsErrorNone && serr != vr.VRSettingsErrorUnsetSettingHasNoDefault {
		return RenderSettings{}, settingsError("read", vr.SteamVRSupersampleScaleFloat, serr)
	}
	return r, nil
}

// SetRenderSettings has SteamVR render by r from here on. SteamVR keeps its
// settings in a file: they stay as set after this app, and SteamVR, end.
func (s *Session) SetRenderSettings(r RenderSettings) error {
	if s.set == nil {
		return ErrNoSettings
	}
	var errs []error
	var serr vr.EVRSettingsError
	// The scale first: as the override goes on, it is the one meant.
	if r.Scale > 0 {
		if s.set.SetFloat(vr.SteamVRSection, vr.SteamVRSupersampleScaleFloat, r.Scale, &serr); serr != vr.VRSettingsErrorNone {
			errs = append(errs, settingsError("set", vr.SteamVRSupersampleScaleFloat, serr))
		}
	}
	if s.set.SetBool(vr.SteamVRSection, vr.SteamVRSupersampleManualOverrideBool, r.ManualScale, &serr); serr != vr.VRSettingsErrorNone {
		errs = append(errs, settingsError("set", vr.SteamVRSupersampleManualOverrideBool, serr))
	}
	return errors.Join(errs...)
}

// SceneApp returns the key of the application that draws the scene, as
// "steam.app.438100": empty when there is none, or SteamVR does not know it.
func (s *Session) SceneApp() string {
	if s.apps == nil {
		return ""
	}
	pid := s.apps.GetCurrentSceneProcessId()
	if pid == 0 {
		return ""
	}
	key, aerr := s.apps.GetApplicationKeyByProcessId(pid)
	if aerr != vr.VRApplicationErrorNone {
		return ""
	}
	return key
}

// keyAdditionalFramesToPredict is the setting SteamVR's own per-application
// video settings write beside framesToThrottle.
const keyAdditionalFramesToPredict = "additionalFramesToPredict"

// AppThrottle is the fixed throttle of one application, which SteamVR's
// per-application video settings show as its frame rate.
type AppThrottle struct {
	// Set says the application has a throttle of its own. Without one it
	// draws every frame it can.
	Set bool
	// Frames is how many of the headset's frames the application sits out
	// after each one it draws: it draws at the refresh rate over one more
	// than this, and SteamVR reprojects the rest.
	Frames int
	// Predict is how many more frames ahead the application's poses are
	// predicted, for the frames it sits out.
	Predict int
}

// AppThrottle reads the throttle of the application of key app.
//
// The throttle is in the application's own section of the settings, named
// by its key. SteamVR follows it at once. The setting of the same name in
// the section of SteamVR itself does nothing to an application that runs.
func (s *Session) AppThrottle(app string) (AppThrottle, error) {
	if s.set == nil {
		return AppThrottle{}, ErrNoSettings
	}
	var t AppThrottle
	var serr vr.EVRSettingsError
	if v := s.set.GetInt32(app, vr.SteamVRFramesToThrottleInt32, &serr); serr == vr.VRSettingsErrorNone {
		t.Set, t.Frames = true, int(v)
	} else if serr != vr.VRSettingsErrorUnsetSettingHasNoDefault {
		return AppThrottle{}, settingsError("read", vr.SteamVRFramesToThrottleInt32, serr)
	}
	if v := s.set.GetInt32(app, keyAdditionalFramesToPredict, &serr); serr == vr.VRSettingsErrorNone {
		t.Predict = int(v)
	}
	return t, nil
}

// SetAppThrottle sets the throttle of the application of key app, or takes
// it away when t is not Set.
func (s *Session) SetAppThrottle(app string, t AppThrottle) error {
	if s.set == nil {
		return ErrNoSettings
	}
	var errs []error
	var serr vr.EVRSettingsError
	if !t.Set {
		for _, key := range []string{vr.SteamVRFramesToThrottleInt32, keyAdditionalFramesToPredict} {
			if s.set.RemoveKeyInSection(app, key, &serr); serr != vr.VRSettingsErrorNone && serr != vr.VRSettingsErrorUnsetSettingHasNoDefault {
				errs = append(errs, settingsError("remove", key, serr))
			}
		}
		return errors.Join(errs...)
	}
	if s.set.SetInt32(app, vr.SteamVRFramesToThrottleInt32, int32(max(t.Frames, 0)), &serr); serr != vr.VRSettingsErrorNone {
		errs = append(errs, settingsError("set", vr.SteamVRFramesToThrottleInt32, serr))
	}
	if s.set.SetInt32(app, keyAdditionalFramesToPredict, int32(max(t.Predict, 0)), &serr); serr != vr.VRSettingsErrorNone {
		errs = append(errs, settingsError("set", keyAdditionalFramesToPredict, serr))
	}
	return errors.Join(errs...)
}

// DisplayHz returns the headset's refresh rate, 0 when it does not say.
func (s *Session) DisplayHz() float32 {
	var perr vr.ETrackedPropertyError
	hz := s.sys.GetFloatTrackedDeviceProperty(vr.TrackedDeviceIndexHmd, vr.PropDisplayFrequencyFloat, &perr)
	if perr != vr.TrackedPropSuccess || hz < 30 || hz > 500 {
		return 0
	}
	return hz
}

// SupportsThrottling reports whether the headset's driver says it can have
// the application throttled. known is false for a driver that does not say.
func (s *Session) SupportsThrottling() (supported, known bool) {
	var perr vr.ETrackedPropertyError
	v := s.sys.GetBoolTrackedDeviceProperty(vr.TrackedDeviceIndexHmd, vr.PropHmdSupportsAppThrottlingBool, &perr)
	return v, perr == vr.TrackedPropSuccess
}

// Gaze returns where the eyes look, as SteamVR has it for foveation: the
// point between the two eyes' centres, in the view, 0 at its middle. ok is
// false for a headset without an eye tracker. It stays true while the eyes
// are shut, where a tracker has nothing to follow: the point then stands
// still.
func (s *Session) Gaze() (x, y float32, ok bool) {
	var left, right vr.HmdVector2
	if !s.sys.GetEyeTrackedFoveationCenter(&left, &right) {
		return 0, 0, false
	}
	return (left.V[0] + right.V[0]) / 2, (left.V[1] + right.V[1]) / 2, true
}
