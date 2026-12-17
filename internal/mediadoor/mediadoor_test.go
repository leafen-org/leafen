package mediadoor

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

const allocate = "\x00\x03\x00\x00\x21\x12\xa4\x42abcdefghijkl"

// keep has calls kept for a test: what each of their connections says first.
func keep(t testing.TB) chan string {
	t.Helper()
	taken := make(chan string, 8)
	t.Cleanup(Open(func(conn net.Conn) {
		defer conn.Close()
		whole := make([]byte, len(allocate))
		_, _ = io.ReadFull(conn, whole)
		taken <- string(whole)
		_, _ = io.WriteString(conn, "a relay")
	}))
	return taken
}

func listen(t testing.TB) net.Listener {
	t.Helper()
	door, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return door
}

// serve has a server of pages answer on a listener, with TLS under Split
// where protocols are given.
func serve(t testing.TB, door net.Listener, handler http.HandlerFunc, secured bool) (*http.Server, string) {
	t.Helper()
	server, address := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}, "http://"+door.Addr().String()
	if secured {
		made := httptest.NewUnstartedServer(nil)
		made.StartTLS()
		config := &tls.Config{Certificates: made.TLS.Certificates, NextProtos: []string{"h2", "http/1.1", TURN}}
		made.Close()
		door, address = tls.NewListener(door, config), "https://"+door.Addr().String()
		Secured(server)
	}
	go func() { _ = server.Serve(Split(door)) }()
	t.Cleanup(func() { _ = server.Close() })
	return server, address
}

func read(t testing.TB, client *http.Client, address string) string {
	t.Helper()
	answer, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	page, err := io.ReadAll(answer.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

// said is how a page came: over which HTTP, and with TLS or not.
func said(response http.ResponseWriter, request *http.Request) {
	_, _ = io.WriteString(response, request.Proto+map[bool]string{true: " secured", false: " plain"}[request.TLS != nil])
}

// plainly is a program that says nothing of what it speaks as TLS begins.
func plainly() *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}}
}

