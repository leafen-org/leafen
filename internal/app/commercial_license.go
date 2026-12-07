package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Leafen's commercial license as a server holds it (docs/self-hosting.md,
// "Commercial license"): the file Leafen issues to a company, signed with
// Leafen's license key, naming the license's number, its issue date and
// term, the company's legal name and country, the company's mail domain —
// or, for a company without one, its owner's address — and its seats. The
// file isn't bound to a server: it holds the same on a new computer, after a
// restore, on a standby that takes over and on a branch's own server.
//
// The server checks it by itself, offline: the signature under a key this
// build trusts, and the term; that one of the server's administrators has a
// proven address in the file's domain (or is its owner's address), so a file
// copied onto another company's server doesn't hold there; and, only when an
// administrator or their agent asks, the revoked numbers Leafen publishes
// beside its other lists (license-revocations-v1.json: SHA-256 hashes of the
// numbers and nothing else), which the server never fetches on its own. It
// locks and unlocks nothing: a license that holds shows as held in
// Settings › Server › General and opens its holder's private report path
// (leafen_bug_report). The members are set against its seats on this server
// alone, to say so: nothing is sent anywhere or kept.

const (
	commercialLicenseEnvelopeFormat = "leafen-commercial-license/1"
	// The revoked numbers' file under the list address (releaseListURL).
	commercialLicenseRevocationsFile = "license-revocations-v1.json"
	maxCommercialLicenseFileBytes    = 16 << 10
	maxCommercialLicenseSeats        = 1_000_000
	maxCommercialLicenseeNameRunes   = 200
	// Where a person reads the license and how to get one.
	commercialLicensePage = "https://leafen.org/commercial-license"
	// Where a company asks for one while licenses are issued by mail.
	commercialLicenseRequestMail = "hello@leafen.org"
)

// The states a held file is in, as the screen and agents read them.
const (
	commercialLicenseNone       = "none"
	commercialLicenseHeld       = "held"
	commercialLicenseNotYet     = "not_yet"
	commercialLicenseEnded      = "ended"
	commercialLicenseOtherOwner = "other_company"
	commercialLicenseRevoked    = "revoked"
	commercialLicenseUnverified = "unverified"
)

var (
	errCommercialLicenseUnreadable = errors.New("commercial license file unreadable")
	errCommercialLicenseSignature  = errors.New("commercial license signature not trusted")
	commercialLicenseNumberPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{2,39}$`)
	commercialLicenseCountry       = regexp.MustCompile(`^[A-Z]{2}$`)
	commercialLicenseDomainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,62}$`)
)

// commercialLicenseTerms is what the signed file says.
type commercialLicenseTerms struct {
	Format     int                `json:"format"`
	Number     string             `json:"number"`
	IssuedOn   string             `json:"issuedOn"`
	ValidFrom  string             `json:"validFrom"`
	ValidUntil string             `json:"validUntil"`
	Licensee   commercialLicensee `json:"licensee"`
	// One of the two: the company's mail domain, or its owner's address.
	EmailDomain string `json:"emailDomain,omitempty"`
	OwnerEmail  string `json:"ownerEmail,omitempty"`
	Seats       int    `json:"seats"`
	// A temporary license, given until a payment after delivery arrives.
	Temporary bool `json:"temporary,omitzero"`
	// Where the licensee's reports go privately, as the license names it.
	Support string `json:"support"`
}

type commercialLicensee struct {
	Name    string `json:"name"`
	Country string `json:"country"`
}

// readCommercialLicenseFile reads a license file as Leafen issues it: its
// signature first, under a key this build trusts, then its terms, refusing a
// field it doesn't know.
func readCommercialLicenseFile(content string) (commercialLicenseTerms, error) {
	raw := []byte(strings.TrimSpace(content))
	if len(raw) == 0 || len(raw) > maxCommercialLicenseFileBytes {
		return commercialLicenseTerms{}, errCommercialLicenseUnreadable
	}
	_, payload, err := verifyReleaseEnvelope(raw, commercialLicenseEnvelopeFormat, commercialLicenseKeys)
	if errors.Is(err, errReleaseManifestSignature) {
		return commercialLicenseTerms{}, errCommercialLicenseSignature
	}
	if err != nil {
		return commercialLicenseTerms{}, errCommercialLicenseUnreadable
	}
	terms := commercialLicenseTerms{}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&terms) != nil || !terms.valid() {
		return commercialLicenseTerms{}, errCommercialLicenseUnreadable
	}
	return terms, nil
}

