package clipboard

import (
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"
)

// putUnterminated puts text on the clipboard the way a careless application
// does: as CF_UNICODETEXT without the terminating NUL.
func putUnterminated(t *testing.T, text string) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ret, _, err := clipOpenCB.Call(0); ret == 0 {
		t.Fatalf("OpenClipboard: %v", err)
	}
	defer clipCloseCB.Call()
	if ret, _, err := clipEmptyCB.Call(); ret == 0 {
		t.Fatalf("EmptyClipboard: %v", err)
	}
	u16 := utf16.Encode([]rune(text))
	data := unsafe.Slice((*byte)(unsafe.Pointer(&u16[0])), len(u16)*2)
	if err := setData(cfUnicodeText, data); err != nil {
		t.Fatal(err)
	}
}

// Windows ends such a block itself, over its last character (seen on the CI
// runner, 2026-12-30), so this passes without the size bound too. It checks
// Read against the real clipboard; TestTextFromBlock is what guards the bound.
func TestReadAnUnterminatedBlock(t *testing.T) {
	text := strings.Repeat("Grüße ", 1000)
	putUnterminated(t, text)

	got, err := NewService().Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if want := strings.TrimSuffix(text, " "); !strings.HasPrefix(got, want) {
		t.Fatalf("Read lost text: got %d bytes, want at least %d", len(got), len(want))
	}
	if extra := len(got) - len(text); extra > 64 {
		t.Errorf("Read went on %d bytes past the text", extra)
	}
}
