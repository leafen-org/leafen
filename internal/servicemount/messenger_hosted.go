//go:build !leafen_noapps

package servicemount

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/hostedjs"
	"leafen.org/leafen/internal/platformmount"
	"leafen.org/leafen/leafen-messenger/messenger"
)

// useHosting hands the messenger the server's runner of the JavaScript it is
// handed (internal/hostedjs): the code of the apps whose functions run on
// the server, in children of its own started as the platform's are, so a
// long function holds up no app's screen. A build without apps
// (leafen_noapps) runs no code it is handed and gives the messenger none
// (messenger_hosted_noapps.go).
func useHosting(service *messenger.Service) {
	service.UseHosting(hostedRunner{hostedjs.New(hostedjs.Config{Command: platformmount.WorkerCommand})})
}

// hostedRunner is the runner as the messenger names it.
type hostedRunner struct{ runner *hostedjs.Runner }

func (hosted hostedRunner) Run(ctx context.Context, job messenger.HostedJob) (json.RawMessage, error) {
	run := hostedjs.Job{Modules: modulesOf(job.Modules), Entry: job.Entry, Input: job.Input, Owner: job.Owner, Limit: job.Limit, Log: job.Log}
	if job.Fetch != nil {
		run.Fetch = func(ctx context.Context, request hostedjs.Request) (hostedjs.Response, error) {
			answer, err := job.Fetch(ctx, messenger.HostedRequest{Method: request.Method, URL: request.URL, Header: request.Header, Body: request.Body})
			return hostedjs.Response{Status: answer.Status, Header: answer.Header, Body: answer.Body, URL: answer.URL}, err
		}
	}
	output, err := hosted.runner.Run(ctx, run)
	return output, hostedError(err)
}

func (hosted hostedRunner) Check(ctx context.Context, modules []messenger.HostedModule) error {
	return hostedError(hosted.runner.Check(ctx, modulesOf(modules)))
}

func modulesOf(modules []messenger.HostedModule) []hostedjs.Module {
	made := make([]hostedjs.Module, 0, len(modules))
	for _, module := range modules {
		made = append(made, hostedjs.Module{Name: module.Name, Code: module.Code})
	}
	return made
}

// hostedError is the runner's error as the messenger names it.
func hostedError(err error) error {
	var failed hostedjs.Failed
	switch {
	case errors.As(err, &failed):
		return messenger.HostedFailed{Message: failed.Message, Stack: failed.Stack}
	case errors.Is(err, hostedjs.ErrTimedOut):
		return messenger.ErrHostedTimedOut
	case errors.Is(err, hostedjs.ErrBusy):
		return messenger.ErrHostedBusy
	}
	return err
}
