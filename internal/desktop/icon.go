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

// iconPNG draws a filled circle with a flag-like notch, readable at 16 pixels.
func iconPNG(c color.RGBA) []byte {
	const n = 32
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			inside := dx*dx+dy*dy <= 15*15
			club := (x >= 14 && x <= 17 && y >= 6 && y <= 23) || (x >= 14 && x <= 23 && y >= 20 && y <= 24)
			if inside && !club {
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
