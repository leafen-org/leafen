package smoke

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// frameHeaderLimit is as much as the answer of one of Leafen's frames may
// carry in its headers: well under the 4 KB a reverse proxy in front takes by
// default (nginx's proxy_buffer_size, one memory page — so Synology's), which
// refused a page plugin's frame with its own error page when its headers came
// to some 7 KB.
const frameHeaderLimit = 3 << 10

// frameLongHost is the name the frames are asked for at: a long one, beside
// the server's written address, as a proxy that hands its own name on makes
// it — each frame's policy names both.
const frameLongHost = "leafen.office-network.example-company.example"

// TestFrameHeadersPassAProxy opens every frame Leafen serves its sandboxed
// screens in — each built-in page plugin's screens, an installed page plugin
// that declares WebAssembly, rooms and outside addresses, a page the screen
// frames itself, the file preview, an HTML file's frame and the screen of an
// app on the app platform — and holds the headers of each answer under
// frameHeaderLimit, so a reverse proxy with its default buffers passes them
// all. Each app frame's policy still names its own
// ticket's folder, so the headers stay small with the frame still held to its
// own files.
func TestFrameHeadersPassAProxy(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the server program")
	}
	t.Parallel()
	program := program(t)
	port, door := ports(t)
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	site := &accessSite{program: program, dir: dir, door: door}
	site.server = serve(t, t, program, dir, port, door, "LEAFEN_PUBLIC_URL=http://127.0.0.1:"+strconv.Itoa(port))
	site.origin = site.server.origin
	admin := site.claimFirstAdministrator(t, "Frame Owner", "")
	workspace := site.firstWorkspace(t, admin)

	// The built-in apps, as an administrator installs them from the list of apps.
	var catalog struct {
		Apps []struct {
			CatalogID string `json:"catalogId"`
			ID        string `json:"id"`
		} `json:"apps"`
	}
	site.call(t, admin.token, http.MethodGet, "/admin/apps/catalogs", nil).want(t, "the list of apps", "", http.StatusOK).into(t, &catalog)
	builtins := 0
	for _, listed := range catalog.Apps {
		if listed.CatalogID != "builtin" {
			continue
		}
		builtins++
		var fetched framePackage
		site.call(t, admin.token, http.MethodPost, "/admin/apps/catalogs/builtin/apps/"+listed.ID+"/fetch", map[string]any{}).
			want(t, "fetching "+listed.ID, "", http.StatusOK).into(t, &fetched)
		site.install(t, admin, fetched)
	}
	if builtins == 0 {
		t.Fatal("the list of apps has no built-in app")
	}
	// A page plugin of someone else's with all a frame's policy names.
	var uploaded framePackage
	frameRaw(t, site.origin+apiPath+"/admin/apps/packages", "", admin.token, "application/octet-stream", framePluginPackage(t), &uploaded)
	site.install(t, admin, uploaded)

	var usable struct {
		Apps []struct {
			InstallID     string `json:"installId"`
			Slug          string `json:"slug"`
			TenancyKey    string `json:"tenancyKey"`
			ImportSources []struct {
				Key string `json:"key"`
			} `json:"importSources"`
			Blocks []struct {
				Key string `json:"key"`
			} `json:"blocks"`
		} `json:"apps"`
	}
	site.call(t, admin.token, http.MethodGet, "/installed-apps", nil).want(t, "the apps to use", "", http.StatusOK).into(t, &usable)
	if len(usable.Apps) != builtins+1 {
		t.Fatalf("%d apps to use, not the %d built-in ones and the page plugin", len(usable.Apps), builtins)
	}
	opened := 0
	for _, app := range usable.Apps {
		places := []map[string]any{{"surface": "page"}}
		for _, source := range app.ImportSources {
			places = append(places, map[string]any{"surface": "importSource", "importSource": source.Key})
		}
		for _, block := range app.Blocks {
			places = append(places, map[string]any{"surface": "block", "block": block.Key})
		}
		for _, place := range places {
			place["tenancyKey"] = app.TenancyKey
			var session struct {
				FrameURL string `json:"frameUrl"`
			}
			site.call(t, admin.token, http.MethodPost, "/installed-apps/"+app.InstallID+"/sessions", place).
				want(t, fmt.Sprintf("opening %s %v", app.Slug, place), "", http.StatusOK).into(t, &session)
			ticket, _, _ := strings.Cut(strings.TrimPrefix(session.FrameURL, "/apps-frame/"), "/")
			if ticket == "" {
				t.Fatalf("%s opened at %q", app.Slug, session.FrameURL)
			}
			files := []string{session.FrameURL}
			if app.Slug == "frame-check" {
				files = append(files, "/apps-frame/"+ticket+"/ui/inner.html", "/apps-frame/"+ticket+"/ui/app.js")
			}
			for _, file := range files {
				policy := frameHeadersFit(t, site.origin+file)
				if !strings.Contains(policy, "/apps-frame/"+ticket+"/") {
					t.Errorf("%s: the policy doesn't name the frame's own folder: %s", file, policy)
				}
				opened++
			}
		}
	}
	frameHeadersFit(t, site.origin+apiPath+"/document-preview/index.html")

	// An HTML file in a page, in its frame.
	var file struct {
		ID string `json:"id"`
	}
	frameRaw(t, site.origin+apiPath+"/files", workspace, admin.token, "", []byte("<!doctype html><p>Frame check</p>"), &file)
	var html struct {
		FrameURL string `json:"frameUrl"`
	}
	site.call(t, admin.token, http.MethodPost, "/files/"+file.ID+"/html-frame", map[string]any{}).
		want(t, "the HTML file's frame", "", http.StatusOK).into(t, &html)
	frameHeadersFit(t, site.origin+html.FrameURL)

	// An app on the app platform with outside addresses, as its developer
	// writes and packs it, its screen in its frame.
	screen := framePlatformScreen(t, site, admin)
	frameHeadersFit(t, site.origin+screen+"index.html")
	t.Logf("%d app frames' answers, the file preview's, an HTML file's and an app platform screen's under %d bytes of headers",
		opened, frameHeaderLimit)
}

