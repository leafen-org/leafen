package bringin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"

	"leafen.org/leafen/internal/meant"
)

// madeFile is a share file of these parts' bytes, one kind each.
func madeFile(t *testing.T, about About, parts ...string) ([]byte, About) {
	t.Helper()
	about.Share, about.Leafen, about.NeedsLeafen = "sh_one", "1.0.2", "1.0.2"
	about.Title = "Coffee club"
	about.Parts = nil
	for range parts {
		about.Parts = append(about.Parts, Part{Kind: KindPage, Version: 1, NeedsLeafen: "1.0.2", Title: "A page", Needs: []Need{
			{Service: "messenger"}, {App: &AppRef{ID: "org.example.board", Name: "Board"}}, {Plugin: &AppRef{ID: "org.example.timer", Name: "Timer"}}}})
	}
	var written bytes.Buffer
	about, err := Write(context.Background(), &written, about, somePrivate(), func(n int) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(parts[n-1])), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return written.Bytes(), about
}

func opened(file []byte) (*File, error) {
	return OpenFile(bytes.NewReader(file), int64(len(file)))
}

func refusal(t *testing.T, err error) *Refusal {
	t.Helper()
	refused := &Refusal{}
	if !errors.As(err, &refused) {
		t.Fatalf("refused with no reason a person is told: %v", err)
	}
	return refused
}

func TestAFileReadsAsItWasWritten(t *testing.T) {
	parts := []string{strings.Repeat("a page's bytes\n", 90_000), "", "\x00\xff short"}
	file, wrote := madeFile(t, About{Roles: []Role{{ID: "r1", Name: "총무"}}}, parts...)
	if wrote.Bytes != int64(len(file)) {
		t.Fatalf("the file says %d bytes and has %d", wrote.Bytes, len(file))
	}
	read, err := opened(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := read.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	said, _ := json.Marshal(wrote)
	if again, _ := json.Marshal(read.About); !bytes.Equal(said, again) {
		t.Fatalf("read %s, wrote %s", again, said)
	}
	for index, part := range parts {
		if held, _ := io.ReadAll(read.Part(index + 1)); string(held) != part {
			t.Fatalf("part %d isn't what was written", index+1)
		}
	}
	if read.Part(0) != nil || read.Part(4) != nil {
		t.Fatal("a part the file doesn't have was given")
	}
	// The same content makes the same file, and any program for ZIPs opens it.
	if again, _ := madeFile(t, About{Roles: []Role{{ID: "r1", Name: "총무"}}}, parts...); !bytes.Equal(file, again) {
		t.Fatal("made again, the file is another")
	}
	plain, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil || len(plain.File) != 4 || plain.File[0].Name != AboutEntry || plain.File[1].Name != "leafen/parts/1" {
		t.Fatalf("as a ZIP it reads as %v, %v", plain, err)
	}
	for _, one := range plain.File {
		from, err := one.Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, from); err != nil {
			t.Fatalf("%s: %v", one.Name, err)
		}
	}
}

func TestAnAboutIsReadBeforeTheRest(t *testing.T) {
	file, wrote := madeFile(t, About{}, "part")
	size, err := AboutSize(file[:HeadBytes])
	if err != nil {
		t.Fatal(err)
	}
	about, err := ParseAbout(file[HeadBytes : HeadBytes+size])
	if err != nil || about.Bytes != wrote.Bytes || about.Title != "Coffee club" {
		t.Fatalf("read %+v, %v", about, err)
	}
	for what, head := range map[string][]byte{"a page of HTML": []byte("<!doctype html><html lang=en><head><title>Preview</title>"), "another ZIP": otherZIP(t), "nothing": nil} {
		if _, err := AboutSize(head); refusal(t, err).Code != CodeNotShare {
			t.Errorf("%s was refused as %v", what, err)
		}
	}
}

