package organization

import (
	"bytes"
	"cmp"
	"fmt"
	"html/template"
	"maps"
	"slices"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"
)

// The document of an evidence archive: what was asked for, then each page
// the file has something of, as it reads — its text in its order, its
// comments and files, what was deleted, and its earlier words — with who
// wrote each and when, in the reader's own time. It stands by itself: no
// script, picture or address, so it opens the same anywhere and later.

type evidencePage struct {
	Anchor, Title, Workspace string
	State                    []string
	Meta                     string
	Found                    bool
	Values                   []evidenceValue
	Lines                    []evidenceLine
	Comments, Files          []evidenceNote
	Versions                 []evidenceNote
}

type evidenceNamed struct{ Name, Value string }

// evidenceValue is a property, what it holds and where its links go; Empty says
// that Value is the document's own word for nothing.
type evidenceValue struct {
	evidenceNamed
	Empty bool
	Links []string
}

type evidenceLine struct {
	Text, Meta string
	Links      []string
	Heading    bool
	Unread     bool
	Found      bool
	Depth      int
}

type evidenceNote struct {
	Head, Text, Kind string
	Found            bool
	More             []string
}

type evidencePageItems struct {
	page                             *evidenceItem
	blocks, comments, files, version []evidenceItem
	workspace, title                 string
}

func (bundle *organizationDiscoveryBundle) document() ([]byte, error) {
	said := bytes.Buffer{}
	err := evidenceTemplate.Execute(&said, map[string]any{
		"Words": bundle.words, "Asked": bundle.asked(), "Pages": bundle.pages(), "Hash": bundle.row.ContentSHA256,
		"Zone": bundle.zoneNote(), "Unread": bundle.unreadNote(), "Whole": bundle.filter.Extent == leafen.OrganizationDiscoveryExtentPage,
	})
	return said.Bytes(), err
}

func (bundle *organizationDiscoveryBundle) unreadNote() string {
	if bundle.unread == 0 {
		return ""
	}
	return fmt.Sprintf(bundle.words.Unread, bundle.unread)
}

func (bundle *organizationDiscoveryBundle) zoneNote() string {
	made := time.UnixMilli(bundle.row.CompletedAt).In(bundle.zone)
	return fmt.Sprintf(bundle.words.Zone, bundle.zone.String(), made.Format("-07:00"))
}

// asked is what the file was made of, as its audit line says it.
func (bundle *organizationDiscoveryBundle) asked() []evidenceNamed {
	words, filter := bundle.words, bundle.filter
	people := []string{}
	for _, id := range filter.UserIDs {
		people = append(people, bundle.person(id, ""))
	}
	workspaces := []string{}
	for _, one := range bundle.scope.Workspaces {
		workspaces = append(workspaces, cmp.Or(one.Name, one.ID))
	}
	trash := ""
	if !filter.IncludeTrashed {
		trash = words.WithoutTrash
	}
	extent := map[string]string{
		leafen.OrganizationDiscoveryExtentPage: words.ExtentPage, leafen.OrganizationDiscoveryExtentMatch: words.ExtentMatch,
	}[filter.Extent]
	rows := []evidenceNamed{
		{words.MadeAt, bundle.at(time.UnixMilli(bundle.row.CompletedAt).UTC().Format(time.RFC3339Nano))},
		{words.AsOf, bundle.at(bundle.asOf)}, {words.MadeBy, bundle.person(bundle.row.OwnerID, "")},
		{words.LegalHold, bundle.hold}, {words.Query, filter.Query}, {words.Extent, extent}, {words.People, strings.Join(people, ", ")},
		{words.Workspaces, strings.Join(workspaces, ", ")},
		{words.Since, bundle.at(filter.Since)}, {words.Until, bundle.at(filter.Until)}, {words.Trash, trash},
		{words.ItemCount, fmt.Sprint(len(bundle.items))},
	}
	return slices.DeleteFunc(rows, func(row evidenceNamed) bool { return row.Value == "" })
}

func (bundle *organizationDiscoveryBundle) at(value string) string {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return ""
	}
	return parsed.In(bundle.zone).Format("2006-01-02 15:04:05")
}

