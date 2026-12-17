package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A move's own settings, as the original's fourth step: who an address at
// the source that neither a line nor its people name is here — the same
// address, or its name at another domain —, and which files come — those
// created or changed since a day, all but some endings, none larger than a
// size. A file left out by them is told as such, never left out unsaid.

// migrationSettings are a move's settings; the zero value takes every file
// and an address nobody named as it is.
type migrationSettings struct {
	// Unmapped is "keep", the same address here, or "domain", its name at
	// Domain.
	Unmapped string `json:"unmapped,omitempty"`
	Domain   string `json:"domain,omitempty"`
	// Since is a day, YYYY-MM-DD: a file created before it stays out, or
	// last changed before it when SinceBy is "modified".
	Since   string `json:"since,omitempty"`
	SinceBy string `json:"sinceBy,omitempty"`
	// Skip are endings whose files stay out, without the dot.
	Skip []string `json:"skip,omitempty"`
	// Largest is the most bytes a file that comes holds, 0 for no limit.
	Largest int64 `json:"largest,omitempty"`
}

const settingsSkipMost = 200

var settingsDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// sound reads settings as an administrator gives them, saying what of them
// can't be taken.
func (settings *migrationSettings) sound() error {
	settings.Domain = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(settings.Domain), "@")))
	switch settings.Unmapped {
	case "", "keep":
		settings.Domain = ""
	case "domain":
		if !settingsDomain.MatchString(settings.Domain) {
			return invalid("settings.domain is the domain an address nobody named takes its name at, such as company.example.")
		}
	default:
		return invalid("settings.unmapped is keep, the same address here, or domain, its name at settings.domain.")
	}
	if settings.Since = strings.TrimSpace(settings.Since); settings.Since != "" {
		if _, err := time.Parse(time.DateOnly, settings.Since); err != nil {
			return invalid("settings.since is a day, as 2024-01-31.")
		}
	}
	switch {
	case settings.Since == "":
		settings.SinceBy = ""
	case settings.SinceBy == "":
		settings.SinceBy = "created"
	case settings.SinceBy != "created" && settings.SinceBy != "modified":
		return invalid("settings.sinceBy is created or modified: which of a file's times settings.since is of.")
	}
	skip := []string{}
	for _, ending := range settings.Skip {
		ending = strings.ToLower(strings.TrimLeft(strings.TrimSpace(ending), "."))
		if ending != "" && !strings.ContainsAny(ending, "/\\") && !slices.Contains(skip, ending) {
			skip = append(skip, ending)
		}
	}
	if len(skip) > settingsSkipMost {
		return invalid(fmt.Sprintf("settings.skip holds at most %d endings.", settingsSkipMost))
	}
	settings.Skip = skip
	if settings.Largest < 0 {
		return invalid("settings.largest is the most bytes a file that comes holds, or 0 for no limit.")
	}
	return nil
}

// leavesOut says whether a file stays out by the settings: its ending, its
// size, or created — or last changed — before the day. A source that gives
// no time it was made, as a ZIP, is read by when it was last changed; one
// that gives no time at all doesn't keep a file out.
func (settings migrationSettings) leavesOut(name string, size int64, created, modified string) bool {
	if ending := strings.ToLower(strings.TrimPrefix(path.Ext(name), ".")); ending != "" && slices.Contains(settings.Skip, ending) {
		return true
	}
	if settings.Largest > 0 && size > settings.Largest {
		return true
	}
	at := modified
	if settings.SinceBy != "modified" && created != "" {
		at = created
	}
	return settings.Since != "" && at != "" && at < settings.Since
}

// addressHere is who an address at the source nobody named is here.
func (settings migrationSettings) addressHere(address string) string {
	name, _, found := strings.Cut(address, "@")
	if settings.Unmapped != "domain" || !found || name == "" {
		return address
	}
	return name + "@" + settings.Domain
}

// settingsOf reads a move's settings, the zero ones for a person's own import.
func settingsOf(ctx context.Context, q querier, migration string) (migrationSettings, error) {
	var settings migrationSettings
	if migration == "" {
		return settings, nil
	}
	var text string
	err := q.QueryRowContext(ctx, `SELECT settings FROM data_migrations WHERE id = ?`, migration).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	return settings, json.Unmarshal([]byte(text), &settings)
}

// settingsSound reads settings given with a move, as they are kept; none
// given are the zero ones.
func settingsSound(response http.ResponseWriter, given *migrationSettings) (string, bool) {
	settings := migrationSettings{}
	if given != nil {
		settings = *given
	}
	if err := settings.sound(); err != nil {
		writeFailure(response, err)
		return "", false
	}
	text, _ := json.Marshal(settings)
	return string(text), true
}

// unnamed is who an address at the source that the move's people don't name
// is here, by its settings: the organization's own account at the same
// address, or at its name at the settings' domain. Anyone else — a guest, an
// address outside — is never shared with by a rule. What it finds is kept
// in people, none found too.
func (run *importRun) unnamed(ctx context.Context, people map[string]permissionInput, address string) (permissionInput, bool, error) {
	if known, asked := people[address]; asked {
		return known, known.Type != "", nil
	}
	here := run.settings.addressHere(address)
	one, err := run.api.migrationPerson(ctx, here)
	if notRefused(err) != nil {
		return permissionInput{}, false, err
	}
	if err != nil || one.UserID == "" {
		people[address] = permissionInput{}
		return permissionInput{}, false, nil
	}
	found := permissionInput{Type: "user", EmailAddress: one.Email}
	people[address] = found
	return found, true, nil
}
