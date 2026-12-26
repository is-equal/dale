package system

import (
	"errors"

	"golang.org/x/sys/windows"
)

func otherDisk(err error) bool { return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) }

// IsLinkLoop tells whether the links of a path lead only to each other, so for sure nothing is there.
func IsLinkLoop(err error) bool { return errors.Is(err, windows.ERROR_CANT_RESOLVE_FILENAME) }

// keepPrivate closes the copy of a file or folder that was closed to others, because a new one
// takes the access list of the folder above.
func keepPrivate(from, to string) error {
	security, err := windows.GetNamedSecurityInfo(from, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	control, _, err := security.Control()
	if err != nil {
		return err
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		return nil
	}
	return makePrivate(to)
}