func (terms commercialLicenseTerms) valid() bool {
	from, fromErr := time.Parse(time.DateOnly, terms.ValidFrom)
	until, untilErr := time.Parse(time.DateOnly, terms.ValidUntil)
	_, issuedErr := time.Parse(time.DateOnly, terms.IssuedOn)
	name := strings.TrimSpace(terms.Licensee.Name)
	_, supportOK := normalizeEmailIdentity(terms.Support)
	// One of the two names the company, as written to be compared.
	company := false
	if terms.OwnerEmail == "" {
		company = commercialLicenseDomainPattern.MatchString(terms.EmailDomain)
	} else if terms.EmailDomain == "" {
		normalized, ok := normalizeEmailIdentity(terms.OwnerEmail)
		company = ok && normalized == terms.OwnerEmail
	}
	return terms.Format == 1 && commercialLicenseNumberPattern.MatchString(terms.Number) &&
		fromErr == nil && untilErr == nil && issuedErr == nil && !until.Before(from) &&
		name != "" && utf8.RuneCountInString(name) <= maxCommercialLicenseeNameRunes &&
		commercialLicenseCountry.MatchString(terms.Licensee.Country) &&
		company && terms.Seats >= 1 && terms.Seats <= maxCommercialLicenseSeats && supportOK
}

// commercialLicenseNumberHash is how the revoked numbers' file names a
// number: its SHA-256, in hex, of the number as the file writes it.
func commercialLicenseNumberHash(number string) string {
	digest := sha256.Sum256([]byte(number))
	return hex.EncodeToString(digest[:])
}

// commercialLicenseState says whether the terms hold on this server today
// (the day a term begins on, and the one it ends on, commercialLicenseToday):
// in their term, for a company one of its administrators is in, and not
// found revoked when last checked.
func commercialLicenseState(terms commercialLicenseTerms, starts, ends string, administrators []string, revoked bool) string {
	switch {
	case revoked:
		return commercialLicenseRevoked
	case starts < terms.ValidFrom:
		return commercialLicenseNotYet
	case ends > terms.ValidUntil:
		return commercialLicenseEnded
	case !commercialLicenseCompanyHere(terms, administrators):
		return commercialLicenseOtherOwner
	}
	return commercialLicenseHeld
}

// commercialLicenseCompanyHere says whether one of the administrators'
// proven addresses is the company's: in its mail domain, or its owner's.
func commercialLicenseCompanyHere(terms commercialLicenseTerms, administrators []string) bool {
	for _, address := range administrators {
		if terms.OwnerEmail != "" && address == terms.OwnerEmail {
			return true
		}
		if at := strings.LastIndexByte(address, '@'); terms.EmailDomain != "" && at >= 0 && address[at+1:] == terms.EmailDomain {
			return true
		}
	}
	return false
}

// commercialLicenseAdministratorAddresses are the proven addresses of the
// server's administrators whose accounts are in use, lowercased.
func commercialLicenseAdministratorAddresses(app core.App) ([]string, error) {
	addresses := []string{}
	err := app.DB().NewQuery(`SELECT DISTINCT [[address]].[[email]] FROM {{leafen_account_emails}} [[address]]
		JOIN {{leafen_administrators}} [[administrator]] ON [[administrator]].[[user_id]] = [[address]].[[user_id]]
		WHERE ` + provenAccountEmailSQL("[[address]].") + ` AND NOT EXISTS (SELECT 1 FROM {{leafen_administrator_account_states}} [[state]]
			WHERE [[state]].[[user_id]] = [[address]].[[user_id]] AND [[state]].[[status]] <> 'active')
		ORDER BY [[address]].[[email]]`).Column(&addresses)
	for index, address := range addresses {
		addresses[index] = strings.ToLower(strings.TrimSpace(address))
	}
	return addresses, err
}

// commercialLicenseMembers counts the server's members as the license counts
// seats: the accounts in use that own or are a member of a workspace, guests
// (who are neither) and agents' accounts left out.
func commercialLicenseMembers(app core.App) (int, error) {
	members := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM (
			SELECT [[user_id]] AS [[person]] FROM {{leafen_workspace_memberships}}
			UNION SELECT COALESCE(NULLIF([[workspace_owner]], ''), [[owner]]) FROM {{leafen_workspaces}} WHERE [[deletion_job_id]] = ''
		) [[member]] WHERE [[member]].[[person]] <> ''
		AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[agent]] WHERE [[agent]].[[user_id]] = [[member]].[[person]])
		AND NOT EXISTS (SELECT 1 FROM {{leafen_administrator_account_states}} [[state]]
			WHERE [[state]].[[user_id]] = [[member]].[[person]] AND [[state]].[[status]] <> 'active')`).Row(&members)
	return members, err
}
