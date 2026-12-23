//go:build !purego

#include "textflag.h"

DATA ·bounds+0(SB)/8,$(-32768.0)
DATA ·bounds+8(SB)/8,$32767.0
DATA ·bounds+16(SB)/8,$0.5
DATA ·bounds+24(SB)/8,$0x8000000000000000
DATA ·bounds+32(SB)/8,$1.0
GLOBL ·bounds(SB),RODATA|NOPTR,$40

// Avoid adding a half before truncation: the predecessor of 0.5 would
// round up. Compare the magnitude of the fractional part instead.
#define AWAY(V) \
 VROUNDPD $3,V,Y2; \
 VSUBPD Y2,V,Y3; \
 VANDNPD Y3,Y12,Y3; \
 VCMPPD $2,Y3,Y11,Y3; \
 VANDPD Y12,V,V; \
 VORPD Y13,V,V; \
 VANDPD Y3,V,V; \
 VADDPD Y2,V,V

TEXT ·interleave(SB),NOSPLIT,$0-41
 MOVQ dst+0(FP),DI
 MOVQ left+8(FP),SI
 MOVQ right+16(FP),DX
 MOVQ n+24(FP),CX
 VBROADCASTSD gain+32(FP),Y8
 VBROADCASTSD ·bounds+0(SB),Y9
 VBROADCASTSD ·bounds+8(SB),Y10
 VBROADCASTSD ·bounds+16(SB),Y11
 VBROADCASTSD ·bounds+24(SB),Y12
 VBROADCASTSD ·bounds+32(SB),Y13
loop:
 VMULPD (SI),Y8,Y0
 VMULPD (DX),Y8,Y1
 VMAXPD Y9,Y0,Y0
 VMAXPD Y9,Y1,Y1
 VMINPD Y10,Y0,Y0
 VMINPD Y10,Y1,Y1
 CMPB even+40(FP),$0
 JNE nearest
 AWAY(Y0)
 AWAY(Y1)
 JMP pack
nearest:
 VROUNDPD $0,Y0,Y0
 VROUNDPD $0,Y1,Y1
pack:
 VCVTTPD2DQY Y0,X0
 VCVTTPD2DQY Y1,X1
 VPACKSSDW X1,X0,X0
 VPSRLDQ $8,X0,X1
 VPUNPCKLWD X1,X0,X0
 VMOVDQU X0,(DI)
 ADDQ $32,SI
 ADDQ $32,DX
 ADDQ $16,DI
 SUBQ $4,CX
 JNZ loop
 VZEROUPPER
 RET
