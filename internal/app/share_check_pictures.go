//go:build !leafen_noapps

package app

import (
	"bytes"
	"errors"
	"image"
	"slices"
)

// hasPictureCode says whether a picture has what looks like a QR code: the three
// squares a camera finds one by. Where such a code leads isn't read, so a picture
// with one isn't taken: looked at, no one sees where it goes. The squares are
// told by their dark and light stripes, 1:1:3:1:1 across and down; a camera reads
// one drawn light on dark as well.
func hasPictureCode(data []byte) (bool, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false, err
	}
	if config.Width*config.Height > 40_000_000 {
		return false, errors.New("it is over 40 million pixels")
	}
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false, err
	}
	bounds := picture.Bounds()
	wide, high := bounds.Dx(), bounds.Dy()
	grey := make([]uint32, wide*high)
	low, top := uint32(0xffff), uint32(0)
	for y := range high {
		for x := range wide {
			r, g, b, a := picture.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			shade := (299*r+587*g+114*b)/1000 + (0xffff - a)
			grey[y*wide+x] = min(shade, 0xffff)
			low, top = min(low, shade), max(top, min(shade, 0xffff))
		}
	}
	if top-low < 0x3000 {
		return false, nil
	}
	middle := low + (top-low)/2
	return hasCodeSquares(wide, high, func(x, y int) bool { return grey[y*wide+x] < middle }) ||
		hasCodeSquares(wide, high, func(x, y int) bool { return grey[y*wide+x] >= middle }), nil
}

// hasCodeSquares says whether three such squares stand in a picture.
func hasCodeSquares(wide, high int, dark func(x, y int) bool) bool {
	centres := [][3]int{} // x, y, how wide the square is
	for y := range high {
		stripes, begins := stripesOf(wide, func(x int) bool { return dark(x, y) })
		for at := 0; at+5 <= len(stripes); at++ {
			if !dark(begins[at], y) || !squareStripes(stripes[at:at+5]) {
				continue
			}
			x := begins[at+2] + stripes[at+2]/2
			// Down through its middle it is the same.
			downs, tops := stripesOf(high, func(y int) bool { return dark(x, y) })
			for each := 0; each+5 <= len(downs); each++ {
				if y < tops[each+2] || y >= tops[each+2]+downs[each+2] || !dark(x, tops[each]) || !squareStripes(downs[each:each+5]) {
					continue
				}
				centre := [3]int{x, tops[each+2] + downs[each+2]/2, begins[at+4] + stripes[at+4] - begins[at]}
				if !slices.ContainsFunc(centres, func(one [3]int) bool {
					return max(one[0]-centre[0], centre[0]-one[0]) < centre[2] && max(one[1]-centre[1], centre[1]-one[1]) < centre[2]
				}) {
					centres = append(centres, centre)
				}
			}
		}
		if len(centres) >= 3 {
			return true
		}
	}
	return false
}

// stripesOf are how long each run of dark or light is along a line, and where each begins.
func stripesOf(length int, dark func(int) bool) (stripes, begins []int) {
	for at := range length {
		if at == 0 || dark(at) != dark(at-1) {
			stripes, begins = append(stripes, 0), append(begins, at)
		}
		stripes[len(stripes)-1]++
	}
	return stripes, begins
}

func squareStripes(stripes []int) bool {
	all := 0
	for _, stripe := range stripes {
		all += stripe
	}
	if all < 7 {
		return false
	}
	for at, share := range [5]int{1, 1, 3, 1, 1} {
		// Each within half a stripe of its share.
		if off := stripes[at]*14 - share*all*2; off > all || off < -all {
			return false
		}
	}
	return true
}
