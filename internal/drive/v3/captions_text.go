package v3

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// The text of a caption track (captions.go): SubRip, as most tracks people
// have are, or WebVTT, which a browser's player reads; a SubRip track is
// kept as it was given and read as WebVTT for the player.

var (
	vttTiming = regexp.MustCompile(`(?m)^[ \t]*(\d+:)?\d{2}:\d{2}\.\d{3}[ \t]+-->[ \t]+(\d+:)?\d{2}:\d{2}\.\d{3}`)
	srtTiming = regexp.MustCompile(`(?m)^[ \t]*\d{1,2}:\d{2}:\d{2}[,.]\d{1,3}[ \t]*-->[ \t]*\d{1,2}:\d{2}:\d{2}[,.]\d{1,3}`)
	srtStamp  = regexp.MustCompile(`(\d{1,2}):(\d{2}):(\d{2})[,.](\d{1,3})`)
	blankRuns = regexp.MustCompile(`\n[ \t]*\n\s*`)
)

// captionFormat says what a track's text is, "vtt" or "srt", with its lines
// ended as one; or "" for a text that is neither, or has no timed line.
func captionFormat(text string) (string, string) {
	if !utf8.ValidString(text) {
		return "", ""
	}
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	head := strings.TrimLeft(text, " \t\n")
	if head == "WEBVTT" || strings.HasPrefix(head, "WEBVTT ") || strings.HasPrefix(head, "WEBVTT\t") || strings.HasPrefix(head, "WEBVTT\n") {
		if vttTiming.MatchString(text) {
			return "vtt", text
		}
		return "", ""
	}
	if srtTiming.MatchString(text) {
		return "srt", text
	}
	return "", ""
}

// webVTT reads a track's text as WebVTT: a SubRip track's cues, each its
// times and its lines, under the WebVTT head.
func webVTT(text string) string {
	format, cleaned := captionFormat(text)
	if format != "srt" {
		return cleaned
	}
	var cues []string
	for _, block := range blankRuns.Split(strings.TrimSpace(cleaned), -1) {
		lines := strings.Split(block, "\n")
		at := -1
		for i, line := range lines {
			if strings.Contains(line, "-->") {
				at = i
				break
			}
		}
		if at < 0 {
			continue
		}
		stamps := srtStamp.FindAllStringSubmatch(lines[at], 2)
		if len(stamps) < 2 {
			continue
		}
		cue := []string{vttStamp(stamps[0]) + " --> " + vttStamp(stamps[1])}
		for _, line := range lines[at+1:] {
			if line = strings.TrimRight(line, " \t"); line != "" {
				cue = append(cue, strings.ReplaceAll(line, "-->", "--&gt;"))
			}
		}
		cues = append(cues, strings.Join(cue, "\n"))
	}
	return "WEBVTT\n\n" + strings.Join(cues, "\n\n") + "\n"
}

// vttStamp writes a SubRip time as WebVTT's: hours of two digits, a dot before the milliseconds.
func vttStamp(parts []string) string {
	hours, millis := parts[1], (parts[4] + "00")[:3]
	if len(hours) == 1 {
		hours = "0" + hours
	}
	return hours + ":" + parts[2] + ":" + parts[3] + "." + millis
}
