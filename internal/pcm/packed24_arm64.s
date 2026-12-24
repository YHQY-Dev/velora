//go:build !purego

#include "textflag.h"

// VTBL zeroes the least significant byte of every widened lane.
DATA shuffle24<>+0(SB)/8, $0x0504038002010080
DATA shuffle24<>+8(SB)/8, $0x0b0a098008070680
DATA shuffle24<>+16(SB)/8, $0x0908078006050480
DATA shuffle24<>+24(SB)/8, $0x0f0e0d800c0b0a80
GLOBL shuffle24<>(SB), RODATA|NOPTR, $32
TEXT ·unpack24(SB),NOSPLIT,$0-24
 MOVD dst+0(FP), R0
 MOVD src+8(FP), R1
 MOVD n+16(FP), R2
 MOVD $shuffle24<>(SB), R3
 VLD1 (R3), [V4.B16,V5.B16]
loop:
 VLD1 (R1), [V0.B16]
 ADD $8, R1
 VLD1.P 16(R1), [V1.B16]
 VTBL V4.B16, [V0.B16], V2.B16
 VTBL V5.B16, [V1.B16], V3.B16
 WORD $0x4f21e442 // SCVTF V2.4S,V2.4S,#31
 WORD $0x4f21e463 // SCVTF V3.4S,V3.4S,#31
 VST1.P [V2.S4,V3.S4], 32(R0)
 SUBS $8,R2,R2
 BNE loop
 RET
