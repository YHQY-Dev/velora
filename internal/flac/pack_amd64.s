//go:build amd64 && !purego

#include "textflag.h"

// Each 128-bit lane starts as L0 L1 R0 R1 (four low words of int64s).
DATA mask16<>+0(SB)/8, $0x0d0c050409080100
DATA mask16<>+8(SB)/8, $0x8080808080808080
GLOBL mask16<>(SB), RODATA|NOPTR, $16
DATA mask24<>+0(SB)/8, $0x05040a0908020100
DATA mask24<>+8(SB)/8, $0x808080800e0d0c06
GLOBL mask24<>(SB), RODATA|NOPTR, $16
DATA mask32<>+0(SB)/8, $0x0b0a090803020100
DATA mask32<>+8(SB)/8, $0x0f0e0d0c07060504
GLOBL mask32<>(SB), RODATA|NOPTR, $16

// Bias signed samples into [0, 2^depth). Accumulate all high bits to
// reject overflow before making any part of this frame visible to Read.
TEXT ·packAVX2(SB), NOSPLIT, $0-49
    MOVQ dst+0(FP), DI
    MOVQ left+8(FP), SI
    MOVQ right+16(FP), DX
    MOVQ frames+24(FP), BX
    MOVQ depth+32(FP), CX
    MOVQ layout+40(FP), R8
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
    CMPQ CX, $24
    JE loop
    VBROADCASTI128 mask32<>(SB), Y3
loop:
    VMOVDQU (SI), Y0
    VMOVDQU (DX), Y1
    CMPQ R8, $8
    JB pack
    JE leftSide
    CMPQ R8, $9
    JE rightSide
    // Emulate arithmetic right shift by restoring the original sign bit.
    VPSRLQ $1, Y1, Y7
    VPSRLQ $63, Y1, Y8
    VPSLLQ $63, Y8, Y8
    VPOR Y8, Y7, Y7
    VPSUBQ Y7, Y0, Y7
    VPADDQ Y7, Y1, Y0
    VMOVDQA Y7, Y1
    JMP pack
leftSide:
    VPSUBQ Y1, Y0, Y1
    JMP pack
rightSide:
    VPADDQ Y1, Y0, Y0
pack:
    VSHUFPS $0x88, Y1, Y0, Y2
    VPADDQ Y5, Y0, Y0
    VPADDQ Y5, Y1, Y1
    VPOR Y0, Y1, Y0
    VPOR Y0, Y4, Y4
    VPSHUFB Y3, Y2, Y2
    VEXTRACTI128 $1, Y2, X1
    CMPQ CX, $24
    JNE aligned
    // Two 12-byte lanes, no overstore at the frame boundary.
    VPSLLDQ $12, X1, X0
    VPOR X0, X2, X2
    VMOVDQU X2, (DI)
    VPSRLDQ $4, X1, X1
    VMOVQ X1, 16(DI)
    ADDQ $24, DI
    JMP advance
aligned:
    JB narrow
    // Keep the 33-bit side channel until both channels are restored.
    VMOVDQU Y2, (DI)
    ADDQ $32, DI
    JMP advance
narrow:
    VPUNPCKLQDQ X1, X2, X2
    VMOVDQU X2, (DI)
    ADDQ $16, DI
advance:
    ADDQ $32, SI
    ADDQ $32, DX
    SUBQ $4, BX
    JNZ loop
    VPSRLQ X6, Y4, Y4
    VPTEST Y4, Y4
    SETEQ ret+48(FP)
    VZEROUPPER
    RET
