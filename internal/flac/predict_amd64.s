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
 // Keep the newest two samples in registers. For orders 9 and 10,
 // vectorizing eight taps would load a just-stored sample and stall
 // the horizontal reduction on a partial store-to-load dependency.
 MOVQ -8(SI)(R9*8), R13
 MOVQ -8(DI)(R9*8), R15
 CMPQ R9,$9
 JA wide
 CMPQ R9,$7
 JBE narrow
 CMPQ R9,$9
 JB order9
#define FIRST7() FIRST3(); TAP(24); TAP(32); TAP(40); TAP(48)
order10:
 FIRST7()
 TAP(56)
 FINISH(80,order10)
order9:
 FIRST7()
 FINISH(72,order9)
narrow:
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
// Keep four recent products out of the vector reduction. The older
// coefficient vectors are constant for the entire subframe.
#define ACC(OFF,Y) VPMULDQ OFF(SI),Y,Y1; VPADDQ Y1,Y0,Y0
#define REDUCE() \
 VEXTRACTI128 $1,Y0,X1; \
 VPADDQ X1,X0,X0; \
 VPSRLDQ $8,X0,X1; \
 VPADDQ X1,X0,X0; \
 VMOVQ X0,DX
#define BASE8() VPMULDQ (SI),Y2,Y0; ACC(32,Y3)
#define BASE12() BASE8(); ACC(64,Y4)
#define BASE16() BASE12(); ACC(96,Y5)
#define BASE20() BASE16(); ACC(128,Y6)
#define BASE24() BASE20(); ACC(160,Y7)
wide:
 VMOVDQU (DI),Y2
 CMPQ R9,$11
 JB generic
 VMOVDQU 32(DI),Y3
 JE order12
 CMPQ R9,$15
 JB generic
 VMOVDQU 64(DI),Y4
 JE order16
 CMPQ R9,$19
 JB generic
 VMOVDQU 96(DI),Y5
 JE order20
 CMPQ R9,$23
 JB generic
 VMOVDQU 128(DI),Y6
 JE order24
 CMPQ R9,$27
 JB generic
 VMOVDQU 160(DI),Y7
 JE order28
 CMPQ R9,$31
 JNE generic
 VMOVDQU 192(DI),Y8
order32:
 BASE24()
 ACC(192,Y8)
 REDUCE()
 TAP(224)
 TAP(232)
 FINISH(256,order32)
order28:
 BASE24()
 REDUCE()
 TAP(192)
 TAP(200)
 FINISH(224,order28)
order24:
 BASE20()
 REDUCE()
 TAP(160)
 TAP(168)
 FINISH(192,order24)
order20:
 BASE16()
 REDUCE()
 TAP(128)
 TAP(136)
 FINISH(160,order20)
order16:
 BASE12()
 REDUCE()
 TAP(96)
 TAP(104)
 FINISH(128,order16)
order12:
 BASE8()
 REDUCE()
 TAP(64)
 TAP(72)
 FINISH(96,order12)
generic:
 // Leave at least three recent samples outside the vector loads,
 // including at orders 4n+1 and 4n+2.
 LEAQ -2(R9), R13
 ANDQ $-4, R13
 VMOVDQU 32(DI),Y3
sample:
 BASE8()
 MOVQ $8, BX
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
 REDUCE()
 // For the remaining orders the scalar tail is 2, 4 or 5 taps
 // before the immediate predecessor. Index backwards from that tap.
#define RECENT(OFF) MOVQ OFF(DI)(R9*8),BX; IMULQ OFF(SI)(R9*8),BX; ADDQ BX,DX
 TESTQ $2,R9
 JNZ lastTwo
 TESTQ $1,R9
 JZ lastFour
 RECENT(-40)
lastFour:
 RECENT(-32)
 RECENT(-24)
lastTwo:
 RECENT(-16)
 RECENT(-8)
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
