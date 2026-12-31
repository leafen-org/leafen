//go:build !leafen_noapps

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/countwords"
)

// shareCheck is what `leafen share check` made of a file, in check.json: what
// the file is by its own bytes, never by what it says of them, for the list to
// name it by (share_cli_list.go); Findings, any one of which keeps it off the
// list whatever a reviewer says; and Listed, all that a reviewer has to decide
// on, each with where it is. What couldn't all be listed is found too.
type shareCheck struct {
	Schema      int                 `json:"schema"`
	Leafen      string              `json:"leafen"`
	File        shareCheckFile      `json:"file"`
	Share       string              `json:"share,omitempty"`
	NeedsLeafen string              `json:"needsLeafen,omitempty"`
	Asked       *sharedListAsked    `json:"asked,omitempty"`
	Pass        bool                `json:"pass"`
	Roles       []bringin.Role      `json:"roles"`
	Parts       []sharedListPart    `json:"parts"`
	Pictures    []sharedListPicture `json:"pictures"`
	Findings    []shareFinding      `json:"findings"`
	Listed      []shareListed       `json:"listed"`
	// Readme is what is in it, as its repository's README tells it (share_readme.go).
	Readme string `json:"readme"`
}

type shareCheckFile struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// shareFinding is one thing that keeps it off: the rule, the part, where in it, and its words.
type shareFinding struct {
	Rule  string `json:"rule"`
	Part  int    `json:"part"`
	Where string `json:"where"`
	Quote string `json:"quote"`
}

// shareListed is one thing to decide on: What it is, the part, where in it, and
// its words — or, where they are many, Path, a file beside check.json with all
// of them. Address is where it leads, Differs that its words read as another
// address, and Count how many letters no one sees it has.
type shareListed struct {
	What    string `json:"what"`
	Part    int    `json:"part"`
	Where   string `json:"where"`
	Text    string `json:"text,omitempty"`
	Address string `json:"address,omitempty"`
	Differs bool   `json:"differs,omitzero"`
	Count   int    `json:"count,omitzero"`
	Path    string `json:"path,omitempty"`
}

// What keeps it off: the names an agent and the review's own words read them by.
const (
	shareFoundFile     = "file"     // the file isn't one a Leafen shares, or isn't what was asked for
	shareFoundKind     = "kind"     // a part this Leafen doesn't know, or can't look through
	shareFoundSends    = "sends"    // a step that sends says anything of to where, to whom or what
	shareFoundOutside  = "outside"  // a screen, a picture or a file of another site that opens by itself
	shareFoundRuns     = "runs"     // a program, an installer or a script
	shareFoundMacro    = "macro"    // an office document with macros
	shareFoundPacked   = "packed"   // an archive, whatever is in it
	shareFoundAsked    = "asked"    // the line asking for it: its license, its use, its pictures
	shareFoundReadme   = "readme"   // its repository's README tells of something else than is in it
	shareFoundUnlisted = "unlisted" // more to decide on than can be listed
)

// What is listed.
const (
	shareListedWords    = "words"    // all the words of a part, each where it is
	shareListedButton   = "button"   // what a button puts in or does, unfolded
	shareListedLink     = "link"     // an address someone may press, with the words shown there
	shareListedFormula  = "formula"  // what makes an address
	shareListedDocument = "document" // a file in it, and the words read of it
	shareListedUnseen   = "unseen"   // letters or words not seen on the screen
	shareListedPerson   = "person"   // a mail address, a phone number, an account's or a card's number, a name a file keeps of its maker
	shareListedSheet    = "sheet"    // a hidden sheet
	shareListedPicture  = "picture"  // a picture of the line asking for it
	shareListedCode     = "code"     // what a browser runs
	shareListedRuns     = "runs"     // what runs by itself: what starts it, and what it does
)