func (bundle *organizationDiscoveryBundle) pages() []evidencePage {
	byPage := map[string]*evidencePageItems{}
	for _, item := range bundle.items {
		on := byPage[item.PageID]
		if on == nil {
			on = &evidencePageItems{workspace: item.WorkspaceName, title: bundle.titles[item.PageID]}
			byPage[item.PageID] = on
		}
		on.title = cmp.Or(on.title, item.Content.PageTitle)
		switch item.Type {
		case "page":
			on.page, on.title = &item, item.Content.Title
		case "block":
			on.blocks = append(on.blocks, item)
		case "file":
			on.files = append(on.files, item)
		case "page_version":
			on.version = append(on.version, item)
		default:
			on.comments = append(on.comments, item)
		}
	}
	ids := slices.Collect(maps.Keys(byPage))
	slices.SortFunc(ids, func(one, other string) int {
		left, right := byPage[one], byPage[other]
		// Files on no page come last in their workspace.
		return cmp.Or(cmp.Compare(left.workspace, right.workspace), -cmp.Compare(min(len(one), 1), min(len(other), 1)),
			cmp.Compare(left.title, right.title), cmp.Compare(one, other))
	})
	pages := make([]evidencePage, 0, len(ids))
	for index, id := range ids {
		pages = append(pages, bundle.page(fmt.Sprintf("p%d", index+1), id, byPage[id]))
	}
	return pages
}

func (bundle *organizationDiscoveryBundle) page(anchor, id string, on *evidencePageItems) evidencePage {
	words := bundle.words
	page := evidencePage{Anchor: anchor, Title: cmp.Or(on.title, words.Untitled), Workspace: on.workspace, Lines: bundle.lines(on.blocks)}
	if id == "" {
		page.Title = words.NoPage
	}
	if on.page != nil {
		page.Meta, page.Values, page.Found = bundle.meta(*on.page), bundle.values(on.page.Content.Properties), on.page.Matched
		if content := on.page.Content; content.DeletedAt != "" {
			state := fmt.Sprintf(words.DeletedForGood, bundle.at(content.DeletedAt), bundle.at(content.RemovedAt))
			if content.DeletedBy != "" {
				state = fmt.Sprintf(words.DeletedForGoodBy, bundle.at(content.DeletedAt), bundle.person(content.DeletedBy, content.DeletedName), bundle.at(content.RemovedAt))
			}
			page.State = append(page.State, state)
		} else if content.InTrash {
			page.State = append(page.State, words.InTrash)
		}
		if left := on.page.Content.PropertiesLeftOut; left > 0 {
			page.State = append(page.State, fmt.Sprintf(words.PropertiesLeftOut, left))
		}
	}
	slices.SortStableFunc(on.comments, func(one, other evidenceItem) int { return cmp.Compare(one.CreatedAt, other.CreatedAt) })
	for _, item := range on.comments {
		page.Comments = append(page.Comments, bundle.comment(item))
	}
	for _, item := range on.files {
		page.Files = append(page.Files, evidenceNote{Head: item.Content.Name, Found: item.Matched, Text: strings.Join([]string{
			fileSizeText(item.Content.Size), bundle.person(item.CreatedBy, item.CreatedByName), bundle.at(item.CreatedAt)}, " · ")})
	}
	slices.SortStableFunc(on.version, func(one, other evidenceItem) int { return cmp.Compare(one.CreatedAt, other.CreatedAt) })
	for _, item := range on.version {
		people := []string{}
		for _, person := range item.CustodianUserIDs {
			people = append(people, bundle.person(person, ""))
		}
		left := ""
		if item.Content.LinesLeftOut > 0 {
			left = fmt.Sprintf(words.LinesLeftOut, item.Content.LinesLeftOut)
		}
		page.Versions = append(page.Versions, evidenceNote{
			Kind: left, Found: item.Matched,
			Head: strings.Join([]string{bundle.at(item.CreatedAt), strings.Join(people, ", "), item.Content.Title}, " · "), Text: item.Content.Text,
			More: bundle.links(item.Content.Links),
		})
	}
	return page
}

// meta is who made something and when, and who last changed it where that was
// someone else or later.
func (bundle *organizationDiscoveryBundle) meta(item evidenceItem) string {
	said := []string{fmt.Sprintf(bundle.words.Made, bundle.person(item.CreatedBy, item.CreatedByName), bundle.at(item.CreatedAt))}
	if item.LastEditedBy != "" && (item.LastEditedBy != item.CreatedBy || bundle.at(item.LastEditedAt) != bundle.at(item.CreatedAt)) {
		said = append(said, fmt.Sprintf(bundle.words.Edited, bundle.person(item.LastEditedBy, item.LastEditedByName), bundle.at(item.LastEditedAt)))
	}
	return strings.Join(said, " · ")
}

