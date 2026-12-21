package thumbs

import (
	"bytes"
	"encoding/binary"
	"image"
)

// segments walks a JPEG's segments before its pixels, until visit says stop.
func segments(head []byte, visit func(marker byte, body []byte) bool) {
	if len(head) < 2 || head[0] != 0xFF || head[1] != 0xD8 {
		return
	}
	for at := 2; at+4 <= len(head) && head[at] == 0xFF; {
		marker := head[at+1]
		switch {
		case marker == 0xFF:
			at++
			continue
		case marker == 0x01, marker >= 0xD0 && marker <= 0xD8:
			at += 2
			continue
		case marker == 0xDA:
			return
		}
		length := int(head[at+2])<<8 | int(head[at+3])
		if visit(marker, head[min(at+4, len(head)):min(at+2+max(length, 2), len(head))]) {
			return
		}
		at += 2 + max(length, 2)
	}
}

// samples is how many bytes decoding a JPEG holds for each of its pixels,
// by its frame (FrameBytes). One whose frame isn't in its head is taken at
// its worst.
func samples(head []byte) float64 {
	held := 4.0 * 5
	segments(head, func(marker byte, body []byte) bool {
		perPixel, frame := FrameBytes(marker, body)
		if frame {
			held = perPixel
		}
		return frame
	})
	return held
}

// FrameBytes is how many bytes decoding a JPEG holds for each of its pixels,
// by the segment of its frame: one for each of its samples — one for grey,
// 1.5 for most photos, up to four — and, for one whose pixels come in
// passes, four more a sample while they do. frame is false for a segment
// that isn't a frame's; a frame that can't be read is taken at its worst.
func FrameBytes(marker byte, body []byte) (perPixel float64, frame bool) {
	if marker < 0xC0 || marker > 0xCF || marker == 0xC4 || marker == 0xC8 || marker == 0xCC {
		return 0, false
	}
	// Precision, height, width, how many components, then each one's
	// name, sampling across and down, and table.
	if len(body) < 6 || body[5] == 0 || len(body) < 6+3*int(body[5]) {
		return 4.0 * 5, true
	}
	across, down, total := 1, 1, 0.0
	for index := range int(body[5]) {
		sampling := body[6+3*index+1]
		across, down = max(across, int(sampling>>4)), max(down, int(sampling&15))
	}
	for index := range int(body[5]) {
		sampling := body[6+3*index+1]
		total += float64(int(sampling>>4)*int(sampling&15)) / float64(across*down)
	}
	if marker == 0xC2 || marker == 0xC6 || marker == 0xCA || marker == 0xCE {
		total *= 5
	}
	return total, true
}

// orientation is the turn a JPEG's camera wrote in its EXIF, 1 to 8: 1 as it
// stands.
func orientation(head []byte) int {
	turn := 1
	segments(head, func(marker byte, body []byte) bool {
		exif, ok := bytes.CutPrefix(body, []byte("Exif\x00\x00"))
		if marker != 0xE1 || !ok || len(exif) < 8 {
			return false
		}
		var order binary.ByteOrder = binary.LittleEndian
		if exif[0] == 'M' {
			order = binary.BigEndian
		}
		directory := int(order.Uint32(exif[4:8]))
		if directory < 8 || directory+2 > len(exif) {
			return true
		}
		for index := range int(order.Uint16(exif[directory:])) {
			entry := directory + 2 + 12*index
			if entry+12 > len(exif) {
				break
			}
			if order.Uint16(exif[entry:]) == 0x0112 {
				if value := int(order.Uint16(exif[entry+8:])); value >= 1 && value <= 8 {
					turn = value
				}
				break
			}
		}
		return true
	})
	return turn
}

// turned is a small picture as its camera held it (EXIF's orientation).
func turned(small *image.RGBA, turn int) *image.RGBA {
	if turn <= 1 || turn > 8 {
		return small
	}
	width, height := small.Bounds().Dx(), small.Bounds().Dy()
	outWidth, outHeight := width, height
	if turn > 4 {
		outWidth, outHeight = height, width
	}
	out := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
	for y := range outHeight {
		for x := range outWidth {
			var fromX, fromY int
			switch turn {
			case 2:
				fromX, fromY = width-1-x, y
			case 3:
				fromX, fromY = width-1-x, height-1-y
			case 4:
				fromX, fromY = x, height-1-y
			case 5:
				fromX, fromY = y, x
			case 6:
				fromX, fromY = y, height-1-x
			case 7:
				fromX, fromY = width-1-y, height-1-x
			case 8:
				fromX, fromY = width-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], small.Pix[small.PixOffset(fromX, fromY):][:4])
		}
	}
	return out
}
