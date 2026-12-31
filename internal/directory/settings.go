package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// Setting is a setting a service lets an administrator set on a unit or a
// group, named as the Policy API names one.
type Setting struct {
	// Type is its name, its beginning the service's: "drive_and_docs.…",
	// "calendar.…", "gmail.…".
	Type string
	// Defaults are its fields, each with the value it has where no unit
	// sets it: true or false, a word, a number (float64) of zero or more, or
	// a list of words ([]string).
	// A field takes values of its default's kind.
	Defaults Values
	// Words are the words a field takes, for one that takes only some.
	Words map[string][]string
	// OnlyOn is a service's status: a group only turns the service on
	// (groups.go).
	OnlyOn bool
	// UnitsOnly is for a setting no group sets: units alone do, as where it
	// says what a unit's people are.
	UnitsOnly bool
	// TopOnly is for a setting that holds for the whole organization: only
	// the top unit sets it.
	TopOnly bool
	// SignedIn is for a setting only an administrator themselves changes: a
	// key of theirs, whichever agent or program has it, is refused
	// (ErrSignedIn).
	SignedIn bool
	// Since names, for a setting that is on or off by its field enabled, the
	// field that says since when it has been on, "" while it is off. The
	// directory writes it: what is given of it is let go of.
	Since string
	// Check, when set, refuses a whole value its fields alone don't.
	Check func(Values) error
}

// Values are a setting's fields. What the directory answers is shared by
// everyone who reads it: never change one, make another.
type Values map[string]any

// Flag is a field that is true or false.
func (values Values) Flag(field string) bool {
	given, _ := values[field].(bool)
	return given
}

// Word is a field that is a word.
func (values Values) Word(field string) string {
	given, _ := values[field].(string)
	return given
}

// Number is a field that is a number.
func (values Values) Number(field string) float64 {
	given, _ := values[field].(float64)
	return given
}

// List is a field that is a list of words.
func (values Values) List(field string) []string {
	switch given := values[field].(type) {
	case []string:
		return given
	case []any:
		words := make([]string, 0, len(given))
		for _, each := range given {
			if word, ok := each.(string); ok {
				words = append(words, word)
			}
		}
		return words
	}
	return nil
}

// SetOn is a setting set on a unit: the fields the unit holds.
type SetOn struct {
	Unit, Type string
	Value      Values
}

// Setting is what a unit goes by for a setting: what it sets, else what the
// nearest unit above it sets, over the defaults of the service whose setting
// it is. No unit, or one that isn't there, is the top one.
func (directory *Directory) Setting(ctx context.Context, unit, settingType string) (Values, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	return current.goesBy(unit, settingType), nil
}

// SettingFor is what a person goes by for a setting: what one of their
// groups sets (groups.go), else what their unit goes by.
func (directory *Directory) SettingFor(ctx context.Context, person, settingType string) (Values, error) {
	values, _, err := directory.SettingSource(ctx, person, settingType)
	return values, err
}

// Settings are the settings set on units, by unit and type.
func (directory *Directory) Settings(ctx context.Context) ([]SetOn, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	return current.setList, nil
}

// Defaults are the settings of the services on this server, each with its
// defaults, by type.
func (directory *Directory) Defaults() map[string]Values {
	directory.serving.RLock()
	defer directory.serving.RUnlock()
	defaults := map[string]Values{}
	for settingType, setting := range directory.settings {
		defaults[settingType] = setting.Defaults
	}
	return defaults
}

// setting is the setting of a type, false for one no service named.
func (directory *Directory) setting(settingType string) (Setting, bool) {
	directory.serving.RLock()
	defer directory.serving.RUnlock()
	setting, known := directory.settings[settingType]
	return setting, known
}

// Invalid is a value a setting doesn't take; it says why.
type Invalid struct{ Why string }

func (invalid Invalid) Error() string { return invalid.Why }

// ErrSignedIn is a setting only an administrator logged in changes, asked of
// by a key of theirs.
var ErrSignedIn = errors.New("directory: only an administrator logged in changes that setting")

// changedBy refuses a change of a setting that isn't whose the request is to
// make (SignedIn).
func (setting Setting) changedBy(ctx context.Context) error {
	if who, known := account.FromContext(ctx); setting.SignedIn && known && !signedIn(who) {
		return ErrSignedIn
	}
	return nil
}

// withoutSince are a setting's values but the one the directory writes itself:
// what of them someone changed.
func (setting Setting) withoutSince(values Values) Values {
	if setting.Since == "" {
		return values
	}
	given := maps.Clone(values)
	delete(given, setting.Since)
	return given
}

// ErrNotSet is a setting the unit doesn't set itself.
var ErrNotSet = errors.New("directory: the unit doesn't set that setting")

