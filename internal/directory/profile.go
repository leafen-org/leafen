package directory

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/directory/store"
)

// A person's profile is what they say of themselves beside their account:
// each field is theirs to write, as far as their unit lets its people (the
// setting directory.profile_editing), and is shown to themselves alone or to
// those of the organization who find them. Their name, address and picture
// are the account's, and their place in the company its directory's
// (account.Place).

// Field is one thing a person says of themselves.
type Field string

// The fields of a profile.
const (
	FieldBirthday      Field = "birthday"
	FieldPhones        Field = "phones"
	FieldPronouns      Field = "pronouns"
	FieldIntroduction  Field = "introduction"
	FieldWorkLocation  Field = "workLocation"
	FieldPronunciation Field = "pronunciation"
	FieldGender        Field = "gender"
)

// Fields are the fields of a profile, in order.
func Fields() []Field {
	return []Field{FieldBirthday, FieldPhones, FieldPronouns, FieldIntroduction, FieldWorkLocation, FieldPronunciation, FieldGender}
}

// Audience is who sees a field.
type Audience string

// The audiences of a field.
const (
	OnlyMe     Audience = "ONLY_ME"
	Colleagues Audience = "ORGANIZATION"
)

// Shown is who sees a field until its person says otherwise: a birthday and
// a gender themselves alone, the rest the organization.
func (field Field) Shown() Audience {
	if field == FieldBirthday || field == FieldGender {
		return OnlyMe
	}
	return Colleagues
}

// allows is the field of directory.profile_editing that lets a unit's
// people write this one.
func (field Field) allows() string {
	return "allow" + strings.ToUpper(string(field[:1])) + string(field[1:])
}

// Profile is what a person says of themselves; a field left empty says
// nothing.
type Profile struct {
	Birthday Birthday
	Phones   []Phone
	// Pronouns, Gender and WorkLocation are in their own words, as is
	// Introduction, a few lines long; Pronunciation is how their name is said.
	Pronouns, Introduction, WorkLocation, Pronunciation, Gender string
}

