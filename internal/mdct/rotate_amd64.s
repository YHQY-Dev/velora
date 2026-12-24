//go:build !purego

#include "textflag.h"

// Complex product (even - i*odd) * twist. Keep separate multiply and
// add/subtract operations to preserve the rounding of the scalar path.
TEXT ·rotate(SB),NOSPLIT,$0-40
 MOVQ work+0(FP), AX
 MOVQ twist+8(FP), BX
 MOVQ in+16(FP), CX
 MOVQ order+24(FP), DX
 MOVQ m+32(FP), SI
 SHLQ $4, SI
 LEAQ -32(CX)(SI*1), DI
 VPCMPEQD Y7, Y7, Y7
 VPSLLQ $63, Y7, Y7
loop:
 VMOVDDUP (CX), Y0
 VPERMQ $0x5f, (DI), Y1
 VMOVUPD (BX), Y2
 VXORPD Y7, Y1, Y1
 VPERMILPD $5, Y2, Y3
 VMULPD Y0, Y2, Y2
 VMULPD Y1, Y3, Y3
 MOVQ (DX), R8
 MOVQ 8(DX), R9
 VADDSUBPD Y3, Y2, Y4
 SHLQ $4, R8
 SHLQ $4, R9
 VMOVUPD X4, (AX)(R8*1)
 VEXTRACTF128 $1, Y4, (AX)(R9*1)
 ADDQ $16, DX
 ADDQ $32, CX
 ADDQ $32, BX
 SUBQ $32, DI
 SUBQ $32, SI
 JNZ loop
 VZEROUPPER
 RET
