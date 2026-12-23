//go:build amd64 && !purego

#include "textflag.h"

// Each 128-bit lane starts as L0 L1 R0 R1 (four low words of int64s).
DATA mask16<>+0(SB)/8, $0x0d0c050409080100
DATA mask16<>+8(SB)/8, $0x8080808080808080
GLOBL mask16<>(SB), RODATA|NOPTR, $16
DATA mask24<>+0(SB)/8, $0x05040a0908020100
DATA mask24<>+8(SB)/8, $0x808080800e0d0c06
GLOBL mask24<>(SB), RODATA|NOPTR, $16

// Bias signed samples into [0, 2^depth). Accumulate all high bits to
// reject overflow before making any part of this frame visible to Read.
TEXT ·packAVX2(SB), NOSPLIT, $0-41
    MOVQ dst+0(FP), DI
    MOVQ left+8(FP), SI
    MOVQ right+16(FP), DX
    MOVQ frames+24(FP), BX
    MOVQ depth+32(FP), CX
    VMOVQ CX, X6
    MOVQ $1, AX
    SHLQ CX, AX
    SHRQ $1, AX
    VMOVQ AX, X5
    VPBROADCASTQ X5, Y5
    VPXOR Y4, Y4, Y4
    VBROADCASTI128 mask16<>(SB), Y3
    CMPQ CX, $16
    JE loop
    VBROADCASTI128 mask24<>(SB), Y3
loop:
    VMOVDQU (SI), Y0
    VMOVDQU (DX), Y1
    VSHUFPS $0x88, Y1, Y0, Y2
    VPADDQ Y5, Y0, Y0
    VPADDQ Y5, Y1, Y1
    VPOR Y0, Y1, Y0
    VPOR Y0, Y4, Y4
    VPSHUFB Y3, Y2, Y2
    VEXTRACTI128 $1, Y2, X1
    VMOVQ X2, (DI)
    CMPQ CX, $16
    JE narrow
    VPEXTRD $2, X2, 8(DI)
    VMOVQ X1, 12(DI)
    VPEXTRD $2, X1, 20(DI)
    ADDQ $24, DI
    JMP advance
narrow:
    VMOVQ X1, 8(DI)
    ADDQ $16, DI
advance:
    ADDQ $32, SI
    ADDQ $32, DX
    SUBQ $4, BX
    JNZ loop
    VPSRLQ X6, Y4, Y4
    VPTEST Y4, Y4
    SETEQ ret+40(FP)
    VZEROUPPER
    RET
