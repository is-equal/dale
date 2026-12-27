package process

import "testing"

// The codes of Windows are in the test of every system, because no program of another system can end with them.
func TestASignalAndACrashOfWindowsEndAProgramEarlyAndACommonFailureDoesNot(t *testing.T) {
	for code, want := range map[int64]bool{
		0: false, 1: false, 3: false, 128: false, 255: false, 259: false,
		130: true, 137: true, 143: true,
		0xC0000005: true,  // an access violation
		0xC000013A: true,  // Ctrl-C
		0xE06D7363: true,  // an exception of C++
		0xE0434352: true,  // an exception of .NET
		0xFFFFFFFF: false, // exit(-1)
		0x80070002: false, // an HRESULT that a program gives
	} {
		if got := endedEarly(int(code)); got != want {
			t.Errorf("the code %#x counts as an early end: %t, want %t", code, got, want)
		}
	}
}
