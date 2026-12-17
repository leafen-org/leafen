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
// conversation, or a list.
const mostPart = 512 << 20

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
	Type       string           `json:"type"`
	Subtype    string           `json:"subtype"`
	User       string           `json:"user"`
	BotID      string           `json:"bot_id"`
	Username   string           `json:"username"`
	Text       string           `json:"text"`
	TS         string           `json:"ts"`
	ThreadTS   string           `json:"thread_ts"`
	Blocks     json.RawMessage  `json:"blocks"`
	Attached   []map[string]any `json:"attachments"`
	Files      []File           `json:"files"`
	Reactions  []Reaction       `json:"reactions"`
	Edited     *Edited          `json:"edited"`
	Inviter    string           `json:"inviter"`
	Topic      string           `json:"topic"`
	Purpose    string           `json:"purpose"`
	Name       string           `json:"name"`
	OldName    string           `json:"old_name"`
	Hidden     bool             `json:"hidden"`
	Room       *Room            `json:"room"`
	BotProfile struct {
		Name string `json:"name"`
	} `json:"bot_profile"`
	UserProfile struct {
		RealName string `json:"real_name"`
	} `json:"user_profile"`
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
	if err := export.read("users.json", &export.Users); err != nil {
		return nil, err
	}
	for _, user := range export.Users {
		if user.Team != "" {
			export.Team = user.Team
			break
		}
	}
	for _, list := range []struct{ file, kind string }{{"channels.json", "public"}, {"groups.json", "private"}, {"mpims.json", "mpim"}, {"dms.json", "im"}} {
		conversations := []Conversation{}
		if export.files[list.file] == nil {
			continue
		}
		if err := export.read(list.file, &conversations); err != nil {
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

func (export *Export) read(name string, into any) error {
	file := export.files[name]
	if file == nil || file.UncompressedSize64 > mostPart {
		return fmt.Errorf("%w: %s", ErrNotExport, name)
	}
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	if err := json.NewDecoder(io.LimitReader(reader, mostPart)).Decode(into); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrNotExport, name, err)
	}
	return nil
}

// Days are the files of a conversation's messages, from its first day on.
func (export *Export) Days(conversation Conversation) []string {
	return export.days[conversation.folder]
}

// Messages are a day's messages, in their order.
func (export *Export) Messages(day string) ([]Message, error) {
	messages := []Message{}
	if err := export.read(day, &messages); err != nil {
		return nil, err
	}
	slices.SortStableFunc(messages, func(a, b Message) int { return strings.Compare(a.TS, b.TS) })
	return messages, nil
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