func shareCheckCommand() *cobra.Command {
	output, line, id, pictures, readme := "", "", "", "", ""
	command := &cobra.Command{
		Use: "check <file> -o <folder>", Short: "Look through a shared file for Leafen’s reviewed list: what keeps it off, and what a reviewer decides on",
		Args: appArguments("shared file", true),
		RunE: func(command *cobra.Command, args []string) error {
			if output == "" {
				return errors.New("-o names the folder check.json, and what has to be read, are written to")
			}
			asked, all := (*sharedListAsked)(nil), []sharedListAsked{}
			if line != "" && readme == "" {
				return errors.New("--readme names the README.md of the repository the line names, as it is at the line's tag")
			}
			if line != "" {
				if err := readJSONFile(line, &all); err != nil {
					return err
				}
				named := func(each sharedListAsked) bool { return each.ID == id }
				at := slices.IndexFunc(all, named)
				if at < 0 {
					return fmt.Errorf("%s has no %q (--id)", line, id)
				}
				// The first alone would be looked through, and the other pass by it.
				if slices.ContainsFunc(all[at+1:], named) {
					return fmt.Errorf("%s has %q twice", line, id)
				}
				asked = &all[at]
			}
			if err := os.MkdirAll(output, 0o755); err != nil {
				return err
			}
			report, err := checkSharedFile(command.Context(), args[0], output, asked, all, pictures, readme)
			if err != nil {
				return err
			}
			encoded, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(output, "check.json"), append(encoded, '\n'), 0o644); err != nil {
				return err
			}
			out := command.OutOrStdout()
			for _, found := range report.Findings {
				fmt.Fprintf(out, "%s: part %d, %s: %q\n", found.Rule, found.Part, found.Where, found.Quote)
			}
			if !report.Pass {
				return errors.New(countwords.Sprintf("it is kept off the list by %d things", len(report.Findings)))
			}
			fmt.Fprint(out, countwords.Sprintf("nothing keeps it off by itself; %d things in %s are to be decided on\n", len(report.Listed), filepath.Join(output, "check.json")))
			return nil
		},
	}
	command.Flags().StringVarP(&output, "output", "o", "", "the `folder` check.json is written to")
	command.Flags().StringVar(&line, "asked", "", "the shared.json `file` with the line asking for it, which it is held to")
	command.Flags().StringVar(&id, "id", "", "the `id` of that line")
	command.Flags().StringVar(&pictures, "pictures", "", "the `folder` that line's pictures were fetched to, as 1, 2, …")
	command.Flags().StringVar(&readme, "readme", "", "the README.md `file` of its repository, whose part on what is in it is held to what is")
	return command
}

// checkSharedFile looks a file through, writing what has to be read of it into
// folder, and holds what was asked for and the README to it, where there are
// any. An error is one of reading: whatever is wrong with the file is found.
func checkSharedFile(ctx context.Context, path, folder string, asked *sharedListAsked, all []sharedListAsked, pictures, readme string) (shareCheck, error) {
	report := shareCheck{Schema: 1, Leafen: leafenReleaseVersion, Asked: asked, Roles: []bringin.Role{}, Parts: []sharedListPart{},
		Pictures: []sharedListPicture{}, Findings: []shareFinding{}, Listed: []shareListed{}}
	file, err := os.Open(path)
	if err != nil {
		return report, err
	}
	defer file.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, file)
	if err != nil {
		return report, err
	}
	report.File = shareCheckFile{Name: filepath.Base(path), Bytes: size, SHA256: hex.EncodeToString(digest.Sum(nil))}
	looks := shareLook{ctx: ctx, report: &report, folder: folder, named: map[string]bool{}, fields: map[string]bool{}}
	if asked != nil {
		if err := looks.asked(*asked, pictures); err != nil {
			return report, err
		}
	}
	shared, err := bringin.OpenFile(file, size)
	if err == nil {
		err = shared.Verify(ctx)
	}
	if refused := (*bringin.Refusal)(nil); errors.As(err, &refused) {
		looks.found(shareFoundFile, "file", refused.Why.In("en"))
		return report, nil
	}
	if err != nil {
		return report, err
	}
	about := shared.About
	report.Share, report.NeedsLeafen, report.Roles = about.Share, about.NeedsLeafen, append(report.Roles, about.Roles...)
	// What the file says of itself is shown to whoever has it from elsewhere than the list.
	looks.words("title", about.Title)
	looks.words("words", about.Words)
	for _, role := range about.Roles {
		looks.words("role "+role.ID, role.Name)
	}
	if err := looks.allWords(); err != nil {
		return report, err
	}
	for _, part := range about.Parts {
		looks.part, looks.named = part.N, map[string]bool{}
		if err := looks.lookThrough(part, shared.Part(part.N)); err != nil {
			return report, err
		}
		if err := looks.allWords(); err != nil {
			return report, err
		}
	}
	looks.part, report.Readme = 0, sharedReadmeInside(about, report.Parts)
	if readme != "" {
		if err := looks.readme(readme); err != nil {
			return report, err
		}
	}
	if asked != nil {
		if asked.Share != "" && asked.Share != about.Share {
			looks.found(shareFoundAsked, asked.ID, "the number it gives (share) isn't the file's")
		}
		if other := asked.numberedAlready(all, nil); other != "" {
			looks.found(shareFoundAsked, asked.ID, fmt.Sprintf("the number it gives (share) is that of %q", other))
		}
	}
	report.Pass = len(report.Findings) == 0
	return report, nil
}

