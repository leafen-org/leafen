package platform

import (
	"mime"
	"path"
	"slices"
	"strings"
	"unicode"

	"leafen.org/leafen/internal/appfiles"
)

// Keeping one of an app's files from its screen (save). The app names what is
// kept, and a name is what a person goes by when they open it later: so it ends
// as the file's kind does, whatever the app calls it, and nothing in it passes
// for another kind. An app that calls each receipt receipt.png is sent a photo
// that is a .jpeg: such a name keeps its front and gets the ending of what the
// file is, by its type and its own name as it came, and the app hears the name
// it was kept under. A file that could run as it is opened — a program, an
// office file with macros, a page or a drawing with scripts — isn't kept from an
// app's screen at all, nor is anything under such a file's ending: who sees it in
// the drive downloads it there, from the app's files, where the drive says what
// it is. What an app made itself, a text or bytes, is held to a shorter list, by
// the page around the screen (platform-web's savedNames.ts).

// runningKinds are the endings of files that run, or run something, as they are
// opened: programs and installers and what starts one, office files with
// macros — those the drive warns of (drive-web's risky.tsx) —, and what a
// browser opens with its scripts.
var runningKinds = strings.Fields(`
	exe msi msix msixbundle appx appxbundle bat cmd com scr pif cpl msc msp mst ps1 psm1 vb vbs vbe js jse mjs ws wsf wsh sct hta jar jnlp lnk url scf reg inf
	apk app command workflow scpt dmg pkg iso img vhd vhdx deb rpm appimage run sh bash zsh desktop chm gadget application
	docm dotm xlsm xltm xlam xll pptm potm ppam ppsm sldm
	html htm xhtml xht shtml mht mhtml webarchive svg svgz xml xsl xslt swf`)

// runningTypes are the types of the same, for a file whose name doesn't say.
var runningTypes = []string{"html", "xhtml", "svg", "javascript", "ecmascript", "macroenabled", "x-msdownload", "x-msdos-program", "x-dosexec", "x-ms-installer",
	"x-msi", "android.package-archive", "java-archive", "x-sh", "x-mimearchive", "multipart/related", "shockwave-flash"}

// documentKinds are endings people know a document or a picture by: one before
// the ending that counts has the file pass for it.
var documentKinds = strings.Fields(`pdf doc docx xls xlsx ppt pptx hwp hwpx rtf odt ods odp txt csv jpg jpeg png gif webp heic mp3 mp4 mov zip`)

// endingOf is what a name ends in, in small letters, "" for one with no ending.
func endingOf(name string) string { return strings.ToLower(strings.TrimPrefix(path.Ext(name), ".")) }

// safeKinds are the types of files that run nothing as they are opened, with
// the endings such a file has, the usual one first: more than one where its type
// says no more than that it is a text, or an archive.
var safeKinds = func() map[string][]string {
	kinds := map[string][]string{}
	for line := range strings.Lines(`
		image/jpeg image/jpg image/pjpeg: jpg jpeg jpe jfif
		image/png: png
		image/gif: gif
		image/webp: webp
		image/heic image/heic-sequence: heic heif
		image/heif image/heif-sequence: heif heic
		image/avif: avif
		image/bmp image/x-ms-bmp: bmp
		image/tiff: tif tiff
		application/pdf: pdf
		application/vnd.openxmlformats-officedocument.wordprocessingml.document: docx
		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet: xlsx
		application/vnd.openxmlformats-officedocument.presentationml.presentation: pptx
		application/msword: doc rtf
		application/vnd.ms-excel: xls csv
		application/vnd.ms-powerpoint: ppt
		application/x-hwp application/haansofthwp application/vnd.hancom.hwp: hwp
		application/hwp+zip application/haansofthwpx application/vnd.hancom.hwpx: hwpx
		application/vnd.oasis.opendocument.text: odt
		application/vnd.oasis.opendocument.spreadsheet: ods
		application/vnd.oasis.opendocument.presentation: odp
		application/rtf text/rtf: rtf
		text/plain: txt csv tsv md json ics log
		text/csv: csv
		text/tab-separated-values: tsv
		text/markdown: md
		application/json: json
		text/calendar: ics
		application/zip application/x-zip-compressed: zip docx xlsx pptx hwpx odt ods odp
		audio/mpeg audio/mp3: mp3
		audio/mp4 audio/x-m4a audio/m4a: m4a
		audio/wav audio/x-wav audio/wave audio/vnd.wave: wav
		audio/ogg: ogg opus
		audio/flac audio/x-flac: flac
		audio/aac: aac
		audio/webm: webm
		video/mp4: mp4 m4v
		video/quicktime: mov
		video/webm: webm
		video/x-msvideo: avi
		video/x-matroska: mkv
		video/3gpp: 3gp`) {
		types, endings, _ := strings.Cut(line, ": ")
		for each := range strings.FieldsSeq(types) {
			kinds[each] = strings.Fields(endings)
		}
	}
	return kinds
}()

