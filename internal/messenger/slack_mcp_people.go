package messenger

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What the MCP server's tools say of people. An address is said only where
// the token may read them (addresses_told.go); without, its line is empty.

// mcpPerson is someone as the tools name them.
type mcpPerson struct {
	id, handle, display, real, email string
	raw                              map[string]any
}

func mcpPersonOf(raw map[string]any) mcpPerson {
	profile, _ := raw["profile"].(map[string]any)
	return mcpPerson{id: mcpArg(raw, "id"), handle: mcpArg(raw, "name"), display: mcpArg(profile, "display_name"),
		real: cmpOr(mcpArg(raw, "real_name"), mcpArg(profile, "real_name")), email: mcpArg(profile, "email"), raw: raw}
}

// called is the name they go by.
func (person mcpPerson) called() string {
	return cmpOr(person.real, person.display, person.handle, person.id)
}

// addressed is their name, their address with it: "Ada Moss <ada@example.com>".
func (person mcpPerson) addressed() string {
	if person.email == "" {
		return person.called()
	}
	return person.called() + " <" + person.email + ">"
}

// identified is their name and their ID.
func (person mcpPerson) identified() string { return person.called() + " (" + person.id + ")" }

// person is someone by their ID, read once a call: by the ID alone for one
// that can't be.
func (c *mcpCaller) person(ctx context.Context, id string) mcpPerson {
	if known, had := c.people[id]; had {
		return known
	}
	person := mcpPerson{id: id}
	if info, err := c.call(ctx, usersInfoMethod, map[string]any{"user": id}); err == nil {
		raw, _ := info["user"].(map[string]any)
		person = mcpPersonOf(raw)
	}
	if c.people == nil {
		c.people = map[string]mcpPerson{}
	}
	c.people[id] = person
	return person
}

// everyone are the workspace's people, a page of users.list at a time.
func (c *mcpCaller) everyone(ctx context.Context) ([]mcpPerson, error) {
	people, cursor := []mcpPerson{}, ""
	for range 50 {
		answer, err := c.call(ctx, usersListMethod, map[string]any{"limit": "1000", "cursor": cursor})
		if err != nil {
			return nil, err
		}
		members, _ := answer["members"].([]any)
		for _, one := range members {
			if raw, ok := one.(map[string]any); ok {
				people = append(people, mcpPersonOf(raw))
			}
		}
		if cursor = pageAfter(answer); cursor == "" {
			break
		}
	}
	return people, nil
}

// zone is the person's time zone, read once a call.
func (c *mcpCaller) zone(ctx context.Context) *time.Location {
	if c.tz == nil {
		c.tz = time.UTC
		if me, err := c.self(ctx); err == nil {
			if zone, err := time.LoadLocation(mcpArg(c.person(ctx, me).raw, "tz")); err == nil {
				c.tz = zone
			}
		}
	}
	return c.tz
}

// when is a message's or a Unix time in the person's zone.
func (c *mcpCaller) when(ctx context.Context, ts string) string {
	seconds, err := strconv.ParseFloat(ts, 64)
	if err != nil {
		return ts
	}
	return time.Unix(int64(seconds), 0).In(c.zone(ctx)).Format("2006-01-02 15:04:05 MST")
}

func yesNo(yes any) string {
	if yes == true {
		return "Yes"
	}
	return "No"
}

