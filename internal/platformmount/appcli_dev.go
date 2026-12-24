//go:build !leafen_noapps

package platformmount

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leafen.org/leafen/internal/commandline"
	"leafen.org/leafen/internal/tryapps"
)

// `leafen app dev <folder>` tries an app on a Leafen of its own on this
// computer, started to try apps (internal/tryapps): the apps' clock can be put
// ahead there and nothing it sends leaves. It makes two people up, installs the
// app with everything it asks for open and people with no account let in, and
// installs it again whenever its files change. `leafen app try` (appcli_try.go)
// asks that server from another terminal.
//
// What it needs to ask it — its address and the made-up people's sign-ins — is
// in the server's folder, and a note of where that is in this computer's cache,
// by the app's folder: nothing is written among the app's own files.

// devState is a server `leafen app dev` started.
type devState struct {
	App     string               `json:"app"`
	Address string               `json:"address"`
	Slug    string               `json:"slug"`
	People  map[string]devPerson `json:"people"`
	devInstall
	folder string
	tried  devTried
	// printed is the last run `leafen app dev` said.
	printed int
}

type devPerson struct {
	Name string `json:"name"`
	tryapps.Person
}

// The two people a server has: who set it up and installed the app, and one more who uses it.
const (
	devMaker     = "developer"
	devColleague = "colleague"
	devGuest     = "guest"
)

