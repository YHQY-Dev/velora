//go:build !purego

#include "textflag.h"

// The descriptor's two controls hold (shift,width) in adjacent bytes.
// ARM variable shifts take the low six bits of the register.
#define EXTRACT(ctrl,out) \
 LSR ctrl,R7,out; \
 LSR $8,ctrl,R13; \
 LSL R13,R15,R14; \
 BIC R14,out,out

TEXT ·executePairs(SB), NOSPLIT, $0-64
 MOVD src+0(FP),R0
 MOVD pos+8(FP),R1
 MOVD limit+16(FP),R2
 MOVD dst+24(FP),R3
 MOVD count+32(FP),R4
 MOVD plans+40(FP),R5
 MOVD $·pairValues(SB),R16
 MOVD $·signedPower(SB),R17
 MOVD $-1,R15
nextPair:
 LSR $3,R1,R6
 MOVD (R0)(R6),R7
 AND $7,R1,R6
 REV R7,R7
 LSL R6,R7,R7
 LSR $53,R7,R6
 MOVD (R5)(R6<<3),R8
 AND $255,R8,R9
 TBZ $63,R8,indirect
 UBFX $16,R8,$16,R10
 UBFX $32,R8,$16,R11
 ADD R16,R10,R10
 ADD R16,R11,R11
 VLD1 (R10),[V0.D2]
 VLD1 (R11),[V1.D2]
 UBFX $8,R8,$8,R12
 VST1 [V0.D2,V1.D2],(R3)
 ADD R12<<3,R3,R3
 SUB R12,R4,R4
advance:
 ADD R9,R1,R1
 CMP $4,R4
 BLT done
 CMP R2,R1
 BLE nextPair
done:
 MOVD R1,next+48(FP)
 MOVD count+32(FP),R6
 SUB R4,R6,R6
 MOVD R6,done+56(FP)
 RET
indirect:
 CBNZ R9,pair
 LSR $32,R8,R6
 EXTRACT(R6,R10)
 UBFX $8,R8,$24,R11
 ADD R11,R10,R10
 MOVD (R5)(R10<<3),R8
 AND $255,R8,R9
pair:
 LSR $32,R8,R6
 EXTRACT(R6,R10)
 LSR $48,R8,R6
 EXTRACT(R6,R11)
 UBFX $8,R8,$8,R12
 ADD R12,R10,R10
 UBFX $16,R8,$8,R12
 ADD R12,R11,R11
 MOVD (R17)(R10<<3),R10
 MOVD (R17)(R11<<3),R11
 STP.P (R10,R11),16(R3)
 SUB $2,R4,R4
 B advance