// mcpSearchUsers finds the people every keyword is in the name, address or
// title of; one with a - before it keeps those it is in out.
func mcpSearchUsers(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	words := append(mcpWords(args), strings.Fields(mcpArg(args, "query"))...)
	if len(words) == 0 {
		words = strings.Fields(mcpArg(args, "natural_language_query"))
	}
	if len(words) == 0 {
		return "", mcpNoCriteria
	}
	people, err := c.everyone(ctx)
	if err != nil {
		return "", err
	}
	people = slices.DeleteFunc(people, func(person mcpPerson) bool {
		profile, _ := person.raw["profile"].(map[string]any)
		said := strings.ToLower(strings.Join([]string{person.handle, person.real, person.display, person.email, mcpArg(profile, "title")}, "\n"))
		return person.raw["deleted"] == true || slices.ContainsFunc(words, func(word string) bool {
			word, out := strings.CutPrefix(strings.ToLower(word), "-")
			return strings.Contains(said, strings.Trim(word, `"`)) == out
		})
	})
	from, limit := mcpPage(args, 20, 20)
	page := people[min(from, len(people)):min(from+limit, len(people))]
	if len(page) == 0 {
		return mcpFound(words, "", ""), nil
	}
	lines := fmt.Sprintf("## Users (%d results)\n", len(page))
	for at, person := range page {
		profile, _ := person.raw["profile"].(map[string]any)
		if mcpArg(args, "response_format") == "concise" {
			lines += fmt.Sprintf("%d. %s - %s - %s\n", at+1, person.called(), person.id, person.email)
			continue
		}
		lines += fmt.Sprintf("### Result %d of %d\nName: %s\nUser ID: %s\nTitle: %s\nEmail: %s\nTimezone: %s\n", at+1, len(page), person.called(), person.id,
			mcpArg(profile, "title"), person.email, mcpArg(person.raw, "tz"))
		if picture := mcpArg(profile, "image_512"); picture != "" {
			lines += "Profile Pic: [Photo](" + picture + ")\n"
		}
		lines += "\n---\n\n"
	}
	return mcpFound(words, lines, mcpFrom(from+limit, len(people))), nil
}

func mcpChannelMembers(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	_, limit := mcpPage(args, 30, 30)
	answer, err := c.call(ctx, conversationsMembersMethod, map[string]any{"channel": channel, "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	ids, _ := answer["members"].([]any)
	format, shown := mcpArg(args, "response_format"), []string{}
	for _, one := range ids {
		id := fmt.Sprint(one)
		if format == "ids_only" {
			shown = append(shown, id+"\n")
			continue
		}
		person := c.person(ctx, id)
		if person.raw["is_bot"] == true && !mcpBool(args, "include_bots", false) || person.raw["deleted"] == true && !mcpBool(args, "include_deleted", false) {
			continue
		}
		if format == "concise" {
			shown = append(shown, "@"+person.handle+" ("+person.display+")\n")
			continue
		}
		shown = append(shown, fmt.Sprintf("## Member %d\nUser ID: %s\nUsername: @%s\nDisplay Name: %s\nReal Name: %s\nEmail: %s\nBot: %s\n\n", len(shown)+1, id, person.handle,
			person.display, person.real, person.email, yesNo(person.raw["is_bot"])))
	}
	return mcpAnswer("members", fmt.Sprintf("# Channel Members (%d)\n\n%s", len(shown), strings.Join(shown, "")), pageAfter(answer), "No more members available."), nil
}

func mcpReadProfile(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	user := mcpArg(args, "user_id")
	if user == "" {
		var err error
		if user, err = c.self(ctx); err != nil {
			return "", err
		}
	}
	answer, err := c.call(ctx, usersInfoMethod, map[string]any{"user": user, "include_locale": mcpBool(args, "include_locale", false)})
	if err != nil {
		return "", err
	}
	raw, _ := answer["user"].(map[string]any)
	person, team := mcpPersonOf(raw), c.as.workspace.Name
	profile, _ := raw["profile"].(map[string]any)
	status := mcpArg(profile, "status_emoji") + " " + mcpArg(profile, "status_text")
	if mcpArg(args, "response_format") == "concise" {
		return mcpResult(fmt.Sprintf("%s (%s)\n%s\n%s\n%s\nStatus: %s\n", person.handle, person.display, team, mcpArg(profile, "title"), person.email, status)), nil
	}
	said := ""
	for _, line := range [][2]string{{"User ID", person.id}, {"Username", person.handle}, {"Display Name", person.display}, {"Real Name", person.real}, {"Pronouns", mcpArg(profile, "pronouns")},
		{"Title", mcpArg(profile, "title")}, {"Email", person.email}, {"Organization Name", team}, {"Phone", mcpArg(profile, "phone")}, {"Status", status},
		{"Timezone", mcpArg(raw, "tz")}, {"Admin", yesNo(raw["is_admin"])}, {"Owner", yesNo(raw["is_owner"])}, {"Bot", yesNo(raw["is_bot"])}, {"Restricted", yesNo(raw["is_restricted"])}} {
		said += line[0] + ": " + line[1] + "\n"
	}
	if raw["deleted"] == true {
		said += "Deactivated: Yes\n"
	}
	if locale := mcpArg(raw, "locale"); locale != "" {
		said += "Locale: " + locale + "\n"
	}
	return mcpResult(said), nil
}
