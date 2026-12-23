//go:build !purego

#include "textflag.h"

// Reverse pairs below the boundary with EXT, then rotate in double precision.
TEXT ·rotateNEON(SB), NOSPLIT, $0-24
 MOVD x+0(FP),R0
 MOVD n+8(FP),R1
 MOVD m+16(FP),R2
 VLD1.P 64(R2),[V8.D2,V9.D2,V10.D2,V11.D2]
 VLD1 (R2),[V12.D2,V13.D2,V14.D2,V15.D2]
 ADD $80,R0
boundary:
 ADD $64,R0,R3
 VLD1 (R0),[V0.D2,V1.D2,V2.D2,V3.D2]
 VLD1 (R3),[V4.D2,V5.D2,V6.D2,V7.D2]
 VEXT $8,V3.B16,V3.B16,V3.B16
 VEXT $8,V2.B16,V2.B16,V2.B16
 VEXT $8,V1.B16,V1.B16,V1.B16
 VEXT $8,V0.B16,V0.B16,V0.B16
 // FMUL left/right by cosine, FMLS/FMLA opposite input times sine.
 WORD $0x6e68dc73
 WORD $0x6e69dc52
 WORD $0x6e6adc31
 WORD $0x6e6bdc10
 WORD $0x6e68dc94
 WORD $0x6e69dcb5
 WORD $0x6e6adcd6
 WORD $0x6e6bdcf7
 WORD $0x4eeccc93
 WORD $0x4eedccb2
 WORD $0x4eeeccd1
 WORD $0x4eefccf0
 WORD $0x4e6ccc74
 WORD $0x4e6dcc55
 WORD $0x4e6ecc36
 WORD $0x4e6fcc17
 VEXT $8,V19.B16,V19.B16,V19.B16
 VEXT $8,V18.B16,V18.B16,V18.B16
 VEXT $8,V17.B16,V17.B16,V17.B16
 VEXT $8,V16.B16,V16.B16,V16.B16
 VST1 [V16.D2,V17.D2,V18.D2,V19.D2],(R0)
 VST1 [V20.D2,V21.D2,V22.D2,V23.D2],(R3)
 ADD $144,R0
 SUBS $1,R1
 BNE boundary
 RET
