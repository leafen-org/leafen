package smoke

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestAdministratorGetsBackIn holds Leafen to its promise that an
// administrator made with a name alone, who has no password, is never kept
// out of their own server once every sign-in they had is gone: a device
// still signed in makes a one-time code that signs another in; an agent
// they connected approves the code a signed-out sign-in screen shows, and
// that screen signs in once the number the approval gave is entered there;
// and on
// the server's own computer, `leafen setup link` and `leafen account
// device-code` give a one-time code. Each code signs one device in, once,
// and a sign-out is a sign-out.
func TestAdministratorGetsBackIn(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t))
	administrator := s.claimFirstAdministrator(t, "Away Person", "")
	agentKey, mcpURL := connectServerAgent(t, s)

	t.Run("CodeFromAnotherDevice", func(t *testing.T) {
		phone := s.joinWithCode(t, ownDeviceCode(t, s, administrator))
		signOutDevice(t, s, administrator)
		code := ownDeviceCode(t, s, phone)
		laptop := s.joinWithCode(t, code)
		wantAdministrator(t, s, laptop)
		s.call(t, "", http.MethodPost, "/auth/device", map[string]any{"code": code}).
			want(t, "the same code again", "LEAFEN_DEVICE_CODE_INVALID", http.StatusBadRequest, http.StatusUnauthorized)
		signOutDevice(t, s, phone)
		signOutDevice(t, s, laptop)
	})
	t.Run("ApprovedByTheirAgent", func(t *testing.T) {
		session := connectMCP(t, mcpURL, agentKey)
		declined := askAgentSignIn(t, s)
		if status, _ := approveSignIn(t, session, declined.Code, true); status != "declined" {
			t.Fatalf("declining the sign-in answered %q", status)
		}
		if waits := pollAgentSignIn(t, s, declined.Token); waits.status != http.StatusOK || waits.wait != "declined" {
			t.Fatalf("the declined screen's poll answered %d %q", waits.status, waits.wait)
		}
		asked := askAgentSignIn(t, s)
		if waits := pollAgentSignIn(t, s, asked.Token); waits.wait != "pending" {
			t.Fatalf("before its agent approved it, the screen's poll answered %d %q", waits.status, waits.wait)
		}
		status, number := approveSignIn(t, session, asked.Code, false)
		if status != "approved" || len(number) != 6 {
			t.Fatalf("approving the sign-in answered %q with a number of %d digits", status, len(number))
		}
		if waits := pollAgentSignIn(t, s, asked.Token); waits.status != http.StatusOK || waits.wait != "approved" || waits.token != "" {
			t.Fatalf("the approval alone answered the screen's poll %d %q (a sign-in given: %t)", waits.status, waits.wait, waits.token != "")
		}
		signedIn := confirmAgentSignIn(t, s, asked.Token, number)
		if signedIn.status != http.StatusCreated || signedIn.token == "" {
			t.Fatalf("the approved screen's number answered %d %q", signedIn.status, signedIn.wait)
		}
		wantAdministrator(t, s, accessPerson{name: "the agent's sign-in", token: signedIn.token})
		if again := confirmAgentSignIn(t, s, asked.Token, number); again.token != "" {
			t.Fatal("the approved request's number signed a second device in")
		}
		signOutDevice(t, s, accessPerson{name: "the agent's sign-in", token: signedIn.token})
	})
	t.Run("CodesOnTheServersComputer", func(t *testing.T) {
		printed := s.leafen(t, "setup", "link")
		code := deviceCodePattern.FindString(printed)
		if code == "" || !strings.Contains(printed, "Away Person") {
			t.Fatalf("setup link, with no administrator signed in, printed no code for them:\n%s", printed)
		}
		device := s.joinWithCode(t, code)
		wantAdministrator(t, s, device)
		signOutDevice(t, s, device)
		printed = s.leafen(t, "account", "device-code", "--name", "Away Person")
		if code = deviceCodePattern.FindString(printed); code == "" {
			t.Fatalf("account device-code printed no code:\n%s", printed)
		}
		wantAdministrator(t, s, s.joinWithCode(t, code))
	})
}

var deviceCodePattern = regexp.MustCompile(`\b[0-9]{4}-[0-9]{4}-[0-9]{4}\b`)

