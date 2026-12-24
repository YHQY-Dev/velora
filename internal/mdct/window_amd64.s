//go:build !purego

#include "textflag.h"

// Consume the old overlap before storing the reversed right window.
TEXT ·window(SB),NOSPLIT,$0-64
 MOVQ w+0(FP), AX
 MOVQ overlap+8(FP), BX
 MOVQ left+16(FP), CX
 MOVQ right+24(FP), DX
 MOVQ out+32(FP), DI
 MOVQ n+40(FP), R8
 SHLQ $3,R8
 LEAQ -32(DX)(R8*1),DX
 MOVQ tail+56(FP), R9
 VBROADCASTSD scale+48(FP), Y0
 XORQ SI, SI
loop:
 VMULPD (CX)(SI*1), Y0, Y1
 VMULPD (DX), Y0, Y2
 VMULPD (AX)(SI*1), Y1, Y1
 VPERMQ $0x1b, Y2, Y2
 VADDPD (BX)(SI*1), Y1, Y1
 VMULPD (R9)(SI*1), Y2, Y2
 VMOVUPD Y1, (DI)(SI*1)
 VMOVUPD Y2, (BX)(SI*1)
 SUBQ $32, DX
 ADDQ $32, SI
 CMPQ SI, R8
 JB loop
 VZEROUPPER
 RET
