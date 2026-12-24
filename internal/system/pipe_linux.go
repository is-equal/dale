package system

import "golang.org/x/sys/unix"

// countWaiting is FIONREAD, which has this other name in Linux.
const countWaiting = unix.TIOCINQ
