package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	apiPath     = "/api/leafen/v1"
	mcpPath     = "/api/leafen/mcp"
	serverStart = 90 * time.Second
	commandWait = 90 * time.Second
	requestWait = 30 * time.Second
)

// The tests run side by side (t.Parallel): each starts servers of its own,
// on empty folders or copies of its own, on ports of its own, with what it
// sets in their environment given to them alone — never through this
// process's environment, which every test shares — so a test's data, ports
// and settings meet no other's. A run takes about as long as its longest
// test, or as its tests' work spread over the computer's processors, not all
// of their times added up. go test's -parallel says how many run at once
// (the computer's processors, by default).

// built is the server program built from this checkout, once for every
// test of the run; TestMain takes it away when they end.
var built struct {
	once      sync.Once
	dir, path string
	err       error
}

// TestMain runs the tests and then takes away the program they built, if
// they built one.
func TestMain(m *testing.M) {
	code := m.Run()
	if built.dir != "" {
		_ = os.RemoveAll(built.dir)
	}
	os.Exit(code)
}

// program is the server program the walk runs: LEAFEN_SMOKE_BINARY (a
// relative path from the repository's root, as dist/leafen), or one built
// from this checkout once, into a folder of the run's own.
func program(t *testing.T) string {
	t.Helper()
	// go test runs in the package's folder, two below the root.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if named := strings.TrimSpace(os.Getenv("LEAFEN_SMOKE_BINARY")); named != "" {
		path := named
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("LEAFEN_SMOKE_BINARY: %v", err)
		}
		return path
	}
	built.once.Do(func() { built.path, built.err = buildProgram(root) })
	if built.err != nil {
		t.Fatal(built.err)
	}
	return built.path
}

// buildProgram builds the server program from the checkout at root.
func buildProgram(root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "web", "dist", "index.html")); err != nil {
		return "", fmt.Errorf("no web build in %s: run npm --prefix web run build first, or name a built program with LEAFEN_SMOKE_BINARY",
			filepath.Join(root, "web", "dist"))
	}
	dir, err := os.MkdirTemp("", "leafen-smoke-")
	if err != nil {
		return "", err
	}
	built.dir = dir
	out := filepath.Join(dir, "leafen")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	build := exec.Command("go", "build", "-ldflags=-s -w", "-o", out, "./cmd/leafen")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("building the server program: %v\n%s", err, output)
	}
	return out, nil
}

// smokePorts lends out the ports the tests serve on: the pairs
// LEAFEN_SMOKE_PORTS names, each to one test at a time, or free loopback
// ports, none twice in a run.
var smokePorts struct {
	once sync.Once
	// named holds the named pairs no test holds now; nil when none are named.
	named chan [2]int
	err   error

	sync.Mutex
	// given are the free ports handed out so far.
	given map[int]bool
}

// ports are the server's port and its tunnel door's, the test's own until
// it ends: a pair LEAFEN_SMOKE_PORTS names, which a test waits for while
// others hold every one, or two free loopback ports.
func ports(t *testing.T) (int, int) {
	t.Helper()
	smokePorts.once.Do(func() { smokePorts.named, smokePorts.err = namedPorts(os.Getenv("LEAFEN_SMOKE_PORTS")) })
	if smokePorts.err != nil {
		t.Fatal(smokePorts.err)
	}
	if smokePorts.named != nil {
		pair := <-smokePorts.named
		// Registered before the test's servers, it runs after their stops.
		t.Cleanup(func() { smokePorts.named <- pair })
		return pair[0], pair[1]
	}
	return freePort(t), freePort(t)
}

// namedPorts reads LEAFEN_SMOKE_PORTS: "<http port>,<door port>", or more
// pairs in a row ("<http>,<door>,<http>,<door>…") for tests that run at once.
func namedPorts(named string) (chan [2]int, error) {
	named = strings.TrimSpace(named)
	if named == "" {
		return nil, nil
	}
	refused := fmt.Errorf("LEAFEN_SMOKE_PORTS is \"<http port>,<door port>\", or more such pairs in a row for tests "+
		"that run at once, not %q", named)
	fields := strings.Split(named, ",")
	if len(fields)%2 != 0 {
		return nil, refused
	}
	pairs := make(chan [2]int, len(fields)/2)
	for index := 0; index < len(fields); index += 2 {
		first, err1 := strconv.Atoi(strings.TrimSpace(fields[index]))
		second, err2 := strconv.Atoi(strings.TrimSpace(fields[index+1]))
		if err1 != nil || err2 != nil {
			return nil, refused
		}
		pairs <- [2]int{first, second}
	}
	return pairs, nil
}

// freePort is a loopback port free as it is picked that no test of the run
// was given before.
func freePort(t *testing.T) int {
	t.Helper()
	smokePorts.Lock()
	defer smokePorts.Unlock()
	if smokePorts.given == nil {
		smokePorts.given = map[int]bool{}
	}
	// Each port asked for stays held until one is found, so the system
	// doesn't answer the same one again.
	var held []net.Listener
	defer func() {
		for _, listener := range held {
			listener.Close()
		}
	}()
	for {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, listener)
		if port := listener.Addr().(*net.TCPAddr).Port; !smokePorts.given[port] {
			smokePorts.given[port] = true
			return port
		}
	}
}

