package smoke

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Addresses from the ranges set apart for documentation (RFC 5737): the
// outside internet as a proxy in front of the server names it.
const (
	outsideAddress   = "203.0.113.7"
	outsideAddress2  = "198.51.100.9"
	outsideProxy     = "203.0.113.50"
	homeAddress      = "192.168.1.20"
	homeProxyAddress = "192.168.7.7"
)

// TestFirstSetup holds Leafen's first setup to who may become a new
// server's administrator: from the same computer or its network a name is
// enough; from the outside internet — as a proxy in front of the server
// names the address it was reached from — it takes the setup code, either
// the one in the setup link the server and `leafen setup link` print or the
// one the operator gave it, and wrong codes are limited by address; once
// there is an administrator no one claims the server again. Who a request
// comes from is read through the proxies in front, never from what a person
// wrote themselves. Each server here starts on an empty folder of its own.
func TestFirstSetup(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	program := program(t)
	for _, each := range []struct {
		name string
		run  func(*testing.T, string)
	}{
		{"NetworkByNameOutsideByCode", networkByNameOutsideByCode},
		{"SetupLinkFromOutside", setupLinkFromOutside},
		{"OperatorCodeAndNamedProxies", operatorCodeAndNamedProxies},
	} {
		// Each on a server of its own, so they run side by side.
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			each.run(t, program)
		})
	}
}

// setupState is what the setup screen reads before it shows.
func setupState(t *testing.T, s *accessSite, header ...string) (configured, codeRequired bool) {
	t.Helper()
	var status struct {
		Configured   bool `json:"configured"`
		CodeRequired bool `json:"codeRequired"`
	}
	s.call(t, "", http.MethodGet, "/setup/status", nil, header...).want(t, "the setup status", "", http.StatusOK).into(t, &status)
	return status.Configured, status.CodeRequired
}

// claimAnswer asks to become the first administrator with a name, and the
// setup code when one is given.
func claimAnswer(t *testing.T, s *accessSite, name, setupCode string, header ...string) accessAnswer {
	t.Helper()
	body := map[string]any{"name": name, "language": "en"}
	if setupCode != "" {
		body["setupCode"] = setupCode
	}
	return s.call(t, "", http.MethodPost, "/setup/claim", body, header...)
}

// From this computer the setup asks no code; from outside — however the
// proxies in front name the outside address — it asks for one and refuses
// a claim without it or with a wrong one, and ten wrong codes from one
// address stop that address while another still tries. A request from the
// server's own network claims it by name alone, and then no one claims it
// again, from anywhere, with any code.
func networkByNameOutsideByCode(t *testing.T, program string) {
	s := startAccessSite(t, program)
	if configured, asked := setupState(t, s); configured || asked {
		t.Fatalf("a new server answered this computer configured %t, code asked %t", configured, asked)
	}
	outside := [][]string{
		{"X-Forwarded-For", outsideAddress},
		{"X-Forwarded-For", outsideAddress + ", " + homeProxyAddress},
		{"Forwarded", "for=" + outsideAddress},
		{"X-Real-Ip", outsideAddress},
		// A home address with an outside one beside it is outside.
		{"X-Forwarded-For", homeAddress, "X-Real-Ip", outsideAddress},
	}
	for _, header := range outside {
		if _, asked := setupState(t, s, header...); !asked {
			t.Fatalf("the setup asked no code of a request through a proxy that named %q", header)
		}
		claimAnswer(t, s, "Outside Person", "", header...).
			want(t, "claiming from outside with no code", "LEAFEN_SETUP_CODE_REQUIRED", http.StatusForbidden)
	}
	wrong := strings.Repeat("1", 36)
	claimAnswer(t, s, "Outside Person", wrong, "X-Forwarded-For", outsideAddress).
		want(t, "claiming from outside with a wrong code", "LEAFEN_SETUP_CODE_INVALID", http.StatusForbidden)
	for try := 0; try < 10; try++ {
		claimAnswer(t, s, "Outside Person", wrong, "X-Forwarded-For", outsideAddress2).
			want(t, "a wrong code", "LEAFEN_SETUP_CODE_INVALID", http.StatusForbidden)
	}
	claimAnswer(t, s, "Outside Person", wrong, "X-Forwarded-For", outsideAddress2).
		want(t, "an eleventh wrong code from one address", "LEAFEN_SETUP_CODE_LIMITED", http.StatusTooManyRequests)
	claimAnswer(t, s, "Outside Person", wrong, "X-Forwarded-For", outsideAddress).
		want(t, "a wrong code from another address", "LEAFEN_SETUP_CODE_INVALID", http.StatusForbidden)

	if _, asked := setupState(t, s, "X-Forwarded-For", homeAddress); asked {
		t.Fatal("the setup asked a code of a request from the server's own network")
	}
	administrator := s.claimFirstAdministrator(t, "Home Person", "", "X-Forwarded-For", homeAddress)
	if ip := currentSessionAddress(t, s, administrator); ip != homeAddress {
		t.Fatalf("the administrator's first sign-in is from %q, not the address the proxy named, %s", ip, homeAddress)
	}
	if configured, _ := setupState(t, s); !configured {
		t.Fatal("the setup status says the server isn't set up after its first administrator")
	}
	claimAnswer(t, s, "Second Person", "").want(t, "claiming again from this computer", "LEAFEN_SETUP_CLOSED", http.StatusConflict)
	claimAnswer(t, s, "Second Person", wrong, "X-Forwarded-For", outsideAddress).
		want(t, "claiming again from outside", "LEAFEN_SETUP_CLOSED", http.StatusConflict)
}

