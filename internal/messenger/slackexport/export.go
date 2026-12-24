// Package slackexport reads a workspace's export as Slack makes them: a ZIP
// with its people (users.json), its conversations (channels.json for public
// channels; groups.json, dms.json and mpims.json where the export has
// them), and a folder for each conversation with a file of messages a day.
package slackexport

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrNotExport is a file that isn't a Slack export.
var ErrNotExport = errors.New("slackexport: not a Slack export")

// mostPart is how large one file of an export may be: a day of one
// conversation, or a list. None is held whole as it is read: a list's
// values are read one at a time as they come (readList), so what is kept is
// what they are once read, and a day's messages come a run at a time
// (MessagesIn), the run put in before the next is read.
const mostPart = 512 << 20

// runMessages and runBytes are how many of a day's messages come at a time,
// and from how much of the file: a run of them is put in at once.
const (
	runMessages = 2000
	runBytes    = 8 << 20
)

// Export is an export opened to be read.
type Export struct {
	Team          string
	Users         []User
	Conversations []Conversation
	files         map[string]*zip.File
	days          map[string][]string
}

// User is a person, or a bot, of the workspace an export is of.
type User struct {
	ID      string `json:"id"`
	Team    string `json:"team_id"`
	Name    string `json:"name"`
	Deleted bool   `json:"deleted"`
	Bot     bool   `json:"is_bot"`
	Profile struct {
		RealName    string `json:"real_name"`
		DisplayName string `json:"display_name"`
		Title       string `json:"title"`
		Email       string `json:"email"`
		Image       string `json:"image_192"`
		BotID       string `json:"bot_id"`
	} `json:"profile"`
}

