//go:build unix

package system

import (
	"errors"
	"os"
	"strconv"
	"syscall"
)

func ownerOf(path string, ofLink bool) (string, error) {
	look := os.Stat
	if ofLink {
		look = os.Lstat
	}
	info, err := look(path)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("the system gives none")
	}
	return strconv.FormatUint(uint64(stat.Uid), 10), nil
}
