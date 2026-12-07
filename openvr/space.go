package openvr

import (
	"errors"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// ErrNoChaperone says SteamVR has no chaperone setup interface: the play
// space cannot be moved.
var ErrNoChaperone = errors.New("openvr: SteamVR has no " + vr.IVRChaperoneSetupVersion)

// RawDevicePose returns where a tracked device is in the raw tracking space:
// the one the play space is placed in, which moving the play space does not
// change.
func (s *Session) RawDevicePose(device uint32) (Matrix34, bool) {
	if device >= uint32(len(s.poses)) {
		return Matrix34{}, false
	}
	s.sys.GetDeviceToAbsoluteTrackingPose(vr.TrackingUniverseRawAndUncalibrated, 0, s.poses[:])
	p := &s.poses[device]
	return Matrix34(p.DeviceToAbsoluteTracking.M), p.PoseIsValid && p.DeviceIsConnected
}

// SyncSpace drops what the working copy of the chaperone holds for what is
// live. MoveSpace changes the working copy, so this comes before the first
// of a run of moves: another app may have changed the play space since.
func (s *Session) SyncSpace() {
	if s.chap != nil {
		s.chap.RevertWorkingCopy()
	}
}

// MoveSpace moves the origin of the play space by d, a vector of the raw
// tracking space in meters, and has SteamVR use it at once. Everything an
// app places in the standing or the seated space moves by d with it, the
// user's view of the app's world by -d. The chaperone bounds are moved back
// by as much, so that they stay where the room's walls are.
func (s *Session) MoveSpace(d [3]float32) error {
	if s.chap == nil {
		return ErrNoChaperone
	}
	var standing vr.HmdMatrix34
	if !s.chap.GetWorkingStandingZeroPoseToRawTrackingPose(&standing) {
		return errors.New("openvr: no standing zero pose")
	}
	// The bounds are in the standing space: d there is Rᵀ·d.
	m := standing.M
	var back [3]float32
	for c := 0; c < 3; c++ {
		back[c] = -(m[0][c]*d[0] + m[1][c]*d[1] + m[2][c]*d[2])
	}
	if _, n := s.chap.GetWorkingCollisionBoundsInfo(nil); n > 0 {
		quads := make([]vr.HmdQuad, n)
		if ok, got := s.chap.GetWorkingCollisionBoundsInfo(quads); ok && got > 0 {
			quads = quads[:min(got, n)]
			for i := range quads {
				for j := range quads[i].Corners {
					v := &quads[i].Corners[j].V
					v[0] += back[0]
					v[1] += back[1]
					v[2] += back[2]
				}
			}
			s.chap.SetWorkingCollisionBoundsInfo(quads)
		}
	}

	for r := 0; r < 3; r++ {
		standing.M[r][3] += d[r]
	}
	s.chap.SetWorkingStandingZeroPoseToRawTrackingPose(&standing)

	var seated vr.HmdMatrix34
	if s.chap.GetWorkingSeatedZeroPoseToRawTrackingPose(&seated) {
		for r := 0; r < 3; r++ {
			seated.M[r][3] += d[r]
		}
		s.chap.SetWorkingSeatedZeroPoseToRawTrackingPose(&seated)
	}

	// Not the base point of the room's setup: a drag moves where one stands
	// for now, and is undone.
	if !s.chap.CommitWorkingCopy(vr.EChaperoneConfigFileLive, false) {
		return errors.New("openvr: CommitWorkingCopy failed")
	}
	return nil
}
