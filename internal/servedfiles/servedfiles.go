// Package servedfiles decides how a stored file's bytes leave Leafen's own
// origin, for the documents and every service beside them. What a file is
// kept as is its sender's word, and a page that runs on Leafen's origin could
// act as whoever opened it: so the server names the type a file goes out as,
// what could run is only ever saved, and under a policy that gives it no
// origin and lets it run nothing should a browser open it all the same. The
// file's own bytes, name and type, as its record keeps them, stay what was
// sent.
//
// Bytes leave by two kinds of door:
//
//   - an address that opens by itself (ServeByAddress) — a signed link, a
//     picture's address, an attachment's —, which any browser may be sent to:
//     a type on the allow list (contracts/file-security-policy.json) goes as
//     it is, a file kept with no type as its name's extension says when that
//     type is on the list, an SVG drawing as the drawing cleaned of what could
//     run or reach out (CleanDrawing), and any other file — HTML, scripts,
//     style sheets, XML and every type not on the list — to save. Pictures,
//     sounds, films, PDFs and plain text open in place, and a text says how
//     its letters are written (WithCharset);
//   - an answer to a request that carries a sign-in, a key or an editor's
//     token (ServeSignedIn), which a program reads by its type: it keeps the
//     type its record names, under the same policy.
//
// Through either, a browser keeps the bytes only to ask again whether they
// are still the file's (Kept), unless their service says their address never
// changes them; and a player is given a file's own bytes, never one that
// would send it elsewhere (elsewhere.go). How many files are on their way at
// once to those with no sign-in, and what they hold meanwhile, has an end
// (Hold, CleanedDrawing).
//
// A service hands its stored bytes out through one of the two and writes
// none of their type, policy or disposition itself;
// `go run ./scripts/check-service-boundaries` refuses one that answers them
// another way. The documents, whose bytes their own file store sends, take
// the decision from here (Decide).
//
// It keeps to the standard library, so a service built on it carries nothing
// of the documents' code or their framework.
package servedfiles

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

const (
	// savedPolicy is what anything that isn't known to be harmless goes out
	// under.
	savedPolicy = "sandbox; default-src 'none'"
	// drawingPolicy is a cleaned drawing's, which draws with its own styles
	// and the pictures held in it.
	drawingPolicy = "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:"
	// openedPolicy is that of the kinds that open in place: the page a
	// browser makes around a film or a sound plays it and styles itself.
	openedPolicy = "sandbox; default-src 'none'; media-src 'self'; style-src 'unsafe-inline'"
)

const pdfType = "application/pdf"

// servedTypes is the allow list, as a set.
var servedTypes = func() map[string]bool {
	set := make(map[string]bool, len(servedTypeList))
	for _, value := range servedTypeList {
		set[value] = true
	}
	return set
}()

// Serving is how a stored file goes out of an address that opens by itself.
type Serving struct {
	// Type is the type it goes as.
	Type string
	// Charset is how its sender said a text's letters are written; "" where
	// nothing was said, and for a file that isn't one.
	Charset string
	// Policy is the content security policy it goes under; "" for a type on
	// the allow list, which the one serving it gives a policy of its own.
	Policy string
	// Save is whether it is always saved rather than opened.
	Save bool
	// Drawing is whether its cleaned drawing (CleanDrawing) goes instead of
	// its bytes; where they clean to none they go as Saved.
	Drawing bool
}

// Saved is how bytes of no known kind go out: to save.
func Saved() Serving {
	return Serving{Type: defaultType, Policy: savedPolicy, Save: true}
}

