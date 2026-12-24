package slackexport

import (
	"archive/zip"
	"bufio"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/zipentry"
)

// Messages from anywhere else, as a file of lines: a message each, its Unix
// time, channel, author's name and words, in that order, between one sign —
// a comma or another. Written out as an export has them, they come in as one
// does: looked over first, who is who chosen, taken back whole.

// csvTeam is the workspace such files are of: whoever goes by a name in one
// goes by it in the next, and a message brought once doesn't come twice.
const csvTeam = "TCSV"

// CSVLine is a line that isn't a message, by its number in the file.
type CSVLine int

func (line CSVLine) Error() string { return fmt.Sprintf("line %d isn't a message", int(line)) }

// csvMessage is a line of the file.
type csvMessage struct {
	at                  time.Time
	channel, user, text string
}

// FromCSV writes the messages of a file of lines out as an export; a CSVLine
// where one isn't a message, ErrNotExport where there is none at all. A first
// line that names the columns is passed over.
func FromCSV(file io.Reader, sign rune, out io.Writer) error {
	messages, err := csvMessages(file, sign)
	if err != nil {
		return err
	}
	if len(messages) == 0 {
		return ErrNotExport
	}
	slices.SortStableFunc(messages, func(a, b csvMessage) int { return a.at.Compare(b.at) })
	type person struct {
		ID      string            `json:"id"`
		Team    string            `json:"team_id"`
		Name    string            `json:"name"`
		Profile map[string]string `json:"profile"`
	}
	type channel struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		Created int64    `json:"created"`
		Creator string   `json:"creator"`
		Members []string `json:"members"`
	}
	type line struct {
		Type string `json:"type"`
		User string `json:"user"`
		Text string `json:"text"`
		TS   string `json:"ts"`
	}
	people, channels := []person{}, []*channel{}
	users, places := map[string]string{}, map[string]*channel{}
	days, order := map[string][]line{}, []string{}
	last, within := map[string]int64{}, map[string]map[int64]int{}
	for _, one := range messages {
		user := users[strings.ToLower(one.user)]
		if user == "" {
			user = csvID("U", strings.ToLower(one.user))
			users[strings.ToLower(one.user)] = user
			profile := map[string]string{"real_name": one.user, "display_name": one.user}
			if strings.Count(one.user, "@") == 1 && !strings.HasPrefix(one.user, "@") && !strings.ContainsAny(one.user, " <>") {
				profile["email"] = one.user
			}
			people = append(people, person{ID: user, Team: csvTeam, Name: one.user, Profile: profile})
		}
		place := places[one.channel]
		if place == nil {
			place = &channel{ID: csvID("C", one.channel), Name: one.channel, Created: one.at.Unix(), Creator: user}
			places[one.channel], channels = place, append(channels, place)
		}
		if !slices.Contains(place.Members, user) {
			place.Members = append(place.Members, user)
		}
		// A message is known by its time, so one of a whole second has the
		// rest of it from where in the second it is and what it says: the same
		// each time the file is read, and not another file's of that second.
		ts := one.at.UnixMicro()
		if ts%1e6 == 0 {
			sum := sha256.Sum256([]byte(one.user + "\x00" + one.text))
			ts += int64(min(within[one.channel][ts], 98))*1e4 + int64(binary.BigEndian.Uint32(sum[:4])%1e4)
			if within[one.channel] == nil {
				within[one.channel] = map[int64]int{}
			}
			within[one.channel][one.at.UnixMicro()]++
		}
		ts = max(ts, last[one.channel]+1)
		last[one.channel] = ts
		day := one.channel + "/" + time.UnixMicro(ts).UTC().Format(time.DateOnly) + ".json"
		if days[day] == nil {
			order = append(order, day)
		}
		days[day] = append(days[day], line{Type: "message", User: user, Text: one.text, TS: fmt.Sprintf("%d.%06d", ts/1e6, ts%1e6)})
	}
	archive := zip.NewWriter(out)
	put := func(name string, what any) error {
		file, err := zipentry.Create(archive, name)
		if err != nil {
			return err
		}
		return json.NewEncoder(file).Encode(what)
	}
	if err := errors.Join(put("users.json", people), put("channels.json", channels)); err != nil {
		return err
	}
	for _, day := range order {
		if err := put(day, days[day]); err != nil {
			return err
		}
	}
	return archive.Close()
}

