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

// Try a fixed group before the checked tail. Only the accumulated bit
// count commits the group. On a short word we decode it again below;
// speculative stores are within out and will be overwritten.
#define TRY(OFF) \
 LZCNTQ DX,AX; \
 LEAQ (AX)(R15*1),CX; \
 ADDQ CX,R13; \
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
 MOVQ AX,OFF(DI)(BX*8)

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
 LEAQ 1(R10),R15
 CMPQ R10,$4
 JB load
 CMPQ R10,$17
 JB group
 // Three high-k codes rarely fit one word. Fetch overlapping windows
 // together: after two codes at least 36 bits have been consumed.
wide:
 LEAQ 4(BX),AX
 CMPQ AX,R9
 JA load
 MOVQ R11,AX
 SHRQ $3,AX
 LEAQ 4(AX),CX
 CMPQ CX,last+8(FP)
 JA load
 MOVQ (SI)(AX*1),DX
 BSWAPQ DX
 MOVQ 4(SI)(AX*1),R9
 BSWAPQ R9
 MOVQ R11,R13
 ANDQ $7,R13
 SHLXQ R13,DX,DX
 TRY(0)
 TRY(8)
 MOVQ R9,DX
 MOVQ count+24(FP),R9
 CMPQ R13,$64
 JA load
 LEAQ -32(R13),CX
 SHLXQ CX,DX,DX
 TRY(16)
 MOVQ $3,R8
 CMPQ R10,$19
 JA wideCheck
 TRY(24)
 MOVQ $4,R8
wideCheck:
 CMPQ R13,$96
 JA load
 ANDQ $-8,R11
 ADDQ R13,R11
 ADDQ R8,BX
 CMPQ BX,R9
 JB wide
 JMP done
group:
 LEAQ 4(BX),AX
 CMPQ AX,R9
 JA load
 MOVQ R11,AX
 SHRQ $3,AX
 CMPQ AX,last+8(FP)
 JA done
 MOVQ (SI)(AX*1),DX
 BSWAPQ DX
 MOVQ R11,R13
 ANDQ $7,R13
 SHLXQ R13,DX,DX
 TRY(0)
 TRY(8)
 TRY(16)
 MOVQ $3,R8
 CMPQ R10,$11
 JA check
 TRY(24)
 MOVQ $4,R8
check:
 CMPQ R13,$64
 JA load
 ANDQ $-8,R11
 ADDQ R13,R11
 ADDQ R8,BX
 CMPQ BX,R9
 JB group
 JMP done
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
 LEAQ (AX)(R15*1),CX
 CMPQ CX,R13
 JA done
 UNPACK()
 CMPQ BX,R9
 JE done
code:
 LZCNTQ DX,AX
 LEAQ (AX)(R15*1),CX
 CMPQ CX,R13
 JA refill
 UNPACK()
 CMPQ BX,R9
 JE done
 CMPQ R13,R10
 JA code
refill:
 // An unusually long quotient should not disable grouped decoding
 // for the rest of the partition.
 CMPQ R10,$17
 JAE wide
 CMPQ R10,$4
 JAE group
 JMP load
done:
 MOVQ R11,used+48(FP)
 MOVQ BX,decoded+56(FP)
 RET