// devApp is `leafen app dev` of an app on the app platform.
func devApp(program Program, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("app dev", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	port := flags.Int("port", 0, "")
	data := flags.String("data", "", "")
	keep := flags.Bool("keep", false, "")
	folders, err := argumentsOf(flags, args)
	if err != nil || len(folders) > 1 {
		return errors.New("usage: " + program.Command("app dev [folder] [--port N] [--data <folder to keep it in>]"))
	}
	if program.StartServer == nil {
		return errors.New("this program starts no server")
	}
	folder, err := filepath.Abs(append(folders, ".")[0])
	if err != nil {
		return err
	}
	kept := *data
	if kept == "" {
		if kept, err = os.MkdirTemp("", "leafen-app-dev-"); err != nil {
			return err
		}
		if !*keep {
			defer os.RemoveAll(kept)
		}
	} else if kept, err = filepath.Abs(kept); err != nil {
		return err
	} else if err := os.MkdirAll(kept, 0o700); err != nil {
		return err
	}
	state := devState{folder: kept}
	if err := state.read(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	ctx, stop := commandline.StopContext(context.Background())
	defer stop()
	server, err := program.StartServer(ctx, tryapps.Start{Folder: kept, Port: *port, Administrator: state.People[devMaker].Person})
	if err != nil {
		return err
	}
	defer server.Stop()
	first := state.People == nil
	state.App, state.Address = folder, server.Address
	if first {
		state.People = map[string]devPerson{devMaker: {Name: "Developer", Person: server.Administrator}}
		colleague, err := state.makeColleague(filepath.Join(kept, "data"))
		if err != nil {
			return fmt.Errorf("the second person wasn't made: %w (the server's log is %s)", err, server.Log)
		}
		state.People[devColleague] = colleague
	} else {
		// A sign-in kept from the time before may have run out.
		for as, person := range state.People {
			if err := state.logIn(&person.Person); err != nil {
				return fmt.Errorf("%s couldn't log in again: %w", person.Name, err)
			}
			state.People[as] = person
		}
	}
	if err := state.keep(); err != nil {
		return err
	}
	defer state.forget()
	fmt.Fprintf(stdout, "A Leafen to try apps on is at %s. Log in as\n", server.Address)
	for _, each := range []string{devMaker, devColleague} {
		fmt.Fprintf(stdout, "  %-10s %s   %s\n", each, state.People[each].Email, state.People[each].Password)
	}
	stays := "removed when done"
	if *data != "" || *keep {
		stays = "kept"
	}
	fmt.Fprintf(stdout, "Mail and pushes don't leave it. Its folder is %s (%s). Press Ctrl-C to stop.\n", kept, stays)
	fmt.Fprintf(stdout, "In another terminal, `%s` says what it does and puts the apps' clock ahead; %s/a/_platform/try/ is the same as a page.\n\n", program.Command("app try"), server.Address)
	taken := ""
	ticks := time.NewTicker(time.Second)
	defer ticks.Stop()
	for {
		if now := folderAsItIs(folder); now != taken {
			// A change made as this one is taken in is the next.
			taken = now
			state.takesIn(program, now, stdout, stderr)
		}
		state.saysNew(stdout)
		select {
		case <-ctx.Done():
			return nil
		case err := <-server.Exited:
			return fmt.Errorf("the server stopped: %v (its log is %s)", err, server.Log)
		case <-ticks.C:
		}
	}
}

// argumentsOf reads flags wherever they stand among the words, and answers the words.
func argumentsOf(flags *flag.FlagSet, args []string) ([]string, error) {
	words := []string{}
	for rest := args; len(rest) > 0; {
		if err := flags.Parse(rest); err != nil {
			return nil, err
		}
		if rest = flags.Args(); len(rest) > 0 {
			words, rest = append(words, rest[0]), rest[1:]
		}
	}
	return words, nil
}

// makeColleague makes the second person up and logs them in.
func (state *devState) makeColleague(data string) (devPerson, error) {
	made := devPerson{Name: "Colleague", Person: tryapps.Person{Email: "colleague@example.test", Password: state.People[devMaker].Password + "-c"}}
	if err := state.call(devMaker, http.MethodPost, "/api/leafen/v1/admin/accounts", map[string]string{"email": made.Email, "name": made.Name}, nil); err != nil {
		return made, err
	}
	command, err := WorkerCommand()
	if err != nil {
		return made, err
	}
	command.Args = append(command.Args[:1], "--dir", data, "account", "reset-password", "--email", made.Email, "--password-stdin")
	command.Stdin = strings.NewReader(made.Password + "\n")
	commandline.NoConsoleWindow(command)
	if said, err := command.CombinedOutput(); err != nil {
		return made, fmt.Errorf("%w: %s", err, bytes.TrimSpace(said))
	}
	return made, state.logIn(&made.Person)
}

// logIn has a made-up person's sign-in.
func (state *devState) logIn(person *tryapps.Person) error {
	session := struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	}{}
	random := sha256.Sum256([]byte(person.Email + time.Now().String()))
	err := state.call("", http.MethodPost, "/api/leafen/v1/auth/login", map[string]string{"email": person.Email, "password": person.Password, "requestId": hex.EncodeToString(random[:10])}, &session)
	person.Token, person.ID = session.Token, session.User.ID
	return err
}

// answered is a refusal of the server's, by its code.
type answered struct {
	status        int
	code, message string
}

func (refusal answered) Error() string {
	if refusal.message == "" {
		return fmt.Sprintf("the server answered %d %s", refusal.status, refusal.code)
	}
	return refusal.message + " (" + refusal.code + ")"
}

// call asks the server something as one of its people, "" for no one.
func (state *devState) call(as, method, path string, body, into any) error {
	return state.callWith(map[string]string{"Authorization": state.bearer(as)}, method, path, body, into)
}

func (state *devState) bearer(as string) string {
	if person, held := state.People[as]; held {
		return "Bearer " + person.Token
	}
	return ""
}

func (state *devState) callWith(headers map[string]string, method, path string, body, into any) error {
	content, kind := []byte(nil), "application/json"
	switch given := body.(type) {
	case nil:
	case []byte:
		content, kind = given, "application/zip"
	case json.RawMessage:
		content = given
	default:
		content, _ = json.Marshal(given)
	}
	request, err := http.NewRequest(method, state.Address+path, bytes.NewReader(content))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", kind)
	for name, value := range headers {
		if value != "" {
			request.Header.Set(name, value)
		}
	}
	response, err := (&http.Client{Timeout: 3 * time.Minute}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 64<<20))
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		refusal := struct {
			Error   json.RawMessage `json:"error"`
			Message string          `json:"message"`
		}{}
		_ = json.Unmarshal(raw, &refusal)
		said := answered{status: response.StatusCode, message: refusal.Message}
		if json.Unmarshal(refusal.Error, &said.code) != nil {
			// The documents' own refusals hold both in one.
			inner := struct{ Code, Message string }{}
			_ = json.Unmarshal(refusal.Error, &inner)
			said.code, said.message = inner.Code, inner.Message
		}
		return said
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(raw, into)
}

// keep writes the state into the server's folder, and where that is into this computer's cache.
func (state *devState) keep() error {
	if err := state.writes(devStateFile, state); err != nil {
		return err
	}
	note, err := devNote(state.App)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(note), 0o700); err != nil {
		return err
	}
	return os.WriteFile(note, []byte(state.folder), 0o600)
}

// forget takes the note away as the server ends.
func (state *devState) forget() {
	if note, err := devNote(state.App); err == nil {
		_ = os.Remove(note)
	}
}

// devNote is the file that says where the server of an app's folder keeps its state.
func devNote(folder string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(folder))
	return filepath.Join(cache, "leafen", "app-dev", hex.EncodeToString(sum[:12])), nil
}
