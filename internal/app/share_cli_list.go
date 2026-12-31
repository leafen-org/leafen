//go:build !leafen_noapps

package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/countwords"
)

// sharedFilesAt is where the repositories whose releases have the files are: a build may say another.
var sharedFilesAt = "https://github.com/"

// sharedListAsked is a line someone asked to have in the list with
// (shared.json): whose repository, which release and file of it, and the file's
// own digest, which ties what was reviewed to what is signed. Share is the file's
// number (bringin.About.Share), by which the entry is offered to whoever has a
// link of that number: one entry's alone, or another's links would offer it.
type sharedListAsked struct {
	Share    string              `json:"share,omitempty"`
	ID       string              `json:"id"`
	Repo     string              `json:"repo"`
	Tag      string              `json:"tag"`
	File     string              `json:"file"`
	SHA256   string              `json:"sha256"`
	Uses     []string            `json:"uses"`
	License  string              `json:"license"`
	Pictures []sharedListPicture `json:"pictures,omitempty"`
}

func (asked sharedListAsked) address() string {
	return sharedFilesAt + asked.Repo + "/releases/download/" + asked.Tag + "/" + asked.File
}

// problem says why a line isn't taken, "" where it is.
func (asked sharedListAsked) problem() string {
	switch {
	case !sharedListIDPattern.MatchString(asked.ID):
		return "the id is lowercase words joined by dots and hyphens"
	case !sharedListRepoPattern.MatchString(asked.Repo) || asked.Tag == "" || strings.ContainsAny(asked.Tag+asked.File, "/\\?#% ") || !strings.HasSuffix(asked.File, bringin.Extension):
		return "it names a repository, a release's tag and its .leafenshare file, with no slashes or spaces"
	case !sharedListDigestPattern.MatchString(asked.SHA256):
		return "it has no SHA-256 of its file"
	case !sharedListLicenses[asked.License]:
		return fmt.Sprintf("the license is CC0-1.0, CC-BY-4.0 or one the Open Source Initiative approved, by its SPDX name, not %q", asked.License)
	case len(asked.Uses) != 1 || !slices.Contains(sharedListUses, asked.Uses[0]):
		return "uses has one of " + strings.Join(sharedListUses, ", ")
	case len(asked.Pictures) > sharedPicturesMost:
		return fmt.Sprintf("it has over %d pictures", sharedPicturesMost)
	}
	for at, picture := range asked.Pictures {
		address, err := url.Parse(picture.URL)
		if err != nil || !sharedPlaceAllowed(address) || !sharedListDigestPattern.MatchString(picture.SHA256) || picture.Bytes < 1 || picture.Bytes > sharedPictureMaxBytes {
			return fmt.Sprintf("picture %d has no https address, SHA-256 or size of at most %d bytes", at+1, sharedPictureMaxBytes)
		}
	}
	return ""
}

// numberedAlready is the line, or the entry of the last list, that has a line's number under another ID, "" for none.
func (asked sharedListAsked) numberedAlready(lines []sharedListAsked, entries []sharedListEntry) string {
	if asked.Share == "" {
		return ""
	}
	for _, line := range lines {
		if line.Share == asked.Share && line.ID != asked.ID {
			return line.ID
		}
	}
	for _, entry := range entries {
		if entry.Share == asked.Share && entry.ID != asked.ID {
			return entry.ID
		}
	}
	return ""
}

// sharedListSaid is what the review wrote of it (shared/<id>/words.json): the
// words shown beside "reviewed", never taken from the file unread.
type sharedListSaid struct {
	Title   map[string]string            `json:"title"`
	Words   map[string]string            `json:"words"`
	Roles   map[string]map[string]string `json:"roles"`
	Parts   map[int]map[string]string    `json:"parts"`
	Updated string                       `json:"updated"`
}