func dialTURN(t *testing.T, conn net.Conn, err error, taken chan string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, part := range []string{allocate[:3], allocate[3:]} {
		if _, err := io.WriteString(conn, part); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case got := <-taken:
		if got != allocate {
			t.Fatalf("what the keeper read: %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the keeper was handed nothing")
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if answer, _ := io.ReadAll(conn); string(answer) != "a relay" {
		t.Fatalf("what the keeper answered: %q", answer)
	}
}

// TestSplit hands what begins as TURN does to the calls' keeper, every byte
// of it, and leaves pages to the server, plain and with TLS: HTTP/2 to who
// speaks it, and what is known of the TLS to who says nothing of it.
func TestSplit(t *testing.T) {
	taken := keep(t)
	plain := listen(t)
	_, address := serve(t, plain, said, false)
	if page := read(t, plainly(), address); page != "HTTP/1.1 plain" {
		t.Fatalf("a page: %q", page)
	}
	conn, err := net.Dial("tcp", plain.Addr().String())
	dialTURN(t, conn, err, taken)

	secured := listen(t)
	_, address = serve(t, secured, said, true)
	if page := read(t, plainly(), address); page != "HTTP/1.1 secured" {
		t.Fatalf("a page for a program that says nothing: %q", page)
	}
	browser := &http.Client{Transport: &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	if page := read(t, browser, address); page != "HTTP/2.0 secured" {
		t.Fatalf("a browser's page: %q", page)
	}
	for _, protocols := range [][]string{nil, {TURN}} {
		conn, err := tls.Dial("tcp", secured.Addr().String(), &tls.Config{InsecureSkipVerify: true, NextProtos: protocols})
		dialTURN(t, conn, err, taken)
	}
}

// given is a listener of what a test gives it.
type given struct {
	net.Listener
	say func(net.Conn, error) (net.Conn, error)
}

func (door *given) Accept() (net.Conn, error) { return door.say(door.Listener.Accept()) }

// TestUntouched has Split be as if it weren't while nobody keeps calls: the
// very connection, the very error; and again once calls are over.
func TestUntouched(t *testing.T) {
	inner, failing := listen(t), errors.New("it fails")
	var last net.Conn
	fails := false
	door := Split(&given{inner, func(conn net.Conn, err error) (net.Conn, error) {
		if last = conn; err == nil && fails {
			_ = conn.Close()
			return nil, failing
		}
		return conn, err
	}})
	t.Cleanup(func() { _ = door.Close() })
	accept := func() (net.Conn, error) {
		t.Helper()
		conn, err := net.Dial("tcp", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return door.Accept()
	}
	if conn, err := accept(); err != nil || conn != last {
		t.Fatalf("not the listener's own: %v %v", conn, err)
	}
	closed := Open(func(net.Conn) {})
	if conn, err := accept(); err != nil || conn == last || Came(conn) != last || !Kept() {
		t.Fatalf("while calls are kept: %v %v", conn, err)
	} else if _, sends := conn.(io.ReaderFrom); !sends {
		t.Fatal("a file isn't sent by the system")
	}
	closed()
	if conn, err := accept(); err != nil || conn != last || Kept() {
		t.Fatalf("once calls are over: %v %v", conn, err)
	}
	fails = true
	if _, err := accept(); err != failing {
		t.Fatalf("not the listener's own error: %v", err)
	}
	_ = door.Close()
	if _, err := door.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("after its end: %v", err)
	}
}

// TestPassingError has the listener fail for a moment, as with too many
// files open: the server hears it, and answers again after.
func TestPassingError(t *testing.T) {
	for _, secured := range []bool{false, true} {
		keep(t)
		inner := listen(t)
		n := 0
		_, address := serve(t, &given{inner, func(conn net.Conn, err error) (net.Conn, error) {
			if n++; err == nil && (n == 2 || n == 3) {
				_ = conn.Close()
				return nil, &net.OpError{Op: "accept", Err: os.NewSyscallError("accept", syscall.EMFILE)}
			}
			return conn, err
		}}, said, secured)
		answers := 0
		for range 6 {
			client := plainly()
			client.Timeout = 5 * time.Second
			if answer, err := client.Get(address); err == nil {
				_ = answer.Body.Close()
				answers++
			}
		}
		if answers != 4 {
			t.Fatalf("with TLS %v: %d answered of the 4 that came after or before", secured, answers)
		}
	}
}

// TestSilent has many connections say nothing: they hold no more than they
// would without Split, and no longer.
func TestSilent(t *testing.T) {
	held := func(split bool) (int, time.Duration) {
		inner := listen(t)
		server := &http.Server{Handler: http.HandlerFunc(said), ReadHeaderTimeout: 400 * time.Millisecond}
		door := net.Listener(inner)
		if split {
			door = Split(inner)
		}
		go func() { _ = server.Serve(door) }()
		defer server.Close()
		time.Sleep(50 * time.Millisecond)
		before, began := runtime.NumGoroutine(), time.Now()
		conns := []net.Conn{}
		for range 200 {
			conn, err := net.Dial("tcp", inner.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			conns = append(conns, conn)
		}
		time.Sleep(150 * time.Millisecond)
		more := runtime.NumGoroutine() - before
		for _, conn := range conns {
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := conn.Read(make([]byte, 1)); errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatal("one that says nothing is never let go")
			}
			_ = conn.Close()
		}
		return more, time.Since(began)
	}
	alone, aloneFor := held(false)
	keep(t)
	with, withFor := held(true)
	if with > alone+5 || withFor > aloneFor+300*time.Millisecond {
		t.Fatalf("with Split %d goroutines for %v, without %d for %v", with, withFor, alone, aloneFor)
	}
}

// TestBegins has a page's server read, through small reads and large, all
// that came, of a connection that only begins as TURN's might.
func TestBegins(t *testing.T) {
	keep(t)
	for _, size := range []int{1, 3, 64} {
		here, there := net.Pipe()
		const words = "\x00\x01 not a call's, and more than a head of it"
		go func() {
			for _, part := range []string{words[:5], words[5:]} {
				_, _ = io.WriteString(there, part)
			}
			_ = there.Close()
		}()
		var all strings.Builder
		if _, err := io.CopyBuffer(struct{ io.Writer }{&all}, struct{ io.Reader }{begin(here)}, make([]byte, size)); err != nil || all.String() != words {
			t.Fatalf("by %d: %q %v", size, all.String(), err)
		}
	}
}
