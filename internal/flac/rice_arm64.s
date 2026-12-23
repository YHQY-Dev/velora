//go:build !purego

#include "textflag.h"

// Only commit complete codes. A quotient that exceeds a fresh word
// belongs to the checked slow path, not another refill of that word.
TEXT ·riceWords(SB), NOSPLIT, $0-64
 MOVD data+0(FP),R0
 MOVD last+8(FP),R1
 MOVD out+16(FP),R2
 MOVD count+24(FP),R3
 MOVD k+32(FP),R4
 MOVD start+40(FP),R5
 MOVD $-1,R6
 LSL R4,R6,R6
 ADD $1,R4,R7
load:
 LSR $3,R5,R8
 CMP R1,R8
 BHI done
 MOVD (R0)(R8),R9
 REV R9,R9
 AND $7,R5,R10
 LSL R10,R9,R9
 MOVD $64,R11
 SUB R10,R11,R11
 MOVD R5,R16
code:
 CLZ R9,R12
 ADD R7,R12,R13
 CMP R11,R13
 BHI refill
 NEG R13,R14
 LSR R14,R9,R15
 LSL R13,R9,R9
 BIC R6,R15,R15
 LSL R4,R12,R12
 ORR R12,R15,R15
 AND $1,R15,R14
 NEG R14,R14
 EOR R15>>1,R14,R14
 MOVD.P R14,8(R2)
 ADD R13,R5,R5
 SUB R13,R11,R11
 SUBS $1,R3
 BEQ done
 CMP R4,R11
 BHI code
refill:
 CMP R16,R5
 BNE load
done:
 MOVD R5,used+48(FP)
 MOVD count+24(FP),R8
 SUB R3,R8,R8
 MOVD R8,decoded+56(FP)
 RET
