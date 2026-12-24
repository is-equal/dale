package system

// countWaiting is FIONREAD of sys/filio.h, which x/sys does not have for macOS.
const countWaiting = 0x4004667f