// asked holds the line asking for a file to what the list takes, and to the file.
func (looks *shareLook) asked(line sharedListAsked, pictures string) error {
	if problem := line.problem(); problem != "" {
		looks.found(shareFoundAsked, line.ID, problem)
	}
	if line.SHA256 != looks.report.File.SHA256 {
		looks.found(shareFoundFile, "file", "it isn't the file the line asks for: the SHA-256 is another")
	}
	if len(line.Pictures) > 0 && pictures == "" {
		return errors.New("--pictures names the folder the line's pictures were fetched to")
	}
	for at, picture := range line.Pictures {
		if at >= sharedPicturesMost {
			break
		}
		where := fmt.Sprintf("picture %d", at+1)
		data, err := os.ReadFile(filepath.Join(pictures, fmt.Sprint(at+1)))
		if errors.Is(err, os.ErrNotExist) {
			looks.found(shareFoundAsked, where, "it wasn't at its address")
			continue
		}
		if err != nil {
			return err
		}
		if len(data) > sharedPictureMaxBytes || !picture.is(data) {
			looks.found(shareFoundAsked, where, "it isn't the PNG, JPEG or WebP picture of at most 2 MB the line names")
			continue
		}
		looks.report.Pictures = append(looks.report.Pictures, picture)
		path, err := looks.takeOut(where, "."+strings.TrimPrefix(listPictureKind(data), "image/"), data)
		if err != nil {
			return err
		}
		looks.list(shareListed{What: shareListedPicture, Where: where, Address: picture.URL, Path: path})
		coded, err := hasPictureCode(data)
		if err != nil {
			looks.found(shareFoundAsked, where, "it can't be drawn: "+err.Error())
		} else if coded {
			looks.found(shareFoundAsked, where, "it has a code a phone's camera opens an address by, which isn't read here")
		}
	}
	return nil
}

type sharedPartOpened struct{ *io.SectionReader }

func (sharedPartOpened) Close() error { return nil }

// lookThrough has a part's service say what it holds, as the server that brings
// it in does, then reads all in it.
func (looks *shareLook) lookThrough(part bringin.Part, bytes *io.SectionReader) error {
	line := sharedListPart{N: part.N, Kind: part.Kind, Version: part.Version, Bytes: part.Bytes, SHA256: part.SHA256, Needs: part.Needs}
	looks.words("title", part.Title)
	looks.doored = false
	filler, known := bringInOf(part.Kind)
	switch {
	case part.Kind == bringin.KindApp:
		looks.found(shareFoundKind, "kind", "an app is reviewed for the list of apps, not here")
	case part.Kind == bringin.KindPlugin:
		looks.found(shareFoundKind, "kind", "a page plugin isn't taken into the list")
	case !known || !filler.reads(part.Version):
		looks.found(shareFoundKind, "kind", fmt.Sprintf("this Leafen doesn't know %s at version %d", part.Kind, part.Version))
	default:
		holds, err := filler.Look(looks.ctx, bringin.Looking{Part: part, Names: true, Open: func() (bringin.Opened, error) {
			return sharedPartOpened{io.NewSectionReader(bytes, 0, bytes.Size())}, nil
		}})
		if err != nil {
			why := err.Error()
			if refused := (*bringin.Refusal)(nil); errors.As(err, &refused) {
				why = refused.Why.In("en")
			}
			looks.found(shareFoundKind, "kind", "it can't be looked through: "+why)
		} else if strings.HasPrefix(part.Kind, "pages.") {
			if err := looks.byTheDoor(bytes); err != nil {
				return err
			}
		}
		line.Holds = holds
		for _, risky := range holds.Risky {
			looks.risky(risky.Name, risky.Why)
		}
	}
	looks.report.Parts = append(looks.report.Parts, line)
	return looks.file("part", io.NewSectionReader(bytes, 0, bytes.Size()), 0)
}

// byTheDoor finds what of a page reaches outside by itself, and what of it says
// where it sends, by the door a page someone shares comes in by: what it would
// keep shut for whoever brings the page in unreviewed. A web page among its files
// is read whole besides (share_check_code.go).
func (looks *shareLook) byTheDoor(bytes *io.SectionReader) error {
	looks.doored = true
	_, err := countBroughtPages(looks.ctx, bytes, bytes.Size(), func(line *broughtLine) {
		for _, held := range line.held {
			where := strings.TrimSpace(line.kind + " " + line.id)
			if line.page.ID != "" && line.page.ID != line.id {
				where += " on page " + line.page.ID
			}
			rule := shareFoundSends
			if held.What == bringin.HeldFrame {
				rule = shareFoundOutside
			}
			for _, to := range held.To {
				looks.found(rule, where, to)
			}
		}
	})
	return err
}
