//go:build !purego

#include "textflag.h"

// LD2/ST2 separate real and imaginary lanes. Use distinct multiply and
// add operations to match scalar rounding on both SIMD backends.
TEXT ·stage(SB),NOSPLIT,$0-32
 MOVD work+0(FP), R0
 MOVD roots+8(FP), R1
 MOVD h+16(FP), R2
 MOVD m+24(FP), R3
 LSL $4, R2
 ADD R3<<4, R0, R3
group:
 ADD R2, R0, R4
 MOVD R1, R5
 ADD R2, R1, R6
pair:
 WORD $0x4c408c00 // LD2 {V0.2D,V1.2D},[R0]
 WORD $0x4c408c82 // LD2 {V2.2D,V3.2D},[R4]
 WORD $0x4c408ca4 // LD2 {V4.2D,V5.2D},[R5]
 WORD $0x6e64dc46 // FMUL V6.2D,V2.2D,V4.2D
 WORD $0x6e65dc67 // FMUL V7.2D,V3.2D,V5.2D
 WORD $0x6e65dc48 // FMUL V8.2D,V2.2D,V5.2D
 WORD $0x6e64dc69 // FMUL V9.2D,V3.2D,V4.2D
 WORD $0x4ee7d4c6 // FSUB V6.2D,V6.2D,V7.2D
 WORD $0x4e69d507 // FADD V7.2D,V8.2D,V9.2D
 WORD $0x4e66d402 // FADD V2.2D,V0.2D,V6.2D
 WORD $0x4e67d423 // FADD V3.2D,V1.2D,V7.2D
 WORD $0x4ee6d400 // FSUB V0.2D,V0.2D,V6.2D
 WORD $0x4ee7d421 // FSUB V1.2D,V1.2D,V7.2D
 WORD $0x4c008c02 // ST2 {V2.2D,V3.2D},[R0]
 WORD $0x4c008c80 // ST2 {V0.2D,V1.2D},[R4]
 ADD $32, R0
 ADD $32, R4
 ADD $32, R5
 CMP R6, R5
 BLO pair
 MOVD R4, R0
 CMP R3, R0
 BLO group
 RET
