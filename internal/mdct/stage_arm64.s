//go:build !purego

#include "textflag.h"

// LD2/ST2 separate real and imaginary lanes. The first two stages are
// fused in Inverse, so the remaining spans are multiples of four. Load
// two pairs before consuming either and preserve separate MUL and ADD.
TEXT ·stage(SB),NOSPLIT,$0-32
 MOVD work+0(FP), R0
 MOVD roots+8(FP), R1
 MOVD h+16(FP), R2
 MOVD m+24(FP), R3
 LSL $4, R2
 ADD R3<<4, R0, R3
group:
 ADD R2, R0, R4
 MOVD R1, R5
 ADD R2, R1, R6
 MOVD R0, R7
 MOVD R4, R8
quad:
 // LD2 .2D with post-increment by 32: a, b and roots.
 WORD $0x4cdf8c00 // V0,V1 [R0]
 WORD $0x4cdf8c82 // V2,V3 [R4]
 WORD $0x4cdf8ca4 // V4,V5 [R5]
 WORD $0x4cdf8c10 // V16,V17 [R0]
 WORD $0x4cdf8c92 // V18,V19 [R4]
 WORD $0x4cdf8cb4 // V20,V21 [R5]
 // Complex products b * roots, independently in V6..9 and V22..25.
 WORD $0x6e64dc46 // FMUL V6.2D,V2.2D,V4.2D
 WORD $0x6e65dc67
 WORD $0x6e65dc48
 WORD $0x6e64dc69
 WORD $0x6e74de56
 WORD $0x6e75de77
 WORD $0x6e75de58
 WORD $0x6e74de79
 WORD $0x4ee7d4c6 // FSUB V6.2D,V6.2D,V7.2D
 WORD $0x4e69d507 // FADD V7.2D,V8.2D,V9.2D
 WORD $0x4ef7d6d6
 WORD $0x4e79d717
 // a + product, a - product
 WORD $0x4e66d402
 WORD $0x4e67d423
 WORD $0x4ee6d400
 WORD $0x4ee7d421
 WORD $0x4e76d612
 WORD $0x4e77d633
 WORD $0x4ef6d610
 WORD $0x4ef7d631
 // ST2 .2D to the original two spans.
 WORD $0x4c9f8ce2
 WORD $0x4c9f8d00
 WORD $0x4c9f8cf2
 WORD $0x4c9f8d10
 CMP R6, R5
 BLO quad
 MOVD R4, R0
 CMP R3, R0
 BLO group
 RET