// Decide says how a file kept under this name and type goes out of an
// address that opens by itself; asked to save it, an SVG goes as its own
// bytes.
func Decide(name, kept string, save bool) Serving {
	base, _, _ := strings.Cut(kept, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	switch base {
	case htmlType:
		return Serving{Type: htmlType, Policy: savedPolicy, Save: true}
	case drawingType:
		if save {
			return Saved()
		}
		return Serving{Type: drawingType, Policy: drawingPolicy, Save: true, Drawing: true}
	}
	if servedTypes[base] && base != defaultType {
		return listed(base, kept, save)
	}
	if base == "" || base == defaultType {
		if byName, known := extensionTypes[extension(name)]; known {
			return listed(byName, kept, save)
		}
	}
	return Serving{Type: defaultType, Save: true}
}

// NoText is the type of a file kept as a type — or, kept with none, of its
// name's extension — that is known here to be no text: a picture, a film, a
// sound, an archive, an office file. It is "" for a text, and for a type not
// known here, of which nothing is said.
func NoText(kept, name string) string {
	base, _, _ := strings.Cut(kept, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	if base == "" || base == defaultType {
		base = extensionTypes[extension(name)]
	}
	switch base {
	case "", defaultType, "application/json", "application/rtf", "application/x-yaml", "application/yaml":
		return ""
	}
	if !servedTypes[base] || strings.HasPrefix(base, "text/") {
		return ""
	}
	return base
}

// listed is how a file that goes as a type on the allow list goes out.
func listed(served, kept string, save bool) Serving {
	serving := Serving{Type: served, Save: save}
	if IsText(served) {
		_, said := keptType(kept)
		serving.Charset = said["charset"]
	}
	return serving
}

// File is a stored file as its service's record keeps it.
type File struct {
	// Name is what it is saved as.
	Name string
	// Type is the type it is kept as, whoever said it.
	Type string
	// Modified is when its bytes were last changed; the zero time says nothing.
	Modified time.Time
	// Version names the bytes its address has now — a version's ID, a
	// checksum —, another once they change; "" says nothing.
	Version string
}

// ServeByAddress answers a stored file's bytes at an address that opens by
// itself, with ranges: opened in place where nothing in it can run, saved
// otherwise or where save asks for it. How long it is kept, and its tag, are
// as Kept writes them, and how many are on their way to who has no sign-in is
// bounded (Hold). It fails, with nothing written, only where a drawing's
// or a text's bytes can't be read.
func ServeByAddress(response http.ResponseWriter, request *http.Request, file File, save bool, content io.ReadSeeker) error {
	response, done, held := Hold(request.Context(), response)
	if !held {
		return nil
	}
	defer done()
	serving := Decide(file.Name, file.Type, save)
	if fromBeginning(partAsked(request)) {
		read, err := begin(content)
		if err != nil {
			return err
		}
		content = read
		if refused, err := KeptFromPlayer(request, content); err != nil || refused {
			if refused {
				RefusePlay(response)
			}
			return err
		}
		if serving.Plays() {
			elsewhere, err := PlaysElsewhere(content)
			if err != nil {
				return err
			}
			if elsewhere {
				serving = Saved()
				response.Header().Set("Cache-Control", notKept)
			}
		}
	}
	if serving.Drawing {
		cleaned, done, err := CleanedDrawing(request.Context(), response, content)
		defer done()
		switch {
		case errors.Is(err, ErrNoRoom):
			RefuseBusy(response)
			return nil
		case err != nil:
			return err
		case cleaned != nil:
			content = cleaned
		default:
			serving = Saved()
		}
	}
	kind := "attachment"
	if serving.InPlace() {
		kind, serving.Policy = "inline", policyOf(serving.Type)
	} else if serving.Policy == "" {
		serving.Policy = savedPolicy
	}
	served, err := serving.WithCharset(serving.Type, content)
	if err != nil {
		return err
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return err
	}
	write(response.Header(), served, serving.Policy, Disposition(kind, file.Name))
	Kept(response.Header(), file)
	http.ServeContent(response, request, "", file.Modified, content)
	return nil
}

// ServeSignedIn answers a stored file's bytes, with ranges, to a request that
// carries a sign-in, a key or an editor's token, as SignedInHeader says; a
// page's player, whose worker may sign in for it, is given no file that
// would send it elsewhere from here either.
func ServeSignedIn(response http.ResponseWriter, request *http.Request, file File, content io.ReadSeeker) {
	response, done, held := Hold(request.Context(), response)
	if !held {
		return
	}
	defer done()
	if AsksAsPlayer(request) {
		read, err := begin(content)
		if err == nil {
			content = read
			var refused bool
			if refused, err = KeptFromPlayer(request, content); refused {
				RefusePlay(response)
				return
			}
		}
		if err != nil {
			http.Error(response, "The file can't be read now.", http.StatusInternalServerError)
			return
		}
	}
	SignedInHeader(response.Header(), file)
	http.ServeContent(response, request, "", file.Modified, content)
}

// SignedInHeader writes how a stored file's bytes go out to a request that
// carries a sign-in, for an answer its service writes itself, such as one made
// of parts of a file. It is a program's, which reads the type, so it stays the
// one the file is kept as — but for a script's, which a page could load as one
// and which goes as plain text, and for one that is no type. How long it is
// kept, and its tag, are as Kept writes them.
func SignedInHeader(header http.Header, file File) {
	Kept(header, file)
	base, parameters := keptType(file.Type)
	if servedTypes[base] && opensInPlace(base) {
		write(header, mime.FormatMediaType(base, parameters), policyOf(base), "")
		return
	}
	if slices.Contains(scriptTypes, base) {
		base, parameters = "text/plain", map[string]string{"charset": "utf-8"}
	}
	write(header, mime.FormatMediaType(base, parameters), savedPolicy, Disposition("attachment", file.Name))
}

func write(header http.Header, contentType, policy, disposition string) {
	header.Set("Content-Type", contentType)
	header.Set("X-Content-Type-Options", "nosniff")
	if policy != "" {
		header.Set("Content-Security-Policy", policy)
	}
	if disposition != "" {
		header.Set("Content-Disposition", disposition)
	}
}

// InPlace is whether a file going out so opens where it is asked for; a browser
// saves any other, asked to or not.
func (serving Serving) InPlace() bool {
	return !serving.Save && opensInPlace(serving.Type)
}

// opensInPlace is whether a type on the allow list is of the kinds that open
// in place: none of them runs anything on the origin it came from.
func opensInPlace(served string) bool {
	return served == pdfType || served == "text/plain" || strings.HasPrefix(served, "image/") && served != drawingType ||
		strings.HasPrefix(served, "audio/") || strings.HasPrefix(served, "video/")
}

// policyOf is the policy a type that opens in place goes under: a PDF's is
// none, as a browser's PDF reader, which runs nothing of a file on the origin
// it came from, opens none in a sandbox.
func policyOf(served string) string {
	if served == pdfType {
		return ""
	}
	return openedPolicy
}

// keptType reads a kept type: its name, in small letters, and what it says
// beside it in plain words, such as a text's charset. One that is no type
// reads as bytes of no known kind — among them several types in one, of which
// a browser takes the last.
func keptType(kept string) (string, map[string]string) {
	base, parameters, err := mime.ParseMediaType(kept)
	if err != nil && !errors.Is(err, mime.ErrInvalidMediaParameter) || !strings.Contains(base, "/") {
		return defaultType, nil
	}
	plain := map[string]string{}
	for name, value := range parameters {
		if value != "" && strings.Trim(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._") == "" {
			plain[name] = value
		}
	}
	return base, plain
}

// scriptTypes are the types a page loads as a script.
var scriptTypes = []string{
	"application/ecmascript", "application/javascript", "application/x-ecmascript", "application/x-javascript",
	"text/ecmascript", "text/javascript", "text/javascript1.0", "text/javascript1.1", "text/javascript1.2",
	"text/javascript1.3", "text/javascript1.4", "text/javascript1.5", "text/jscript", "text/livescript",
	"text/x-ecmascript", "text/x-javascript",
}

// extension is a file name's extension, in small letters, without its dot.
func extension(name string) string {
	return strings.TrimPrefix(strings.ToLower(path.Ext(strings.TrimSpace(name))), ".")
}

// Disposition says how a file is given ("inline", "attachment") and under
// what name, in the standard form (RFC 6266): a name written as raw bytes —
// any Korean one — makes WebKit, Safari's and the apps', refuse the whole
// answer.
func Disposition(kind, name string) string {
	if value := mime.FormatMediaType(kind, map[string]string{"filename": name}); value != "" {
		return value
	}
	return kind
}
