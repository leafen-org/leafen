package main

import (
	"encoding/base64"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The person's folders: what their mail server lists (IMAP LIST, RFC 3501
// 6.3.8) — Gmail's labels among them — or, through Google's sign-in, the
// labels Gmail's API lists. A folder with a special use (RFC 6154: sent
// mail, drafts, spam …) is named by that use, which the screen says in the
// person's language whatever the server calls it; any other by its own name,
// decoded from IMAP's modified UTF-7. Each comes with the id the inbox and
// read actions take as their folder. Every folder is listed, a page at a
// time, each answer ending with the cursor the next page starts from; a
// folder whose name can't go into a command is counted, not left out unsaid.
// Folders are only read here: nothing is moved, renamed, made or deleted.

const (
	inboxName = "INBOX"
	// How long a folder's id may be.
	folderNameMax = 1000
	// How much of the folders one answer holds, well inside what a run may
	// answer; the rest come by the cursor it ends with.
	folderPageBytes = 512 << 10
)

type folder struct {
	// What inbox and read take as their folder: the IMAP mailbox's name as
	// the server gave it, or a Gmail label's id.
	ID string `json:"id"`
	// Its special use, if it has one: inbox, flagged, important, sent,
	// drafts, all, archive, junk or trash.
	Role string `json:"role,omitempty"`
	// Its own name: the last part of its path, or the path below the
	// nearest folder of the person's own listed above it.
	Name string `json:"name"`
	// How many of the person's own folders it is inside.
	Depth int `json:"depth"`
}

// The order the special folders come in, after the inbox.
var roleOrder = []string{"inbox", "flagged", "important", "sent", "drafts", "all", "archive", "junk", "trash"}

// The roles IMAP's special-use attributes give (\Important is Gmail's).
var specialUse = map[string]string{
	`\flagged`: "flagged", `\important`: "important", `\sent`: "sent", `\drafts`: "drafts",
	`\all`: "all", `\archive`: "archive", `\junk`: "junk", `\trash`: "trash",
}

// listedFolder is a folder as the server gave it: its id, its role, and the
// parts of its path, decoded.
type listedFolder struct {
	id    string
	role  string
	parts []string
}

func isInbox(name string) bool { return name == "" || strings.EqualFold(name, inboxName) }

// usableName is a folder name that can go into a command as it came: plain
// characters, nothing Leafen would fill as a placeholder.
func usableName(name string) bool {
	if name == "" || len(name) > folderNameMax || strings.Contains(name, "{{") {
		return false
	}
	for index := 0; index < len(name); index++ {
		if name[index] < 0x20 || name[index] > 0x7e {
			return false
		}
	}
	return true
}

// mailboxArgument is a folder's name as a command's argument: the inbox as
// itself, any other quoted.
func mailboxArgument(name string) (string, error) {
	if isInbox(name) {
		return inboxName, nil
	}
	if !usableName(name) {
		return "", errFolder
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`, nil
}

// decodeFolderName reads a name in IMAP's modified UTF-7 (RFC 3501 5.1.3):
// "&", UTF-16 in base64 with "," for "/", then "-"; "&-" is "&". A part
// that doesn't decode is kept as it came.
func decodeFolderName(raw string) string {
	var out strings.Builder
	for index := 0; index < len(raw); index++ {
		if raw[index] != '&' {
			out.WriteByte(raw[index])
			continue
		}
		end := strings.IndexByte(raw[index+1:], '-')
		if end < 0 {
			out.WriteString(raw[index:])
			break
		}
		run := raw[index+1 : index+1+end]
		index += end + 1
		if run == "" {
			out.WriteByte('&')
			continue
		}
		data, err := base64.RawStdEncoding.DecodeString(strings.ReplaceAll(run, ",", "/"))
		if err != nil || len(data)%2 != 0 {
			out.WriteString("&" + run + "-")
			continue
		}
		units := make([]uint16, len(data)/2)
		for at := range units {
			units[at] = uint16(data[2*at])<<8 | uint16(data[2*at+1])
		}
		out.WriteString(string(utf16.Decode(units)))
	}
	return out.String()
}

// listedFolders reads the LIST responses: every folder that can be opened,
// with its role and its path's parts, and how many more the server listed
// whose names can't go into a command (usableName).
func listedFolders(answers []response) ([]listedFolder, int) {
	out, unopenable := []listedFolder{}, 0
	for _, answer := range answers {
		values := answer.values
		if len(values) < 4 || !strings.EqualFold(values[0].text, "LIST") || values[1].kind != 'l' || values[3].kind == 'n' {
			continue
		}
		name := values[3].text
		attributes := flagsOf(values[1])
		// Only a place in the folders' tree, no folder of its own.
		if hasFlag(attributes, `\Noselect`) || hasFlag(attributes, `\NonExistent`) {
			continue
		}
		if !usableName(name) {
			unopenable++
			continue
		}
		role := ""
		if isInbox(name) {
			role, name = "inbox", inboxName
		} else {
			for _, attribute := range attributes {
				if found := specialUse[strings.ToLower(attribute)]; found != "" {
					role = found
					break
				}
			}
		}
		raw := []string{name}
		if values[2].kind != 'n' && values[2].text != "" {
			raw = strings.Split(name, values[2].text)
		}
		parts := make([]string, len(raw))
		for index, part := range raw {
			parts[index] = decodeFolderName(part)
		}
		out = append(out, listedFolder{id: name, role: role, parts: parts})
	}
	return out, unopenable
}

// folderListing is the folders action's answer: a page of the folders in
// the order they are shown, the cursor the next page starts from (none at
// the end), how many folders there are in all, and how many the server
// listed whose names this app can't open.
type folderListing struct {
	Folders    []folder `json:"folders"`
	Next       string   `json:"next,omitempty"`
	Total      int      `json:"total"`
	Unopenable int      `json:"unopenable,omitempty"`
}

// folderPage is the page of all that a cursor starts: "<place>:<id>", the
// place after the last folder an earlier page gave and that folder's id.
// The page goes on after that folder wherever it is now, folders having come
// or gone since, or from the place it left if it's gone — a folder given
// twice rather than one left out; it holds as many folders as fit in
// folderPageBytes, at least one.
func folderPage(all []folder, cursor string) ([]folder, string, error) {
	start := 0
	if cursor != "" {
		place, last, ok := strings.Cut(cursor, ":")
		at, err := strconv.Atoi(place)
		if !ok || err != nil || at < 1 {
			return nil, "", errInput
		}
		start = min(at, len(all))
		if start == 0 || all[start-1].ID != last {
			start = min(at-1, len(all))
			for index, each := range all {
				if each.ID == last {
					start = index + 1
					break
				}
			}
		}
	}
	end, size := start, 0
	for end < len(all) {
		encoded, err := json.Marshal(all[end])
		if err != nil {
			return nil, "", err
		}
		if end > start && size+len(encoded)+1 > folderPageBytes {
			break
		}
		size += len(encoded) + 1
		end++
	}
	next := ""
	if end < len(all) {
		next = strconv.Itoa(end) + ":" + all[end-1].ID
	}
	return all[start:end], next, nil
}

// arrange puts the folders in the order they are shown: the inbox, the
// special ones (the first of each use; another of the same use is one of
// the person's own), then the person's own by their paths, each inside the
// one above it.
func arrange(all []listedFolder) []folder {
	taken := map[string]bool{}
	special, own := []listedFolder{}, []listedFolder{}
	for _, each := range all {
		if each.role != "" && !taken[each.role] {
			taken[each.role] = true
			special = append(special, each)
			continue
		}
		each.role = ""
		own = append(own, each)
	}
	if !taken["inbox"] {
		special = append(special, listedFolder{id: inboxName, role: "inbox", parts: []string{inboxName}})
	}
	rank := map[string]int{}
	for index, role := range roleOrder {
		rank[role] = index
	}
	sort.SliceStable(special, func(left, right int) bool { return rank[special[left].role] < rank[special[right].role] })
	sort.SliceStable(own, func(left, right int) bool { return pathBefore(own[left].parts, own[right].parts) })
	out := make([]folder, 0, len(special)+len(own))
	for _, each := range special {
		out = append(out, folder{ID: each.id, Role: each.role, Name: each.parts[len(each.parts)-1]})
	}
	depths := map[string]int{}
	key := func(parts []string) string { return strings.Join(parts, "\x00") }
	for _, each := range own {
		depth, from := 0, 0
		for above := len(each.parts) - 1; above >= 1; above-- {
			if found, ok := depths[key(each.parts[:above])]; ok {
				depth, from = found+1, above
				break
			}
		}
		// Folders under the inbox (INBOX.Projects) are the person's own, shown as theirs.
		if from == 0 && len(each.parts) > 1 && isInbox(each.parts[0]) {
			from = 1
		}
		depths[key(each.parts)] = depth
		out = append(out, folder{ID: each.id, Name: strings.Join(each.parts[from:], "/"), Depth: depth})
	}
	return out
}

// pathBefore orders paths part by part, ignoring case, a folder before
// those inside it.
func pathBefore(left, right []string) bool {
	for index := 0; index < len(left) && index < len(right); index++ {
		a, b := strings.ToLower(left[index]), strings.ToLower(right[index])
		if a != b {
			return a < b
		}
		if left[index] != right[index] {
			return left[index] < right[index]
		}
	}
	return len(left) < len(right)
}
