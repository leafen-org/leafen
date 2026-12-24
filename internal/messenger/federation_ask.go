package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What another server answers takes room counted against that server
// (federation_sizes.go) as it is read, and keeps it for as long as it is in
// use here: through the request being answered here that asked for it, or
// the copy's page being filled, however long that goes on once the answer
// is read (usingAnswers). It is read once, into the shape it is used in.

// errAnswerShape is an answer that is JSON, but not of the shape asked for.
var errAnswerShape = errors.New("messenger: an answer not of the shape asked for")

// federate sends another server a signed request and reads its JSON answer:
// nil where none came.
func (w *web) federate(ctx context.Context, data *store.Store, to, op string, job any) (map[string]any, error) {
	var answer map[string]any
	err := w.federateInto(ctx, data, to, op, job, &answer)
	return answer, err
}

// federateInto sends another server a signed request and reads its JSON
// answer into what it is used as; a refusal is read into it too, as far as
// it fits, and errAnswerShape is an answer that says it is fine but is not
// of that shape.
func (w *web) federateInto(ctx context.Context, data *store.Store, to, op string, job, into any) error {
	size, said := sizeOf(op), bytes.Buffer{}
	// The marks of a message's text (<, >, &) go as they are: escaped, they
	// would be six times as long.
	writer := json.NewEncoder(&said)
	writer.SetEscapeHTML(false)
	if err := writer.Encode(job); err != nil {
		return err
	}
	body := said.Bytes()
	if int64(len(body)) > size.asked {
		return slackapi.Refuse("too_large")
	}
	if code := w.plainWith(to); code != "" {
		return plainRefusal(code)
	}
	// One that takes the request and never answers isn't waited for longer.
	asking, cancel := context.WithCancel(ctx)
	defer cancel()
	waiting := time.AfterFunc(askWait+time.Duration(len(body)/askPace)*time.Second, cancel)
	defer waiting.Stop()
	request, err := w.signedRequest(asking, data, http.MethodPost, to, op, body)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := w.clientFor(asking, data, to).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	waiting.Reset(askWait + time.Duration(max(response.ContentLength, 1<<20)/askPace)*time.Second)
	held := w.answersRooms.hold(to)
	read, err := held.read(asking, response.Body, response.ContentLength, size.answered)
	if err == nil {
		err = w.checkAnswer(asking, data, to, request, response.Header, read)
	}
	if err == nil {
		// Read whole, it is waited for no longer but for room.
		waiting.Reset(askWait)
		err = held.toDecode(asking, read)
	}
	if err != nil {
		held.letGo()
	}
	switch {
	case errors.Is(err, errTooLarge):
		return slackapi.Refuse("too_large")
	case errors.Is(err, errTooMany):
		return slackapi.Refuse("ratelimited")
	case err != nil:
		return err
	}
	defer keepAnswer(ctx, held)
	var status struct{ OK, Error any }
	if err := json.Unmarshal(read, &status); err != nil {
		return fmt.Errorf("messenger: %s answered %d, not JSON", to, response.StatusCode)
	}
	shaped := json.Unmarshal(read, into)
	if ok, _ := status.OK.(bool); !ok {
		code, _ := status.Error.(string)
		if code == plainHere || code == plainThere {
			told := map[string]any{}
			_ = json.Unmarshal(read, &told)
			return w.heardPlain(ctx, data, to, code, told)
		}
		return &slackapi.Error{Code: code}
	}
	if shaped != nil {
		return errAnswerShape
	}
	return nil
}