// Birthday is a day of the year, with the year 0 for one not given.
type Birthday struct {
	Year  int `json:"year,omitempty"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

// Phone is a phone number, as its person writes it, and its kind: "work",
// "mobile", "home" or their own word.
type Phone struct {
	Number string `json:"number"`
	Kind   string `json:"kind,omitempty"`
}

// The most a field holds.
const (
	mostPhones       = 10
	mostWords        = 256
	mostIntroduction = 2000
)

func (profile *Profile) words(field Field) *string {
	switch field {
	case FieldPronouns:
		return &profile.Pronouns
	case FieldIntroduction:
		return &profile.Introduction
	case FieldWorkLocation:
		return &profile.WorkLocation
	case FieldPronunciation:
		return &profile.Pronunciation
	case FieldGender:
		return &profile.Gender
	}
	return nil
}

// encode is a field as the directory keeps it, "" for one that says
// nothing, refusing what it doesn't hold.
func (profile Profile) encode(field Field) (string, error) {
	var value any
	switch field {
	case FieldBirthday:
		day := profile.Birthday
		if day == (Birthday{}) {
			return "", nil
		}
		// A year not given may be a leap one.
		year := day.Year
		if year == 0 {
			year = 2000
		}
		at := time.Date(year, time.Month(day.Month), day.Day, 0, 0, 0, 0, time.UTC)
		if at.Year() != year || int(at.Month()) != day.Month || at.Day() != day.Day || year < 1800 || at.After(time.Now().AddDate(0, 0, 1)) {
			return "", Invalid{"Not a birthday: a month and a day, and a year up to now when it is given."}
		}
		value = day
	case FieldPhones:
		phones := []Phone{}
		for _, phone := range profile.Phones {
			phone.Number, phone.Kind = strings.TrimSpace(phone.Number), strings.TrimSpace(phone.Kind)
			if phone.Number == "" {
				continue
			}
			if utf8.RuneCountInString(phone.Number) > mostWords || utf8.RuneCountInString(phone.Kind) > mostWords {
				return "", Invalid{"A phone number is too long."}
			}
			phones = append(phones, phone)
		}
		if len(phones) == 0 {
			return "", nil
		}
		if len(phones) > mostPhones {
			return "", Invalid{fmt.Sprintf("A profile holds up to %d phone numbers.", mostPhones)}
		}
		value = phones
	default:
		words := profile.words(field)
		if words == nil {
			return "", Invalid{"Not a field of a profile: " + string(field)}
		}
		said, most := strings.TrimSpace(*words), mostWords
		if field == FieldIntroduction {
			most = mostIntroduction
		}
		if said == "" {
			return "", nil
		}
		if utf8.RuneCountInString(said) > most {
			return "", Invalid{fmt.Sprintf("%s holds up to %d characters.", field, most)}
		}
		value = said
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

// read puts a field as the directory keeps it into the profile; one that
// can't be read says nothing.
func (profile *Profile) read(field store.ProfileField) {
	switch Field(field.Field) {
	case FieldBirthday:
		_ = json.Unmarshal([]byte(field.Value), &profile.Birthday)
	case FieldPhones:
		_ = json.Unmarshal([]byte(field.Value), &profile.Phones)
	default:
		if words := profile.words(Field(field.Field)); words != nil {
			_ = json.Unmarshal([]byte(field.Value), words)
		}
	}
}

// OwnField is a field of a person's own profile: who sees it, and whether
// their unit lets them write it. One it doesn't is shown to no one else.
type OwnField struct {
	Audience Audience
	Allowed  bool
}

// OwnProfile is a person's profile as they themselves see it, whole, with
// who sees each field.
func (directory *Directory) OwnProfile(ctx context.Context, person string) (Profile, map[Field]OwnField, error) {
	profile, fields := Profile{}, map[Field]OwnField{}
	allowed, err := directory.SettingFor(ctx, person, profileEditing)
	if err != nil {
		return profile, nil, err
	}
	for _, field := range Fields() {
		fields[field] = OwnField{Audience: field.Shown(), Allowed: allowed.Flag(field.allows())}
	}
	data, err := directory.file()
	if err != nil {
		return profile, nil, err
	}
	kept, err := data.Profiles(ctx, []string{person}, "")
	if err != nil {
		return profile, nil, err
	}
	for _, field := range kept {
		profile.read(field)
		own := fields[Field(field.Field)]
		own.Audience = Audience(field.Audience)
		fields[Field(field.Field)] = own
	}
	return profile, fields, nil
}

// ErrNotAllowed is a field a person's unit doesn't let its people write.
var ErrNotAllowed = Invalid{"Drive and Office's administrator doesn't let people change this part of their profile."}

// SaveProfile writes the fields of a person's profile that shown names,
// each as it is in profile, shown to its audience — "" for who sees it now,
// or would by default; an empty one is taken away.
func (directory *Directory) SaveProfile(ctx context.Context, person string, profile Profile, shown map[Field]Audience) error {
	_, own, err := directory.OwnProfile(ctx, person)
	if err != nil {
		return err
	}
	fields := []store.ProfileField{}
	for _, field := range Fields() {
		audience, named := shown[field]
		if !named {
			continue
		}
		if audience == "" {
			audience = own[field].Audience
		}
		if audience != OnlyMe && audience != Colleagues {
			return Invalid{"Not an audience: " + string(audience)}
		}
		value, err := profile.encode(field)
		if err != nil {
			return err
		}
		// Taking one's own words away is always theirs to do.
		if value != "" && !own[field].Allowed {
			return ErrNotAllowed
		}
		fields = append(fields, store.ProfileField{Person: person, Field: string(field), Value: value, Audience: string(audience)})
	}
	if len(fields) != len(shown) {
		return Invalid{"Not a field of a profile."}
	}
	if len(fields) == 0 {
		return nil
	}
	return directory.change(ctx, func(*held) error {
		return directory.write(ctx, func(data *store.Store) error { return data.PutProfile(ctx, fields) })
	})
}

// shownProfiles are what people show the organization of themselves, by
// ID, leaving out what their unit doesn't let them say.
func (directory *Directory) shownProfiles(ctx context.Context, people []string) (map[string]Profile, error) {
	shown := map[string]Profile{}
	if len(people) == 0 {
		return shown, nil
	}
	data, err := directory.file()
	if err != nil {
		return nil, err
	}
	kept, err := data.Profiles(ctx, slices.Compact(slices.Sorted(slices.Values(people))), string(Colleagues))
	if err != nil {
		return nil, err
	}
	for _, field := range kept {
		allowed, err := directory.SettingFor(ctx, field.Person, profileEditing)
		if err != nil {
			return nil, err
		}
		if !allowed.Flag(Field(field.Field).allows()) {
			continue
		}
		profile := shown[field.Person]
		profile.read(field)
		shown[field.Person] = profile
	}
	return shown, nil
}
