//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/commandline"
	"leafen.org/leafen/internal/tryapps"
)

// The server `leafen app dev` starts on this computer: this program again,
// serving a folder of its own on the loopback. A page plugin is tried on an
// ordinary one; an app on the app platform on one started to try apps
// (internal/tryapps), which the platform's command asks for (StartTryServer).

// launchedDevServer is such a server, once its program was started.
type launchedDevServer struct {
	dev *appDevServer
	// address is its host and port, setupCode what opens its first setup, and log its log's file.
	address, setupCode, log string
	exited                  <-chan error
	stop                    func()
}

// launchAppDevServer starts one on the data folder within data, at port or a
// free one, with flags beside its own.
func launchAppDevServer(ctx context.Context, data string, port int, flags ...string) (*launchedDevServer, error) {
	if port == 0 {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		port = listener.Addr().(*net.TCPAddr).Port
		_ = listener.Close()
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(filepath.Join(data, "server.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	address := "127.0.0.1:" + strconv.Itoa(port)
	server := exec.Command(executable, append([]string{"--dir", filepath.Join(data, "data"), "serve", "--http", address}, flags...)...)
	server.Stdout, server.Stderr = logFile, logFile
	commandline.NoConsoleWindow(server)
	// The throwaway server opens its first setup to this command's own code.
	setupCode := appDevPassword()
	server.Env = append(os.Environ(), "LEAFEN_PUBLIC_URL=http://"+address, "LEAFEN_SETUP_OPEN_MODE=print", setupCodeEnv+"="+setupCode)
	if err := server.Start(); err != nil {
		_ = logFile.Close()
		return nil, err
	}
	// How it ended is told once, and that it did to whoever asks after.
	exited := make(chan error, 1)
	go func() {
		exited <- server.Wait()
		close(exited)
	}()
	return &launchedDevServer{dev: &appDevServer{base: "http://" + address + apiRoot, client: &http.Client{Timeout: 60 * time.Second}},
		address: address, setupCode: setupCode, log: logFile.Name(), exited: exited, stop: func() {
			defer logFile.Close()
			_ = server.Process.Signal(os.Interrupt)
			select {
			case <-exited:
			case <-time.After(5 * time.Second):
				_ = server.Process.Kill()
				<-exited
			}
		}}, nil
}

// up waits until the server answers.
func (dev *appDevServer) up(ctx context.Context, exited <-chan error) error {
	deadline := time.Now().Add(90 * time.Second)
	for {
		response, err := dev.client.Get(dev.base + "/health")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-exited:
			return fmt.Errorf("the throwaway server didn't start: %v", err)
		case <-time.After(300 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return errors.New("the throwaway server didn't answer in 90 seconds")
		}
	}
}

// StartTryServer starts a server to try apps on, for the app platform's
// `leafen app dev` (internal/platformmount): with a made-up administrator the
// first time, and as the one before on a folder it was started on already.
func StartTryServer(ctx context.Context, start tryapps.Start) (*tryapps.Started, error) {
	launched, err := launchAppDevServer(ctx, start.Folder, start.Port, "--"+tryapps.Flag)
	if err != nil {
		return nil, err
	}
	dev, person := launched.dev, start.Administrator
	if person.Email == "" {
		person = tryapps.Person{Email: "developer@example.test", Password: appDevPassword()}
		err = dev.start(ctx, launched.exited, person.Email, person.Password, launched.setupCode)
		person.ID = dev.person
	} else if err = dev.up(ctx, launched.exited); err == nil {
		dev.token = person.Token
	}
	if err != nil {
		launched.stop()
		return nil, fmt.Errorf("%w%s (the server's log is %s)", err, lastLine(launched.log), launched.log)
	}
	person.Token = dev.token
	return &tryapps.Started{Address: "http://" + launched.address, Log: launched.log, Administrator: person, Exited: launched.exited, Stop: launched.stop}, nil
}

// lastLine is what a server that didn't start said last, "" for nothing.
func lastLine(log string) string {
	said, err := os.ReadFile(log)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(said)), "\n")
	if last := lines[len(lines)-1]; last != "" {
		return ": " + last
	}
	return ""
}
