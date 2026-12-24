package filetext

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"time"
)

// An HWP 5 file saved for distribution ("배포용 문서") opens for whoever has
// it, with no password: what it holds back is its being changed, and, where
// its maker chose so, copied or printed from. Its sections are in ViewText in
// place of BodyText, which holds a line that says so to older readers. Each
// starts with a record of 256 bytes that hides the key its rest is encrypted
// with and what the maker holds back, as Hancom's published description of
// these files has it: the bytes are masked by a sequence their first four
// seed, and the seed says where the key stands among them.
//
// Its words are read for search, which shows them to who may see the file as
// opening it does. Given whole, they would be the copy its maker holds back,
// and saved by an editor the file would hold back nothing: whoever gives a
// file's words as text, or lets it be changed, asks HeldBack first. A screen
// that draws such a file reads the same of its bytes (shared-web's
// hangulShut.js), as it draws one without the server too.
//
// An HWPX saved so is shut whole instead, by a key only its maker's program
// knows, with no password that opens it: it says so of itself (hwpxDistributed)
// beside the list that names its parts encrypted, as one a password keeps shut
// does. Nothing here reads it, its words for search among it.
//
// 본 제품은 한글과컴퓨터의 한글 문서 파일(.hwp) 공개 문서를 참고하여
// 개발하였습니다.

const (
	// hwpTagDistribute is the record a distributed section starts with.
	hwpTagDistribute    = 28
	hwpDistributeLength = 256
	hwpDistributeStart  = 4 + hwpDistributeLength
	hwpDistributePrefix = "ViewText/Section"
	// hwpDistributeHash is the length of the hash the key is the start of;
	// what the maker holds back is the two bytes after it.
	hwpDistributeHash = 80
	hwpHoldsCopying   = 1 << 0
	hwpHoldsPrinting  = 1 << 1
)

var errHWPDistributed = errors.New("a distributed HWP section can't be made out")

// hwpDistributeData is the hash a distributed section starts with, and after
// it what its maker holds back.
func hwpDistributeData(section []byte) ([]byte, error) {
	if len(section) < hwpDistributeStart {
		return nil, errHWPDistributed
	}
	if header := binary.LittleEndian.Uint32(section); header&0x3ff != hwpTagDistribute || header>>20 != hwpDistributeLength {
		return nil, errHWPDistributed
	}
	hidden := append([]byte(nil), section[4:hwpDistributeStart]...)
	seed := binary.LittleEndian.Uint32(hidden)
	// The mask is runs of one byte: each run's byte and its length, one to
	// sixteen, are the next two of the sequence.
	state := seed
	next := func() uint32 {
		state = state*214013 + 2531011
		return state >> 16 & 0x7fff
	}
	for at := 0; at < len(hidden); {
		mask, run := byte(next()), int(next()&0xf)+1
		for ; run > 0 && at < len(hidden); run, at = run-1, at+1 {
			hidden[at] ^= mask
		}
	}
	start := 4 + int(seed&0xf)
	return hidden[start : start+hwpDistributeHash+2], nil
}

// hwpDistributed is a distributed file's section as its body would hold it:
// its records, compressed where the file's header says so.
func hwpDistributed(section []byte) ([]byte, error) {
	data, err := hwpDistributeData(section)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(data[:aes.BlockSize])
	if err != nil {
		return nil, err
	}
	body := section[hwpDistributeStart:]
	body = body[:len(body)-len(body)%aes.BlockSize]
	opened := make([]byte, len(body))
	for at := 0; at < len(body); at += aes.BlockSize {
		block.Decrypt(opened[at:], body[at:])
	}
	return opened, nil
}

// Held is what whoever made a file holds back of it from everyone who has it.
type Held struct{ Changing, Copying, Printing bool }

// HeldBack says what a file's maker holds back of it: of a Hangul file saved
// for distribution its being changed, and its being copied and printed from
// where they chose so; of any other file nothing. An error is one that can't
// be made out.
func HeldBack(source io.ReaderAt, size int64) (Held, error) {
	if isZip(source) {
		archive, _ := zip.NewReader(source, size)
		if archive == nil {
			return Held{}, nil
		}
		held, err := hwpxDistributed(archive, &textCollector{deadline: time.Now().Add(readTimeLimit)})
		return Held{Changing: held, Copying: held, Printing: held}, err
	}
	head := make([]byte, len(compoundSignature))
	if _, err := source.ReadAt(head, 0); err != nil || !bytes.Equal(head, compoundSignature) {
		if errors.Is(err, io.EOF) {
			err = nil
		}
		return Held{}, err
	}
	file, err := openCompoundFile(source, size, &textCollector{deadline: time.Now().Add(readTimeLimit)})
	if err != nil {
		return Held{}, err
	}
	header, err := file.head("FileHeader", compoundHeadMost)
	if errors.Is(err, errCompoundStreamMissing) {
		return Held{}, nil
	}
	if err != nil || len(header) < 40 || !bytes.HasPrefix(header, []byte(hwpSignature)) ||
		binary.LittleEndian.Uint32(header[36:])&hwpHeaderDistribute == 0 {
		return Held{}, err
	}
	// One that doesn't say what it holds back is taken to hold it all.
	all := Held{Changing: true, Copying: true, Printing: true}
	section, err := file.head(hwpDistributePrefix+"0", hwpDistributeStart)
	if err != nil {
		return all, err
	}
	data, err := hwpDistributeData(section)
	if err != nil {
		return all, err
	}
	chosen := data[hwpDistributeHash]
	return Held{Changing: true, Copying: chosen&hwpHoldsCopying != 0, Printing: chosen&hwpHoldsPrinting != 0}, nil
}

// hwpxDistributed is whether an HWPX file was saved for distribution: its
// parts are encrypted, and the first element of its package's description is
// marked so. What its maker holds back is among what is encrypted, so it is
// taken to be all.
func hwpxDistributed(archive *zip.Reader, collected *textCollector) (bool, error) {
	if shut, err := archiveShut(archive, collected); err != nil || !shut {
		return false, err
	}
	described := zipParts(archive)["Contents/content.hpf"]
	if described == nil {
		return false, nil
	}
	reader, err := described.Open()
	if err != nil {
		return false, err
	}
	defer reader.Close()
	decoder := xml.NewDecoder(collected.part(reader))
	decoder.Strict = false
	for {
		token, err := decoder.RawToken()
		if err != nil {
			return false, nil // no element in it, so no mark
		}
		if first, ok := token.(xml.StartElement); ok {
			return slices.ContainsFunc(first.Attr, func(one xml.Attr) bool { return one.Name.Local == "distribution" && one.Value == "1" }), nil
		}
	}
}
