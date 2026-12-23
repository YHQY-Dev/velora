//go:build !purego

#include "textflag.h"

#define TAP(OFF) \
 MOVQ OFF(DI),BX; \
 IMULQ OFF(SI),BX; \
 ADDQ BX,DX

#define FIRST3() \
 MOVQ (DI),DX; \
 IMULQ (SI),DX; \
 TAP(8); \
 TAP(16)

#define FINISH(OFF,LABEL) \
 IMULQ R15,R13; \
 ADDQ R13,DX; \
 MOVQ AX,R13; \
 IMULQ R12,AX; \
 ADDQ DX,AX; \
 SARQ CX,AX; \
 ADDQ OFF(SI),AX; \
 LEAQ (AX)(R10*1),DX; \
 CMPQ DX,R11; \
 JAE invalid; \
 MOVQ AX,OFF(SI); \
 ADDQ $8,SI; \
 DECQ R8; \
 JNZ LABEL; \
 JMP valid

// Keep the immediate predecessor in AX so its dependency chain does not
// include a store/load round trip or the horizontal vector reduction.
TEXT ·restoreAVX2(SB), NOSPLIT, $0-49
 MOVQ samples+0(FP), SI
 MOVQ taps+8(FP), DI
 MOVQ count+16(FP), R8
 MOVQ order+24(FP), R9
 MOVQ shift+32(FP), CX
 MOVQ limit+40(FP), R10
 LEAQ (R10)(R10*1), R11
 DECQ R9
 MOVQ (DI)(R9*8), R12
 MOVQ (SI)(R9*8), AX
 // Orders five through eight dominate music. Keep the newest two
 // samples in registers and start the older products independently.
 CMPQ R9,$7
 JA wide
 MOVQ -8(SI)(R9*8), R13
 MOVQ -8(DI)(R9*8), R15
 CMPQ R9,$6
 JE order7
 JB small
order8:
 FIRST3()
 TAP(24)
 TAP(32)
 TAP(40)
 FINISH(64,order8)
order7:
 FIRST3()
 TAP(24)
 TAP(32)
 FINISH(56,order7)
small:
 CMPQ R9,$4
 JE order5
order6:
 FIRST3()
 TAP(24)
 FINISH(48,order6)
order5:
 FIRST3()
 FINISH(40,order5)
wide:
 MOVQ R9, R13
 ANDQ $-4, R13
 VMOVDQU (DI), Y2
sample:
 VPMULDQ (SI), Y2, Y0
 MOVQ $4, BX
 CMPQ BX, R13
 JE reduce
more:
 VMOVDQU (DI)(BX*8), Y1
 VPMULDQ (SI)(BX*8), Y1, Y1
 VPADDQ Y1, Y0, Y0
 ADDQ $4, BX
 CMPQ BX, R13
 JB more
reduce:
 VEXTRACTI128 $1, Y0, X1
 VPADDQ X1, X0, X0
 VPSRLDQ $8, X0, X1
 VPADDQ X1, X0, X0
 VMOVQ X0, DX
 CMPQ BX, R9
 JE last
tail:
 MOVQ (DI)(BX*8), R15
 IMULQ (SI)(BX*8), R15
 ADDQ R15, DX
 INCQ BX
 CMPQ BX, R9
 JB tail
last:
 IMULQ R12, AX
 ADDQ DX, AX
 SARQ CX, AX
 ADDQ 8(SI)(R9*8), AX
 LEAQ (AX)(R10*1), DX
 CMPQ DX, R11
 JAE invalid
 MOVQ AX, 8(SI)(R9*8)
 ADDQ $8, SI
 DECQ R8
 JNZ sample
valid:
 MOVB $1, ret+48(FP)
 VZEROUPPER
 RET
invalid:
 MOVB $0, ret+48(FP)
 VZEROUPPER
 RET
