package bringin

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/url"
	"strings"
	"testing"
)

const (
	someID     = "g244afwlfez7to8"
	someEmail  = "Bora.Kim+club@example.test"
	someHook   = "https://hooks.example.test/in?room=7&key=one \"two\""
	someSecret = "비밀값-abcdef"
)

func somePrivate() *Private {
	private := NewPrivate()
	private.Add(PrivateAccount, someID)
	private.Add(PrivateEmail, someEmail)
	private.Add(PrivateToken, "lmc_a1b2c3")
	private.Add(PrivateSend, someHook)
	private.Add(PrivateSecret, someSecret)
	private.Add(PrivateSecret, "on")
	return private
}

func TestWhatMayNotLeaveStopsThePart(t *testing.T) {
	private := somePrivate()
	quoted := func(value any) string {
		written, _ := json.Marshal(value)
		return string(written)
	}
	for value, code := range map[string]string{someID: "account", someEmail: "Bora.Kim+club@example.test", "lmc_a1b2c3": "token", someHook: "button", someSecret: "secret"} {
		for how, text := range map[string]string{
			"as it is": value, "in JSON": quoted(map[string]string{"a": value}), "in JSON in JSON": quoted(quoted(map[string]string{"a": value})),
			"in HTML": html.EscapeString(value), "in an address": "/x?of=" + url.QueryEscape(value), "in capitals": strings.ToUpper(value),
			"in hexadecimal": hex.EncodeToString([]byte("ab" + value + "c")), "in base64": base64.StdEncoding.EncodeToString([]byte("a" + value + "bc")),
			"in base64, one on": base64.StdEncoding.EncodeToString([]byte("ab" + value)), "in base64, two on": base64.RawURLEncoding.EncodeToString([]byte("abc" + value + "?")),
		} {
			for _, step := range []int{1, 7, 1 << 20} {
				var out bytes.Buffer
				watched := private.Watch(&out, "The page")
				held := []byte("before " + text + " after")
				var err error
				for at := 0; at < len(held) && err == nil; at += step {
					_, err = watched.Write(held[at:min(at+step, len(held))])
				}
				if !errors.Is(err, ErrLeaves) {
					t.Errorf("%s, %s, written by %d, went out", value, how, step)
					continue
				}
				refused := refusal(t, err)
				if said := refused.Why.In("en"); refused.Code != CodeLeaves || !strings.Contains(said, "The page") || !strings.Contains(said, code) {
					t.Errorf("%s is said to be %q", value, said)
				}
				if said := refused.Why.In("en"); value != someEmail && strings.Contains(said, value) {
					t.Errorf("what may not leave is said: %q", said)
				}
				if strings.Contains(strings.ToLower(out.String()), strings.ToLower(text)) {
					t.Errorf("%s, %s, was written before it stopped", value, how)
				}
				if _, again := watched.Write([]byte("more")); !errors.Is(again, ErrLeaves) {
					t.Errorf("stopped, it went on")
				}
			}
		}
	}
}

func TestWhatMayLeaveIsWrittenAsItIs(t *testing.T) {
	held := []byte(`{"title":"김보라의 글","on":"on","email":"club@example.test","id":"g244afwlfez7to9","token":"lmc_"}` + strings.Repeat("plain words ", 9_000))
	for _, private := range []*Private{somePrivate(), NewPrivate()} {
		var out bytes.Buffer
		watched := private.Watch(&out, "The page")
		if _, err := io.CopyBuffer(watched, struct{ io.Reader }{bytes.NewReader(held)}, make([]byte, 1000)); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.Bytes(), held) {
			t.Fatal("what was written isn't what came")
		}
	}
}

func TestTheInsideOfAFileSomeonePutInIsNotRead(t *testing.T) {
	var out bytes.Buffer
	watched := somePrivate().Watch(&out, "The page")
	packed := zip.NewWriter(watched)
	entry, err := packed.CreateHeader(&zip.FileHeader{Name: "file", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if err := packed.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := Unwatched(watched).Write([]byte("a letter to " + someEmail + ", g244afw")); err != nil {
		t.Fatalf("a file's own bytes were read: %v", err)
	}
	// What goes before a file and what comes after are no value together.
	if _, err := watched.Write([]byte("g244afw")); err != nil {
		t.Fatal(err)
	}
	if _, err := Unwatched(watched).Write([]byte("a file")); err != nil {
		t.Fatal(err)
	}
	if _, err := watched.Write([]byte("lfez7to8")); err != nil {
		t.Fatalf("two halves were taken for one: %v", err)
	}
	if _, err := entry.Write([]byte(someID)); err == nil {
		err = packed.Flush()
		if !errors.Is(err, ErrLeaves) {
			t.Fatalf("back in the text it isn't read: %v", err)
		}
	}
	if plain := Unwatched(&out); plain != io.Writer(&out) {
		t.Fatal("a writer no one watches was changed")
	}
}

func BenchmarkWatch(b *testing.B) {
	private := somePrivate()
	for index := range 20_000 {
		private.Add(PrivateAccount, "a"+hex.EncodeToString([]byte{byte(index >> 8), byte(index), 7, 9, 11, 13, 17}))
	}
	held := bytes.Repeat([]byte(`{"type":"paragraph","content":{"richText":[{"text":"A line of a page"}]}}`), 1000)
	watched := private.Watch(io.Discard, "The page")
	b.SetBytes(int64(len(held)))
	for b.Loop() {
		if _, err := watched.Write(held); err != nil {
			b.Fatal(err)
		}
	}
}
