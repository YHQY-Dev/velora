//go:build !purego

#include "textflag.h"

TEXT ·executePairs(SB), NOSPLIT, $0-64
 MOVQ src+0(FP),SI
 MOVQ pos+8(FP),CX
 MOVQ limit+16(FP),R8
 MOVQ dst+24(FP),DI
 MOVQ count+32(FP),R9
 MOVQ plans+40(FP),R10
reload:
 MOVQ CX,AX
 SHRQ $3,AX
 MOVQ (SI)(AX*1),DX
 BSWAPQ DX
 MOVQ CX,AX
 ANDL $7,AX
 SHLXQ AX,DX,DX
 // Leave 19 valid bits for the next lookup, including any suffix.
 LEAQ 64(CX),R11
 SUBQ AX,R11
 LEAQ -19(R11),R15
 // Cap the inner loop at the logical part boundary as well.
 CMPQ R15,R8
 CMOVQGT R8,R15
short:
 MOVQ DX,AX
 SHRQ $53,AX
 MOVQ (R10)(AX*8),BX
 TESTQ BX,BX
 JNS indirect
 MOVBLZX BL,AX
 SHLXQ BX,DX,DX
 ADDQ AX,CX
 // Extract the line count and both byte offsets independently.
 MOVBLZX BH,AX
 MOVL BX,R12
 SHRL $16,R12
 SHRQ $32,BX
 MOVWLZX BX,BX
 LEAQ ·pairValues(SB),R13
 MOVOU (R13)(R12*1),X0
 MOVOU (R13)(BX*1),X1
 MOVOU X0,(DI)
 // A single-pair plan writes zeros into the following two lanes.
 // There are always four lanes available and the tail overwrites them.
 MOVOU X1,16(DI)
 LEAQ (DI)(AX*8),DI
 SUBQ AX,R9
advance:
 CMPQ R9,$4
 JL done
 CMPQ CX,R15
 JLE short
 CMPQ CX,R8
 JLE reload
 JMP done
indirect:
 TESTB BL,BL
 JE suffix
pair:
 MOVBLZX BL,AX
 ADDQ CX,AX
 CMPQ AX,R11
 JG reload
 MOVQ AX,CX
 MOVQ BX,R12
 SHRQ $32,R12
 BEXTRQ R12,DX,R13
 SHRQ $16,R12
 BEXTRQ R12,DX,AX
 SHLXQ BX,DX,DX
 SHRL $8,BX
 MOVBLZX BL,R12
 ADDQ R12,R13
 SHRL $8,BX
 ADDQ BX,AX
 LEAQ ·signedPower(SB),BX
 MOVQ (BX)(R13*8),R12
 MOVQ (BX)(AX*8),BX
 MOVQ R12,(DI)
 MOVQ BX,8(DI)
 ADDQ $16,DI
 SUBQ $2,R9
 JMP advance
done:
 MOVQ CX,next+48(FP)
 MOVQ count+32(FP),AX
 SUBQ R9,AX
 MOVQ AX,done+56(FP)
 RET
suffix:
 MOVQ BX,AX
 SHRQ $32,AX
 BEXTRQ AX,DX,AX
 SHRL $8,BX
 ADDQ AX,BX
 MOVQ (R10)(BX*8),BX
 JMP pair
