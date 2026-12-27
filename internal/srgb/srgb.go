// Package srgb converts 16-bit sRGB samples to and from linear light.
package srgb

import "math"

var decode, encode [65536]float64

func init() {
	for i := range decode {
		x := float64(i) / 65535
		decode[i] = x / 12.92
		if x > .04045 {
			decode[i] = math.Pow((x+.055)/1.055, 2.4)
		}
		y := 12.92 * x
		if x > .0031308 {
			y = 1.055*math.Pow(x, 1/2.4) - .055
		}
		encode[i] = y * 65535
	}
}

func Linear(v uint16) float64 { return decode[v] }

func Encode(v float64) uint16 {
	if v >= 1 {
		return 65535
	}
	if v <= 0 {
		return 0
	}
	x := v * 65535
	i := int(x)
	return uint16(encode[i] + (encode[i+1]-encode[i])*(x-float64(i)) + .5)
}