// framePlatformScreen installs an app on the app platform that has rooms and
// reaches two outside addresses directly, made and packed by the program's own
// app commands, and answers the folder its screen's files are under.
func framePlatformScreen(t *testing.T, site *accessSite, admin accessPerson) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "frame-screen")
	packed := filepath.Join(t.TempDir(), "frame-screen.zip")
	run := func(args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), commandWait)
		defer cancel()
		command := exec.CommandContext(ctx, site.program, args...)
		command.Env = environment(site.door)
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("leafen %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("app", "init", folder, "--slug", "frame-screen", "--name", "Frame Screen", "--developer", "Example Labs", "--id", "test.example.framescreen")
	manifestPath := filepath.Join(folder, "leafen-service-app.json")
	manifest := map[string]any{}
	raw, err := os.ReadFile(manifestPath)
	if err == nil {
		err = json.Unmarshal(raw, &manifest)
	}
	if err != nil {
		t.Fatal(err)
	}
	manifest["network"] = map[string]any{"direct": []any{
		map[string]any{"url": "https://tiles.example-maps.example/", "kinds": []string{"img", "connect"}},
		map[string]any{"url": "https://*.cdn.example-fonts.example/", "kinds": []string{"font", "media"}},
	}}
	manifest["realtime"] = map[string]any{"maxParticipants": 8}
	if raw, err = json.Marshal(manifest); err == nil {
		err = os.WriteFile(manifestPath, raw, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	run("app", "build", folder, "-o", packed)
	data, err := os.ReadFile(packed)
	if err != nil {
		t.Fatal(err)
	}
	var installed struct {
		OK bool `json:"ok"`
	}
	frameRaw(t, site.origin+"/a/_platform/api/apps?trust=unsigned", "", admin.token, "application/zip", data, &installed)
	var info struct {
		Files struct {
			Folder string `json:"folder"`
		} `json:"files"`
	}
	if status, err := request(http.MethodGet, site.origin+"/a/frame-screen/_/info", admin.token, nil, &info); err != nil ||
		status != http.StatusOK || !installed.OK || info.Files.Folder == "" {
		t.Fatalf("the app platform's app: installed %v, its screen's folder %q (%d %v)", installed.OK, info.Files.Folder, status, err)
	}
	return info.Files.Folder
}

// framePackage is an app's package as the server read it, to install.
type framePackage struct {
	PackageHash     string `json:"packageHash"`
	PermissionsHash string `json:"permissionsHash"`
}

// install installs a package the administrator agrees to as it asks.
func (s *accessSite) install(t *testing.T, admin accessPerson, pkg framePackage) {
	t.Helper()
	s.call(t, admin.token, http.MethodPost, "/admin/apps/installs", map[string]any{
		"packageHash": pkg.PackageHash, "acceptPermissionsHash": pkg.PermissionsHash,
	}).want(t, "installing "+pkg.PackageHash, "", http.StatusOK)
}

// frameHeadersFit asks for one of the frames' files at frameLongHost, as a
// browser that takes gzip does, and holds the headers of the answer — its
// status line and each header line as they come — under frameHeaderLimit.
// It answers the answer's Content-Security-Policy.
func frameHeadersFit(t *testing.T, address string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = frameLongHost + ":" + req.URL.Port()
	req.Header.Set("Accept-Encoding", "gzip")
	response, err := (&http.Client{Transport: &http.Transport{DisableCompression: true}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	size := len(response.Proto) + len(response.Status) + 3 + 2
	for name, values := range response.Header {
		for _, value := range values {
			size += len(name) + 2 + len(value) + 2
		}
	}
	policy := response.Header.Get("Content-Security-Policy")
	if response.StatusCode != http.StatusOK || policy == "" {
		t.Fatalf("%s: %d, policy %q", address, response.StatusCode, policy)
	}
	if size > frameHeaderLimit {
		t.Errorf("%s: %d bytes of headers, over %d — a reverse proxy with default buffers refuses it: %s", address, size, frameHeaderLimit, policy)
	}
	return policy
}

// frameRaw sends body as it is — a package's file, or a file into the
// workspace as a form when one is named — and reads the answer into into.
func frameRaw(t *testing.T, address, workspace, token, contentType string, body []byte, into any) {
	t.Helper()
	if workspace != "" {
		var form bytes.Buffer
		writer := multipart.NewWriter(&form)
		for field, value := range map[string]string{"requestId": accessRequestID("frame-file"), "workspaceId": workspace} {
			if err := writer.WriteField(field, value); err != nil {
				t.Fatal(err)
			}
		}
		part, err := writer.CreatePart(map[string][]string{
			"Content-Disposition": {`form-data; name="file"; filename="frame-check.html"`}, "Content-Type": {"text/html"},
		})
		if err == nil {
			_, err = part.Write(body)
		}
		if err == nil {
			err = writer.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
		body, contentType = form.Bytes(), writer.FormDataContentType()
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode/100 != 2 || json.Unmarshal(raw, into) != nil {
		t.Fatalf("POST %s: %d %s", address, response.StatusCode, raw)
	}
}

// framePluginPackage is a page plugin's package that declares what makes a
// frame's policy longest: WebAssembly, rooms, and outside addresses of every
// kind, its screen framing a page of its own.
func framePluginPackage(t *testing.T) []byte {
	t.Helper()
	manifest, err := json.Marshal(map[string]any{
		"schema": 1, "id": "test.example.framecheck", "slug": "frame-check", "version": "1.0.0",
		"name": map[string]string{"en": "Frame Check"}, "developer": map[string]string{"name": "Example Labs"},
		"category": "work", "personAccess": "read", "webAssembly": true,
		"surfaces": map[string]any{"fullPage": map[string]string{"entry": "ui/index.html"}},
		"realtime": map[string]any{"maxParticipants": 4},
		"network": map[string]any{"direct": []any{
			map[string]any{"url": "https://tiles.example-maps.example/", "kinds": []string{"img", "connect"}},
			map[string]any{"url": "https://*.cdn.example-fonts.example/", "kinds": []string{"font", "media", "frame"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var packed bytes.Buffer
	writer := zip.NewWriter(&packed)
	for name, data := range map[string]string{
		"leafen-app.json": string(manifest),
		"ui/index.html":   `<!doctype html><meta charset="utf-8"><title>Frame Check</title><iframe src="inner.html"></iframe><script type="module" src="app.js"></script>`,
		"ui/inner.html":   `<!doctype html><meta charset="utf-8"><p>Inner</p>`,
		"ui/app.js":       `document.title = "Frame Check";`,
	} {
		entry, err := writer.Create(name)
		if err == nil {
			_, err = entry.Write([]byte(data))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}
