package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/agenttools"
)

// A service's tool that opens something to more people only in some of its
// calls — a file moved into a shared folder, not one moved between one's own —
// asks its person about those alone (agenttools.Tool.Opens), as Leafen's own
// move of a page does (agent_page_opening_ask.go): the service's route says
// whom the call would open it to, and the question names them.

// serviceToolOpening is whom a call would open something to.
type serviceToolOpening struct {
	To []agenttools.Opening
	// Uncounted is that they are more than the server reads an answer of.
	Uncounted bool
}

func (opening serviceToolOpening) opens() bool { return opening.Uncounted || len(opening.To) > 0 }

// heldBy is a request's hash with whom the call opens to in it: the person's
// yes holds for those the question named, so a folder shared more widely
// since has the call ask again.
func (opening serviceToolOpening) heldBy(inputHash string) string {
	named, _ := json.Marshal(opening)
	digest := sha256.Sum256([]byte(inputHash + "\x00" + string(named)))
	return hex.EncodeToString(digest[:])
}

// readServiceToolOpening asks the tool's service whom the call would open
// something to; a refusal or failure of it is the call's own answer, given
// before the person is asked, with nothing done.
func readServiceToolOpening(ctx context.Context, app core.App, authority mcpAuthority, found serviceAgentTool,
	input json.RawMessage) (serviceToolOpening, *mcp.CallToolResult, error) {
	opening := serviceToolOpening{}
	made, err := serviceAgentToolRequest(ctx, found, found.tool.Opens, input)
	if err != nil || made == nil {
		return opening, nil, err
	}
	if !serviceRequestReads(found.service, made) {
		return opening, nil, serviceAgentToolBroken(found, "looks at what it opens with a request that may change what the service keeps")
	}
	answer := runServiceAgentToolRequest(ctx, app, authority, found.tool, made)
	result, ran := answer.StructuredContent.(nativeOperationResult)
	if !ran || result.Status >= http.StatusBadRequest {
		return opening, answer, nil
	}
	if result.Body == nil && result.Bytes > 0 {
		opening.Uncounted = true
		return opening, nil, nil
	}
	body, err := json.Marshal(result.Body)
	said := struct {
		OpensTo *[]agenttools.Opening `json:"opensTo"`
	}{}
	if err != nil || result.Status != http.StatusOK || json.Unmarshal(body, &said) != nil || said.OpensTo == nil {
		return opening, nil, serviceAgentToolBroken(found, "was not told whom the call opens something to")
	}
	opening.To = *said.OpensTo
	// The widest first, and in one order each time, so a yes is held to the
	// same list.
	slices.SortFunc(opening.To, func(one, other agenttools.Opening) int {
		return cmp.Or(serviceOpeningWidth(one)-serviceOpeningWidth(other), strings.Compare(one.DisplayName, other.DisplayName),
			strings.Compare(one.EmailAddress, other.EmailAddress), strings.Compare(one.Domain, other.Domain), strings.Compare(one.Role, other.Role))
	})
	return opening, nil, nil
}

func serviceOpeningWidth(opening agenttools.Opening) int {
	if width := slices.Index([]string{"anyone", "domain", "group", "user"}, opening.Type); width >= 0 {
		return width
	}
	return 0
}

// serviceOpeningNamed is how many of those it opens to a question names: more
// than one reads, and after reading what came from outside no question is asked
// that leaves any out (askedAfterOutside).
const serviceOpeningNamed = 200

// serviceOpeningNameRunes is how much of a name others chose is said; an
// address is said whole.
const serviceOpeningNameRunes = 80

var (
	serviceOpeningEdit      = mcpWords{"그러면 다음 사람이 편집할 수 있게 됩니다: %s", "These can then edit it: %s"}
	serviceOpeningComment   = mcpWords{"그러면 다음 사람이 보고 댓글을 달 수 있게 됩니다: %s", "These can then view it and comment: %s"}
	serviceOpeningView      = mcpWords{"그러면 다음 사람이 볼 수 있게 됩니다: %s", "These can then view it: %s"}
	serviceOpeningAny       = mcpWords{"그러면 다음 사람에게 열립니다: %s", "It then opens to: %s"}
	serviceOpeningUncounted = mcpWords{"그러면 이름을 다 들 수 없을 만큼 많은 사람에게 열립니다.", "It then opens to more people than can be named here."}
	serviceOpeningLink      = mcpWords{"링크가 있는 누구나", "anyone with the link"}
	serviceOpeningFound     = mcpWords{"검색으로도 찾을 수 있는 누구나", "anyone, by searching too"}
	serviceOpeningAllOf     = mcpWords{"%s 조직의 모두", "everyone at %s"}
	serviceOpeningOthers    = mcpWords{"다른 사람", "someone else"}
	serviceOpeningMore      = mcpWords{"외 %d명", "and %d more"}
)

// counts says whether its lines leave out some of whom it opens to.
func (opening serviceToolOpening) counts() bool {
	return opening.Uncounted || len(opening.To) > serviceOpeningNamed
}

// lines says the opening as the person reads it: who could edit it, who
// comment, who view, and who it opens to some other way.
func (opening serviceToolOpening) lines(language string) []string {
	if opening.Uncounted {
		return []string{serviceOpeningUncounted.in(language)}
	}
	kinds := []mcpWords{serviceOpeningEdit, serviceOpeningComment, serviceOpeningView, serviceOpeningAny}
	names := make([][]string, len(kinds))
	for _, one := range opening.To {
		kind := slices.Index(kinds, serviceOpeningKind(one.Role))
		names[kind] = append(names[kind], serviceOpeningName(one, language))
	}
	lines := []string{}
	for kind, words := range kinds {
		if len(names[kind]) == 0 {
			continue
		}
		said := names[kind]
		if len(said) > serviceOpeningNamed {
			said = append(slices.Clone(said[:serviceOpeningNamed]), fmt.Sprintf(serviceOpeningMore.in(language), len(names[kind])-serviceOpeningNamed))
		}
		lines = append(lines, fmt.Sprintf(words.in(language), strings.Join(said, ", ")))
	}
	return lines
}

func serviceOpeningKind(role string) mcpWords {
	switch role {
	case "reader":
		return serviceOpeningView
	case "commenter":
		return serviceOpeningComment
	case "writer", "fileOrganizer", "organizer", "owner":
		return serviceOpeningEdit
	}
	return serviceOpeningAny
}

// serviceOpeningName names one it opens to; a name is others' to choose, so
// it is said on one line and no longer than a name is.
func serviceOpeningName(opening agenttools.Opening, language string) string {
	name, address := appOneLine(opening.DisplayName, serviceOpeningNameRunes), saidWhole(opening.EmailAddress)
	switch {
	case opening.Type == "anyone" && opening.AllowFileDiscovery:
		return serviceOpeningFound.in(language)
	case opening.Type == "anyone":
		return serviceOpeningLink.in(language)
	case opening.Type == "domain":
		return fmt.Sprintf(serviceOpeningAllOf.in(language), cmp0(saidWhole(opening.Domain), cmp0(name, "?")))
	case name != "" && address != "" && name != address:
		return name + " (" + address + ")"
	}
	return cmp0(name, cmp0(address, serviceOpeningOthers.in(language)))
}