// lines are a page's blocks in the order they stand, those in another under
// it; one whose holder the file doesn't have stands by itself.
func (bundle *organizationDiscoveryBundle) lines(blocks []evidenceItem) []evidenceLine {
	there, under := map[string]bool{}, map[string][]evidenceItem{}
	for _, block := range blocks {
		there[block.ID] = true
	}
	for _, block := range blocks {
		holder := block.Content.ParentBlock
		if !there[holder] {
			holder = ""
		}
		under[holder] = append(under[holder], block)
	}
	for _, held := range under {
		slices.SortStableFunc(held, func(one, other evidenceItem) int {
			return cmp.Or(cmp.Compare(one.Content.Position, other.Content.Position), cmp.Compare(one.ID, other.ID))
		})
	}
	lines, told := []evidenceLine{}, map[string]bool{}
	var tell func(holder string, depth int)
	tell = func(holder string, depth int) {
		for _, block := range under[holder] {
			if told[block.ID] {
				continue
			}
			told[block.ID] = true
			if block.Content.PlainText != "" || block.Content.TextUnread || len(block.Content.Links) > 0 {
				lines = append(lines, evidenceLine{
					Text: block.Content.PlainText, Links: bundle.links(block.Content.Links), Meta: bundle.meta(block), Depth: min(depth, 6), Unread: block.Content.TextUnread, Found: block.Matched,
					Heading: strings.HasPrefix(block.Content.BlockType, "heading"),
				})
			}
			tell(block.ID, depth+1)
		}
	}
	tell("", 0)
	return lines
}

func (bundle *organizationDiscoveryBundle) comment(item evidenceItem) evidenceNote {
	words := bundle.words
	note := evidenceNote{Head: bundle.meta(item), Text: item.Content.PlainText, Found: item.Matched, More: bundle.links(item.Content.Links)}
	switch item.Type {
	case "deleted_comment":
		note.Kind = fmt.Sprintf(words.CommentDeletedWith, bundle.at(item.DeletedAt))
		if item.DeletedWith == "" {
			note.Kind = fmt.Sprintf(words.CommentDeleted, bundle.at(item.DeletedAt), bundle.person(item.DeletedBy, item.DeletedByName))
		}
	case "comment_version":
		note.Kind = fmt.Sprintf(words.CommentReplaced, bundle.at(item.ReplacedAt), bundle.person(item.ReplacedBy, item.ReplacedByName))
	}
	files := []string{}
	for _, file := range item.Content.Attachments {
		files = append(files, file.Name)
	}
	if len(files) > 0 {
		note.More = append(note.More, words.Files+": "+strings.Join(files, ", "))
	}
	reactions := []string{}
	for _, reaction := range item.Content.Reactions {
		reactions = append(reactions, reaction.Emoji+" "+bundle.person(reaction.UserID, reaction.UserName))
	}
	if len(reactions) > 0 {
		note.More = append(note.More, strings.Join(reactions, ", "))
	}
	return note
}

func fileSizeText(size int64) string {
	for _, unit := range []struct {
		name string
		of   int64
	}{{"MB", 1 << 20}, {"KB", 1 << 10}} {
		if size >= unit.of {
			return fmt.Sprintf("%.1f %s", float64(size)/float64(unit.of), unit.name)
		}
	}
	return fmt.Sprintf("%d B", size)
}

