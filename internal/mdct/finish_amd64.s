//go:build !purego

#include "textflag.h"

#define ROTATE(offset, dest) \
 VMOVUPD (AX)(offset*1), Y0; \
 VMOVUPD (BX)(offset*1), Y1; \
 VMOVDDUP Y0, Y2; \
 VPERMILPD $15, Y0, Y3; \
 VPERMILPD $5, Y1, Y4; \
 VMULPD Y1, Y2, Y2; \
 VMULPD Y4, Y3, Y3; \
 VADDSUBPD Y3, Y2, dest

TEXT ·finish(SB),NOSPLIT,$0-32
 MOVQ work+0(FP), AX
 MOVQ twist+8(FP), BX
 MOVQ out+16(FP), CX
 MOVQ m+24(FP), DX
 LEAQ (CX)(DX*8), SI
 SHLQ $4, DX
 LEAQ (SI)(DX*1), DI
 LEAQ -32(SI), R9
 SUBQ $32, DX
 XORQ R8, R8
 VPCMPEQD Y7, Y7, Y7
 VPSLLQ $63, Y7, Y7
loop:
 ROTATE(R8, Y5)
 ROTATE(DX, Y6)
 // Pair imaginary parts with reversed real parts from opposite ends.
 VPERMQ $0x4e, Y6, Y6
 VSHUFPD $5, Y6, Y5, Y0
 VSHUFPD $5, Y5, Y6, Y1
 VPERMQ $0x4e, Y1, Y1
 VPERMQ $0x1b, Y0, Y2
 VXORPD Y7, Y0, Y0
 VXORPD Y7, Y1, Y1
 VPERMQ $0x1b, Y1, Y3
 VMOVUPD Y0, (SI)(R8*1)
 VMOVUPD Y1, (SI)(DX*1)
 VMOVUPD Y2, (R9)
 SUBQ $32, R9
 VMOVUPD Y3, (DI)(R8*1)
 ADDQ $32, R8
 SUBQ $32, DX
 CMPQ R8, DX
 JB loop
 VZEROUPPER
 RET
