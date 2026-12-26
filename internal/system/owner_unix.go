//go:build unix

package system

import (
	"errors"
	"os"
	"strconv"
	"syscall"
)

func ownerOf(folder string) (string, error) {
	info, err := os.Stat(folder)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("the system gives none")
	}
	return strconv.FormatUint(uint64(stat.Uid), 10), nil
}
