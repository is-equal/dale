#include "textflag.h"

// FUNCTION gives Go the address of a function of the library.
#define FUNCTION(jump, function, address) \
TEXT jump(SB), NOSPLIT, $0-0 \
	JMP function(SB) \
GLOBL address(SB), RODATA, $8 \
DATA address(SB)/8, $jump(SB)

FUNCTION(spawn<>, libc_posix_spawn, ·spawnAddress)
FUNCTION(attributesInit<>, libc_posix_spawnattr_init, ·attributesInitAddress)
FUNCTION(attributesFlags<>, libc_posix_spawnattr_setflags, ·attributesFlagsAddress)
FUNCTION(attributesDestroy<>, libc_posix_spawnattr_destroy, ·attributesDestroyAddress)
FUNCTION(actionsInit<>, libc_posix_spawn_file_actions_init, ·actionsInitAddress)
FUNCTION(actionsDup2<>, libc_posix_spawn_file_actions_adddup2, ·actionsDup2Address)
FUNCTION(actionsFolder<>, libc_posix_spawn_file_actions_addchdir_np, ·actionsFolderAddress)
FUNCTION(actionsDestroy<>, libc_posix_spawn_file_actions_destroy, ·actionsDestroyAddress)
