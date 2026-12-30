//go:build unix

package run

import "os"

// sameOutput tells whether two outputs go to the same place. It is false if dale does not know.
func sameOutput(a, b *os.File) bool {
	first, errA := a.Stat()
	second, errB := b.Stat()
	return errA == nil && errB == nil && os.SameFile(first, second)
}