var evidenceTemplate = template.Must(template.New("evidence").Parse(`<!doctype html>
<html lang="{{.Words.Language}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Words.Title}}</title>
<style>
body { font: 16px/1.6 system-ui, sans-serif; color: #222; max-inline-size: 760px; margin: 0 auto; padding: 32px 20px; }
h1 { font-size: 28px; } h2 { font-size: 21px; margin-block: 0 4px; } h3 { font-size: 15px; margin-block: 20px 6px; }
table { border-collapse: collapse; } th { text-align: start; font-weight: 600; padding-inline-end: 20px; white-space: nowrap; } th, td { vertical-align: top; padding-block: 2px; }
section { border-block-start: 1px solid #ddd; margin-block-start: 32px; padding-block-start: 24px; break-inside: auto; }
.quiet { color: #666; font-size: 13px; overflow-wrap: anywhere; } .state { color: #a33; font-size: 14px; } .text { white-space: pre-wrap; overflow-wrap: anywhere; }
.line { margin-block: 6px; } .line .quiet { display: block; } .head { font-weight: 600; font-size: 18px; }
.note { margin-block: 10px; padding-inline-start: 12px; border-inline-start: 3px solid #ddd; }
details { margin-block: 6px; } summary { cursor: pointer; } .found { background: #fff2b3; print-color-adjust: exact; }
.d1 { margin-inline-start: 20px; } .d2 { margin-inline-start: 40px; } .d3 { margin-inline-start: 60px; }
.d4 { margin-inline-start: 80px; } .d5 { margin-inline-start: 100px; } .d6 { margin-inline-start: 120px; }
</style>
</head>
<body>
<h1>{{.Words.Title}}</h1>
<table>{{range .Asked}}<tr><th>{{.Name}}</th><td>{{.Value}}</td></tr>{{end}}</table>
<p class="quiet">{{.Zone}} {{.Words.Original}}<br>SHA-256 {{.Hash}}</p>
{{if .Unread}}<p class="state">{{.Unread}}</p>{{end}}
{{if .Whole}}<p class="quiet"><span class="found">{{.Words.Found}}</span></p>{{end}}
<h3>{{.Words.Contents}}</h3>
<ol>{{range .Pages}}<li><a href="#{{.Anchor}}">{{.Title}}</a> <span class="quiet">{{.Workspace}}</span></li>{{end}}</ol>
{{$words := .Words}}{{range .Pages}}<section id="{{.Anchor}}">
<h2{{if .Found}} class="found"{{end}}>{{.Title}}</h2>
<div class="quiet">{{.Workspace}}{{if .Meta}} · {{.Meta}}{{end}}</div>
{{range .State}}<div class="state">{{.}}</div>{{end}}
{{if .Values}}<table>{{range .Values}}
<tr><th>{{.Name}}</th><td class="{{if .Empty}}quiet{{else}}text{{end}}">{{.Value}}{{range .Links}}<div class="quiet">{{.}}</div>{{end}}</td></tr>{{end}}</table>{{end}}
{{range .Lines}}<div class="line d{{.Depth}}">
<div{{if .Found}} class="found"{{end}}>{{if or .Text .Unread}}
<div class="text{{if .Heading}} head{{end}}">{{if .Unread}}<span class="state">{{$words.UnreadLine}}</span>{{else}}{{.Text}}{{end}}</div>{{end}}
{{range .Links}}<div class="quiet">{{.}}</div>{{end}}</div>
<span class="quiet">{{.Meta}}</span></div>
{{end}}{{if .Files}}<h3>{{$words.Files}}</h3>{{range .Files}}<div class="note{{if .Found}} found{{end}}">{{.Head}}<div class="quiet">{{.Text}}</div></div>{{end}}{{end}}
{{if .Comments}}<h3>{{$words.Comments}}</h3>{{range .Comments}}<div class="note{{if .Found}} found{{end}}">
<div class="quiet">{{.Head}}</div>{{if .Kind}}<div class="state">{{.Kind}}</div>{{end}}
<div class="text">{{.Text}}</div>{{range .More}}<div class="quiet">{{.}}</div>{{end}}</div>
{{end}}{{end}}{{if .Versions}}<h3>{{$words.Versions}}</h3>{{range .Versions}}<details><summary{{if .Found}} class="found"{{end}}>{{.Head}}</summary>
<div class="note"><div class="text">{{.Text}}</div>{{range .More}}<div class="quiet">{{.}}</div>{{end}}{{if .Kind}}<div class="quiet">{{.Kind}}</div>{{end}}</div></details>
{{end}}{{end}}</section>
{{end}}</body>
</html>
`))

// evidenceWords is what the document and the table say in one language.
type evidenceWords struct {
	Language, Title, DocumentFile, PeopleFile, ItemsFile       string
	MadeAt, AsOf, MadeBy, LegalHold, Query, People, Workspaces string
	Since, Until, Trash, WithoutTrash, ItemCount               string
	Zone, Original, Contents, Unread, UnreadLine               string
	Untitled, NoPage, InTrash                                  string
	DeletedForGood, DeletedForGoodBy, Made, Edited             string
	Comments, CommentDeleted, CommentDeletedWith               string
	CommentReplaced, Files, Versions                           string
	Extent, ExtentPage, ExtentMatch, Found                     string
	PropertiesLeftOut, LinesLeftOut                            string
	Name, Email, UserID, ItemsMade, ItemsEdited, UnknownItem   string
	Empty, Checked, Unchecked, Link                            string
	Verified, VerificationExpired, Unverified                  string
}

