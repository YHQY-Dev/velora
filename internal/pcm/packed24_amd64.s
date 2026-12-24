//go:build !purego

#include "textflag.h"

// Two overlapping loads stay entirely inside the 24-byte input group.
DATA shuffle24<>+0(SB)/8, $0x0504038002010080
DATA shuffle24<>+8(SB)/8, $0x0b0a098008070680
DATA shuffle24<>+16(SB)/8, $0x0908078006050480
DATA shuffle24<>+24(SB)/8, $0x0f0e0d800c0b0a80
GLOBL shuffle24<>(SB), RODATA|NOPTR, $32
DATA gain24<>+0(SB)/4, $0x30000000
GLOBL gain24<>(SB), RODATA|NOPTR, $4
TEXT ·unpack24(SB),NOSPLIT,$0-24
 MOVQ dst+0(FP), DI
 MOVQ src+8(FP), SI
 MOVQ n+16(FP), CX
 VMOVDQU shuffle24<>(SB), Y2
 VBROADCASTSS gain24<>(SB), Y3
loop:
 VMOVDQU (SI), X0
 VINSERTI128 $1, 8(SI), Y0, Y0
 VPSHUFB Y2, Y0, Y1
 VCVTDQ2PS Y1, Y1
 VMULPS Y3, Y1, Y1
 VMOVUPS Y1, (DI)
 ADDQ $24, SI
 ADDQ $32, DI
 SUBQ $8, CX
 JNZ loop
 VZEROUPPER
 RET
