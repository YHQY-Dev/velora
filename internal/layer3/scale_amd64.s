//go:build !purego

#include "textflag.h"

// Long bands always span an even number of coefficients. Requantize in
// place using one scale per band and stop at the last occupied band.
TEXT ·scaleAVX2(SB), NOSPLIT, $0-56
 MOVQ x+0(FP),AX
 MOVQ bands+8(FP),BX
 MOVQ sf+16(FP),SI
 MOVQ gain+24(FP),R8
 MOVQ scale+32(FP),R9
 MOVQ emphasis+40(FP),R10
 MOVQ lines+48(FP),R11
 LEAQ ·gainTable(SB),R12
 LEAQ ·pre(SB),R13
 XORQ CX,CX
 XORQ DX,DX
band:
 MOVQ (R13)(CX*8),DI
 IMULQ R10,DI
 ADDQ (SI)(CX*8),DI
 IMULQ R9,DI
 MOVQ R8,R15
 SUBQ DI,R15
 VBROADCASTSD (R12)(R15*8),Y0
 INCQ CX
 MOVQ (BX)(CX*8),DI
 SUBQ DX,DI
 TESTQ $2,DI
 JE vector
 VMULPD (AX)(DX*8),X0,X1
 VMOVUPD X1,(AX)(DX*8)
 ADDQ $2,DX
 SUBQ $2,DI
 JE next
vector:
 VMULPD (AX)(DX*8),Y0,Y1
 VMOVUPD Y1,(AX)(DX*8)
 ADDQ $4,DX
 SUBQ $4,DI
 JNE vector
next:
 CMPQ DX,R11
 JL band
 VZEROUPPER
 RET