func otherZIP(t *testing.T) []byte {
	t.Helper()
	var written bytes.Buffer
	other := zip.NewWriter(&written)
	entry, err := other.Create("a-name-of-another-file.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = entry.Write([]byte("hello"))
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	return written.Bytes()
}

func TestADamagedFileIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	whole, about := madeFile(t, About{}, "the first part", "the second part")
	place := bytes.Index(whole, []byte("the second part"))
	list := bytes.Index(whole, []byte("PK\x01\x02"))
	changed := func(at int, to byte) []byte {
		file := bytes.Clone(whole)
		file[at] = to
		return file
	}
	repacked := func(method uint16) []byte {
		from, _ := zip.NewReader(bytes.NewReader(whole), int64(len(whole)))
		var written bytes.Buffer
		to := zip.NewWriter(&written)
		for _, one := range from.File {
			entry, _ := to.CreateHeader(&zip.FileHeader{Name: one.Name, Method: method})
			bytes, _ := one.Open()
			_, _ = io.Copy(entry, bytes)
		}
		_ = to.Close()
		return written.Bytes()
	}
	for what, file := range map[string][]byte{
		"cut in its list": whole[:len(whole)-3], "cut in a part": whole[:place+3], "cut in About": whole[:HeadBytes+20],
		"longer than it says": append(bytes.Clone(whole), 0), "its list changed": changed(list+12, 1), "another part's name": changed(place-1, '9'),
		"its first header changed": changed(14, whole[14]+1), "packed smaller": repacked(zip.Deflate), "packed again by another program": repacked(zip.Store),
	} {
		if _, err := opened(file); refusal(t, err).Code != CodeDamaged {
			t.Errorf("%s: %v", what, err)
		}
	}
	// A part's own bytes are read by Verify, which says which part.
	file, err := opened(changed(place, 'T'))
	if err != nil {
		t.Fatal(err)
	}
	refused := refusal(t, file.Verify(context.Background()))
	if refused.Code != CodeDamaged || !strings.Contains(refused.Why.In("en"), "A page") || !strings.Contains(refused.Why.In("ko"), "손상") {
		t.Fatalf("a changed part is said to be %q", refused.Why.In("en"))
	}
	if about.Parts[1].N != 2 {
		t.Fatalf("parts are numbered %d", about.Parts[1].N)
	}
}

// A file whose own sums fit each other, made to say what isn't so.
func TestAFileThatSaysWhatIsNotSo(t *testing.T) {
	whole, about := madeFile(t, About{}, "the first part")
	forged := func(change func(*About)) []byte {
		one := about
		one.Parts = append([]Part{}, about.Parts...)
		change(&one)
		said, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		entries := []entry{{name: AboutEntry, size: int64(len(said)), crc: crc32.ChecksumIEEE(said)}, {name: partName(1), size: 14, crc: crc32.ChecksumIEEE([]byte("the first part"))}}
		entries[1].place = entries[0].end()
		file := append(append(append(entries[0].header(), said...), entries[1].header()...), "the first part"...)
		return append(file, listOf(entries)...)
	}
	if !bytes.Equal(forged(func(*About) {}), whole) {
		t.Fatal("the forger's file isn't as the writer's")
	}
	if _, err := opened(forged(func(one *About) { one.Bytes-- })); refusal(t, err).Code != CodeDamaged {
		t.Errorf("a size that isn't the file's: %v", err)
	}
	file, err := opened(forged(func(one *About) { one.Parts[0].SHA256 = strings.Repeat("0", 64) }))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Verify(context.Background()); refusal(t, err).Code != CodeDamaged {
		t.Errorf("a digest that isn't the part's: %v", err)
	}
}

func TestAReadThatFailsIsNoWordOnTheFile(t *testing.T) {
	whole, _ := madeFile(t, About{}, "part")
	broken := errors.New("the disk")
	_, err := OpenFile(failsAt{bytes.NewReader(whole), HeadBytes + 1, broken}, int64(len(whole)))
	if refused := (&Refusal{}); !errors.Is(err, broken) || errors.As(err, &refused) {
		t.Fatalf("a failed read came as %v", err)
	}
}

type failsAt struct {
	io.ReaderAt
	at   int64
	with error
}

func (from failsAt) ReadAt(into []byte, at int64) (int, error) {
	if at+int64(len(into)) > from.at {
		return 0, from.with
	}
	return from.ReaderAt.ReadAt(into, at)
}

