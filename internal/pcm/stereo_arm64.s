//go:build !purego

#include "textflag.h"

// Multiply four doubles by V8, round with FCVTNS or FCVTAS, then
// saturate from 64 to 32 to 16 bits before interleaving with ST2.
#define CHANNEL(PTR,A,B,NARROW) \
 VLD1.P 32(PTR),[V0.D2,V1.D2]; \
 WORD $0x6e68dc00; \
 WORD $0x6e68dc21; \
 WORD A; \
 WORD B; \
 WORD $0x0ea14802; \
 WORD $0x4ea14822; \
 WORD NARROW
#define PACK(A,B) \
 CHANNEL(R1,A,B,$0x0e614844); \
 CHANNEL(R2,A,B,$0x0e614845); \
 VST2.P [V4.H4,V5.H4],16(R0); \
 SUBS $4,R3

TEXT ·interleave(SB), NOSPLIT, $0-41
 MOVD dst+0(FP),R0
 MOVD left+8(FP),R1
 MOVD right+16(FP),R2
 MOVD n+24(FP),R3
 MOVD gain+32(FP),R4
 VDUP R4,V8.D2
 MOVBU even+40(FP),R5
 CBZ R5,away
evenloop:
 PACK($0x4e61a800,$0x4e61a821)
 BNE evenloop
 RET
away:
 PACK($0x4e61c800,$0x4e61c821)
 BNE away
 RET
