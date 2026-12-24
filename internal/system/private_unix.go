//go:build unix

package system

import "os"

// makePrivate takes away what the group and the others can do.
func makePrivate(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 == 0 {
		return nil
	}
	return os.Chmod(path, info.Mode()&^0o077)
}
