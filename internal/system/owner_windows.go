package system

import (
	"errors"

	"golang.org/x/sys/windows"
)

// ownerOf gives the owner as Windows has it. A folder that a terminal of an administrator made belongs to the group
// Administrators, and it is not taken for one of the user, because the root of a second disk belongs to the same group
// and every user can write to it. A disk without owners, such as FAT, gives "" for all its folders, so that the search
// goes on there.
//
// A program that saves a file by writing a new one makes the user its owner. So in a project that an administrator
// cloned, a tasks.dale that the user changed is refused from a folder below.
func ownerOf(path string, ofLink bool) (string, error) {
	look := securityOf
	if ofLink {
		look = securityOfLink
	}
	security, err := look(path)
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

func securityOf(path string) (*windows.SECURITY_DESCRIPTOR, error) {
	return windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
}

// securityOfLink opens the link itself, because GetNamedSecurityInfo has no option for it.
func securityOfLink(path string) (*windows.SECURITY_DESCRIPTOR, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	link, err := windows.CreateFile(name, windows.READ_CONTROL, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(link) }() // it was only read
	return windows.GetSecurityInfo(link, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
}
