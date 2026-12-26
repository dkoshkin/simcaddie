// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// iconColors tell the icons apart.
var iconColors = map[Icon]color.RGBA{
	Good: {0xc9, 0xff, 0x4a, 255}, Idle: {0x8d, 0x93, 0x85, 255}, Problem: {0xff, 0xb4, 0x5c, 255},
}

// iconPNG draws a golf flag on a filled circle, readable at 16 pixels.
func iconPNG(c color.RGBA) []byte {
	const n = 32
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			inside := dx*dx+dy*dy <= 15*15
			pole := x >= 11 && x <= 13 && y >= 6 && y <= 25
			// The pennant narrows from the pole to a point on the right.
			pennant := x > 13 && y >= 6 && y <= 16 && x-13 <= 12-2*max(y-11, 11-y)
			flag := pole || pennant
			if inside && !flag {
				img.SetRGBA(x, y, c)
			} else if inside {
				img.SetRGBA(x, y, color.RGBA{0x0b, 0x0d, 0x0a, 255})
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		panic(err) // encoding to memory cannot fail
	}
	return out.Bytes()
}
