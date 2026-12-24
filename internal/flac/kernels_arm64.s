//go:build !purego

#include "textflag.h"

// Four signed products per group. Validated samples fit a signed word.
TEXT ·restoreNEON(SB), NOSPLIT, $0-49
 MOVD samples+0(FP),R0
 MOVD taps+8(FP),R1
 MOVD count+16(FP),R2
 MOVD order+24(FP),R3
 MOVD shift+32(FP),R4
 MOVD limit+40(FP),R5
 LSL $1,R5,R6
 SUB $1,R3,R7
 LSR $2,R7,R8
 AND $3,R7,R9
 MOVW (R1)(R7<<2),R10
 MOVD (R0)(R7<<3),R11
 // The first three vectors cover orders 5..16. Do not read past
 // the supplied taps for smaller orders.
 VLD1.P 16(R1),[V3.S4]
 CMP $1,R8
 BEQ sample
 VLD1.P 16(R1),[V5.S4]
 CMP $2,R8
 BEQ sample
 VLD1.P 16(R1),[V6.S4]
 // Narrow four validated samples with UZP1. SMULL/SMULL2 start
 // the two independent chains; subsequent groups use SMLAL/SMLAL2.
#define SAMPLES VLD1.P 32(R12),[V1.D2,V2.D2]; WORD $0x4e821821
sample:
 MOVD R0,R12
 MOVD R1,R13
 SAMPLES
 WORD $0x0ea3c020
 WORD $0x4ea3c024
 CMP $1,R8
 BEQ reduce
 SAMPLES
 WORD $0x0ea58020
 WORD $0x4ea58024
 CMP $2,R8
 BEQ reduce
 SAMPLES
 WORD $0x0ea68020
 WORD $0x4ea68024
 SUBS $3,R8,R14
 BEQ reduce
group:
 SAMPLES
 VLD1.P 16(R13),[V7.S4]
 WORD $0x0ea78020
 WORD $0x4ea78024
 SUBS $1,R14
 BNE group
reduce:
 VADD V4.D2,V0.D2,V0.D2
 VADDP V0.D2,V0.D2,V0.D2
 VMOV V0.D[0],R14
 MOVD R9,R15
 CBZ R15,last
tail:
 MOVD.P 8(R12),R16
 MOVW.P 4(R13),R17
 MADD R16,R14,R17,R14
 SUBS $1,R15
 BNE tail
last:
 MADD R10,R14,R11,R14
 ASR R4,R14
 MOVD (R0)(R3<<3),R11
 ADD R14,R11
 ADD R5,R11,R15
 CMP R6,R15
 BHS invalid
 MOVD R11,(R0)(R3<<3)
 ADD $8,R0
 SUBS $1,R2
 BNE sample
 MOVD $1,R0
 MOVB R0,ret+48(FP)
 RET
invalid:
 MOVB ZR,ret+48(FP)
 RET

// VTBL selects only the low two or three bytes of each decoded channel.
TEXT ·stereoNEON(SB), NOSPLIT, $0-57
 MOVD dst+0(FP),R0
 MOVD left+8(FP),R1
 MOVD right+16(FP),R2
 MOVD frames+24(FP),R3
 MOVD depth+32(FP),R4
 MOVD layout+40(FP),R5
 MOVD mask+48(FP),R6
 VLD1 (R6),[V6.B16]
 MOVD $1,R7
 LSL R4,R7
 LSR $1,R7
 VDUP R7,V5.D2
 VEOR V4.B16,V4.B16,V4.B16
pair:
 VLD1.P 16(R1),[V0.D2]
 VLD1.P 16(R2),[V1.D2]
 CMP $8,R5
 BLT pack
 BEQ left
 CMP $9,R5
 BEQ right
 // SSHR V2.2D,V1.2D,#1
 WORD $0x4f7f0422
 VSUB V2.D2,V0.D2,V2.D2
 VADD V1.D2,V2.D2,V0.D2
 VMOV V2.B16,V1.B16
 B pack
left:
 VSUB V1.D2,V0.D2,V1.D2
 B pack
right:
 VADD V1.D2,V0.D2,V0.D2
pack:
 VTBL V6.B16,[V0.B16,V1.B16],V3.B16
 VADD V5.D2,V0.D2,V0.D2
 VADD V5.D2,V1.D2,V1.D2
 VORR V0.B16,V4.B16,V4.B16
 VORR V1.B16,V4.B16,V4.B16
 FMOVD.P F3,8(R0)
 CMP $16,R4
 BEQ next
 VMOV V3.S[2],R7
 MOVW.P R7,4(R0)
next:
 SUBS $2,R3
 BNE pair
 VMOV V4.D[0],R6
 VMOV V4.D[1],R7
 ORR R6,R7
 LSR R4,R7
 CMP $0,R7
 CSET EQ,R7
 MOVB R7,ret+56(FP)
 RET
