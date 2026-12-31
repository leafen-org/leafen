package outbound

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"slices"
)

// OutcomeCertificate is how a connection ended whose server's certificate wasn't one to trust.
const OutcomeCertificate = "certificate"

// secured is the TLS an entry's address is met by.
func (entry *SocketEntry) secured() *tls.Config {
	return entry.Trust.by(&tls.Config{ServerName: entry.Host, MinVersion: tls.VersionTLS12, RootCAs: socketRoots})
}

// connect opens a run's socket at an approved address, logged in where the
// entry says how; says is why it didn't, "" once it is open.
func (run *Sockets) connect(ctx context.Context, opened *socket, entry *SocketEntry, login string) (why, says string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	opened.held = hold(Underway{Owner: run.Owner, Host: entry.Host}, cancel)
	defer func() {
		if says != "" {
			opened.held.release()
		}
	}()
	if err := run.carries(opened, "", login); err != nil {
		opened.Outcome, opened.cause = "not approved", causeOf(err)
		return whyOf(err, WhyClosed), err.Error()
	}
	if run.Logins.keepsHost(entry.Host) {
		opened.Outcome = "refused"
		return WhyListed, "Leafen alone reaches a login's own host"
	}
	if entry.Login != "" || login != "" {
		why, says = run.loggedIn(ctx, opened, entry, login)
	} else {
		why, says = run.unopened(opened, entry, opened.dialed(ctx, entry))
	}
	if says != "" {
		return why, says
	}
	if conn := opened.conn; !opened.held.becomes(func() { _ = conn.Close() }) {
		_ = conn.Close()
		opened.Outcome = "refused"
		return WhyClosed, "apps' connections were turned off as it opened"
	}
	return "", ""
}

// carries has a socket stay open only while each credential named, "" for its
// address alone, stands as it does now (Sockets.Stands), and answers why it may
// not carry one, nil where it may.
func (run *Sockets) carries(opened *socket, credentials ...string) error {
	if run.Stands == nil {
		return nil
	}
	for _, each := range credentials {
		if slices.Contains(opened.carried, each) {
			continue
		}
		opened.carried = append(opened.carried, each)
		if err := opened.held.also(run.Stands(opened.to, each)); err != nil {
			return err
		}
	}
	return nil
}

// unopened is why an address wasn't connected to, "" where it was.
func (run *Sockets) unopened(opened *socket, entry *SocketEntry, err error) (why, says string) {
	if err == nil {
		return "", ""
	}
	opened.Outcome = "refused"
	if no := run.certificateNo(entry, err); no != "" {
		opened.Outcome = OutcomeCertificate
		return WhyCertificate, no
	}
	if refused := new(UnreachableError); errors.As(err, &refused) {
		return WhyListed, "the address reaches " + refused.Reason
	}
	return WhyFailed, "the address can't be reached"
}

// certificateNo is why an entry's certificate wasn't taken, "" where that isn't what an error is of. A page
// plugin's address (SettingPlace) has no certificate of its own yet.
func (run *Sockets) certificateNo(entry *SocketEntry, err error) string {
	return entry.Trust.certificateNo(err, entry.Host, entry.Setting != "" && run.SettingPlace == "")
}

// dialed connects to an entry's address, by TLS where it says so.
func (opened *socket) dialed(ctx context.Context, entry *SocketEntry) error {
	ctx, cancel := context.WithTimeout(ctx, SocketDial)
	defer cancel()
	conn, err := DialContext(ctx, "tcp", opened.Address, entry.PrivateNetwork)
	if err != nil {
		return err
	}
	if entry.TLS {
		secured := tls.Client(conn, entry.secured())
		if err = secured.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return err
		}
		conn = secured
	}
	opened.conn = conn
	return nil
}

// loggedIn connects and logs in with the credential named. Such a socket
// carries no credential after: what the app writes there is its own.
func (run *Sockets) loggedIn(ctx context.Context, opened *socket, entry *SocketEntry, login string) (why, says string) {
	opened.credentials, opened.Outcome = nil, "refused"
	switch {
	case entry.Login == "":
		return WhyListed, "the address's entry doesn't say how Leafen logs in there (login)"
	case login == "":
		return WhyRequest, "Leafen logs in there before the app has the socket: name the credential in login"
	case !slices.Contains(entry.Credentials, keyOf(login)):
		return WhyListed, fmt.Sprintf("the address doesn't take the %s credential", login)
	}
	user, password, err := run.Credentials.login(login)
	if err != nil {
		opened.cause = causeOf(err)
		return whyOf(err, WhyNotSet), err.Error()
	}
	conn, rest, err := logIn(ctx, entry, opened.Address, user, password)
	switch {
	case errors.Is(err, errLoginNo):
		opened.Outcome = "login refused"
		return WhyLogin, err.Error()
	case errors.Is(err, errLoginTLS):
		opened.Outcome = OutcomeCertificate
		return WhyCertificate, cmp.Or(run.certificateNo(entry, err), errLoginTLS.Error())
	case slices.ContainsFunc(loginTroubles, func(each error) bool { return errors.Is(err, each) }):
		opened.Outcome = "login failed"
		return WhyFailed, err.Error()
	}
	opened.conn, opened.pending = conn, rest
	if err == nil && run.Credentials.Told != nil && run.Credentials.Told(keyOf(login)) {
		opened.user = user
	}
	return run.unopened(opened, entry, err)
}

// login is a credential as a login takes it, its password masked from now on
// wherever the run reads.
func (filler *Credentials) login(key string) (user, password string, err error) {
	if filler == nil || filler.Open == nil {
		return "", "", fmt.Errorf("%w: only a run for a person carries their credentials", ErrCredentialRefused)
	}
	filler.mu.Lock()
	defer filler.mu.Unlock()
	values, err := filler.Open(key)
	if err != nil {
		return "", "", err
	}
	user, password = values["user"], values["password"]
	if user == "" || password == "" {
		return "", "", fmt.Errorf("%w: the %s credential has no user and password", ErrCredentialRefused, key)
	}
	for _, form := range loginForms(user, password) {
		filler.remember(true, form)
	}
	return user, password, nil
}
