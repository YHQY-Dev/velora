//go:build !purego

#include "textflag.h"

// Process two doubles per iteration. Read the old overlap before replacing it.
TEXT ·window(SB),NOSPLIT,$0-64
 MOVD w+0(FP), R0
 MOVD overlap+8(FP), R1
 MOVD left+16(FP), R2
 MOVD right+24(FP), R3
 MOVD out+32(FP), R4
 MOVD n+40(FP), R5
 MOVD scale+48(FP), R6
 VDUP R6, V0.D2
 MOVD tail+56(FP), R7
 ADD R5<<3, R3, R3
loop:
 SUB $16, R3
 VLD1.P 16(R2), [V1.D2]
 VLD1 (R3), [V2.D2]
 VLD1.P 16(R0), [V3.D2]
 VLD1.P 16(R7), [V4.D2]
 VLD1 (R1), [V5.D2]
 VEXT $8, V2.B16, V2.B16, V2.B16
 WORD $0x6e60dc21 // FMUL V1.2D,V1.2D,V0.2D
 WORD $0x6e60dc42 // FMUL V2.2D,V2.2D,V0.2D
 WORD $0x6e61dc63 // FMUL V3.2D,V3.2D,V1.2D
 WORD $0x6e62dc84 // FMUL V4.2D,V4.2D,V2.2D
 WORD $0x4e63d4a5 // FADD V5.2D,V5.2D,V3.2D
 VST1.P [V5.D2], 16(R4)
 VST1.P [V4.D2], 16(R1)
 SUBS $2, R5
 BNE loop
 RET
