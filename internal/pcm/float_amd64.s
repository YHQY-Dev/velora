//go:build !purego

#include "textflag.h"

// SSE2 is part of the amd64 baseline. Convert after the double multiply.
TEXT ·floatPairs(SB),NOSPLIT,$0-40
 MOVQ dst+0(FP), DI
 MOVQ left+8(FP), SI
 MOVQ right+16(FP), DX
 MOVQ n+24(FP), CX
 MOVSD gain+32(FP), X4
 UNPCKLPD X4, X4
pairs:
 MOVUPD (SI), X0
 MOVUPD (DX), X1
 MOVUPD 16(SI), X2
 MOVUPD 16(DX), X3
 MULPD X4, X0
 MULPD X4, X1
 MULPD X4, X2
 MULPD X4, X3
 CVTPD2PS X0, X0
 CVTPD2PS X1, X1
 CVTPD2PS X2, X2
 CVTPD2PS X3, X3
 UNPCKLPS X1, X0
 UNPCKLPS X3, X2
 MOVUPS X0, (DI)
 MOVUPS X2, 16(DI)
 ADDQ $32, SI
 ADDQ $32, DX
 ADDQ $32, DI
 SUBQ $4, CX
 JNZ pairs
 RET
