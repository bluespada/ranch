//go:build arm64

#include "textflag.h"

TEXT ·Current(SB), NOSPLIT|NOFRAME, $0-8
	MOVD	g, R0
	MOVD	R0, ret+0(FP)
	RET
