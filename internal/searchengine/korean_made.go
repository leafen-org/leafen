package searchengine

import (
	"bufio"
	"bytes"
	"compress/flate"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"strings"

	ko "github.com/ikawaha/kagome-dict-ko"
)

// What search reads of the dictionary's words made of others — a compound,
// an inflected form, an analysed one: how each is made (koreanReader's
// made, at and parts) — is kept here as a table, made once from the
// dictionary by cmd/leafen-korean-table, so a server reads it without the
// rest of the dictionary's features. Those features, 138 MB as the
// dictionary unpacks them, were read only to make this table and let go:
// the server held some 335 MB for a few seconds as it first read Korean,
// more than a small container spares. With the table, the dictionary is
// read without them and the server holds less than half of that.
//
// The table is data of mecab-ko-dic (Apache License 2.0, as kagome's
// Korean dictionary carries it — see its notice), reshaped. It is the
// dictionary's own only for the release of the dictionary module it was
// made from: a server built with another reads the whole dictionary as
// before and says so once.

//go:embed korean_made.table
var koreanMadeTable []byte

const (
	koreanMadeHead       = "leafen korean made words 1"
	koreanDictionaryPath = "github.com/ikawaha/kagome-dict-ko"
)

// koreanDictionaryRelease is the dictionary module this build has, its
// version and checksum, or "" when the build doesn't say or replaces it.
func koreanDictionaryRelease() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, module := range info.Deps {
		if module.Path == koreanDictionaryPath && module.Replace == nil && module.Sum != "" {
			return module.Path + " " + module.Version + " " + module.Sum
		}
	}
	return ""
}

// koreanMadeRead is a table's words: how many words its dictionary has,
// and how each of those made of others is made.
type koreanMadeRead struct {
	morphs int
	made   []int32
	at     []uint32
	parts  string
}

// koreanMadeTableFor reads a table, when it was made from the dictionary
// release named.
func koreanMadeTableFor(table []byte, release string) (koreanMadeRead, error) {
	read := koreanMadeRead{}
	if release == "" {
		return read, errors.New("this build doesn't name its Korean dictionary's release")
	}
	in := bufio.NewReader(flate.NewReader(bytes.NewReader(table)))
	line := func() string {
		text, _ := in.ReadString('\n')
		return strings.TrimSuffix(text, "\n")
	}
	if head := line(); head != koreanMadeHead {
		return read, fmt.Errorf("the table is %q, not %q", head, koreanMadeHead)
	}
	if from := line(); from != release {
		return read, fmt.Errorf("the table was made from %q, this build has %q", from, release)
	}
	number := func() int {
		value, err := binary.ReadUvarint(in)
		if err != nil || value > 1<<31 {
			return -1
		}
		return int(value)
	}
	read.morphs = number()
	count := number()
	if read.morphs < 0 || count < 0 || count > read.morphs {
		return read, errors.New("the table's counts are unreadable")
	}
	read.made, read.at = make([]int32, count), make([]uint32, count+1)
	last := 0
	for index := range read.made {
		step := number()
		if step < 0 || last+step >= read.morphs || index > 0 && step == 0 {
			return read, errors.New("the table's words are unreadable")
		}
		last += step
		read.made[index] = int32(last)
	}
	total := 0
	for index := range count {
		length := number()
		if length < 0 {
			return read, errors.New("the table's parts are unreadable")
		}
		read.at[index] = uint32(total)
		total += length
	}
	read.at[count] = uint32(total)
	parts := strings.Builder{}
	parts.Grow(total)
	if written, err := io.CopyN(&parts, in, int64(total)); err != nil || written != int64(total) {
		return read, errors.New("the table's parts are cut short")
	}
	if _, err := in.ReadByte(); err != io.EOF {
		return read, errors.New("the table goes on past its parts")
	}
	read.parts = parts.String()
	return read, nil
}

// koreanMadeOf is how each of a dictionary's words made of others is made,
// read from its features: each part's form and whether search keeps it,
// koreanPartKept or koreanPartLeft after it.
func koreanMadeOf(contents [][]string) (made []int32, at []uint32, parts string) {
	written := strings.Builder{}
	for id, features := range contents {
		// A word's features after its part of speech: meaning, final
		// consonant, reading, type, first and last part, expression.
		if len(features) < 7 || features[3] == "*" {
			continue
		}
		made, at = append(made, int32(id)), append(at, uint32(written.Len()))
		for _, part := range strings.Split(features[6], "+") {
			fields := strings.Split(part, "/")
			if len(fields) < 2 || fields[0] == "" {
				continue
			}
			written.WriteString(fields[0])
			if koreanTagKept(fields[1]) {
				written.WriteByte(koreanPartKept)
			} else {
				written.WriteByte(koreanPartLeft)
			}
		}
	}
	return made, append(at, uint32(written.Len())), written.String()
}

// koreanMadeTableWritten is the table of a dictionary's words made of
// others, read from its whole features, as koreanMadeTableFor reads it.
func koreanMadeTableWritten(release string, morphs int, contents [][]string) ([]byte, error) {
	made, at, parts := koreanMadeOf(contents)
	raw := bytes.Buffer{}
	raw.WriteString(koreanMadeHead + "\n" + release + "\n")
	number := func(value int) { raw.Write(binary.AppendUvarint(nil, uint64(value))) }
	number(morphs)
	number(len(made))
	last := 0
	for _, id := range made {
		number(int(id) - last)
		last = int(id)
	}
	for index := range made {
		number(int(at[index+1] - at[index]))
	}
	raw.WriteString(parts)
	packed := bytes.Buffer{}
	writer, err := flate.NewWriter(&packed, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(raw.Bytes()); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

// KoreanMadeTable makes the table of the Korean dictionary's words made of
// others from the whole dictionary of this build (cmd/leafen-korean-table).
func KoreanMadeTable() ([]byte, error) {
	release := koreanDictionaryRelease()
	if release == "" {
		return nil, errors.New("this build doesn't name its Korean dictionary's release")
	}
	dictionary := ko.Dict()
	return koreanMadeTableWritten(release, len(dictionary.Morphs), dictionary.Contents)
}

// CheckKoreanMadeTable is nil when the table this build holds says what its
// whole dictionary says, word for word.
func CheckKoreanMadeTable() error {
	release := koreanDictionaryRelease()
	table, err := KoreanMadeTable()
	if err != nil {
		return err
	}
	fresh, err := koreanMadeTableFor(table, release)
	if err != nil {
		return err
	}
	held, err := koreanMadeTableFor(koreanMadeTable, release)
	if err != nil {
		return err
	}
	if held.morphs != fresh.morphs || !slices.Equal(held.made, fresh.made) || !slices.Equal(held.at, fresh.at) || held.parts != fresh.parts {
		return errors.New("the table held differs from the one the dictionary makes")
	}
	return nil
}