// check refuses fields a setting doesn't have, or values of another kind.
func (setting Setting) check(given Values) error {
	for _, field := range fieldsOf(given) {
		value := given[field]
		fallback, has := setting.Defaults[field]
		if !has {
			return Invalid{"Unknown field in " + setting.Type + ": " + field}
		}
		switch fallback.(type) {
		case bool:
			if _, ok := value.(bool); !ok {
				return Invalid{field + " takes true or false."}
			}
		case string:
			word, ok := value.(string)
			if !ok {
				return Invalid{field + " takes a string."}
			}
			if words := setting.Words[field]; len(words) > 0 && !slices.Contains(words, word) {
				return Invalid{field + " takes one of " + strings.Join(words, ", ") + "."}
			}
		case float64:
			if number, ok := value.(float64); !ok || number < 0 {
				return Invalid{field + " takes a number of zero or more."}
			}
		case []string:
			if each, ok := value.([]any); !ok || len(given.List(field)) != len(each) {
				return Invalid{field + " takes a list of strings."}
			}
		}
	}
	return nil
}

func fieldsOf(values Values) []string {
	fields := make([]string, 0, len(values))
	for field := range values {
		fields = append(fields, field)
	}
	slices.Sort(fields)
	return fields
}

// Set sets a setting on a unit: the fields given over what the unit goes by
// now, which the unit then holds whole, so a later change above it doesn't
// reach it. It answers the whole.
func (directory *Directory) Set(ctx context.Context, unit, settingType string, given Values) (Values, error) {
	setting, known := directory.setting(settingType)
	if !known {
		return nil, Invalid{"Unknown setting type: settings/" + settingType}
	}
	if err := setting.check(given); err != nil {
		return nil, err
	}
	whole := Values{}
	err := directory.change(ctx, func(current *held) error {
		at, found := current.units.Get(unit)
		if !found {
			return ErrNoUnit
		}
		if err := setting.changedBy(ctx); err != nil {
			return err
		}
		if setting.TopOnly && unit != current.units.top {
			return Invalid{settingType + " holds for the whole organization: it is set on the top org unit."}
		}
		before := current.goesBy(unit, settingType)
		for field, value := range before {
			whole[field] = value
		}
		for field, value := range given {
			whole[field] = value
		}
		if setting.Since != "" {
			switch {
			case !whole.Flag("enabled"):
				whole[setting.Since] = ""
			case before.Flag("enabled"):
				whole[setting.Since] = before[setting.Since]
			default:
				whole[setting.Since] = stamp()
			}
		}
		if setting.Check != nil {
			if err := setting.Check(whole); err != nil {
				return err
			}
		}
		encoded, err := json.Marshal(whole)
		if err != nil {
			return fmt.Errorf("directory: setting %s: %w", settingType, err)
		}
		_, existed := current.set[unit][settingType]
		ctx := telling(ctx, settingActs(settingType, before, setting.withoutSince(whole), existed, "ORG_UNIT_NAME", at.Path)...)
		return directory.write(ctx, func(data *store.Store) error {
			return data.Set(ctx, store.Setting{Unit: unit, Type: settingType, Value: string(encoded), Updated: stamp()})
		})
	})
	if err != nil {
		return nil, err
	}
	return whole, nil
}

// Clear takes a setting off a unit, which goes by the unit above it again;
// ErrNotSet for one it doesn't set.
func (directory *Directory) Clear(ctx context.Context, unit, settingType string) error {
	return directory.change(ctx, func(current *held) error {
		value, set := current.set[unit][settingType]
		if !set {
			return ErrNotSet
		}
		if setting, known := directory.setting(settingType); known {
			if err := setting.changedBy(ctx); err != nil {
				return err
			}
		}
		at, _ := current.units.Get(unit)
		ctx := telling(ctx, settingActs(settingType, value, nil, true, "ORG_UNIT_NAME", at.Path)...)
		return directory.write(ctx, func(data *store.Store) error { return data.Clear(ctx, unit, settingType) })
	})
}

// Domains are the mail domains the organization allowlists, in order.
func (directory *Directory) Domains(ctx context.Context) ([]string, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	return slices.Clone(current.domains), nil
}

// Allowlists says whether the organization allowlists an address's domain.
func (directory *Directory) Allowlists(ctx context.Context, address string) (bool, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return false, err
	}
	return current.allowed[domainOf(address)], nil
}

// DomainKept is a mail domain as it is kept: in small letters, without what an
// address has before it.
func DomainKept(given string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(given), "@")))
}

// SetDomains puts domains in place of the ones the organization allowlists.
func (directory *Directory) SetDomains(ctx context.Context, wanted []string) ([]string, error) {
	domains := []string{}
	for _, given := range wanted {
		domain := DomainKept(given)
		if domain == "" || strings.ContainsAny(domain, " /@") || !strings.Contains(domain, ".") {
			return nil, Invalid{"Not a mail domain: " + domain}
		}
		domains = append(domains, domain)
	}
	if err := directory.change(ctx, func(current *held) error {
		acts := []Act{}
		for _, domain := range domains {
			if !current.allowed[domain] {
				acts = append(acts, Did(domainSettings, "ADD_TRUSTED_DOMAINS", "DOMAIN_NAME", domain))
			}
		}
		for _, domain := range current.domains {
			if !slices.Contains(domains, domain) {
				acts = append(acts, Did(domainSettings, "REMOVE_TRUSTED_DOMAINS", "DOMAIN_NAME", domain))
			}
		}
		ctx := telling(ctx, acts...)
		return directory.write(ctx, func(data *store.Store) error { return data.SetDomains(ctx, current.organization.ID, domains) })
	}); err != nil {
		return nil, err
	}
	return directory.Domains(ctx)
}
