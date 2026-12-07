// Package surface shows a MyGo view on an OpenVR overlay. It is the one
// place of the kit where the UI toolkit and OpenVR meet: package openvr
// knows no toolkit, and an app that draws its overlay with mygo/ui joins the
// two here instead of writing it again. It holds no component: those are
// another module, mygo-md3kit.
//
// A view is drawn without a window by a ui.Tester. A Surface takes what the
// tester drew, lets the app paint over it, and gives it to the overlay only
// when it changed: through a texture SteamVR shares, which is updated in
// place and does not blink, or as raw pixels where there is none.
package surface

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/SayukiDev/mygo-ovrkit/openvr"
	"github.com/egoist/mygo/ui"
)

// Surface is the image of one overlay. Like the overlay, it is used from
// the session's goroutine only.
type Surface struct {
	// Paint, when set, draws over a frame before it is sent: a pointer,
	// rounded corners, a mask. pix is RGBA, its rows stride bytes apart. It
	// paints a copy: the view's own image stays as the view drew it.
	Paint func(pix []byte, stride, width, height int)
	// Fallback, when set, is told once why the overlay's image goes as raw
	// pixels from here on. It is not told where the system has no texture
	// to share at all, which is no fault.
	Fallback func(err error)

	ov      *openvr.Overlay
	tex     *openvr.Texture
	rawOnly bool
	// frame is the image being made, and last the one the overlay shows.
	frame, last []byte
	sent        bool
}

// New makes the surface of an overlay.
func New(ov *openvr.Overlay) *Surface { return &Surface{ov: ov} }

// Present gives the overlay what the tester last drew, with Paint over it.
// An image the overlay shows already is not sent again: it reports whether
// this one was sent. The tester may be another one each time, of any size.
func (s *Surface) Present(tt *ui.Tester) (sent bool, err error) {
	stride, width, height, changed := s.take(tt)
	if !changed {
		return false, nil
	}
	if err := s.upload(stride, width, height); err != nil {
		return false, err
	}
	s.keep()
	return true, nil
}

// Invalidate has the next Present send its image whether it changed or not.
func (s *Surface) Invalidate() { s.sent = false }

// take makes the frame of what the tester drew, and reports whether it is
// another image than the one the overlay shows.
func (s *Surface) take(tt *ui.Tester) (stride, width, height int, changed bool) {
	img := tt.Image()
	b := img.Bounds()
	stride, width, height = img.Stride, b.Dx(), b.Dy()
	s.frame = append(s.frame[:0], img.Pix...)
	if s.Paint != nil {
		s.Paint(s.frame, stride, width, height)
	}
	return stride, width, height, !s.sent || !bytes.Equal(s.frame, s.last)
}

// keep notes that the overlay shows the frame.
func (s *Surface) keep() {
	s.frame, s.last = s.last, s.frame
	s.sent = true
}

func (s *Surface) fallback(err error) {
	s.rawOnly = true
	if s.tex != nil {
		s.tex.Release()
		s.tex = nil
	}
	if s.Fallback != nil && !errors.Is(err, openvr.ErrNoTexture) {
		s.Fallback(err)
	}
}

// upload gives the overlay the frame: through the texture, made anew when
// the frame's size is another, or as raw pixels where a texture cannot be
// had.
func (s *Surface) upload(stride, width, height int) error {
	if !s.rawOnly {
		if s.tex != nil {
			if w, h := s.tex.Size(); w != width || h != height {
				s.tex.Release()
				s.tex = nil
			}
		}
		if s.tex == nil {
			t, err := openvr.NewTexture(width, height)
			if err != nil {
				s.fallback(fmt.Errorf("surface: no texture: %w", err))
			} else {
				s.tex = t
			}
		}
	}
	if s.tex != nil {
		err := s.tex.Update(s.frame, stride)
		if err == nil {
			err = s.ov.SetTexture(s.tex)
		}
		if err == nil {
			return nil
		}
		s.fallback(fmt.Errorf("surface: texture not taken: %w", err))
	}
	return s.ov.SetRaw(s.frame, width, height)
}

// Release frees the surface's texture. The overlay is the app's to destroy.
func (s *Surface) Release() {
	if s.tex != nil {
		s.tex.Release()
		s.tex = nil
	}
	s.sent = false
}
