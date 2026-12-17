package mediafacts

import (
	"encoding/binary"
	"math"
	"strings"
)

// EXIF, the tags a camera writes: a TIFF's folders of entries, each a tag, a
// type, a count and a value or where it is.

type tiff struct {
	text  []byte
	order binary.ByteOrder
}

type entry struct {
	kind  uint16
	count int
	value []byte
}

// sizes are the bytes a value of each type takes.
var sizes = map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8}

// folder reads the entries at an offset.
func (file tiff) folder(at int) map[uint16]entry {
	entries := map[uint16]entry{}
	if at < 8 || at+2 > len(file.text) {
		return entries
	}
	count := int(file.order.Uint16(file.text[at:]))
	for index := range count {
		start := at + 2 + index*12
		if start+12 > len(file.text) {
			break
		}
		raw := file.text[start : start+12]
		one := entry{kind: file.order.Uint16(raw[2:]), count: int(file.order.Uint32(raw[4:]))}
		size := sizes[one.kind]
		if size == 0 || one.count < 0 || one.count > 1<<16 {
			continue
		}
		length := size * one.count
		if length <= 4 {
			one.value = raw[8 : 8+length]
		} else {
			from := int(file.order.Uint32(raw[8:]))
			if from < 0 || from > len(file.text) || length > len(file.text)-from {
				continue
			}
			one.value = file.text[from : from+length]
		}
		entries[file.order.Uint16(raw)] = one
	}
	return entries
}

// number is an entry's value at an index; false where it has none.
func (file tiff) number(one entry, index int) (float64, bool) {
	if index >= one.count || len(one.value) < (index+1)*sizes[one.kind] {
		return 0, false
	}
	at := one.value[index*sizes[one.kind]:]
	switch one.kind {
	case 1, 7:
		return float64(at[0]), true
	case 3:
		return float64(file.order.Uint16(at)), true
	case 4:
		return float64(file.order.Uint32(at)), true
	case 8:
		return float64(int16(file.order.Uint16(at))), true
	case 9:
		return float64(int32(file.order.Uint32(at))), true
	case 5, 10:
		over, under := float64(file.order.Uint32(at)), float64(file.order.Uint32(at[4:]))
		if one.kind == 10 {
			over, under = float64(int32(file.order.Uint32(at))), float64(int32(file.order.Uint32(at[4:])))
		}
		if under == 0 {
			return 0, false
		}
		return over / under, true
	}
	return 0, false
}

func (one entry) text() string {
	if one.kind != 2 {
		return ""
	}
	text, _, _ := strings.Cut(string(one.value), "\x00")
	return strings.TrimSpace(strings.ToValidUTF8(text, ""))
}

// turns are how many quarter turns clockwise each orientation says the
// picture is to be turned by.
var turns = map[int]int{1: 0, 2: 0, 3: 2, 4: 2, 5: 1, 6: 1, 7: 3, 8: 3}

var metering = map[int]string{1: "Average", 2: "CenterWeightedAverage", 3: "Spot", 4: "MultiSpot", 5: "Pattern", 6: "Partial"}

var sensing = map[int]string{2: "One-chip color area", 3: "Two-chip color area", 4: "Three-chip color area", 5: "Color sequential area", 7: "Trilinear", 8: "Color sequential linear"}

// exif adds to a picture's facts what its EXIF says, in the words and units
// of Google's imageMediaMetadata.
func exif(text []byte, facts map[string]any) map[string]any {
	if facts == nil {
		facts = map[string]any{}
	}
	if len(text) < 8 {
		return facts
	}
	file := tiff{text: text}
	switch string(text[:2]) {
	case "II":
		file.order = binary.LittleEndian
	case "MM":
		file.order = binary.BigEndian
	default:
		return facts
	}
	main := file.folder(int(file.order.Uint32(text[4:])))
	say := func(name string, value string) {
		if value != "" {
			facts[name] = value
		}
	}
	whole := func(from map[uint16]entry, tag uint16) (int, bool) {
		value, ok := file.number(from[tag], 0)
		return int(value), ok
	}
	measure := func(from map[uint16]entry, tag uint16, name string) {
		if value, ok := file.number(from[tag], 0); ok && !math.IsInf(value, 0) && !math.IsNaN(value) {
			facts[name] = math.Round(value*1e6) / 1e6
		}
	}
	say("cameraMake", main[0x010F].text())
	say("cameraModel", main[0x0110].text())
	if turned, ok := whole(main, 0x0112); ok {
		if turn, known := turns[turned]; known {
			facts["rotation"] = turn
		}
	}
	if facts["width"] == nil {
		width, has := whole(main, 0x0100)
		height, too := whole(main, 0x0101)
		if has && too && width > 0 && height > 0 {
			facts["width"], facts["height"] = width, height
		}
	}
	at, has := whole(main, 0x8769)
	if has {
		taken := file.folder(at)
		say("time", taken[0x9003].text())
		measure(taken, 0x829A, "exposureTime")
		measure(taken, 0x829D, "aperture")
		measure(taken, 0x920A, "focalLength")
		measure(taken, 0x9204, "exposureBias")
		measure(taken, 0x9205, "maxApertureValue")
		if far, ok := whole(taken, 0x9206); ok && far > 0 {
			facts["subjectDistance"] = far
		}
		if speed, ok := whole(taken, 0x8827); ok {
			facts["isoSpeed"] = speed
		}
		if flash, ok := whole(taken, 0x9209); ok {
			facts["flashUsed"] = flash&1 == 1
		}
		if mode, ok := whole(taken, 0x9207); ok {
			say("meteringMode", metering[mode])
		}
		if sensor, ok := whole(taken, 0xA217); ok {
			say("sensor", sensing[sensor])
		}
		if mode, ok := whole(taken, 0xA402); ok {
			say("exposureMode", map[int]string{0: "Auto", 1: "Manual", 2: "Auto bracket"}[mode])
		}
		if space, ok := whole(taken, 0xA001); ok {
			say("colorSpace", map[int]string{1: "sRGB", 0xFFFF: "Uncalibrated"}[space])
		}
		if balance, ok := whole(taken, 0xA403); ok {
			say("whiteBalance", map[int]string{0: "Auto", 1: "Manual"}[balance])
		}
		say("lens", taken[0xA434].text())
	}
	if facts["time"] == nil {
		say("time", main[0x0132].text())
	}
	if at, has := whole(main, 0x8825); has {
		if place := file.place(file.folder(at)); place != nil {
			facts["location"] = place
		}
	}
	return facts
}

// place is where a picture was taken.
func (file tiff) place(where map[uint16]entry) map[string]any {
	angle := func(tag, side uint16, less string) (float64, bool) {
		degrees, ok := file.number(where[tag], 0)
		minutes, has := file.number(where[tag], 1)
		seconds, _ := file.number(where[tag], 2)
		if !ok || !has {
			return 0, false
		}
		value := degrees + minutes/60 + seconds/3600
		if strings.EqualFold(where[side].text(), less) {
			value = -value
		}
		return math.Round(value*1e7) / 1e7, value >= -180 && value <= 180
	}
	latitude, ok := angle(2, 1, "S")
	longitude, has := angle(4, 3, "W")
	if !ok || !has || latitude < -90 || latitude > 90 || latitude == 0 && longitude == 0 {
		return nil
	}
	place := map[string]any{"latitude": latitude, "longitude": longitude, "altitude": 0.0}
	if height, ok := file.number(where[6], 0); ok {
		if below, ok := file.number(where[5], 0); ok && below == 1 {
			height = -height
		}
		place["altitude"] = math.Round(height*1000) / 1000
	}
	return place
}