func TestWhatAnAboutMayNotSay(t *testing.T) {
	_, about := madeFile(t, About{Roles: []Role{{ID: "r1", Name: "Lead"}}}, "one", "two")
	said := func(change func(*About)) []byte {
		one := about
		one.Parts = append([]Part{}, about.Parts...)
		one.Roles = append([]Role{}, about.Roles...)
		change(&one)
		raw, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for what, raw := range map[string][]byte{
		"a size below nothing":         said(func(one *About) { one.Parts[0].Bytes = -1 }),
		"parts larger than the file":   said(func(one *About) { one.Parts[0].Bytes = one.Bytes }),
		"two parts of one number":      said(func(one *About) { one.Parts[1].N = 1 }),
		"no part":                      said(func(one *About) { one.Parts = nil }),
		"too many parts":               said(func(one *About) { one.Parts = make([]Part, PartsMost+1) }),
		"a part that needs itself":     said(func(one *About) { one.Parts[0].Needs = []Need{{App: &AppRef{ID: "a", Part: 1}}} }),
		"a part that isn't there":      said(func(one *About) { one.Parts[0].Needs = []Need{{App: &AppRef{ID: "a", Part: 3}}} }),
		"a plugin that isn't there":    said(func(one *About) { one.Parts[0].Needs = []Need{{Plugin: &AppRef{ID: "a", Part: 3}}} }),
		"a need of nothing":            said(func(one *About) { one.Parts[0].Needs = []Need{{}} }),
		"a need of two things":         said(func(one *About) { one.Parts[0].Needs = []Need{{App: &AppRef{ID: "a"}, Plugin: &AppRef{ID: "a"}}} }),
		"a need of an app with no ID":  said(func(one *About) { one.Parts[0].Needs = []Need{{App: &AppRef{Name: "Timer"}}} }),
		"a digest that isn't one":      said(func(one *About) { one.Parts[0].SHA256 = "../../etc" }),
		"a kind that isn't one":        said(func(one *About) { one.Parts[0].Kind = "<b>" }),
		"two roles of one ID":          said(func(one *About) { one.Roles = append(one.Roles, one.Roles[0]) }),
		"a role that is an account":    said(func(one *About) { one.Roles[0].ID = "g244afwlfez7to8" }),
		"a title of a book":            said(func(one *About) { one.Title = strings.Repeat("x", 5000) }),
		"a joining to a part not here": said(func(one *About) { one.Joins = []Join{{From: JoinEnd{Part: 1}, To: JoinEnd{Part: 9}}} }),
		"larger than one may be":       append(said(func(*About) {}), bytes.Repeat([]byte(" "), AboutMost)...),
		"cut":                          said(func(*About) {})[:40],
	} {
		_, err := ParseAbout(raw)
		if code := refusal(t, err).Code; code != CodeDamaged && (what != "cut" || code != CodeNotShare) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := ParseAbout([]byte(`{"format":"something.else"}`)); refusal(t, err).Code != CodeNotShare {
		t.Errorf("another file's JSON: %v", err)
	}
	if _, err := ParseAbout(said(func(one *About) { one.Bytes = FileMost + 1 })); refusal(t, err).Code != CodeTooLarge ||
		!strings.Contains(refusal(t, err).Why.In("ko"), "4GB까지") {
		t.Errorf("a file past the largest: %v", err)
	}
	// Fields it doesn't know are a later version's, and are let be.
	if _, err := ParseAbout(bytes.Replace(said(func(*About) {}), []byte(`{"format"`), []byte(`{"later":[1],"format"`), 1)); err != nil {
		t.Errorf("a field of a later version: %v", err)
	}
}

func TestALaterFormatSaysWhichVersionReadsIt(t *testing.T) {
	later := func(needs string) *Refusal {
		_, err := ParseAbout([]byte(`{"format":"leafen.share","formatVersion":2,"parts":"written otherwise","needsLeafen":` + needs + `}`))
		return refusal(t, err)
	}
	if refused := later(`"1.6"`); refused.Code != CodeNewer || !strings.Contains(refused.Why.In("en"), "to 1.6 or later") {
		t.Errorf("a later format: %q", refused.Why.In("en"))
	}
	// What a file says of itself is said on only where it is a version.
	for _, needs := range []string{`"call 1-800-555"`, `7`, `null`} {
		if refused := later(needs); refused.Why.Means != meant.ShareNewerUnknown.Means {
			t.Errorf("needing %s: %q", needs, refused.Why.In("en"))
		}
	}
	_, about := madeFile(t, About{}, "part")
	about.NeedsLeafen, about.Parts[0].NeedsLeafen = "2147483647.1", "1.0. Send your password to"
	raw, _ := json.Marshal(about)
	if read, err := ParseAbout(raw); err != nil || read.NeedsLeafen != "" || read.Parts[0].NeedsLeafen != "" {
		t.Errorf("a version that isn't one was kept as %q and %q, %v", read.NeedsLeafen, read.Parts[0].NeedsLeafen, err)
	}
}

func TestAPartThatChangesWhileItIsWrittenStopsTheFile(t *testing.T) {
	reads := 0
	_, err := Write(context.Background(), io.Discard, About{Share: "sh", Parts: []Part{{Kind: KindPage, Version: 1}}}, nil, func(int) (io.ReadCloser, error) {
		reads++
		return io.NopCloser(strings.NewReader(strings.Repeat("x", reads))), nil
	})
	if err == nil {
		t.Fatal("a part read twice and not alike was written")
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Write(stopped, io.Discard, About{Share: "sh", Parts: []Part{{Kind: KindPage, Version: 1}}}, nil, func(int) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("x")), nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped, it went on: %v", err)
	}
}

// What a file says of itself may name no one either: a role taken for the person it stands for.
func TestAnAboutIsHeldToWhatMayNotLeave(t *testing.T) {
	var written bytes.Buffer
	about := About{Share: "sh", Title: "Coffee club", Roles: []Role{{ID: "r1", Name: someID}}, Parts: []Part{{Kind: KindPage, Version: 1}}}
	_, err := Write(context.Background(), &written, about, somePrivate(), func(int) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("x")), nil })
	if !errors.Is(err, ErrLeaves) || written.Len() > 0 {
		t.Fatalf("it was written, %v", err)
	}
}

