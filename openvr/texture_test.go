package openvr

import "testing"

// A texture is made and filled on this machine's graphics adapter, without
// SteamVR.
func TestTexture(t *testing.T) {
	tex, err := NewTexture(1380, 708)
	if err != nil {
		t.Skipf("no Direct3D 11 device: %v", err)
	}
	defer tex.Release()
	pix := make([]byte, 1380*708*4)
	for i := range pix {
		pix[i] = byte(i)
	}
	for i := 0; i < 3; i++ {
		if err := tex.Update(pix, 1380*4); err != nil {
			t.Fatal(err)
		}
	}
	if err := tex.Update(pix[:100], 1380*4); err == nil {
		t.Fatal("a short buffer was taken")
	}
}
