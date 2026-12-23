#include "textflag.h"

TEXT hostSelf<>(SB), NOSPLIT, $0-0
	JMP libc_mach_host_self(SB)

GLOBL ·hostSelfAddress(SB), RODATA, $8
DATA ·hostSelfAddress(SB)/8, $hostSelf<>(SB)

TEXT hostStatistics<>(SB), NOSPLIT, $0-0
	JMP libc_host_statistics(SB)

GLOBL ·hostStatisticsAddress(SB), RODATA, $8
DATA ·hostStatisticsAddress(SB)/8, $hostStatistics<>(SB)
