package bringin

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"html"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A file is told by its name and by what is in it, and is risky if either
// says so: a name can be changed, and so can what a person takes a name for.
// What can't be looked into is risky, and what can't be read is an error:
// neither is ever "not risky". Nothing here says a file is safe — it only
// leaves out what is known to run.

// The endings of a file that runs, or that has a program run, as it is
// opened; of an office document that holds macros; and of an archive.
var (
	programEndings = endings(`exe msi msix msp mst appx msixbundle appxbundle appinstaller application appref-ms bat cmd com scr pif cpl
		ps1 psm1 psd1 ps1xml psc1 vb vbs vbe js jse mjs cjs ws wsf wsc wsh sct hta lnk reg dll ocx sys drv jar jnlp apk xapk aab ipa
		app dmg pkg mpkg command tool workflow action terminal scptd sh bash zsh csh ksh fish scpt applescript desktop appimage deb rpm run
		url website webloc fileloc inetloc iso img vhd vhdx chm hlp inf gadget msc ade adp mde accde library-ms search-ms settingcontent-ms
		xpi crx prefpane kext diagcab py pyw pyz pyc iqy slk
		job one rdp vsix mobileconfig msu scf shb shs xbap vsto oxt pl rb ahk`)
	macroEndings  = endings(`docm dotm xlsm xltm xlam xlsb xll xla xlm pptm potm ppsm ppam sldm vsdm vssm vstm wll wiz ppa mda mdb accda accdb`)
	packedEndings = endings(`zip zipx 7z rar r00 tar gz gzip tgz bz2 tbz tbz2 xz txz lz lzma zst tzst cab ace arj lzh lha z taz uue egg alz`)
	// folderEndings are of folders a Mac opens as a program.
	folderEndings = endings(`app pkg mpkg workflow action scptd prefpane kext`)
)

func endings(listed string) map[string]bool {
	set := map[string]bool{}
	for _, one := range strings.Fields(listed) {
		set[one] = true
	}
	return set
}