// shareListCommand makes the signed list of what was reviewed from a folder:
// its shared.json (what was asked for), for each of its lines the check's
// report (shared/<id>/check.json, of `leafen share check`) and the review's
// words (shared/<id>/words.json), and shared-revoked.json, what was taken back.
//
// Before it signs, each file is fetched again: a line new to the list, or at
// another version, whose file isn't the one that was reviewed stops it with
// nothing signed. One already listed whose maker changed or took away its file
// is listed as gone, so no maker stops everyone's list. Nothing of the files is
// kept. What the last list had of an earlier version stays reviewed, for whoever
// has it, until it is taken back. The result is read back as a server would.
//
// It is made again each week, changed or not: a server takes one made more than
// two weeks ago for none (sharedListHolds).
func shareListCommand() *cobra.Command {
	keyPath, output, first := "", "", false
	command := &cobra.Command{
		Use: "list <folder> --key <file> -o <folder>", Short: "Make the signed list of the shared things Leafen reviewed", Args: appArguments("folder", true),
		RunE: func(command *cobra.Command, args []string) error {
			if err := appKeyMissing(keyPath, leafenCommand("share list "+typedDirWord(args[0]))); err != nil {
				return err
			}
			private, _, err := readAppKeyFile(keyPath)
			if err != nil {
				return err
			}
			if output == "" {
				return errors.New("-o names the folder shared.json and shared.json.sig are written to")
			}
			public := base64.StdEncoding.EncodeToString(private.Public().(ed25519.PublicKey))
			listPath, signaturePath := filepath.Join(output, "shared.json"), filepath.Join(output, "shared.json.sig")
			if sameFile(listPath, filepath.Join(args[0], "shared.json")) {
				return errors.New("-o is the folder what was asked for is in: the signed list has the same name")
			}
			last, err := lastSharedList(listPath, signaturePath, public, first)
			if err != nil {
				return err
			}
			making := sharedListMaking{folder: args[0], last: last, list: writtenSharedList{Schema: sharedListSchema, List: sharedListKind, Serial: last.Serial + 1,
				Made: time.Now().UTC().Truncate(time.Second), Entries: []sharedListEntry{}, Passed: []sharedListPassed{}, Revoked: []sharedListRevoked{}}}
			if err := making.make(command.Context()); err != nil {
				return err
			}
			encoded, err := json.MarshalIndent(making.list, "", " ")
			if err != nil {
				return err
			}
			encoded = append(encoded, '\n')
			signature := base64.StdEncoding.EncodeToString(ed25519.Sign(private, append([]byte(sharedListSignatureMessage), encoded...)))
			read, err := verifySharedList(public, encoded, []byte(signature))
			if err == nil && len(read.PassedOver) > 0 {
				err = errors.New(strings.Join(read.PassedOver, "; "))
			}
			if err != nil {
				return fmt.Errorf("nothing is signed, as the list wouldn't be read: %w", err)
			}
			if err := os.MkdirAll(output, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(listPath, encoded, 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(signaturePath, []byte(signature+"\n"), 0o644); err != nil {
				return err
			}
			out := command.OutOrStdout()
			for _, said := range making.said {
				fmt.Fprintln(out, said)
			}
			fmt.Fprint(out, countwords.Sprintf("wrote %s, number %d (%d entries, %d parts of earlier versions, %d revoked), and %s\n",
				listPath, read.Serial, len(read.Entries), len(read.Passed), len(read.Revoked), signaturePath))
			fmt.Fprintf(out, "list key:\n%s\n", public)
			return nil
		},
	}
	command.Flags().StringVar(&keyPath, "key", "", "the list key, a `file` made by the app key command")
	command.Flags().StringVarP(&output, "output", "o", "", "the `folder` the signed list is written to, where the last one still is")
	command.Flags().BoolVar(&first, "first", false, "make the first list there is, with none before it")
	return command
}

// lastSharedList is the list before this one, which has to be there and be this
// key's: a list numbered before one a server holds is refused there, and what
// was reviewed of earlier versions is known from it alone.
func lastSharedList(listPath, signaturePath, public string, first bool) (sharedList, error) {
	raw, err := os.ReadFile(listPath)
	if errors.Is(err, os.ErrNotExist) {
		if first {
			return sharedList{}, nil
		}
		return sharedList{}, errors.New("there's no " + listPath + ": get the last list published, with its .sig, which the new one goes on from, or make the first with --first")
	}
	if err != nil {
		return sharedList{}, err
	}
	if first {
		return sharedList{}, errors.New("--first is for the first list there is, and " + listPath + " is one")
	}
	signature, err := os.ReadFile(signaturePath)
	if err != nil {
		return sharedList{}, err
	}
	last, err := verifySharedList(public, raw, signature)
	if err != nil {
		return sharedList{}, fmt.Errorf("%s: %w", listPath, err)
	}
	if len(last.PassedOver) > 0 {
		return sharedList{}, fmt.Errorf("%s has lines this Leafen can't read, which the next would lose: %s", listPath, strings.Join(last.PassedOver, "; "))
	}
	return last, nil
}

// writtenSharedList is the list as it is written.
type writtenSharedList struct {
	Schema  int                 `json:"schema"`
	List    string              `json:"list"`
	Serial  int64               `json:"serial"`
	Made    time.Time           `json:"made"`
	Entries []sharedListEntry   `json:"entries"`
	Passed  []sharedListPassed  `json:"passed"`
	Revoked []sharedListRevoked `json:"revoked"`
}

type sharedListMaking struct {
	folder string
	last   sharedList
	list   writtenSharedList
	// said is what whoever signs is told: what is new, and what is gone.
	said []string
}

func (making *sharedListMaking) make(ctx context.Context) error {
	asked := []sharedListAsked{}
	if err := readJSONFile(filepath.Join(making.folder, "shared.json"), &asked); err != nil {
		return err
	}
	if err := readJSONFile(filepath.Join(making.folder, "shared-revoked.json"), &making.list.Revoked); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	back := map[string]string{}
	for _, revoked := range making.list.Revoked {
		switch {
		case !sharedListFingerprint(revoked.Fingerprint):
			return fmt.Errorf("shared-revoked.json: %q has no fingerprint", revoked.Entry)
		case revoked.Reason["en"] == "":
			return fmt.Errorf("shared-revoked.json: %s doesn't say why, in English", revoked.Fingerprint)
		}
		back[revoked.digest()] = revoked.Fingerprint
	}
	// One revoked once stays so: a line left out by mistake would have it reviewed again.
	for _, revoked := range making.last.Revoked {
		if back[revoked.digest()] == "" {
			return fmt.Errorf("shared-revoked.json: %s was revoked in the last list, and isn't here", revoked.Fingerprint)
		}
	}
	listed := map[string]bool{}
	for _, line := range asked {
		if listed[line.ID] {
			return fmt.Errorf("shared.json: %q is there twice", line.ID)
		}
		if problem := line.problem(); problem != "" {
			return fmt.Errorf("shared.json: %q: %s", line.ID, problem)
		}
		if other := line.numberedAlready(asked, making.last.Entries); other != "" {
			return fmt.Errorf("shared.json: %q goes by the number of %q (share): a number is one entry's", line.ID, other)
		}
		entry, err := making.entry(ctx, line)
		if err != nil {
			return fmt.Errorf("shared.json: %q: %w", line.ID, err)
		}
		for _, part := range entry.Parts {
			if revoked := back[part.SHA256]; revoked != "" {
				return fmt.Errorf("shared.json: %q has part %d, revoked as %s", line.ID, part.N, revoked)
			}
			listed[entry.ID+" "+part.fingerprint()] = true
		}
		listed[line.ID] = true
		making.list.Entries = append(making.list.Entries, entry)
	}
	making.passed(listed, back)
	slices.SortFunc(making.list.Entries, func(one, other sharedListEntry) int { return strings.Compare(one.ID, other.ID) })
	return nil
}

// passed keeps what the last list had reviewed and this one's entries no longer
// have, but for what was revoked.
func (making *sharedListMaking) passed(listed map[string]bool, back map[string]string) {
	keep := func(passed sharedListPassed) {
		_, digest, _ := strings.Cut(passed.Fingerprint, ":")
		if name := passed.Entry + " " + passed.Fingerprint; back[digest] == "" && !listed[name] {
			listed[name] = true
			making.list.Passed = append(making.list.Passed, passed)
		}
	}
	for _, passed := range making.last.Passed {
		keep(passed)
	}
	for _, entry := range making.last.Entries {
		for at := range entry.Parts {
			said := entry.said(&entry.Parts[at])
			keep(sharedListPassed{Fingerprint: entry.Parts[at].fingerprint(), Bytes: entry.Parts[at].Bytes, Entry: entry.ID, Version: entry.Version,
				Maker: entry.Maker, License: entry.License, Title: said.Title, Needs: said.Needs, Roles: entry.Roles})
		}
	}
}

func (making *sharedListMaking) entry(ctx context.Context, asked sharedListAsked) (sharedListEntry, error) {
	entry := sharedListEntry{}
	checked, said := shareCheck{}, sharedListSaid{}
	own := filepath.Join(making.folder, "shared", asked.ID)
	if err := readJSONFile(filepath.Join(own, "check.json"), &checked); err != nil {
		return entry, err
	}
	if err := readJSONFile(filepath.Join(own, "words.json"), &said); err != nil {
		return entry, err
	}
	switch {
	case !checked.Pass || len(checked.Findings) > 0:
		return entry, fmt.Errorf("its check.json has %d findings: it hasn't passed", len(checked.Findings))
	case checked.Asked == nil || !reflect.DeepEqual(*checked.Asked, asked):
		return entry, errors.New("its check.json is of another line than this: check it again with --asked")
	case asked.Share != "" && checked.Share != asked.Share:
		return entry, errors.New("the number the line gives (share) isn't its file's")
	case checked.File.SHA256 != asked.SHA256:
		return entry, errors.New("its check.json is of another file than the line asks for")
	}
	if _, err := time.Parse(time.DateOnly, said.Updated); err != nil {
		return entry, errors.New("its words.json doesn't say which day it was updated, as 2026-12-30")
	}
	maker, _, _ := strings.Cut(asked.Repo, "/")
	entry = sharedListEntry{ID: asked.ID, Share: asked.Share, Version: asked.Tag, Repo: asked.Repo, Maker: maker, URL: asked.address(),
		Bytes: checked.File.Bytes, SHA256: checked.File.SHA256, Title: said.Title, Words: said.Words, Uses: asked.Uses, License: asked.License,
		NeedsLeafen: checked.NeedsLeafen, Updated: said.Updated, Pictures: asked.Pictures}
	for _, role := range checked.Roles {
		name := said.Roles[role.ID]
		if name["en"] == "" {
			return entry, fmt.Errorf("its words.json has no name in English for the role %s", role.ID)
		}
		entry.Roles = append(entry.Roles, sharedListRole{ID: role.ID, Name: name})
	}
	for _, part := range checked.Parts {
		part.Title = said.Parts[part.N]
		if len(checked.Parts) > 1 && part.Title["en"] == "" {
			return entry, fmt.Errorf("its words.json has no title in English for part %d", part.N)
		}
		entry.Parts = append(entry.Parts, part)
	}
	if problem := sharedListEntryProblem(entry); problem != "" {
		return entry, errors.New("the entry " + problem)
	}
	return entry, making.stillThere(ctx, &entry)
}

// stillThere fetches an entry's file once more, and holds it to what was reviewed.
func (making *sharedListMaking) stillThere(ctx context.Context, entry *sharedListEntry) error {
	before := (*sharedListEntry)(nil)
	if at := slices.IndexFunc(making.last.Entries, func(each sharedListEntry) bool { return each.ID == entry.ID }); at >= 0 {
		if last := &making.last.Entries[at]; last.Version == entry.Version && last.SHA256 == entry.SHA256 && last.URL == entry.URL {
			before = last
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	digest := sha256.New()
	err := fetchSharedPlace(ctx, entry.URL, entry.Bytes, digest)
	why := ""
	switch {
	case errors.Is(err, errSharedPlaceGone):
		why = "isn't there any more"
	case errors.Is(err, errSharedPlaceLonger), err == nil && hex.EncodeToString(digest.Sum(nil)) != entry.SHA256:
		why = "is another file than was reviewed"
	case err != nil && before == nil:
		return fmt.Errorf("nothing is signed: its file couldn't be fetched to be held to what was reviewed: %w", err)
	case err != nil:
		// Not having an answer says nothing of the file.
		entry.Gone = before.Gone
		making.said = append(making.said, fmt.Sprintf("%s %s: its file couldn't be asked for, so it stays as it was: %v", entry.ID, entry.Version, err))
		return nil
	}
	switch {
	case why != "" && before == nil:
		return fmt.Errorf("nothing is signed: the file at %s %s", entry.URL, why)
	case why != "":
		entry.Gone = true
		making.said = append(making.said, fmt.Sprintf("gone: %s %s: the file at %s %s", entry.ID, entry.Version, entry.URL, why))
	case before == nil:
		making.said = append(making.said, fmt.Sprintf("new: %s %s, by %s, %s: %q", entry.ID, entry.Version, entry.Maker, entry.License, entry.Title["en"]))
	}
	return nil
}

func readJSONFile(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%s isn't in the form it should be: %w", path, err)
	}
	return nil
}

func sameFile(one, other string) bool {
	first, err := os.Stat(one)
	if err != nil {
		return false
	}
	second, err := os.Stat(other)
	return err == nil && os.SameFile(first, second)
}