// connectServerAgent connects an agent on the server's own computer, as the
// core path's does: asked first, then with its person's yes.
func connectServerAgent(t *testing.T, s *accessSite) (string, string) {
	t.Helper()
	args := []string{"connect", "--name", "Away Person's agent", "--json"}
	for attempt := 1; ; attempt++ {
		_, err := tryLeafen(s.program, s.dir, s.door, args...)
		if err != nil && strings.Contains(err.Error(), "still being listed") && attempt < 10 {
			time.Sleep(time.Second)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	var connected struct {
		Status string `json:"status"`
		Key    string `json:"key"`
		MCPURL string `json:"mcpUrl"`
	}
	readJSON(t, s.leafen(t, append(args, "--approved")...), &connected, args...)
	if connected.Status != "connected" || connected.Key == "" {
		t.Fatalf("connect --approved answered %q (a key given: %t)", connected.Status, connected.Key != "")
	}
	return connected.Key, connected.MCPURL
}

// signOutDevice ends the person's current sign-in, and checks it is ended.
func signOutDevice(t *testing.T, s *accessSite, person accessPerson) {
	t.Helper()
	var sessions []struct {
		ID      string `json:"id"`
		Current bool   `json:"current"`
	}
	s.call(t, person.token, http.MethodGet, "/account/sessions", nil).want(t, "listing the sign-ins", "", http.StatusOK).into(t, &sessions)
	for _, session := range sessions {
		if session.Current {
			s.call(t, person.token, http.MethodDelete, "/account/sessions/"+session.ID, nil).
				want(t, "signing out", "", http.StatusOK, http.StatusNoContent)
		}
	}
	s.call(t, person.token, http.MethodGet, "/bootstrap", nil).want(t, "a signed-out device", "", http.StatusUnauthorized)
}

// wantAdministrator checks that the sign-in is the server's administrator's.
func wantAdministrator(t *testing.T, s *accessSite, person accessPerson) {
	t.Helper()
	s.call(t, person.token, http.MethodGet, "/admin/accounts", nil).want(t, "the administration, signed in again", "", http.StatusOK)
}

// signInAsk is what a signed-out sign-in screen gets when it asks to be
// signed in by an agent: the code it shows and the secret it polls with.
type signInAsk struct {
	Code  string `json:"code"`
	Token string `json:"token"`
}

func askAgentSignIn(t *testing.T, s *accessSite) signInAsk {
	t.Helper()
	var asked signInAsk
	s.call(t, "", http.MethodPost, "/auth/agent-sign-in", map[string]any{}).
		want(t, "the screen asking for an agent's sign-in", "", http.StatusCreated).into(t, &asked)
	if asked.Code == "" || asked.Token == "" {
		t.Fatalf("the screen's ask answered %+v", asked)
	}
	return asked
}

// signInPoll is what the screen's poll answered: still waiting, declined,
// or its sign-in.
type signInPoll struct {
	status      int
	wait, token string
}

func pollAgentSignIn(t *testing.T, s *accessSite, secret string) signInPoll {
	t.Helper()
	answer := s.call(t, "", http.MethodPost, "/auth/agent-sign-in/poll", map[string]any{"token": secret})
	var read struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal(answer.raw, &read)
	return signInPoll{status: answer.status, wait: read.Status, token: read.Token}
}

// confirmAgentSignIn is what the screen's number answered: its sign-in, or
// why not.
func confirmAgentSignIn(t *testing.T, s *accessSite, secret, number string) signInPoll {
	t.Helper()
	answer := s.call(t, "", http.MethodPost, "/auth/agent-sign-in/confirm", map[string]any{"token": secret, "number": number})
	var read struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	_ = json.Unmarshal(answer.raw, &read)
	return signInPoll{status: answer.status, wait: read.Status, token: read.Token}
}

// approveSignIn approves, or declines, a screen's code as the agent does
// once its person gave it the code, and answers the tool's status and,
// approved, the number the screen takes.
func approveSignIn(t *testing.T, session *mcp.ClientSession, code string, decline bool) (string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	arguments := map[string]any{"code": code}
	if decline {
		arguments["decline"] = true
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "leafen_sign_in_requests", Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("leafen_sign_in_requests refused: %s", toolText(result))
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		Status string `json:"status"`
		Number string `json:"number"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("leafen_sign_in_requests answered %s: %v", raw, err)
	}
	return answer.Status, answer.Number
}
