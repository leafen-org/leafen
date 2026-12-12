package organization

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server's one list of verified domains (leafen_server_domains): an SSO
// connection signs in the people of the domains it holds, a domain belongs
// to one connection at most, and the server's mail is to read the same list.
// A domain is verified by a DNS TXT record under _leafen-challenge.<domain>
// holding its challenge.
const samlDomainChallengePrefix = "leafen-domain-verification="

var samlTXTLookup = net.DefaultResolver.LookupTXT

var errConnectionDomainNotVerified = errors.New(leafen.ErrorCodeSCIMConfigurationInvalid)

type storedServerDomain struct {
	Domain       string `db:"domain"`
	ConnectionID string `db:"connection_id"`
	Status       string `db:"status"`
	Challenge    string `db:"challenge"`
	VerifiedAt   int64  `db:"verified_at"`
	CreatedAt    int64  `db:"created_at"`
	UpdatedAt    int64  `db:"updated_at"`
	// The last check: when, why it proved nothing, and the value found.
	CheckedAt  int64  `db:"verification_checked_at"`
	CheckCode  string `db:"verification_error_code"`
	CheckFound string `db:"verification_found"`
}

// storedServerDomainColumns are the columns a domain is read with.
const storedServerDomainColumns = `[[domain]], [[connection_id]], [[status]], [[challenge]], [[verified_at]],
	[[created_at]], [[updated_at]], [[verification_checked_at]], [[verification_error_code]], [[verification_found]]`

// checkDomainChallenge looks the domain's TXT record up: the reason it
// doesn't hold the challenge, and the first value found instead, or "" when
// it does.
func checkDomainChallenge(ctx context.Context, domain, challenge string) (string, string) {
	records, err := samlTXTLookup(ctx, "_leafen-challenge."+domain)
	var dnsError *net.DNSError
	switch {
	case errors.As(err, &dnsError) && dnsError.IsNotFound:
		return leafen.OrganizationDomainRecordMissing, ""
	case err != nil:
		return leafen.OrganizationDomainLookupFailed, ""
	}
	for _, record := range records {
		if strings.TrimSpace(record) == challenge {
			return "", ""
		}
	}
	if len(records) == 0 {
		return leafen.OrganizationDomainRecordMissing, ""
	}
	found := strings.TrimSpace(records[0])
	if len(found) > 255 {
		found = found[:255]
	}
	return leafen.OrganizationDomainRecordMismatch, found
}

// recordServerDomainCheck keeps a check's outcome on the domain.
func recordServerDomainCheck(app core.App, domain, code, found string, now int64) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_server_domains}}
		SET [[verification_checked_at]] = {:now}, [[verification_error_code]] = {:code}, [[verification_found]] = {:found}
		WHERE [[domain]] = {:domain}
	`).Bind(dbx.Params{"now": now, "code": code, "found": found, "domain": domain}).Execute()
	return err
}

// addServerDomain adds a domain the server's list hasn't, to verify with
// challenge, under a connection or none; it reports whether it did. A
// domain on the list already is left as it is: re-adding a verified one
// once put it back to pending under a new challenge, and every sign-in of
// its people through single sign-on stopped until the new record was
// published.
func addServerDomain(app core.App, domain, connectionID, challenge string, now int64) (bool, error) {
	result, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_server_domains}} (
			[[domain]], [[connection_id]], [[status]], [[challenge]], [[verified_at]], [[created_at]], [[updated_at]]
		) VALUES ({:domain}, {:connectionId}, {:status}, {:challenge}, 0, {:now}, {:now})
		ON CONFLICT ([[domain]]) DO NOTHING
	`).Bind(dbx.Params{
		"domain": domain, "connectionId": connectionID, "status": leafen.SAMLDomainPending,
		"challenge": challenge, "now": now,
	}).Execute()
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	return added == 1, err
}

func serverDomain(app core.App, domain string) (storedServerDomain, error) {
	row := storedServerDomain{}
	err := app.DB().NewQuery(`SELECT ` + storedServerDomainColumns + ` FROM {{leafen_server_domains}} WHERE [[domain]] = {:domain}`).
		Bind(dbx.Params{"domain": domain}).One(&row)
	return row, err
}

// markServerDomainVerified verifies a pending domain whose record held its
// challenge. Its people are now its connection's managed people, whose
// sign-ins last no longer than the connection's session duration.
func markServerDomainVerified(app core.App, domain, challenge string, now int64) error {
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_server_domains}}
		SET [[status]] = 'verified', [[verified_at]] = {:now}, [[updated_at]] = {:now}
		WHERE [[domain]] = {:domain} AND [[status]] = 'pending' AND [[challenge]] = {:challenge}
	`).Bind(dbx.Params{"now": now, "domain": domain, "challenge": challenge}).Execute()
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return errors.New(leafen.ErrorCodeSSODomainVerificationFailed)
	}
	stored, err := serverDomain(app, domain)
	if err != nil || stored.ConnectionID == "" {
		return err
	}
	return applyManagedUserSessionDeadlines(app, stored.ConnectionID, now)
}

// emailDomainOf is the domain of an email, as the server's list keeps it.
func emailDomainOf(email string) (string, bool) {
	email, ok := leafen.NormalizeEmailIdentity(email)
	if !ok {
		return "", false
	}
	separator := strings.LastIndexByte(email, '@')
	if separator < 1 || separator == len(email)-1 {
		return "", false
	}
	domain, err := leafen.NormalizeOrganizationDomain(email[separator+1:])
	return domain, err == nil
}

// requireConnectionDomain holds an email to the verified domains of a
// connection.
func requireConnectionDomain(app core.App, connectionID string, email string) error {
	domain, ok := emailDomainOf(email)
	if !ok {
		return errConnectionDomainNotVerified
	}
	row, err := serverDomain(app, domain)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (row.ConnectionID != connectionID ||
		row.Status != leafen.SAMLDomainVerified || row.VerifiedAt <= 0)) {
		return errConnectionDomainNotVerified
	}
	return err
}

func samlDomainVerificationRecord(domain string, challenge string) string {
	return "_leafen-challenge." + domain + " TXT \"" + challenge + "\""
}
