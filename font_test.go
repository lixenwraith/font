package font

import "testing"

// A Face is lixenwraith/terminal's glyph.Face, which neither module names to the other
var _ interface {
	Cover(mask []byte, runes []rune, width, height, baseline int) bool
} = (*Face)(nil)

// With no engine no file opens, and the nil Face that leaves its caller draws nothing
// and lets the mask be
func TestNoFileOpensAndNoFaceDraws(t *testing.T) {
	face, err := Open([]byte("OTTO"), 0)
	if face != nil || err == nil {
		t.Errorf("a file is opened as %v, %v", face, err)
	}
	if mask := []byte{1, 2}; face.Cover(mask, []rune{'a'}, 1, 2, 1) || string(mask) != "\x01\x02" {
		t.Errorf("a face of no file drew %v", mask)
	}
}