// ShownName is a file's name without what hides its ending: letters that turn
// the line's way or aren't seen, and dots and spaces at its end. It has no
// slash.
func ShownName(name string) string {
	letters := []rune(name)
	shown := make([]rune, 0, len(letters))
	for index, letter := range letters {
		if letter == '\u200d' || letter == '\u200c' || unicode.Is(unicode.Variation_Selector, letter) {
			// These join the letters of some languages, and of an emoji. Beside an
			// ending's own letters they only hide it.
			if len(shown) > 0 && shown[len(shown)-1] > unicode.MaxASCII && (index+1 == len(letters) || letters[index+1] > unicode.MaxASCII || letters[index+1] == '.') {
				shown = append(shown, letter)
			}
			continue
		}
		if Unseen(letter) {
			continue
		}
		shown = append(shown, letter)
	}
	trimmed := strings.TrimRightFunc(string(shown), func(letter rune) bool {
		return letter == '.' || unicode.IsSpace(letter) || Unseen(letter)
	})
	if trimmed = strings.TrimLeftFunc(trimmed, unicode.IsSpace); trimmed == "" {
		return "_"
	}
	// A name is one name, wherever it is written: no way to another folder.
	return strings.NewReplacer("/", "_", `\`, "_").Replace(trimmed)
}

// endingOf is the ending of the last name of a path, small.
func endingOf(name string) string {
	name = ShownName(name[strings.LastIndexAny(name, `/\`)+1:])
	at := strings.LastIndexByte(name, '.')
	if at < 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(name[at+1:]))
}

// Risky says why a file could run on someone's computer, "" for one that
// couldn't as far as it can be told. name is as it was written; bytes are its
// own, read where they are needed: its head, its end, a ZIP's list.
func Risky(name string, bytes io.ReaderAt, size int64) (RiskyKind, error) {
	return (&look{entries: entriesMost, unpacked: unpackedMost}).file(name, bytes, size, 0, 0)
}

const (
	// headMost is how much of a file's beginning is read: a disk image says what it is at 32 KB.
	headMost = 34 << 10
	// entriesMost and unpackedMost bound what is looked into inside one file.
	entriesMost  = 50_000
	unpackedMost = 256 << 20
	// nestMost is how deep it goes: a document in an archive has a sheet in it.
	// Of archives in archives it goes into one more alone.
	nestMost, archivesMost = 5, 2
)

// look is one file looked at, and what is left to look at of what is in it.
type look struct {
	entries  int
	unpacked int64
}

// reading keeps the error of a read that failed, which is no word on the file.
type reading struct {
	io.ReaderAt
	failed error
}

func (from *reading) ReadAt(into []byte, at int64) (int, error) {
	n, err := from.ReaderAt.ReadAt(into, at)
	if err != nil && !errors.Is(err, io.EOF) {
		from.failed = err
	}
	return n, err
}

// file looks at a file, or at one unpacked whole from an archive. nest is how
// many files it is in, and archives how many of those are archives.
func (doing *look) file(name string, from io.ReaderAt, size int64, nest, archives int) (RiskyKind, error) {
	ending := endingOf(name)
	if programEndings[ending] {
		return RiskyProgram, nil
	}
	source := &reading{ReaderAt: from}
	head := make([]byte, min(size, headMost))
	if n, err := source.ReadAt(head, 0); n < len(head) {
		return "", cannotRead(err)
	}
	tail := make([]byte, min(size, 512))
	if n, err := source.ReadAt(tail, size-int64(len(tail))); n < len(tail) {
		return "", cannotRead(err)
	}
	why := doing.inside(ending, source, size, head, tail, nest, archives)
	if source.failed != nil {
		return "", source.failed
	}
	return why, nil
}

func cannotRead(err error) error {
	if err == nil || errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (doing *look) inside(ending string, source io.ReaderAt, size int64, head, tail []byte, nest, archives int) RiskyKind {
	if runs(head, tail) {
		return RiskyProgram
	}
	why := RiskyKind("")
	switch {
	case bytes.HasPrefix(head, []byte(oleMagic)):
		why = oleRisky(source, size)
	case bytes.HasPrefix(head, []byte("PK\x03\x04")), bytes.HasPrefix(head, []byte("PK\x05\x06")), ending == "zip":
		why = doing.zip(source, size, nest, archives)
	case packedEndings[ending], packed(head), zipBehind(source, size):
		return RiskyPacked
	}
	if why == "" && macroEndings[ending] {
		return RiskyMacro
	}
	return why
}

// runs says whether a file's own bytes are a program's, or a disk image's.
func runs(head, tail []byte) bool {
	for _, begins := range []string{
		"\x7fELF", "\xfe\xed\xfa\xce", "\xce\xfa\xed\xfe", "\xfe\xed\xfa\xcf", "\xcf\xfa\xed\xfe",
		"\xca\xfe\xba\xbe", "\xbe\xba\xfe\xca", "\xca\xfe\xba\xbf", "\xbf\xba\xfe\xca",
		"\x4c\x00\x00\x00\x01\x14\x02\x00", // a Windows shortcut
		"xar!", "Cr24", "ITSF", "!<arch>\n", "\xed\xab\xee\xdb", "conectix", "vhdxfile",
	} {
		if bytes.HasPrefix(head, []byte(begins)) {
			return true
		}
	}
	if bytes.HasPrefix(head, []byte("MZ")) && windowsProgram(head) {
		return true
	}
	// A script says by what it runs: "#!" and the way there. A text may begin so too.
	if by, is := bytes.CutPrefix(head, []byte("#!")); is && bytes.HasPrefix(bytes.TrimLeft(by, " \t"), []byte("/")) {
		return true
	}
	return bytes.HasPrefix(tail, []byte("koly")) || bytes.HasPrefix(tail, []byte("conectix")) ||
		len(head) > 32774 && string(head[32769:32774]) == "CD001"
}

// windowsProgram says whether what begins with MZ, as a text may too, goes on
// as a program: with the header it names, or as only a program is, with bytes
// no text has.
func windowsProgram(head []byte) bool {
	if len(head) >= 64 {
		if at := int64(binary.LittleEndian.Uint32(head[60:])); at+4 <= int64(len(head)) {
			if named := head[at : at+4]; string(named) == "PE\x00\x00" || slices.Contains([]string{"NE", "LE", "LX"}, string(named[:2])) {
				return true
			}
		}
	}
	return bytes.IndexByte(head[:min(len(head), 64)], 0) >= 0 || !utf8.Valid(head[:min(len(head), 28)]) && !textLike(head)
}

// textLike says whether bytes are a text in some encoding: no control letter but a line's own.
func textLike(head []byte) bool {
	return bytes.IndexFunc(head[:min(len(head), 512)], func(letter rune) bool {
		return letter < ' ' && letter != '\n' && letter != '\r' && letter != '\t'
	}) < 0
}

// packed says whether a file is an archive nothing here looks into.
func packed(head []byte) bool {
	for _, begins := range []string{"7z\xbc\xaf\x27\x1c", "Rar!\x1a\x07", "\x1f\x8b", "\x1f\x9d", "\x1f\xa0", "BZh", "\xfd7zXZ\x00", "\x28\xb5\x2f\xfd",
		"MSCF", "LZIP", "EGGA", "ALZ\x01", "PK00PK\x03\x04", "PK\x07\x08"} {
		if bytes.HasPrefix(head, []byte(begins)) && (begins != "BZh" || len(head) > 4 && bytes.HasPrefix(head[4:], []byte("1AY&SY"))) {
			return true
		}
	}
	return len(head) > 14 && string(head[7:14]) == "**ACE**" || len(head) > 7 && string(head[2:4]) == "-l" && head[6] == '-' ||
		len(head) > 262 && string(head[257:262]) == "ustar"
}

// zip looks through a ZIP: an archive, or a document that is one. What isn't
// laid out as its list says can't be looked into.
func (doing *look) zip(source io.ReaderAt, size int64, nest, archives int) RiskyKind {
	listed, err := zip.NewReader(source, size)
	if err != nil || nest >= nestMost || len(listed.File) > doing.entries || !laidOut(source, listed.File) {
		return RiskyPacked
	}
	doing.entries -= len(listed.File)
	names := make(map[string]*zip.File, len(listed.File))
	for _, file := range listed.File {
		names[strings.ToLower(strings.ReplaceAll(file.Name, `\`, "/"))] = file
	}
	for name := range names {
		if programLists[name] || strings.HasPrefix(name, "payload/") && strings.HasSuffix(name, ".app/info.plist") {
			return RiskyProgram
		}
	}
	types, office := names["[content_types].xml"]
	_, open := names["mimetype"]
	_, manifest := names["meta-inf/manifest.xml"]
	open = open || manifest
	if office || open {
		for name := range names {
			if strings.HasSuffix(name, "vbaproject.bin") || strings.Contains(name, "xl/macrosheets/") ||
				(strings.HasPrefix(name, "basic/") || strings.HasPrefix(name, "scripts/")) && open && !emptyLibraries[name] && !strings.HasSuffix(name, "/") {
				return RiskyMacro
			}
		}
		for name, file := range names {
			// What each part is, and what leads to its macros, or to a template it
			// brings from outside with whatever is in that.
			if !office || file != types && !strings.HasSuffix(name, ".rels") {
				continue
			}
			said, whole := doing.words(file)
			if !whole || strings.Contains(said, "macroenabled") || strings.Contains(said, "vbaproject") ||
				strings.Contains(said, "/attachedtemplate") && externalTarget.MatchString(said) {
				return RiskyMacro
			}
		}
	} else if archives++; archives > archivesMost {
		return RiskyPacked
	}
	for _, file := range listed.File {
		if doing.entry(file, nest, archives) {
			return RiskyPacked
		}
	}
	return ""
}

// programLists are the lists a program that is a ZIP has of itself.
var programLists = map[string]bool{"androidmanifest.xml": true, "meta-inf/manifest.mf": true, "appxmanifest.xml": true, "appxblockmap.xml": true,
	"appxmetadata/appxbundlemanifest.xml": true}

// emptyLibraries are the lists an OpenDocument file with no macro may have.
var emptyLibraries = map[string]bool{"basic/script-lc.xml": true, "basic/dialog-lc.xml": true,
	"basic/standard/script-lb.xml": true, "basic/standard/dialog-lb.xml": true}

// laidOut says whether a ZIP's files stand one after another from its first
// byte, each headed by the name its list has: so a program that reads it from
// the start finds in it what one that reads the list does.
func laidOut(source io.ReaderAt, files []*zip.File) bool {
	type placed struct {
		file *zip.File
		at   int64
	}
	placement := make([]placed, 0, len(files))
	for _, file := range files {
		at, err := file.DataOffset()
		if err != nil || file.Flags&1 != 0 {
			return false
		}
		placement = append(placement, placed{file, at})
	}
	slices.SortStableFunc(placement, func(one, other placed) int { return cmp.Compare(one.at, other.at) })
	end, described := int64(0), false
	for _, one := range placement {
		// After a file made without knowing its size comes a note of it, of one of four lengths.
		after := []int64{0}
		if described {
			after = []int64{12, 16, 20, 24}
		}
		if !slices.ContainsFunc(after, func(note int64) bool { return headedAt(source, end+note, one.at, one.file.Name) }) {
			return false
		}
		end, described = one.at+int64(one.file.CompressedSize64), one.file.Flags&8 != 0
	}
	return true
}

// headedAt says whether the header at a place is of a file of a name, whose bytes begin at dataAt.
func headedAt(source io.ReaderAt, at, dataAt int64, name string) bool {
	header := make([]byte, 30)
	if n, _ := source.ReadAt(header, at); n < len(header) || string(header[:4]) != "PK\x03\x04" || header[6]&1 != 0 {
		return false
	}
	named := int64(binary.LittleEndian.Uint16(header[26:]))
	if at+30+named+int64(binary.LittleEndian.Uint16(header[28:])) != dataAt || named != int64(len(name)) {
		return false
	}
	written := make([]byte, named)
	n, _ := source.ReadAt(written, at+30)
	return int64(n) == named && string(written) == name
}

// externalTarget is a part of an office document that is kept elsewhere.
var externalTarget = regexp.MustCompile(`targetmode\s*=\s*["']external`)

// words are what one of an office document's own lists says, small, whichever
// way its letters are written, and whether that is all of it.
func (doing *look) words(file *zip.File) (string, bool) {
	listed, whole := doing.unpack(file, 4<<20)
	return strings.ToLower(html.UnescapeString(string(bytes.ReplaceAll(listed, []byte{0}, nil)))), whole
}

// zipBehind says whether an archive stands behind what a file begins as, a
// picture say: a program for archives opens it by its end.
func zipBehind(source io.ReaderAt, size int64) bool {
	end := make([]byte, min(size, 22+1<<16))
	if n, _ := source.ReadAt(end, size-int64(len(end))); n < len(end) || !bytes.Contains(end, []byte("PK\x05\x06")) {
		return false
	}
	behind, err := zip.NewReader(source, size)
	return err == nil && len(behind.File) > 0
}

// entry says whether one file of a ZIP is risky, or can't be looked at.
func (doing *look) entry(file *zip.File, nest, archives int) bool {
	for _, folder := range strings.FieldsFunc(file.Name, func(letter rune) bool { return letter == '/' || letter == '\\' }) {
		if folderEndings[endingOf(folder)] {
			return true
		}
	}
	if strings.HasSuffix(file.Name, "/") {
		return false
	}
	ending := endingOf(file.Name)
	if programEndings[ending] || macroEndings[ending] {
		return true
	}
	head, whole := doing.unpack(file, headMost)
	if !whole && int64(len(head)) < min(int64(file.UncompressedSize64), headMost) {
		return true
	}
	if !bytes.HasPrefix(head, []byte(oleMagic)) && !bytes.HasPrefix(head, []byte("PK")) && !packedEndings[ending] {
		return runs(head, nil) || packed(head)
	}
	if !whole {
		if head, whole = doing.unpack(file, doing.unpacked); !whole {
			return true
		}
	}
	why, err := doing.file(file.Name, bytes.NewReader(head), int64(len(head)), nest+1, archives)
	return err != nil || why != ""
}

// unpack reads the first of a file in a ZIP, and says whether that was all of it.
func (doing *look) unpack(file *zip.File, most int64) ([]byte, bool) {
	most = min(most, doing.unpacked)
	from, err := file.Open()
	if err != nil {
		return nil, false
	}
	defer from.Close()
	read, err := io.ReadAll(io.LimitReader(from, most+1))
	doing.unpacked -= int64(len(read))
	if int64(len(read)) > most {
		return read[:most], false
	}
	return read, err == nil
}
