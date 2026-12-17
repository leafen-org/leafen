package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	v3 "leafen.org/leafen/internal/drive/v3"
)

// What the server asks the drive of its people: how they stand in the
// family's organization, what one is asked before an app or an agent acts
// for them, and the invitations mailed to people with no account here.

// Standings is how the server's accounts stand in the family's organization,
// which the drive's administrators keep (directory.Standings).
func (service *Service) Standings() account.Standings {
	if service.config.Directory == nil {
		return account.Standings{}
	}
	return service.config.Directory.Standings()
}

// AppQuestion words what a person is asked before an app of theirs does in
// the drive what v3.AppRule says is asked about, or their agent what
// v3.AgentAsks says is.
func (service *Service) AppQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	if !service.ready() {
		return account.AppQuestion{}, errors.New("drive: its file isn't open")
	}
	if directoryAt.Hold(request.URL.Path) {
		if refused, err := service.directoryRefuses(request); refused != nil || err != nil {
			return account.AppQuestion{}, errors.Join(refused, err)
		}
	}
	return service.api.AppQuestion(request, language)
}

// directoryRefuses tries a change of the organization's, which writes
// nothing, and is what it would be refused with: no one is asked for a yes
// that leads nowhere.
func (service *Service) directoryRefuses(request *http.Request) (error, error) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	tried := request.Clone(directory.Trying(request.Context()))
	tried.Body = io.NopCloser(bytes.NewReader(body))
	answer := &triedAnswer{header: http.Header{}}
	service.console.ServeHTTP(answer, tried)
	if answer.status < http.StatusBadRequest {
		return nil, nil
	}
	if answer.status >= http.StatusInternalServerError {
		return nil, fmt.Errorf("drive: the directory answered %d to a change tried", answer.status)
	}
	return account.AppRefusal{Status: answer.status, Body: json.RawMessage(answer.body.Bytes())}, nil
}

// triedAnswer keeps the answer to a change that is only tried.
type triedAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (tried *triedAnswer) Header() http.Header { return tried.header }

func (tried *triedAnswer) WriteHeader(status int) {
	if tried.status == 0 {
		tried.status = status
	}
}

func (tried *triedAnswer) Write(content []byte) (int, error) { return tried.body.Write(content) }

// Invitations is what the server asks and tells the drive of the
// invitations it mails to people with no account here (app.Service's
// Invitations). While its file isn't open the drive answers for none: no one
// comes in by a link then, and one who came is told of again as they open it.
func (service *Service) Invitations() account.Invitations {
	api := func() (*v3.API, error) {
		if !service.ready() {
			return nil, errors.New("drive: its file isn't open")
		}
		return service.api, nil
	}
	return account.Invitations{
		Waits: func(ctx context.Context, id string) (bool, error) {
			made, err := api()
			if err != nil {
				return false, err
			}
			return made.Invitations().Waits(ctx, id)
		},
		Arrived: func(ctx context.Context, arrival account.Arrival) error {
			made, err := api()
			if err != nil {
				return err
			}
			return made.Invitations().Arrived(ctx, arrival)
		},
	}
}
