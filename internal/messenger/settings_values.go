package messenger

import (
	"context"
	"encoding/json"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Settings' values as they are kept and read: approved email domains,
// blocked previews, the workspace's language.

// domainName is an email address's domain as an approved one is written.
var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// emailDomains are approved domains as they are kept: lower-case, each once,
// no more than 50; one not a domain is refused.
func emailDomains(given []string) ([]string, error) {
	kept := []string{}
	for _, one := range given {
		one = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(one), "@")))
		if one == "" || slices.Contains(kept, one) {
			continue
		}
		if !domainName.MatchString(one) || len(kept) == 50 {
			return nil, slackapi.Refuse("invalid_email_domain")
		}
		kept = append(kept, one)
	}
	return kept, nil
}

// emailDomain is the workspace's approved domains as Slack's team.info and
// email_domain_changed say them: joined by commas, "" while none lets anyone
// in.
func (set settings) emailDomain() string {
	if !set.DomainsJoin {
		return ""
	}
	return strings.Join(set.Domains, ",")
}

// joinsByDomain says whether a person's email address lets them come into a
// workspace by themselves.
func (set settings) joinsByDomain(email string) bool {
	_, domain, found := strings.Cut(strings.ToLower(email), "@")
	return found && set.DomainsJoin && slices.Contains(set.Domains, domain)
}

// mostBlocked is how many websites a workspace may show no previews of.
const mostBlocked = 1000

// websiteName is a website's host as two of them are compared: lower-case, no
// "www." before it, a name in another script than Latin's in the letters it
// is looked up by; "" for none. An address of numbers and a bare name of the
// server's own network are hosts as well.
func websiteName(host string) string {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if at, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return at.String()
	}
	host = strings.TrimPrefix(host, "www.")
	if plainHost.MatchString(host) && len(host) <= 253 {
		return host
	}
	plain, err := idna.Lookup.ToASCII(host)
	if err != nil || len(plain) > 253 {
		return ""
	}
	return plain
}

// plainHost is a host written in Latin letters.
var plainHost = regexp.MustCompile(`^[a-z0-9_]([a-z0-9._-]*[a-z0-9_])?$`)

// websiteShown is a website's name as people read it.
func websiteShown(name string) string {
	if shown, err := idna.Lookup.ToUnicode(name); err == nil {
		return shown
	}
	return name
}

// linkAlone is a link blocked by itself, not its whole website, as it is
// kept; "" for what is no web link with a page in it.
func linkAlone(one string) string {
	address, err := url.Parse(strings.TrimSpace(one))
	if err != nil || (address.Scheme != "https" && address.Scheme != "http") || websiteName(address.Hostname()) == "" || len(one) > previewLinkLength {
		return ""
	}
	return address.String()
}

// websites are the blocked websites as they are kept, each once, as people
// read them — and the links blocked alone among them, whole. Those kept already stay whatever they are; a new one that is no
// host is refused, and so is one too many.
func websites(given, was []string) ([]string, error) {
	kept, seen := []string{}, map[string]bool{}
	for _, one := range given {
		name := websiteName(one)
		if link := linkAlone(one); name == "" && link != "" {
			if !seen[link] {
				seen[link] = true
				kept = append(kept, link)
			}
			continue
		}
		if name == "" && slices.Contains(was, one) {
			name = one
		} else if name == "" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		if !seen[name] {
			seen[name] = true
			kept = append(kept, websiteShown(name))
		}
	}
	if len(kept) > mostBlocked && len(kept) > len(was) {
		return nil, slackapi.Refuse("too_many_websites")
	}
	return kept, nil
}

// previewBlocked says whether a link is of a website the workspace shows no
// previews of — its host, or one under it —, or is blocked itself.
func (set settings) previewBlocked(link string) bool {
	address, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := websiteName(address.Hostname())
	return host != "" && slices.ContainsFunc(set.BlockedPreviews, func(one string) bool {
		if one == address.String() {
			return true
		}
		blocked := websiteName(one)
		return blocked != "" && (host == blocked || strings.HasSuffix(host, "."+blocked))
	})
}

// blockPreviews adds a link's website — or the link alone — to those the
// workspace shows no previews of.
func (w *web) blockPreviews(ctx context.Context, me caller, link string, alone bool) error {
	address, err := url.Parse(link)
	if err != nil || websiteName(address.Hostname()) == "" {
		return slackapi.Refuse("invalid_arguments")
	}
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	set, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return err
	}
	if set.previewBlocked(link) {
		return nil
	}
	host := websiteShown(websiteName(address.Hostname()))
	if alone {
		host = address.String()
	}
	if set.BlockedPreviews, err = websites(append(slices.Clone(set.BlockedPreviews), host), set.BlockedPreviews); err != nil {
		return err
	}
	kept, err := json.Marshal(set)
	if err != nil {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceSetting(me.workspace.ID, settingsKey, string(kept)); err != nil {
			return err
		}
		return w.audit(writer, me, "pref.settings", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"blocked_preview": host})
	})
}

// localeTag is a language's tag as the server's languages are named.
var localeTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)

// workspaceLocale is the language a workspace writes in: its own, else its
// primary owner's; English when neither is known.
func (service *Service) workspaceLocale(ctx context.Context, data *store.Store, workspace store.Workspace) string {
	if set, err := settingsOf(ctx, data, workspace.ID); err == nil && set.Locale != "" {
		return set.Locale
	}
	service.mu.RLock()
	language := service.language
	service.mu.RUnlock()
	if language == nil {
		return "en"
	}
	members, err := data.Members(ctx, workspace)
	if err != nil {
		return "en"
	}
	for _, member := range members {
		if member.Role == "primary_owner" && member.AccountID != "" {
			if tag, err := language(ctx, member.AccountID); err == nil && tag != "" {
				return tag
			}
		}
	}
	return "en"
}
