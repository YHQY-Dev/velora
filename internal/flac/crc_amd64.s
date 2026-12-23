//go:build !purego

#include "textflag.h"

DATA reverse<>+0(SB)/8,$0x08090a0b0c0d0e0f
DATA reverse<>+8(SB)/8,$0x0001020304050607
GLOBL reverse<>(SB),RODATA|NOPTR,$16

#define MERGE(A,B,K) \
 MOVOU A,X8; \
 PCLMULQDQ $0,K,A; \
 PCLMULQDQ $17,K,X8; \
 PXOR A,B; \
 PXOR X8,B

// Combine four interleaved streams modulo the FLAC CRC polynomial.
// The caller finishes the remaining 128 bits using the byte tables.
TEXT ·foldBlocks(SB), NOSPLIT, $0-40
 MOVQ data+0(FP),SI
 MOVQ n+8(FP),CX
 MOVQ powers+24(FP),AX
 MOVQ result+32(FP),DI
 MOVOU reverse<>(SB),X9
 MOVOU (AX),X10
 MOVOU 16(AX),X11
 MOVQ initial+16(FP),X8
 MOVOU (SI),X0
 MOVOU 16(SI),X1
 MOVOU 32(SI),X2
 MOVOU 48(SI),X3
 PXOR X8,X0
 PSHUFB X9,X0
 PSHUFB X9,X1
 PSHUFB X9,X2
 PSHUFB X9,X3
 SUBQ $64,CX
loop:
 ADDQ $64,SI
 MOVOU (SI),X4
 MOVOU 16(SI),X5
 MOVOU 32(SI),X6
 MOVOU 48(SI),X7
 PSHUFB X9,X4
 PSHUFB X9,X5
 PSHUFB X9,X6
 PSHUFB X9,X7
 MERGE(X0,X4,X11)
 MERGE(X1,X5,X11)
 MERGE(X2,X6,X11)
 MERGE(X3,X7,X11)
 MOVOU X4,X0
 MOVOU X5,X1
 MOVOU X6,X2
 MOVOU X7,X3
 SUBQ $64,CX
 JNZ loop
 MERGE(X0,X1,X10)
 MERGE(X1,X2,X10)
 MERGE(X2,X3,X10)
 PSHUFB X9,X3
 MOVOU X3,(DI)
 RET