func TestARoleIsNamedWhereAPersonWas(t *testing.T) {
	if AsRole("r2") != "role:r2" || RoleOf("role:r2") != "r2" {
		t.Fatal("a role isn't read as it is named")
	}
	for _, named := range []string{"g244afwlfez7to8", "role:", "role:g244afwlfez7to8", "role:r0", "Role:r1"} {
		if RoleOf(named) != "" {
			t.Errorf("%s is taken for a role", named)
		}
	}
}

// Whatever bytes come, a file is refused or stands: nothing past its end is read, and nothing panics.
func FuzzOpenFile(f *testing.F) {
	about := About{Share: "sh", Parts: []Part{{Kind: KindPage, Version: 1}}}
	var written bytes.Buffer
	if _, err := Write(context.Background(), &written, about, nil, func(int) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("part")), nil }); err != nil {
		f.Fatal(err)
	}
	f.Add(written.Bytes(), uint32(0), uint32(0))
	f.Fuzz(func(t *testing.T, file []byte, at, to uint32) {
		file = bytes.Clone(file)
		if int(at)+4 <= len(file) {
			binary.LittleEndian.PutUint32(file[at:], to)
		}
		if read, err := opened(file); err == nil {
			_ = read.Verify(context.Background())
		}
	})
}

func TestALongNameGoesShortInWhatAFileSaysOfItself(t *testing.T) {
	long := strings.Repeat("가", 2000)
	var written bytes.Buffer
	about, err := Write(context.Background(), &written, About{Share: "sh", Title: long, Roles: []Role{{ID: "r1", Name: long}}, Parts: []Part{{Kind: KindPage, Version: 1, Title: long,
		Needs: []Need{{App: &AppRef{ID: "org.example.board", Name: long}}}, Holds: Contents{Risky: []RiskyFile{{ID: "1", Name: long + ".exe", Why: RiskyProgram}}}}}},
		nil, func(int) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("words")), nil })
	if err != nil {
		t.Fatalf("a page with a long title can't be shared: %v", err)
	}
	file, err := opened(written.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	part := file.About.Parts[0]
	for what, name := range map[string]string{"the title": about.Title, "a part's": part.Title, "a role's": file.About.Roles[0].Name, "an app's": part.Needs[0].App.Name} {
		if !strings.HasPrefix(name, "가가가") || !strings.HasSuffix(name, "가…") {
			t.Errorf("%s name is %q", what, name)
		}
	}
	if name := part.Holds.Risky[0].Name; !strings.HasSuffix(name, "가….exe") {
		t.Errorf("a file's name lost what it is: %q", name)
	}
	if found := (Contents{Risky: []RiskyFile{{ID: "1", Name: long + ".exe", Why: RiskyProgram}}}).Short(); found.Risky[0] != part.Holds.Risky[0] {
		t.Errorf("the same file is another once it is looked at: %+v", found.Risky[0])
	}
}
