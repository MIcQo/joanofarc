#include "textflag.h"

// func addChain(n uint64) uint64
// n iterations of 64 dependent one-cycle ADDs; the loop counter and branch
// run beside the chain, so the chain's latency sets the time.
TEXT ·addChain(SB), NOSPLIT, $0-16
	MOVD n+0(FP), R1
	MOVD $0, R0
loop:
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	ADD $1, R0, R0
	SUBS $1, R1, R1
	BNE loop
	MOVD R0, ret+8(FP)
	RET
