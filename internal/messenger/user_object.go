package messenger

import (
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// outOfUse says whether someone has no account to use here: deactivated, or
// brought by an import and not invited.
func outOfUse(person store.Person) bool {
	return person.Deactivated || person.Kind == "imported" && !person.Invited
}

// userRecord is a person as users.list and users.info show them, in its
// contract's shape (contracts/messenger-users-wire.json): an app's bot by
// its username (handleOf), its display name its real name.
func userRecord(workspace store.Workspace, person store.Person) userWire {
	name := person.Name()
	if person.Kind == "bot" && person.App != "" {
		name = handleOf(person)
	}
	zone, label, offset := zoneOf(person.Profile.TZ, time.Now())
	return userWire{
		Color:             nameColor(person.ID),
		ID:                person.ID,
		TeamID:            workspace.ID,
		Name:              name,
		RealName:          person.RealName,
		Deleted:           outOfUse(person),
		IsBot:             person.Kind == "bot",
		IsWorkflowBot:     person.Kind == "bot" && person.App == "" && !store.IsServiceBot(workspace.Org, person.ID),
		IsAdmin:           isAdmin(person.Role),
		IsOwner:           person.Role == "owner" || person.Role == "primary_owner",
		IsPrimaryOwner:    person.Role == "primary_owner",
		IsRestricted:      isGuest(person.Role),
		IsUltraRestricted: person.Role == "single_channel_guest",
		// Someone of another server's organization, met in a shared channel.
		IsExternal: person.Kind == "remote",
		// Someone invited by address who hasn't come yet, as the Web API says
		// one.
		IsInvitedUser: person.Invited,
		TZ:            zone,
		TZLabel:       label,
		TZOffset:      offset,
		Profile:       profileObject(workspace, person),
	}
}

// profileObject is a person's profile as Slack's Web API writes it.
func profileObject(workspace store.Workspace, person store.Person) userProfileWire {
	profile := person.Profile
	text, canonical, emoji, expires := statusNow(profile, time.Now())
	object := userProfileWire{
		RealName: person.RealName, RealNameNormalized: person.RealName,
		DisplayName: person.DisplayName, DisplayNameNormalized: person.DisplayName,
		Title: profile.Title, Phone: profile.Phone, Pronouns: profile.Pronouns, Email: profile.Email,
		NamePronunciation: profile.NamePronunciation, NameRecording: nameRecordingObject(profile.NameRecording), StartDate: profile.StartDate,
		StatusText: text, StatusTextCanonical: canonical, StatusEmoji: emoji, StatusExpiration: expires,
		OutsideImage512: photoURL(store.Profile{PhotoKey: profile.OutsidePhotoKey}),
		Team:            workspace.ID,
		// An app's bot says its app, and its ID as a bot, its app taken out or not.
		APIAppID: person.App, BotID: person.Bot.ID,
	}
	if url := photoURL(profile); url != "" {
		object.AvatarHash, object.IsCustomImage = strconv.FormatInt(profile.PhotoChanged, 36), true
		object.Image24, object.Image32, object.Image48, object.Image72 = url, url, url, url
		object.Image192, object.Image512, object.Image1024, object.ImageOriginal = url, url, url, url
	}
	return object
}

// zoneOf is a person's time zone as the Web API's user object writes it: its
// name, label and offset from UTC in seconds now.
func zoneOf(name string, now time.Time) (string, string, int) {
	zone, err := time.LoadLocation(name)
	if name == "" || err != nil {
		zone, name = time.Local, time.Local.String()
	}
	label, offset := now.In(zone).Zone()
	return name, label, offset
}

// ofTeam is a person as users.list and users.info show them, of their
// organization where it is another's ("" for this one's).
func ofTeam(object userWire, team string) userWire {
	if team != "" {
		object.TeamID, object.Profile.Team = team, team
	}
	return object
}

// profileFieldsSaid are what a profile says in the organization's own
// fields, as a profile carries them: {} for nothing.
func profileFieldsSaid(values map[string]store.ProfileValue) map[string]userProfileFieldWire {
	said := make(map[string]userProfileFieldWire, len(values))
	for id, one := range values {
		said[id] = userProfileFieldWire(one)
	}
	return said
}

// userEvent is the live line's word of someone as they are now
// (userChangeEvent and the others of the contract's).
func userEvent(record userEventWire) realtime.Event {
	return realtime.Event(slackapi.Fields(record))
}
