package hostedjs

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"leafen.org/leafen/internal/appengine"
)

// outside is what a run reaches: the host function's questions (web.js),
// answered one at a time. A request goes on beside the code and its answer is
// taken by the next wait, so several go at once. Its questions come one at a
// time, so what it keeps needs no lock; only answers and large are shared
// with the requests going.
//
// What the server holds of a run's requests and answers is bounded, whatever
// the code sends: atOnce requests, counted until their answers are taken, of
// which one at a time is larger than small, and one answer at a time read
// past it. That is some 35 MB a run, and about as much again while one is
// passed to the code; as many runs go at once as the runner has children.
// The requests past that wait in web.js, in the code's own memory.
type outside struct {
	ctx     context.Context
	stop    context.CancelFunc
	job     Job
	answers chan fetched
	// going are the requests not yet answered, with the way to give each up,
	// and held how many there are, those given up too until they end.
	going map[int64]context.CancelFunc
	held  int
	// largeSent is the one request going that is larger than small, or 0, and
	// large the place of the one answer that is.
	largeSent int64
	large     chan struct{}
	sent      int
	// lines and bytes are what the log took so far.
	lines, bytes int
}

// fetched is a request's answer, or why it has none.
type fetched struct {
	id       int64
	response Response
	body     []byte
	// large says it holds the place of the one large answer.
	large bool
	err   error
}

const (
	// atOnce is how many requests of a run go at once, and small the most a
	// request or an answer is beside others; web.js holds the rest by the
	// same two (MOST, SMALL).
	atOnce, small = 8, 1 << 20
	// maxLines and maxLogged bound what one run logs, and maxLine one line.
	maxLines, maxLogged, maxLine = 1000, 1 << 20, 16 << 10
)

func newOutside(ctx context.Context, job Job) *outside {
	run := &outside{job: job, answers: make(chan fetched, atOnce), going: map[int64]context.CancelFunc{}, large: make(chan struct{}, 1)}
	run.ctx, run.stop = context.WithCancel(ctx)
	return run
}

// end gives up what the run asked for and didn't wait for.
func (run *outside) end() { run.stop() }

// question is what web.js asks the host.
type question struct {
	Op      string      `json:"op"`
	ID      int64       `json:"id"`
	Method  string      `json:"method"`
	URL     string      `json:"url"`
	Headers [][2]string `json:"headers"`
	MS      int64       `json:"ms"`
	Level   string      `json:"level"`
	Text    string      `json:"text"`
	Hash    string      `json:"hash"`
	Key     []int       `json:"key"`
}

// answered is a request's answer as web.js reads it; its bytes go beside it.
type answered struct {
	ID         int64       `json:"id"`
	Status     int         `json:"status,omitempty"`
	StatusText string      `json:"statusText,omitempty"`
	URL        string      `json:"url,omitempty"`
	Headers    [][2]string `json:"headers,omitempty"`
	Error      string      `json:"error,omitempty"`
	// Gone is a request given up that has ended.
	Gone    bool   `json:"gone,omitempty"`
	Refused string `json:"refused,omitempty"`
}

// answer answers one question: a head in JSON after its length, then bytes.
func (run *outside) answer(ctx context.Context, payload []byte) ([]byte, error) {
	parts, asked := payload, question{}
	if len(parts) < 4 || int(binary.LittleEndian.Uint32(parts)) > len(parts)-4 {
		return nil, errors.New("the question doesn't read")
	}
	end := 4 + int(binary.LittleEndian.Uint32(parts))
	if err := json.Unmarshal(parts[4:end], &asked); err != nil {
		return nil, errors.New("the question doesn't read")
	}
	head, body := run.asked(ctx, asked, parts[end:])
	if err := run.ctx.Err(); err != nil {
		return nil, appengine.EndRun(err)
	}
	encoded, err := json.Marshal(head)
	if err != nil {
		return nil, err
	}
	return append(pack(encoded), body...), nil
}

func (run *outside) asked(ctx context.Context, asked question, body []byte) (answered, []byte) {
	switch asked.Op {
	case "fetch":
		return answered{Refused: run.fetch(ctx, asked, body)}, nil
	case "abort":
		if give := run.going[asked.ID]; give != nil {
			give()
			delete(run.going, asked.ID)
		}
		return answered{}, nil
	case "wait":
		return run.wait(ctx, asked.MS)
	case "log":
		run.log(asked.Level, asked.Text)
		return answered{}, nil
	case "digest":
		made := map[string]func() hash.Hash{"SHA-1": sha1.New, "SHA-256": sha256.New, "SHA-384": sha512.New384, "SHA-512": sha512.New}[asked.Hash]
		if made == nil {
			return answered{Refused: "no hash " + asked.Hash}, nil
		}
		sum := made()
		if asked.Key != nil {
			key := make([]byte, len(asked.Key))
			for index, each := range asked.Key {
				key[index] = byte(each)
			}
			sum = hmac.New(made, key)
		}
		_, _ = sum.Write(body)
		return answered{}, sum.Sum(nil)
	}
	return answered{Refused: "the host answers no " + asked.Op}, nil
}

