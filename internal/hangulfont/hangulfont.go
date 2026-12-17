// Package hangulfont carries the one font the server draws with itself —
// Noto Sans KR, which has Korean, Latin with its accents, kana and the
// commoner Chinese characters — for what is drawn without a browser: a PDF's
// pages whose fonts it doesn't carry (internal/pdfpages) and the words
// written into one. It is the program's own, so a server has it whatever
// apps are on it.
package hangulfont

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"sync"
)

//go:embed NotoSansKR-Regular.otf.gz
var packed []byte

// Regular is the font's file (OpenType), unpacked once; nobody changes it.
var Regular = sync.OnceValues(func() ([]byte, error) {
	unpacked, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(unpacked)
})
