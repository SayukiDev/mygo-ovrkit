package surface

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A frame is taken with the app's paint over it, and is another image only
// when what shows changed. No SteamVR is needed up to the sending itself.
func TestTake(t *testing.T) {
	text := "一"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(8).Children(func() { ui.Text(c, text) })
	}, 64, 32)
	tt.Frame()

	painted := 0
	s := &Surface{Paint: func(pix []byte, stride, width, height int) {
		painted++
		pix[0], pix[1], pix[2], pix[3] = 1, 2, 3, 4
	}}
	stride, w, h, changed := s.take(tt)
	if !changed || stride < w*4 || w <= 0 || h <= 0 {
		t.Fatalf("first frame: changed=%v stride=%d %dx%d", changed, stride, w, h)
	}
	if s.frame[0] != 1 || s.frame[3] != 4 {
		t.Fatal("the paint is not on the frame")
	}
	if pix := tt.Image().Pix; pix[0] == 1 && pix[1] == 2 && pix[2] == 3 && pix[3] == 4 {
		t.Fatal("the paint went onto the view's own image")
	}
	s.keep()

	if _, _, _, changed := s.take(tt); changed {
		t.Fatal("the same image counts as changed")
	}
	s.Invalidate()
	if _, _, _, changed := s.take(tt); !changed {
		t.Fatal("Invalidate did not have the image sent again")
	}
	s.keep()

	text = "二三四"
	tt.Frame()
	if _, _, _, changed := s.take(tt); !changed {
		t.Fatal("another image does not count as changed")
	}
	if painted != 4 {
		t.Fatalf("painted %d times", painted)
	}
}