// Called is the name a user goes by.
func (user User) Called() string {
	for _, name := range []string{user.Profile.RealName, user.Profile.DisplayName, user.Name} {
		if strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return user.ID
}

// Conversation is a channel, a private one, or a direct or group message.
type Conversation struct {
	// Kind is public, private, im or mpim.
	Kind     string   `json:"-"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Created  int64    `json:"created"`
	Creator  string   `json:"creator"`
	Archived bool     `json:"is_archived"`
	General  bool     `json:"is_general"`
	Members  []string `json:"members"`
	Topic    Said     `json:"topic"`
	Purpose  Said     `json:"purpose"`
	Pins     []Pin    `json:"pins"`
	// folder is where its messages are.
	folder string
}

// Said is a channel's topic or purpose.
type Said struct {
	Value   string `json:"value"`
	Creator string `json:"creator"`
}

// Pin is a message pinned in a conversation, by its time.
type Pin struct {
	TS   string `json:"id"`
	Type string `json:"type"`
	User string `json:"user"`
}

// Message is a message as an export holds it.
type Message struct {
	Type      string           `json:"type"`
	Subtype   string           `json:"subtype"`
	User      string           `json:"user"`
	BotID     string           `json:"bot_id"`
	AppID     string           `json:"app_id"`
	Username  string           `json:"username"`
	Text      string           `json:"text"`
	TS        string           `json:"ts"`
	ThreadTS  string           `json:"thread_ts"`
	Blocks    json.RawMessage  `json:"blocks"`
	Attached  []map[string]any `json:"attachments"`
	Files     []File           `json:"files"`
	Reactions []Reaction       `json:"reactions"`
	Edited    *Edited          `json:"edited"`
	Inviter   string           `json:"inviter"`
	Topic     string           `json:"topic"`
	Purpose   string           `json:"purpose"`
	Name      string           `json:"name"`
	OldName   string           `json:"old_name"`
	Hidden    bool             `json:"hidden"`
	Room      *Room            `json:"room"`
	// Who updated a canvas tab, and which canvas, on Slackbot's line that
	// says so (tabbed_canvas_updated).
	CanvasUpdaters []string `json:"canvas_update_user_ids"`
	CanvasUpdated  string   `json:"canvas_update_canvas_id"`
	// BotLink links to an app put in the channel, on the line that says so
	// (bot_add), and Metadata is what a message tells other apps.
	BotLink  string          `json:"bot_link"`
	Metadata json.RawMessage `json:"metadata"`
	// Own are the lines of this messenger's own exports (Own).
	Own
	BotProfile struct {
		Name string `json:"name"`
	} `json:"bot_profile"`
	UserProfile struct {
		RealName string `json:"real_name"`
	} `json:"user_profile"`
}

// Own is what a line only this messenger has carries in its own exports: a
// canvas tab's update as an earlier server wrote it, and a conversation's
// message history changed.
type Own struct {
	Canvas        string `json:"canvas"`
	CanvasTitle   string `json:"canvas_title"`
	Editors       string `json:"editors"`
	RetentionDays string `json:"retention_days"`
}

// Room is the huddle a huddle_thread message stands for: who began it,
// when it went on, who came.
type Room struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	CreatedBy    string   `json:"created_by"`
	Start        int64    `json:"date_start"`
	End          int64    `json:"date_end"`
	Participants []string `json:"participants"`
	History      []string `json:"participant_history"`
	Ended        bool     `json:"has_ended"`
}

// Edited is when a message was changed last, and by whom.
type Edited struct {
	User string `json:"user"`
	TS   string `json:"ts"`
}

// Reaction is an emoji's reactions to a message.
type Reaction struct {
	Name  string   `json:"name"`
	Users []string `json:"users"`
}

// File is a file on a message: what it is, and where Slack keeps it.
type File struct {
	ID       string `json:"id"`
	Created  int64  `json:"created"`
	Name     string `json:"name"`
	Title    string `json:"title"`
	Mimetype string `json:"mimetype"`
	Filetype string `json:"filetype"`
	User     string `json:"user"`
	Size     int64  `json:"size"`
	Mode     string `json:"mode"`
	External bool   `json:"is_external"`
	Download string `json:"url_private_download"`
	Private  string `json:"url_private"`
}

// day is a file of a conversation's messages of one day.
var day = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.json$`)

// Open reads an export's lists and finds its days.
func Open(reader io.ReaderAt, size int64) (*Export, error) {
	archive, err := zip.NewReader(reader, size)
	if err != nil {
		return nil, errors.Join(ErrNotExport, err)
	}
	export := &Export{files: map[string]*zip.File{}, days: map[string][]string{}}
	for _, file := range archive.File {
		name := path.Clean(strings.ReplaceAll(file.Name, "\\", "/"))
		if file.FileInfo().IsDir() || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		export.files[name] = file
	}
	// One made again from its folder has everything inside that folder.
	root := ""
	if export.files["users.json"] == nil {
		for name := range export.files {
			if strings.HasSuffix(name, "/users.json") && strings.Count(name, "/") == 1 {
				root = strings.TrimSuffix(name, "users.json")
			}
		}
		if root == "" {
			return nil, ErrNotExport
		}
		inside := map[string]*zip.File{}
		for name, file := range export.files {
			if rest, ok := strings.CutPrefix(name, root); ok {
				inside[rest] = file
			}
		}
		export.files = inside
	}
	for name := range export.files {
		folder, file := path.Split(name)
		if folder = strings.TrimSuffix(folder, "/"); folder != "" && !strings.Contains(folder, "/") && day.MatchString(file) {
			export.days[folder] = append(export.days[folder], name)
		}
	}
	for _, days := range export.days {
		slices.Sort(days)
	}
	if export.Users, err = readAll[User](export, "users.json"); err != nil {
		return nil, err
	}
	for _, user := range export.Users {
		if user.Team != "" {
			export.Team = user.Team
			break
		}
	}
	for _, list := range []struct{ file, kind string }{{"channels.json", "public"}, {"groups.json", "private"}, {"mpims.json", "mpim"}, {"dms.json", "im"}} {
		if export.files[list.file] == nil {
			continue
		}
		conversations, err := readAll[Conversation](export, list.file)
		if err != nil {
			return nil, err
		}
		for _, one := range conversations {
			one.Kind = list.kind
			// A direct message has no name; its folder is its ID.
			if one.folder = one.Name; one.Kind == "im" || one.folder == "" || export.days[one.folder] == nil && export.days[one.ID] != nil {
				one.folder = one.ID
			}
			export.Conversations = append(export.Conversations, one)
		}
	}
	if len(export.Conversations) == 0 {
		return nil, ErrNotExport
	}
	return export, nil
}

// readList reads a file of the export that holds a JSON list, one value
// at a time as it comes: each run of them is given to each as it is read,
// up to many values or what runBytes of the file came to (none, for many 0:
// all of them at once).
func readList[T any](export *Export, name string, many int, each func([]T) error) error {
	file := export.files[name]
	if file == nil || file.UncompressedSize64 > mostPart {
		return fmt.Errorf("%w: %s", ErrNotExport, name)
	}
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	bad := func(err error) error { return fmt.Errorf("%w: %s: %w", ErrNotExport, name, err) }
	decoder := json.NewDecoder(io.LimitReader(reader, mostPart))
	switch start, err := decoder.Token(); {
	case err != nil:
		return bad(err)
	case start == nil:
		return nil
	case start != json.Delim('['):
		return bad(errors.New("not a list"))
	}
	run, from := []T{}, decoder.InputOffset()
	for decoder.More() {
		var one T
		if err := decoder.Decode(&one); err != nil {
			return bad(err)
		}
		if run = append(run, one); many > 0 && (len(run) >= many || decoder.InputOffset()-from >= runBytes) {
			if err := each(run); err != nil {
				return err
			}
			run, from = []T{}, decoder.InputOffset()
		}
	}
	if _, err := decoder.Token(); err != nil {
		return bad(err)
	}
	if len(run) == 0 && many > 0 {
		return nil
	}
	return each(run)
}

// readAll reads a file of the export that holds a JSON list, whole.
func readAll[T any](export *Export, name string) ([]T, error) {
	all := []T{}
	return all, readList(export, name, 0, func(read []T) error {
		all = read
		return nil
	})
}

// Days are the files of a conversation's messages, from its first day on.
func (export *Export) Days(conversation Conversation) []string {
	return export.days[conversation.folder]
}

// Messages are a day's messages, in their order.
func (export *Export) Messages(day string) ([]Message, error) {
	messages, err := readAll[Message](export, day)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(messages, func(a, b Message) int { return strings.Compare(a.TS, b.TS) })
	return messages, nil
}

// MessagesIn reads a day's messages a run at a time, as they come in it —
// as Slack writes them, in their order —, each run in its order: each is
// given a run, which it puts in before the next is read, so that a day
// however long is never held whole.
func (export *Export) MessagesIn(day string, each func([]Message) error) error {
	return readList(export, day, runMessages, func(run []Message) error {
		slices.SortStableFunc(run, func(a, b Message) int { return strings.Compare(a.TS, b.TS) })
		return each(run)
	})
}

// Time reads a Slack time ("1700000000.123456") as microseconds.
func Time(ts string) (int64, bool) {
	whole, part, _ := strings.Cut(ts, ".")
	seconds, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || seconds <= 0 || seconds > 1<<33 || len(part) > 6 {
		return 0, false
	}
	part += strings.Repeat("0", 6-len(part))
	micros, err := strconv.ParseInt(part, 10, 64)
	return seconds*1_000_000 + micros, err == nil
}
