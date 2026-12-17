package messenger

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// A file another server keeps goes out here as any file does, whatever that
// server says of it: a page is only saved, a drawing is cleaned, a picture
// said to be a page is no page, a film is read from where it is asked, and
// one its host breaks off breaks off here too.
func TestHostFileServed(t *testing.T) {
	_, service := serverWith(t)
	service.web.appClient = newAppClient(func(netip.Addr) bool { return true })
	service.web.tailnetClient = service.web.appClient
	const script = `<script>parent.postMessage(localStorage, "*")</script>`
	film := bytes.Repeat([]byte("synthetic film "), 20_000)
	kept := map[string][]byte{
		"page":    []byte("<!doctype html><p>Synthetic</p>" + script),
		"drawing": []byte(`<svg xmlns="http://www.w3.org/2000/svg">` + script + `<rect width="4" height="4"/></svg>`),
		"film":    film,
	}
	host := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		name := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		if request.Header.Get("Leafen-Signature") == "" {
			t.Errorf("%s asked for unsigned", name)
		}
		switch body, ok := kept[name]; {
		case ok:
			response.Header().Set("Content-Type", "text/html")
			http.ServeContent(response, request, "", time.Time{}, bytes.NewReader(body))
		case name == "broken":
			response.Header().Set("Content-Length", strconv.Itoa(len(film)))
			_, _ = response.Write(film[:100_000])
		default:
			http.NotFound(response, request)
		}
	}))
	defer host.Close()
	server := "S" + strings.Repeat("A", 20)
	if err := service.Data().Write(t.Context(), func(w *store.Writer) error {
		return w.KnowServer(store.RemoteServer{ID: server, Name: "Host", Address: host.URL, Trust: "trusted", CreatedAt: 1})
	}); err != nil {
		t.Fatal(err)
	}
	here := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		service.web.serveHostFile(response, request, store.File{Name: query.Get("name"), Mimetype: query.Get("type"), URL: hostFilePrefix + server + "/" + query.Get("id")})
	}))
	defer here.Close()
	get := func(id, name, kind, part string) (*http.Response, []byte, error) {
		t.Helper()
		request, _ := http.NewRequest(http.MethodGet, here.URL+"/?id="+id+"&name="+name+"&type="+strings.ReplaceAll(kind, "+", "%2B"), nil)
		if part != "" {
			request.Header.Set("Range", part)
		}
		answer, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		body, err := io.ReadAll(answer.Body)
		return answer, body, err
	}
	for name, kind := range map[string]string{"report.html": "text/html", "report.htm": "", "photo.png": "text/html"} {
		answer, _, err := get("page", name, kind, "")
		if err != nil || answer.StatusCode != http.StatusOK || !strings.HasPrefix(answer.Header.Get("Content-Disposition"), "attachment") ||
			!strings.Contains(answer.Header.Get("Content-Security-Policy"), "sandbox") || answer.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s said to be %q: %v %v", name, kind, err, answer.Header)
		}
	}
	if answer, body, err := get("drawing", "plan.svg", "image/svg+xml", ""); err != nil || answer.StatusCode != http.StatusOK ||
		bytes.Contains(body, []byte("script")) || !bytes.Contains(body, []byte("rect")) || !strings.Contains(answer.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("a drawing with a script in it: %v %v %s", err, answer.Header, body)
	}
	if answer, body, err := get("film", "film.mp4", "video/mp4", ""); err != nil || answer.Header.Get("Content-Type") != "video/mp4" ||
		!strings.HasPrefix(answer.Header.Get("Content-Disposition"), "inline") || !bytes.Equal(body, film) {
		t.Errorf("a film: %v %v, %d bytes", err, answer.Header, len(body))
	}
	from := len(film) - 1000
	if answer, body, err := get("film", "film.mp4", "video/mp4", "bytes="+strconv.Itoa(from)+"-"); err != nil || answer.StatusCode != http.StatusPartialContent || !bytes.Equal(body, film[from:]) {
		t.Errorf("a film's end: %v %d, %d bytes", err, answer.StatusCode, len(body))
	}
	if _, body, err := get("broken", "film.mp4", "video/mp4", ""); err == nil {
		t.Errorf("a film its host broke off came as whole: %d bytes", len(body))
	}
	if answer, _, _ := get("gone", "film.mp4", "video/mp4", ""); answer.StatusCode != http.StatusNotFound {
		t.Errorf("a file its host doesn't give: %d", answer.StatusCode)
	}
}