func evidenceWordsIn(language string) evidenceWords {
	if language == leafen.AccountLanguageKo {
		return evidenceWords{
			Language: "ko", Title: "증거 자료", DocumentFile: "증거 자료.html", PeopleFile: "사람 이름표.csv", ItemsFile: "원본 항목",
			MadeAt: "만든 때", AsOf: "이때의 내용", MadeBy: "만든 사람", LegalHold: "법적 보존", Query: "검색어", People: "사람", Workspaces: "워크스페이스",
			Since: "이때부터", Until: "이때까지", Trash: "휴지통", WithoutTrash: "뺌", ItemCount: "항목 수",
			Zone: "이 문서의 시각은 %s(UTC%s) 기준입니다.", Original: "원본 항목 파일의 시각은 세계시(UTC)입니다. 원본 항목 파일의 지문:",
			Contents: "페이지", Unread: "글을 읽지 못한 블록이 %d개 있습니다. 어느 페이지의 것인지는 원본 항목 파일의 끝에 있습니다.", UnreadLine: "글을 읽지 못한 블록",
			Untitled: "제목 없음", NoPage: "어느 페이지에도 없는 파일", InTrash: "휴지통에 있음",
			DeletedForGood:   "%s에 영구 삭제되어 30일 동안만 보관 중입니다. %s에 서버에서 완전히 지워집니다.",
			DeletedForGoodBy: "%s에 %s 님이 영구 삭제해 30일 동안만 보관 중입니다. %s에 서버에서 완전히 지워집니다.",
			Made:             "만든 사람 %s, %s", Edited: "마지막으로 편집한 사람 %s, %s",
			Comments: "댓글", CommentDeleted: "%s에 %s 님이 지운 댓글", CommentDeletedWith: "%s에 페이지와 함께 지워진 댓글",
			CommentReplaced: "%s에 %s 님이 편집하기 전의 댓글", Files: "파일", Versions: "예전 내용",
			Extent: "담은 내용", ExtentPage: "페이지 전체", ExtentMatch: "검색어가 있는 부분만", Found: "검색어가 있는 곳은 이 색으로 표시했습니다.",
			PropertiesLeftOut: "검색어가 없는 속성 %d개는 뺐습니다.", LinesLeftOut: "검색어가 없는 %d줄은 뺐습니다.",
			Name: "이름", Email: "이메일", UserID: "사용자 ID", ItemsMade: "만든 항목", ItemsEdited: "마지막으로 편집한 항목", UnknownItem: "찾을 수 없는 항목",
			Empty: "비어 있음", Checked: "체크됨", Unchecked: "체크 안 됨", Link: "링크",
			Verified: "인증됨", VerificationExpired: "인증 만료됨", Unverified: "인증되지 않음",
		}
	}
	return evidenceWords{
		Language: "en", Title: "Evidence", DocumentFile: "Evidence.html", PeopleFile: "People.csv", ItemsFile: "Original items",
		MadeAt: "Made at", AsOf: "Content as of", MadeBy: "Made by", LegalHold: "Legal hold", Query: "Search words", People: "People", Workspaces: "Workspaces",
		Since: "From", Until: "Until", Trash: "Trash", WithoutTrash: "Left out", ItemCount: "Items",
		Zone: "Times in this document are in %s (UTC%s).", Original: "Times in the original items file are in UTC. The original items file’s digest:",
		Contents: "Pages", Unread: "%d blocks’ text couldn’t be read. The end of the original items file says which pages they are on.", UnreadLine: "A block whose text couldn’t be read",
		Untitled: "Untitled", NoPage: "Files on no page", InTrash: "In the trash",
		DeletedForGood:   "Permanently deleted at %s and kept for 30 days only. It is removed from the server at %s.",
		DeletedForGoodBy: "Permanently deleted at %s by %s and kept for 30 days only. It is removed from the server at %s.",
		Made:             "Made by %s, %s", Edited: "Last edited by %s, %s",
		Comments: "Comments", CommentDeleted: "A comment deleted at %s by %s", CommentDeletedWith: "A comment deleted at %s with its page",
		CommentReplaced: "A comment as it was before %[2]s changed it at %[1]s", Files: "Files", Versions: "Earlier versions",
		Extent: "Included", ExtentPage: "Whole pages", ExtentMatch: "Only the parts with the search text", Found: "What has the search text is in this color.",
		PropertiesLeftOut: "Properties without the search text, left out: %d.", LinesLeftOut: "Lines without the search text, left out: %d.",
		Name: "Name", Email: "Email", UserID: "User ID", ItemsMade: "Items made", ItemsEdited: "Items last edited", UnknownItem: "Item not found",
		Empty: "Empty", Checked: "Checked", Unchecked: "Unchecked", Link: "Link",
		Verified: "Verified", VerificationExpired: "Verification expired", Unverified: "Unverified",
	}
}
