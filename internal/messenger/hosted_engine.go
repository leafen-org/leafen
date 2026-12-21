package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

// The engine the code of an app whose functions run on the server
// (function_runtime "slack") runs in, handed to the messenger by the program
// (UseHosting): the server's one runner of code it is handed, which shuts
// it in with no files, no network and no environment of its own. The
// messenger names nothing of it: a build that runs no code it is handed has
// none, and the messenger then answers as a server that runs no app's code.

// HostedModule is one ES module of a run, read once the run's turn came.
type HostedModule struct {
	Name string
	Code func() ([]byte, error)
}

// HostedRequest is a request the code sends, and HostedResponse its answer:
// a body read by the engine to its limit, and closed.
type HostedRequest struct {
	Method, URL string
	Header      http.Header
	Body        []byte
}

type HostedResponse struct {
	Status int
	Header http.Header
	Body   io.ReadCloser
	// URL is where the answer came from, after its redirects; "" for the
	// request's own address.
	URL string
}

// HostedJob is one run: the entry's default function, called with the input.
type HostedJob struct {
	Modules []HostedModule
	Entry   string
	Input   json.RawMessage
	// Owner is whose run it is, for one's many not to take every place.
	Owner string
	Limit time.Duration
	// Fetch is the code's one way out, and Log its console.
	Fetch func(ctx context.Context, request HostedRequest) (HostedResponse, error)
	Log   func(level, text string)
}

// HostedRunner runs jobs. A run's own errors are HostedFailed, one past its
// time ErrHostedTimedOut and one whose turn didn't come ErrHostedBusy.
type HostedRunner interface {
	Run(ctx context.Context, job HostedJob) (json.RawMessage, error)
	// Check reads modules as a run would, running nothing of them.
	Check(ctx context.Context, modules []HostedModule) error
}

// HostedFailed is what the code threw, as it words itself, and where.
type HostedFailed struct{ Message, Stack string }

func (failed HostedFailed) Error() string { return failed.Message }

var (
	ErrHostedTimedOut = errors.New("the code ran past its time")
	ErrHostedBusy     = errors.New("the server runs as much code as it can at once")
)

// UseHosting hands the messenger the runner of its apps' code; until it
// does, no app's code is deployed or run.
func (service *Service) UseHosting(runner HostedRunner) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.hosting = runner
}

func (service *Service) hostingRunner() HostedRunner {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.hosting
}
