package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"slices"
)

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
	if run.Closed != nil {
		if err := run.Closed(); err != nil {
			opened.Outcome = "not approved"
			return WhyClosed, err.Error()
		}
	}
	if entry.Login != "" || login != "" {
		why, says = run.loggedIn(ctx, opened, entry, login)
	} else {
		why, says = unopened(opened, opened.dialed(ctx, entry))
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

// unopened is why an address wasn't connected to, "" where it was.
func unopened(opened *socket, err error) (why, says string) {
	if err == nil {
		return "", ""
	}
	opened.Outcome = "refused"
	if refused := new(UnreachableError); errors.As(err, &refused) {
		return WhyListed, "the address reaches " + refused.Reason
	}
	return WhyFailed, "the address can't be reached"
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
		secured := tls.Client(conn, &tls.Config{ServerName: entry.Host, MinVersion: tls.VersionTLS12, RootCAs: socketRoots})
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
	case !slices.Contains(entry.Credentials, login):
		return WhyListed, fmt.Sprintf("the address doesn't take the %s credential", login)
	}
	user, password, err := run.Credentials.login(login)
	if err != nil {
		return WhyNotSet, err.Error()
	}
	conn, rest, err := logIn(ctx, entry, opened.Address, user, password)
	switch {
	case errors.Is(err, errLoginNo):
		opened.Outcome = "login refused"
		return WhyLogin, err.Error()
	case slices.ContainsFunc(loginTroubles, func(each error) bool { return errors.Is(err, each) }):
		opened.Outcome = "login failed"
		return WhyFailed, err.Error()
	}
	opened.conn, opened.pending = conn, rest
	if err == nil && run.Credentials.Told != nil && run.Credentials.Told(login) {
		opened.user = user
	}
	return unopened(opened, err)
}

// login is a credential as a login takes it, its password masked from now on
// wherever the run reads.
func (filler *Credentials) login(key string) (user, password string, err error) {
	if filler == nil || filler.Open == nil {
		return "", "", fmt.Errorf("%w: only a run for a person carries their credentials", ErrCredentialRefused)
	}
	filler.mu.Lock()
	defer filler.mu.Unlock()
	values, err := filler.open(key)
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
