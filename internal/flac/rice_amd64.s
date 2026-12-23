//go:build !purego

#include "textflag.h"

// On older x86 the LZCNT encoding executes BSR. The nonzero operand
// makes both results defined and distinct, without a CPUID dependency.
TEXT ·hasLZCNT(SB), NOSPLIT, $0-1
 MOVQ $1, AX
 LZCNTQ AX, CX
 CMPQ CX, $63
 SETEQ ret+0(FP)
 RET

// Unpack a complete code. Keep the next LZCNT independent of the
// remainder extraction; negated counts wrap modulo 64 for SHRX.
#define UNPACK() \
 SUBQ CX,R13; \
 ADDQ CX,R11; \
 SHLXQ R10,AX,AX; \
 MOVQ DX,R8; \
 SHLXQ CX,DX,DX; \
 NEGQ CX; \
 SHRXQ CX,R8,R8; \
 ANDQ R12,R8; \
 ORQ R8,AX; \
 SHRQ $1,AX; \
 SBBQ CX,CX; \
 XORQ CX,AX; \
 MOVQ AX,(DI)(BX*8); \
 INCQ BX

// k <= 24: any quotient fitting this window gives a legal residual.
// Keep a left-aligned word and shift it only after proving the code fits.
TEXT ·riceWords(SB), NOSPLIT, $0-64
 MOVQ data+0(FP), SI
 MOVQ out+16(FP), DI
 MOVQ count+24(FP), R9
 MOVQ k+32(FP), R10
 MOVQ start+40(FP), R11
 XORQ BX,BX
 MOVQ $1,R12
 SHLXQ R10,R12,R12
 DECQ R12
load:
 MOVQ R11,AX
 SHRQ $3,AX
 CMPQ AX,last+8(FP)
 JA done
 MOVQ (SI)(AX*1),DX
 BSWAPQ DX
 MOVQ R11,CX
 ANDQ $7,CX
 SHLXQ CX,DX,DX
 MOVQ $64,R13
 SUBQ CX,R13
 // A long first code cannot benefit from refilling the same span.
 LZCNTQ DX,AX
 LEAQ 1(AX)(R10*1),CX
 CMPQ CX,R13
 JA done
 UNPACK()
 CMPQ BX,R9
 JE done
code:
 LZCNTQ DX,AX
 LEAQ 1(AX)(R10*1),CX
 CMPQ CX,R13
 JA load
 UNPACK()
 CMPQ BX,R9
 JE done
 CMPQ R13,R10
 JA code
 JMP load
done:
 MOVQ R11,used+48(FP)
 MOVQ BX,decoded+56(FP)
 RET