// environment is what the server and its commands run with: no browser to
// open and no update check, so the walk asks nothing of the network; and
// env (NAME=value), what the test sets for this one.
func environment(door int, env ...string) []string {
	return append(append(os.Environ(),
		"LEAFEN_SETUP_OPEN_MODE=print",
		"LEAFEN_UPDATE_CHECK=off",
		"LEAFEN_TUNNEL_DOOR_PORT="+strconv.Itoa(door),
	), env...)
}

// server is one run of `leafen serve` on a data folder.
type server struct {
	origin string
	log    string
	cmd    *exec.Cmd
	exited chan error
	once   sync.Once
}

// serve starts the program on dir, with env (NAME=value) added to its
// environment, and waits until its health answers ok. It runs until stopped
// or until the walk (owner) ends.
func serve(t, owner *testing.T, program, dir string, port, door int, env ...string) *server {
	t.Helper()
	logFile, err := os.Create(dir + ".log")
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	address := "127.0.0.1:" + strconv.Itoa(port)
	s := &server{origin: "http://" + address, log: logFile.Name(), exited: make(chan error, 1)}
	s.cmd = exec.Command(program, "--dir", dir, "serve", "--http", address)
	s.cmd.Env = environment(door, env...)
	s.cmd.Stdout, s.cmd.Stderr = logFile, logFile
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { s.exited <- s.cmd.Wait() }()
	owner.Cleanup(func() {
		s.stop()
		if owner.Failed() {
			s.showLog(owner)
		}
	})
	deadline := time.Now().Add(serverStart)
	for {
		var health struct {
			Status string `json:"status"`
		}
		if status, err := request(http.MethodGet, s.origin+apiPath+"/health", "", nil, &health); err == nil &&
			status == http.StatusOK && health.Status == "ok" {
			return s
		}
		select {
		case err := <-s.exited:
			s.exited <- err
			t.Fatalf("the server stopped before it answered: %v", err)
		case <-time.After(250 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server's health didn't answer ok within %s", serverStart)
		}
	}
}

// stop ends the server as a person's Ctrl-C does, and waits for it.
func (s *server) stop() {
	s.once.Do(func() {
		_ = s.cmd.Process.Signal(os.Interrupt)
		select {
		case <-s.exited:
		case <-time.After(30 * time.Second):
			_ = s.cmd.Process.Kill()
			<-s.exited
		}
	})
}

// showLog puts the end of the server's log beside a failure.
func (s *server) showLog(t *testing.T) {
	raw, err := os.ReadFile(s.log)
	if err != nil {
		return
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) > 60 {
		lines = lines[len(lines)-60:]
	}
	t.Logf("the end of the server's log (%s):\n%s", s.log, strings.Join(lines, "\n"))
}

// tryLeafen runs one of the program's commands on dir and answers what it
// printed; a command that fails answers what it said as the error.
func tryLeafen(program, dir string, door int, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandWait)
	defer cancel()
	command := exec.CommandContext(ctx, program, append([]string{"--dir", dir}, args...)...)
	command.Env = environment(door)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return stdout.String(), fmt.Errorf("leafen %s: %w\n%s%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String(), nil
}

// leafen is tryLeafen failing the step when the command fails.
func leafen(t *testing.T, program, dir string, door int, args ...string) string {
	t.Helper()
	out, err := tryLeafen(program, dir, door, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// leafenJSON runs a command that prints JSON and reads it into into.
func leafenJSON(t *testing.T, program, dir string, door int, into any, args ...string) {
	t.Helper()
	readJSON(t, leafen(t, program, dir, door, args...), into, args...)
}

// readJSON reads what a command printed as JSON into into.
func readJSON(t *testing.T, out string, into any, args ...string) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), into); err != nil {
		t.Fatalf("leafen %s printed no JSON: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// request sends one HTTP request, with the key as its bearer when there is
// one, and reads a JSON answer into into.
func request(method, url, key string, body, into any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return response.StatusCode, err
	}
	if into != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, into); err != nil {
			return response.StatusCode, fmt.Errorf("%s %s answered %d with no JSON: %v: %.300s", method, url, response.StatusCode, err, raw)
		}
	}
	return response.StatusCode, nil
}

// api calls the native API with the agent's key and fails the step unless
// it answers one of the statuses wanted.
func api(t *testing.T, origin, key, method, path string, body, into any, wanted ...int) {
	t.Helper()
	status, err := request(method, origin+apiPath+path, key, body, into)
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range wanted {
		if status == each {
			return
		}
	}
	t.Fatalf("%s %s answered %d, not %v", method, path, status, wanted)
}

// bearer adds the agent's key to every MCP request, as an agent's MCP
// settings do.
type bearer struct {
	key  string
	next http.RoundTripper
}

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.key)
	return b.next.RoundTrip(req)
}

// connectMCP connects to the server's MCP as an agent with its key.
func connectMCP(t *testing.T, address, key string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "leafen-smoke", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             address,
		HTTPClient:           &http.Client{Transport: bearer{key: key, next: http.DefaultTransport}, Timeout: requestWait},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connecting to %s: %v", address, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// fetchPage reads a page as an agent does, with leafen_fetch called by its
// name (the core list leaves it out), answering its title and its content
// as text.
func fetchPage(t *testing.T, session *mcp.ClientSession, pageID string) (string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "leafen_fetch", Arguments: map[string]any{"id": pageID}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("leafen_fetch refused: %s", toolText(result))
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("leafen_fetch answered %s: %v", raw, err)
	}
	return page.Title, page.Content
}

func toolText(result *mcp.CallToolResult) string {
	var words []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			words = append(words, text.Text)
		}
	}
	return strings.Join(words, "\n")
}