// fetch starts a request, or says why not.
func (run *outside) fetch(ctx context.Context, asked question, body []byte) string {
	if run.sent++; run.sent > MaxFetches {
		return fmt.Sprintf("one run sends at most %d requests", MaxFetches)
	}
	if len(body) > MaxFetchBody {
		return fmt.Sprintf("a request sends at most %d MB", MaxFetchBody>>20)
	}
	if run.held == atOnce || len(body) > small && run.largeSent != 0 {
		return "too many requests at once"
	}
	request := Request{Method: asked.Method, URL: asked.URL, Header: http.Header{}, Body: body}
	for _, header := range asked.Headers {
		request.Header.Add(header[0], header[1])
	}
	// The question's ctx ends with the run's time, the run's own with the run.
	deadline, timed := ctx.Deadline()
	going, give := context.WithCancel(run.ctx)
	if timed {
		going, give = context.WithDeadline(run.ctx, deadline)
	}
	run.going[asked.ID] = give
	run.held++
	if len(body) > small {
		run.largeSent = asked.ID
	}
	go func() {
		defer give()
		came := fetched{id: asked.ID}
		// What answering it does wrong ends the request, never the server.
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("a hosted run's request panicked", "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()))
				came.err = errors.New("the request stopped on a defect of the server's")
			}
			run.answers <- came
		}()
		if run.job.Fetch == nil {
			came.err = errors.New("this code reaches nothing outside")
			return
		}
		if came.response, came.err = run.job.Fetch(going, request); came.err == nil && came.response.Body != nil {
			defer came.response.Body.Close()
			came.body, came.large, came.err = run.read(going, came.response.Body)
		}
	}()
	return ""
}

// read reads an answer's body: past small only in the place of the one large
// answer, which is free again once the code took the one before.
func (run *outside) read(ctx context.Context, body io.Reader) (read []byte, large bool, err error) {
	if read, err = io.ReadAll(io.LimitReader(body, small+1)); err != nil || len(read) <= small {
		return read, false, err
	}
	select {
	case run.large <- struct{}{}:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	rest, err := io.ReadAll(io.LimitReader(body, MaxFetchBody+1-int64(len(read))))
	if read = append(read, rest...); err == nil && len(read) > MaxFetchBody {
		err = fmt.Errorf("the answer is larger than %d MB", MaxFetchBody>>20)
	}
	if err != nil {
		read = nil
	}
	return read, true, err
}

// taken is an answer out of the server's hands.
func (run *outside) taken(came fetched) {
	run.held--
	if run.largeSent == came.id {
		run.largeSent = 0
	}
	if came.large {
		<-run.large
	}
}

// wait waits for the next answer, ms at most (below 0: as long as it takes);
// an answer with no id says the time passed first.
func (run *outside) wait(ctx context.Context, ms int64) (answered, []byte) {
	var passed <-chan time.Time
	if ms >= 0 {
		timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer timer.Stop()
		passed = timer.C
	}
	select {
	case came := <-run.answers:
		run.taken(came)
		if run.going[came.id] == nil {
			return answered{ID: came.id, Gone: true}, nil
		}
		delete(run.going, came.id)
		return said(came)
	case <-passed:
		return answered{}, nil
	case <-ctx.Done():
		return answered{Refused: "the code's time is up"}, nil
	}
}

func said(came fetched) (answered, []byte) {
	if came.err != nil {
		return answered{ID: came.id, Error: came.err.Error()}, nil
	}
	head := answered{ID: came.id, Status: came.response.Status, StatusText: http.StatusText(came.response.Status), URL: came.response.URL}
	for name, values := range came.response.Header {
		for _, value := range values {
			head.Headers = append(head.Headers, [2]string{name, value})
		}
	}
	return head, came.body
}

// log passes a line on, until the run has logged all it may.
func (run *outside) log(level, text string) {
	if run.job.Log == nil || run.lines > maxLines {
		return
	}
	if len(text) > maxLine {
		text = strings.ToValidUTF8(text[:maxLine], "") + "…"
	}
	run.lines++
	run.bytes += len(text)
	if run.lines > maxLines || run.bytes > maxLogged {
		run.lines = maxLines + 1
		level, text = "warn", "The run logged more than is kept; what came after isn't here."
	}
	run.job.Log(level, text)
}
