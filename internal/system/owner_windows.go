package system

import (
	"errors"

	"golang.org/x/sys/windows"
)

// ownerOf gives the owner as Windows has it. A folder that a terminal of an administrator made belongs to the group
// Administrators, and it is not taken for one of the user, because the root of a second disk belongs to the same group
// and every user can write to it. A disk without owners, such as FAT, gives "" for all its folders, so that the search
// goes on there.
func ownerOf(folder string) (string, error) {
	security, err := windows.GetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if errors.Is(err, windows.ERROR_INVALID_FUNCTION) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	owner, _, err := security.Owner()
	if err != nil || owner == nil {
		return "", err
	}
	return owner.String(), nil
}
