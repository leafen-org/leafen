package directory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/directory/store"
)

// TargetAudience is a target audience: people and company groups a file is shared
// with all at once, as one is with the whole organization. A service's
// setting (AudienceList) says which of them it offers whom.
type TargetAudience struct {
	ID, Name, Description string
	// Users and Groups are the IDs of its members.
	Users, Groups []string
}

// Everyone is the ID of the audience there always is: all the organization's
// people, by its name.
const Everyone = "everyone"

// audienceDomain ends the domain a target audience is shared with as, as
// Google's API names it: a permission of the type domain.
const audienceDomain = ".audience.googledomains.com"

// Domain is what a permission of the type domain calls the audience, in an
// organization of the ID given.
func (audience TargetAudience) Domain(organization string) string {
	if audience.ID == Everyone {
		return organization
	}
	return audience.ID + audienceDomain
}

// The limits of a target audience, as Google's.
const (
	longestAudienceName        = 40
	longestAudienceDescription = 150
	mostAudiencesOffered       = 5
)

// The refusals of a change to the target audiences.
var (
	ErrNoAudience   = errors.New("directory: no such target audience")
	ErrAudienceName = errors.New("directory: a target audience needs a name no other has, up to 40 characters")
)

// AudienceList is the setting, of the type given, of the target audiences a
// service offers a unit's or a group's people when they share, the first the
// one it takes for its own: one to five of them, everyone until it is set.
func (directory *Directory) AudienceList(settingType string) Setting {
	return Setting{Type: settingType, Defaults: Values{audienceList: []string{Everyone}}, Check: func(values Values) error {
		listed := values.List(audienceList)
		if len(listed) < 1 || len(listed) > mostAudiencesOffered {
			return Invalid{audienceList + " takes one to five target audiences."}
		}
		current := directory.held.Load()
		if current == nil {
			return errNotOpen
		}
		for at, id := range listed {
			if _, found := current.audience(id); !found {
				return Invalid{"Not a target audience: " + id}
			}
			if slices.Contains(listed[:at], id) {
				return Invalid{"A target audience is listed once: " + id}
			}
		}
		return nil
	}}
}

// audienceList is the field of AudienceList.
const audienceList = "targetAudiences"

func (current *held) audience(id string) (TargetAudience, bool) {
	at := slices.IndexFunc(current.audiences, func(audience TargetAudience) bool { return audience.ID == id })
	if at < 0 {
		return TargetAudience{}, false
	}
	return current.audiences[at], true
}

// belongs says whether an account of the server is of the organization: a
// target audience takes in no guest, whoever its groups hold, and a guest is
// offered none.
func (directory *Directory) belongs(ctx context.Context, current *held, person string) (bool, error) {
	guest, err := directory.isGuest(ctx, current, person)
	return !guest, err
}

// Audiences are the organization's target audiences: everyone, then those
// its administrators made, by name.
func (directory *Directory) Audiences(ctx context.Context) ([]TargetAudience, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	return current.audiences, nil
}

// AudiencesFor are the target audiences a person's setting of AudienceList
// offers them, in its order; none to someone outside the organization.
func (directory *Directory) AudiencesFor(ctx context.Context, person, settingType string) ([]TargetAudience, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	if belongs, err := directory.belongs(ctx, current, person); err != nil || !belongs {
		return []TargetAudience{}, err
	}
	values, err := directory.SettingFor(ctx, person, settingType)
	if err != nil {
		return nil, err
	}
	return directory.offered(ctx, values)
}

// AudiencesOn are the target audiences a unit's setting of AudienceList
// offers, in its order; the top unit's for no unit.
func (directory *Directory) AudiencesOn(ctx context.Context, unit, settingType string) ([]TargetAudience, error) {
	values, err := directory.Setting(ctx, unit, settingType)
	if err != nil {
		return nil, err
	}
	return directory.offered(ctx, values)
}

func (directory *Directory) offered(ctx context.Context, values Values) ([]TargetAudience, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	offered := []TargetAudience{}
	for _, id := range values.List(audienceList) {
		if audience, found := current.audience(id); found {
			offered = append(offered, audience)
		}
	}
	return offered, nil
}

