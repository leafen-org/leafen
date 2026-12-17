//go:build unix

package mediadoor

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// BenchmarkFile sends a large file by HTTP without Split, with it while
// nobody keeps calls, and while they are kept.
func BenchmarkFile(b *testing.B) {
	const size = 256 << 20
	at := filepath.Join(b.TempDir(), "file")
	file, err := os.Create(at)
	if err != nil {
		b.Fatal(err)
	}
	if err := file.Truncate(size); err != nil {
		b.Fatal(err)
	}
	_ = file.Close()
	for _, how := range []string{"alone", "split", "kept"} {
		b.Run(how, func(b *testing.B) {
			if how == "kept" {
				keep(b)
			}
			door := listen(b)
			server, address := &http.Server{Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) { http.ServeFile(response, request, at) })}, "http://"+door.Addr().String()
			if how != "alone" {
				door = Split(door)
			}
			go func() { _ = server.Serve(door) }()
			defer server.Close()
			b.SetBytes(size)
			var before, after syscall.Rusage
			_ = syscall.Getrusage(syscall.RUSAGE_SELF, &before)
			for b.Loop() {
				answer, err := http.Get(address)
				if err != nil {
					b.Fatal(err)
				}
				_, _ = io.Copy(io.Discard, answer.Body)
				_ = answer.Body.Close()
			}
			_ = syscall.Getrusage(syscall.RUSAGE_SELF, &after)
			b.ReportMetric(float64(after.Stime.Nano()-before.Stime.Nano()+after.Utime.Nano()-before.Utime.Nano())/1e6/float64(b.N), "cpu-ms/op")
		})
	}
}