// csvID is the ID someone, or a channel, goes by: the same for the same name.
func csvID(kind, name string) string {
	sum := sha256.Sum256([]byte(name))
	return kind + "CSV" + base32.StdEncoding.EncodeToString(sum[:])[:10]
}

func csvMessages(file io.Reader, sign rune) ([]csvMessage, error) {
	lines := &csvReader{in: bufio.NewReaderSize(file, 64<<10), sign: sign, at: 1}
	messages := []csvMessage{}
	for {
		start := lines.at
		fields, err := lines.next()
		if errors.Is(err, io.EOF) {
			return messages, nil
		} else if err != nil {
			return nil, err
		}
		if len(fields) == 1 && strings.TrimSpace(fields[0]) == "" {
			continue
		}
		if len(fields) < 4 {
			return nil, CSVLine(start)
		}
		at, ok := csvTime(fields[0])
		if !ok && start == 1 {
			continue
		}
		// More signs than there are columns are the words', unquoted.
		one := csvMessage{at: at, channel: csvChannel(fields[1]), user: strings.TrimPrefix(strings.TrimSpace(fields[2]), "@"), text: csvText(strings.Join(fields[3:], string(sign)))}
		if !ok || one.channel == "" || one.user == "" {
			return nil, CSVLine(start)
		}
		messages = append(messages, one)
	}
}

// csvTime reads a Unix time, in seconds or with a part of one.
func csvTime(field string) (time.Time, bool) {
	whole, part, _ := strings.Cut(strings.TrimSpace(field), ".")
	seconds, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || seconds <= 0 || seconds > 1<<33 {
		return time.Time{}, false
	}
	micro, err := strconv.ParseInt((part + "000000")[:6], 10, 64)
	if err != nil || micro < 0 {
		return time.Time{}, false
	}
	return time.Unix(seconds, micro*1000), true
}

// csvChannel is a channel's name as one is written here.
func csvChannel(field string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(field), "#")), "-"))
}

// csvMarks are what stands for itself in a message's words: a link or someone
// named between angle brackets, and a sign already written as its entity.
var csvMarks = regexp.MustCompile(`<(?:https?://|mailto:|tel:|[@#!])[^<>\s][^<>]*>|&(?:amp|lt|gt);`)

// csvText is a message's words as they are kept: any other sign that would
// read as a mark, written as its entity.
func csvText(words string) string {
	plain := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	text, from := strings.Builder{}, 0
	for _, mark := range csvMarks.FindAllStringIndex(words, -1) {
		text.WriteString(plain.Replace(words[from:mark[0]]))
		text.WriteString(words[mark[0]:mark[1]])
		from = mark[1]
	}
	text.WriteString(plain.Replace(words[from:]))
	return text.String()
}

// csvReader reads such a file's fields: one in quotes holds signs and new
// lines, and a quote in it doubled or after a backslash, as files of both
// kinds are written.
type csvReader struct {
	in   *bufio.Reader
	sign rune
	// at is the number of the line it is at.
	at int
}

func (lines *csvReader) next() ([]string, error) {
	fields, field := []string{}, strings.Builder{}
	started, quoted, read := false, false, false
	start := lines.at
	for {
		letter, size, err := lines.in.ReadRune()
		if errors.Is(err, io.EOF) {
			if quoted {
				return nil, CSVLine(start)
			}
			if !read {
				return nil, io.EOF
			}
			return append(fields, field.String()), nil
		} else if err != nil {
			return nil, err
		}
		if letter == utf8.RuneError && size == 1 {
			return nil, CSVLine(lines.at)
		}
		if letter == '\uFEFF' && !read && lines.at == 1 {
			continue
		}
		read = true
		if letter == '\n' {
			lines.at++
		}
		following := func() rune {
			next, _, err := lines.in.ReadRune()
			if err != nil {
				return 0
			}
			_ = lines.in.UnreadRune()
			return next
		}
		switch {
		case quoted && letter == '\\' && following() == '"', quoted && letter == '"' && following() == '"':
			_, _, _ = lines.in.ReadRune()
			field.WriteByte('"')
		case quoted && letter == '"':
			quoted = false
		case quoted:
			field.WriteRune(letter)
		case letter == '"' && !started:
			quoted, started = true, true
		case letter == lines.sign:
			fields = append(fields, field.String())
			field.Reset()
			started = false
		case letter == '\r' && following() == '\n':
		case letter == '\n':
			return append(fields, field.String()), nil
		default:
			started = started || letter != ' '
			field.WriteRune(letter)
		}
	}
}