var setupLinkPattern = regexp.MustCompile(`(http://\S+)/setup#code=([0-9]+)`)

// The setup link `leafen setup link` prints — the one the install command
// ends with — is this server's, and its code, and no other, sets the server
// up from outside.
func setupLinkFromOutside(t *testing.T, program string) {
	s := startAccessSite(t, program)
	printed := s.leafen(t, "setup", "link")
	link := setupLinkPattern.FindStringSubmatch(printed)
	if link == nil {
		t.Fatalf("setup link printed no setup link with its code:\n%s", printed)
	}
	if link[1] != s.origin {
		t.Fatalf("the setup link names %s, not this server's address %s", link[1], s.origin)
	}
	if !strings.Contains(printed, "give it to no one else") {
		t.Fatalf("setup link doesn't say the link's code makes its holder the administrator:\n%s", printed)
	}
	other := []byte(link[2])
	other[len(other)-1] = '0' + (other[len(other)-1]-'0'+1)%10
	claimAnswer(t, s, "Linked Person", string(other), "X-Forwarded-For", outsideAddress).
		want(t, "a code that isn't the link's", "LEAFEN_SETUP_CODE_INVALID", http.StatusForbidden)
	s.claimFirstAdministrator(t, "Linked Person", link[2], "X-Forwarded-For", outsideAddress)
	claimAnswer(t, s, "Second Person", link[2], "X-Forwarded-For", outsideAddress).
		want(t, "the link's code again", "LEAFEN_SETUP_CLOSED", http.StatusConflict)
}

// A code the operator gave the server sets it up from outside as the
// link's does. Who a request comes from goes by the proxies in front: one on
// this computer or its network, or one the operator named in
// LEAFEN_TRUSTED_PROXIES, hands on the address it was reached from, and an
// address a person wrote themselves, left of it, is never read; headers that
// disagree count the request as the proxy's own. The first setup's rule is
// stricter: any outside address named makes the request outside.
func operatorCodeAndNamedProxies(t *testing.T, program string) {
	code := randomCode(t)
	s := startAccessSite(t, program, "LEAFEN_SETUP_CODE="+code, "LEAFEN_TRUSTED_PROXIES="+outsideProxy)
	claimAnswer(t, s, "Operator Person", "", "X-Forwarded-For", homeAddress+", "+outsideProxy).
		want(t, "claiming through a named outside proxy with no code", "LEAFEN_SETUP_CODE_REQUIRED", http.StatusForbidden)
	administrator := s.claimFirstAdministrator(t, "Operator Person", code, "X-Forwarded-For", outsideAddress)

	for _, each := range []struct {
		header []string
		person string
	}{
		{[]string{"X-Forwarded-For", outsideAddress2 + ", " + outsideProxy}, outsideAddress2},
		{[]string{"X-Forwarded-For", outsideAddress2 + ", " + homeProxyAddress}, outsideAddress2},
		{[]string{"X-Forwarded-For", "10.1.2.3, " + outsideAddress2}, outsideAddress2},
		{[]string{"X-Forwarded-For", outsideAddress2, "X-Real-Ip", "198.51.100.77"}, "127.0.0.1"},
	} {
		device := s.joinWithCode(t, ownDeviceCode(t, s, administrator), each.header...)
		if ip := currentSessionAddress(t, s, device); ip != each.person {
			t.Fatalf("a sign-in through proxies that wrote %q is from %q, not %s", each.header, ip, each.person)
		}
	}
}

// randomCode is an operator's setup code no one else knows.
func randomCode(t *testing.T) string {
	t.Helper()
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	return "op-" + hex.EncodeToString(raw[:])
}

// ownDeviceCode is a one-time code a signed-in device makes for another of
// its person's devices.
func ownDeviceCode(t *testing.T, s *accessSite, person accessPerson) string {
	t.Helper()
	var code struct {
		Code string `json:"code"`
	}
	s.call(t, person.token, http.MethodPost, "/account/device-codes", map[string]any{}).
		want(t, "a signed-in device making a code", "", http.StatusCreated).into(t, &code)
	return code.Code
}

// currentSessionAddress is the address the person's current sign-in was
// made from, as their list of sign-ins shows it.
func currentSessionAddress(t *testing.T, s *accessSite, person accessPerson) string {
	t.Helper()
	var sessions []struct {
		IP      string `json:"ip"`
		Current bool   `json:"current"`
	}
	s.call(t, person.token, http.MethodGet, "/account/sessions", nil).want(t, "listing the sign-ins", "", http.StatusOK).into(t, &sessions)
	for _, session := range sessions {
		if session.Current {
			return session.IP
		}
	}
	t.Fatal("the list of sign-ins has no current one")
	return ""
}