// AudienceDomains are the domains (TargetAudience.Domain) of the target audiences
// a person is in, themselves or in a group of theirs, everyone's left out:
// a permission names the organization itself. Someone outside it is in none.
// The server is asked for their groups only where an audience has some.
func (directory *Directory) AudienceDomains(ctx context.Context, person string) ([]string, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	if belongs, err := directory.belongs(ctx, current, person); err != nil || !belongs {
		return []string{}, err
	}
	var groups []string
	if read := directory.server().InCompanyGroups; read != nil && slices.ContainsFunc(current.audiences, func(audience TargetAudience) bool { return len(audience.Groups) > 0 }) {
		if groups, err = read(ctx, person); err != nil {
			return nil, err
		}
	}
	domains := []string{}
	for _, audience := range current.audiences {
		in := slices.Contains(audience.Users, person) || slices.ContainsFunc(audience.Groups, func(group string) bool { return slices.Contains(groups, group) })
		if audience.ID != Everyone && in {
			domains = append(domains, audience.Domain(current.organization.ID))
		}
	}
	return domains, nil
}

// AudienceOfDomain is the target audience a permission's domain names.
func (directory *Directory) AudienceOfDomain(ctx context.Context, domain string) (TargetAudience, bool, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return TargetAudience{}, false, err
	}
	id := strings.TrimSuffix(domain, audienceDomain)
	if domain == current.organization.ID {
		id = Everyone
	} else if id == domain {
		return TargetAudience{}, false, nil
	}
	audience, found := current.audience(id)
	return audience, found, nil
}

// PutAudience makes a target audience, with no ID, or writes the whole of
// the one its ID names, and answers it.
func (directory *Directory) PutAudience(ctx context.Context, wanted TargetAudience) (TargetAudience, error) {
	wanted.Name, wanted.Description = strings.TrimSpace(wanted.Name), strings.TrimSpace(wanted.Description)
	err := directory.change(ctx, func(current *held) error {
		act := "CHANGE_TARGET_AUDIENCE"
		if wanted.ID == "" {
			act, wanted.ID = "CREATE_TARGET_AUDIENCE", newID()
		} else if _, found := current.audience(wanted.ID); !found {
			return ErrNoAudience
		} else if wanted.ID == Everyone {
			return Invalid{"The audience of the whole organization can't be changed."}
		}
		if wanted.Name == "" || utf8.RuneCountInString(wanted.Name) > longestAudienceName || slices.ContainsFunc(current.audiences, func(audience TargetAudience) bool {
			return audience.ID != wanted.ID && strings.EqualFold(audience.Name, wanted.Name)
		}) {
			return ErrAudienceName
		}
		if utf8.RuneCountInString(wanted.Description) > longestAudienceDescription {
			return Invalid{"A target audience's description is up to 150 characters."}
		}
		for _, person := range wanted.Users {
			if belongs, err := directory.belongs(ctx, current, person); err != nil {
				return err
			} else if !belongs {
				return Invalid{"A target audience takes the organization's own people: " + directory.personNamed(ctx, person) + " is outside it."}
			}
		}
		ctx := telling(ctx, Did(domainSettings, act, "TARGET_AUDIENCE_NAME", wanted.Name))
		return directory.write(ctx, func(data *store.Store) error {
			return data.PutAudience(ctx, current.organization.ID, store.Audience{ID: wanted.ID, Name: wanted.Name, Description: wanted.Description,
				Created: stamp(), Users: wanted.Users, Groups: wanted.Groups})
		})
	})
	return wanted, err
}

// RemoveAudience removes a target audience no setting offers any more. What
// was shared with it reaches no one by it from then on.
func (directory *Directory) RemoveAudience(ctx context.Context, id string) error {
	return directory.change(ctx, func(current *held) error {
		audience, found := current.audience(id)
		if !found {
			return ErrNoAudience
		}
		if id == Everyone {
			return Invalid{"The audience of the whole organization can't be deleted."}
		}
		var holding []string
		if slices.ContainsFunc(current.setList, func(set SetOn) bool { return slices.Contains(set.Value.List(audienceList), id) }) {
			holding = append(holding, "org units")
		}
		if slices.ContainsFunc(current.groupList, func(set SetOnGroup) bool { return slices.Contains(set.Value.List(audienceList), id) }) {
			holding = append(holding, "groups")
		}
		if len(holding) > 0 {
			return Held{Kind: heldAudience, What: holding}
		}
		ctx := telling(ctx, Did(domainSettings, "DELETE_TARGET_AUDIENCE", "TARGET_AUDIENCE_NAME", audience.Name))
		return directory.write(ctx, func(data *store.Store) error { return data.RemoveAudience(ctx, id) })
	})
}