// sameEndings are endings that say one kind.
var sameEndings = [][]string{{"jpg", "jpeg", "jpe", "jfif"}, {"tif", "tiff"}, {"heic", "heif"}}

func sameEnding(one, other string) bool {
	return one == other || slices.ContainsFunc(sameEndings, func(each []string) bool { return slices.Contains(each, one) && slices.Contains(each, other) })
}

// safeEnding says an ending is a safe kind's, and reallyEnding that what follows
// a name's last dot is an ending at all: the rest of a date, or of a sentence, is none.
func safeEnding(ending string) bool {
	return slices.ContainsFunc(sameEndings, func(each []string) bool { return slices.Contains(each, ending) }) || slices.Contains(allSafeEndings, ending)
}

var allSafeEndings = func() (all []string) {
	for _, endings := range safeKinds {
		all = append(all, endings...)
	}
	return all
}()

func reallyEnding(ending string) bool {
	letter := false
	for _, each := range ending {
		if each >= 'a' && each <= 'z' {
			letter = true
		} else if each < '0' || each > '9' {
			return false
		}
	}
	return letter && len(ending) <= 10
}

// runs says a file is of a kind that runs, or runs something, as it is opened.
func runs(file appfiles.File) bool {
	kind := strings.ToLower(file.Type)
	return slices.Contains(runningKinds, endingOf(file.Name)) || slices.ContainsFunc(runningTypes, func(each string) bool { return strings.Contains(kind, each) })
}

// trueEnding is how a file's name ends by what it is, and whether that is known:
// its type says so, as it was told when the file came. Its own name's ending
// stands where that is one of the type's, or one no type here has.
func trueEnding(file appfiles.File) (ending string, known bool) {
	own := endingOf(file.Name)
	kind, _, err := mime.ParseMediaType(file.Type)
	endings := safeKinds[kind]
	switch {
	case err != nil || len(endings) == 0:
		return own, false
	case slices.Contains(endings, own) || reallyEnding(own) && !safeEnding(own):
		return own, true
	}
	return endings[0], true
}

// keptAs is the name a file of an app's is kept under from its screen, where
// the app calls it name; or why it isn't kept: save_kind for one that runs, or a
// name that has it pass for something else, and save_name, with the ending the
// name would have to have, where it ends otherwise and what the file is isn't known.
func keptAs(file appfiles.File, name string) (as string, why map[string]any) {
	asked := endingOf(name)
	if runs(file) || slices.Contains(runningKinds, asked) || !shownWhole(name) {
		return "", notKept()
	}
	ending, known := trueEnding(file)
	switch {
	case sameEnding(asked, ending) && (known || asked == endingOf(file.Name)):
	case !known:
		body := refusalBody("save_name", "What this file is isn't known, so it is kept from an app's screen only under a name that ends as its own does.")
		body["ending"] = ending
		return "", body
	default:
		if safeEnding(asked) {
			name = strings.TrimSuffix(name, path.Ext(name))
		}
		// What is before it may end so already: IMG_1.jpeg.png.
		if !sameEnding(endingOf(name), ending) {
			name += "." + ending
		}
	}
	if before := endingOf(stemOf(name)); !sameEnding(before, ending) && slices.Contains(documentKinds, before) {
		return "", notKept()
	}
	return name, nil
}

func notKept() map[string]any {
	return refusalBody("save_kind", "A file that runs as it is opened isn't kept from an app's screen, nor is one under a name that passes for another kind.")
}

// stemOf is a name without its ending, and what else hides before that.
func stemOf(name string) string {
	return strings.TrimRightFunc(strings.TrimSuffix(name, path.Ext(name)), func(letter rune) bool { return unicode.IsSpace(letter) || letter == '_' || letter == '.' })
}

// shownWhole says a name shows all it is: with no ending pushed out of sight,
// none turned round, and nothing at its end that a computer leaves out, which
// makes another ending of what is before it.
func shownWhole(name string) bool {
	return strings.TrimRightFunc(name, func(letter rune) bool { return unicode.IsSpace(letter) || letter == '.' }) == name &&
		!strings.Contains(name, strings.Repeat(" ", 8)) && !strings.ContainsFunc(name, func(letter rune) bool {
		// Joiners are letters' own: names in Persian and Hindi, and a picture of a family, hold them.
		return unicode.IsControl(letter) || unicode.Is(unicode.Bidi_Control, letter) || unicode.Is(unicode.Cf, letter) && letter != '\u200c' && letter != '\u200d'
	})
}
