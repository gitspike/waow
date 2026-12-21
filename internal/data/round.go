package data

import "math"

// RoundInt rounds like Python's round(x): half to even.
func RoundInt(x float64) int { return int(math.RoundToEven(x)) }

// Round1 rounds like Python's round(x, 1). Python rounds the exact decimal value, so a few
// edge cases can differ in the last digit; this does not change any finding.
func Round1(x float64) float64 { return math.RoundToEven(x*10) / 10 }
