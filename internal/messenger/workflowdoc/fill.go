package workflowdoc

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/fillbound"
)

// Shape is what writing a value in a shape of its own needs beyond the
// value: a person's names and address by their ID, and the language ("ko"
// or "en") and time zone the words go out in. Its zero value writes people
// and channels as mentions and times in English, in UTC.
type Shape struct {
	Person   func(id string) (Person, bool)
	Language string
	Zone     *time.Location
}

// Person is a person as a value's shapes name them.
type Person struct {
	Display, Real, Email string
}

// FillBlocks puts a run's values in rich text blocks: each variable in them
// ({"type":"variable","name":…,"format":…}) becomes what it holds in the
// shape it asks for — a person a mention or their names, a channel its link
// or its ID, a time in words — rich text its own words; the words named in
// plain text are filled in too, each value in its own shape. Past
// fillbound.Most of values put in, it stops: fillbound.ErrTooLong.
func (vars Vars) FillBlocks(raw json.RawMessage, shape Shape) (json.RawMessage, error) {
	blocks := []any{}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, err
	}
	budget := &fillbound.Budget{}
	filled := vars.fillNode(blocks, shape, budget)
	if budget.Over() {
		return nil, fillbound.ErrTooLong
	}
	return json.Marshal(filled)
}

func (vars Vars) fillNode(node any, shape Shape, budget *fillbound.Budget) any {
	switch is := node.(type) {
	case []any:
		filled := []any{}
		for _, one := range is {
			if budget.Over() {
				return filled
			}
			if inner, ok := one.(map[string]any); ok && inner["type"] == "variable" {
				name, _ := inner["name"].(string)
				format, _ := inner["format"].(string)
				filled = append(filled, counted(vars[name].shaped(format, inner["style"], shape), budget)...)
				continue
			} else if ok && inner["type"] == "text" {
				if text, _ := inner["text"].(string); named.MatchString(text) {
					filled = append(filled, vars.split(text, inner["style"], shape, budget)...)
					continue
				}
			}
			filled = append(filled, vars.fillNode(one, shape, budget))
		}
		return filled
	case map[string]any:
		filled := map[string]any{}
		for key, one := range is {
			filled[key] = vars.fillNode(one, shape, budget)
		}
		return filled
	}
	return node
}

// counted are parts of a line put in, counted against a budget: as much as
// their words and links say, written out once for each place.
func counted(parts []any, budget *fillbound.Budget) []any {
	for _, part := range parts {
		inner, _ := part.(map[string]any)
		text, _ := inner["text"].(string)
		url, _ := inner["url"].(string)
		if !budget.Take(len(text) + len(url)) {
			return nil
		}
	}
	return parts
}

// split is a part of a line that names values, as the parts around them and
// theirs.
func (vars Vars) split(text string, style any, shape Shape, budget *fillbound.Budget) []any {
	parts, done := []any{}, 0
	plain := func(words string) {
		if words != "" {
			part := map[string]any{"type": "text", "text": words}
			if style != nil {
				part["style"] = style
			}
			parts = append(parts, part)
		}
	}
	for _, at := range named.FindAllStringSubmatchIndex(text, -1) {
		if budget.Over() {
			return parts
		}
		plain(text[done:at[0]])
		parts = append(parts, counted(vars[text[at[2]:at[3]]].shaped("", style, shape), budget)...)
		done = at[1]
	}
	plain(text[done:])
	return parts
}

// shaped is a value as parts of a line of rich text in a shape ("" its
// kind's own): a person as a mention, as <@U…> written out, by their display
// name, ID, full name or address; a channel as its link, as <#C…> written out
// or its ID; a time in words in UTC or the zone of the shape; a canvas by its
// title or its address.
func (value Value) shaped(format string, style any, shape Shape) []any {
	words := func(each func(id string) string) []any {
		said := []string{}
		for _, id := range value.IDs() {
			said = append(said, each(id))
		}
		if len(said) == 0 {
			return nil
		}
		part := map[string]any{"type": "text", "text": strings.Join(said, ", ")}
		if style != nil {
			part["style"] = style
		}
		return []any{part}
	}
	person := func(id string, name func(Person) string) string {
		if shape.Person != nil {
			if found, ok := shape.Person(id); ok {
				return name(found)
			}
		}
		return id
	}
	switch value.Type {
	case User, Users:
		switch format {
		case "mention_id":
			return words(func(id string) string { return "<@" + id + ">" })
		case "id":
			return words(func(id string) string { return id })
		case "display_name":
			return words(func(id string) string {
				return person(id, func(one Person) string { return cmp.Or(one.Display, one.Real) })
			})
		case "real_name":
			return words(func(id string) string {
				return person(id, func(one Person) string { return cmp.Or(one.Real, one.Display) })
			})
		case "email":
			return words(func(id string) string { return person(id, func(one Person) string { return one.Email }) })
		}
	case Channel, Channels:
		switch format {
		case "mention_id":
			return words(func(id string) string { return "<#" + id + ">" })
		case "id":
			return words(func(id string) string { return id })
		}
	case Time:
		if at, ok := value.Is.(float64); ok {
			part := map[string]any{"type": "text", "text": shape.when(time.Unix(int64(at), 0), format)}
			if style != nil {
				part["style"] = style
			}
			return []any{part}
		}
	case Canvas:
		if is, ok := value.Is.(map[string]any); ok && format == "url" {
			if address, _ := is["address"].(string); address != "" {
				link := map[string]any{"type": "link", "url": address}
				if style != nil {
					link["style"] = style
				}
				return []any{link}
			}
		}
	}
	return value.elements(style)
}

// when is a time in words, as a workflow's message writes it in the shape
// asked ("" UTC's date and time): a date, a date to sort by, a date and time
// with its zone named, both to the second, or Unix seconds.
func (shape Shape) when(at time.Time, format string) string {
	if format == "timestamp" {
		return strconv.FormatInt(at.Unix(), 10)
	}
	zone := time.UTC
	if strings.HasPrefix(format, "local_") && shape.Zone != nil {
		zone = shape.Zone
	}
	at = at.In(zone)
	ko := shape.Language == "ko"
	date := at.Format("January 2, 2006")
	if ko {
		date = fmt.Sprintf("%d년 %d월 %d일", at.Year(), at.Month(), at.Day())
	}
	switch strings.TrimPrefix(strings.TrimPrefix(format, "utc_"), "local_") {
	case "date":
		return date
	case "sortable":
		return at.Format(time.DateOnly)
	case "compact":
		if ko {
			return date + " " + koreanClock(at, true)
		}
		return date + " at " + at.Format("3:04:05 PM")
	}
	if ko {
		return date + " " + koreanClock(at, false) + "(" + zoneWords(at, true) + ")"
	}
	return date + " at " + at.Format("3:04 PM") + " (" + zoneWords(at, false) + ")"
}

// koreanClock is a time of day as Korean says it: 오후 6:43, or 오후 6:43:46.
func koreanClock(at time.Time, seconds bool) string {
	half, hour := "오전", at.Hour()%12
	if at.Hour() >= 12 {
		half = "오후"
	}
	if hour == 0 {
		hour = 12
	}
	if seconds {
		return fmt.Sprintf("%s %d:%02d:%02d", half, hour, at.Minute(), at.Second())
	}
	return fmt.Sprintf("%s %d:%02d", half, hour, at.Minute())
}

// zoneWords is a zone's long name, its summer one in summer: Korean and
// English for the zones most people keep, any other by its offset.
func zoneWords(at time.Time, ko bool) string {
	if names, ok := longZones[at.Location().String()]; ok {
		pick := 0
		if !ko {
			pick = 2
		}
		if at.IsDST() && names[pick+1] != "" {
			pick++
		}
		return names[pick]
	}
	_, offset := at.Zone()
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	return fmt.Sprintf("GMT%s%02d:%02d", sign, offset/3600, offset%3600/60)
}

// longZones are zones' long names: Korean, its summer one, English, its
// summer one (Slack writes Seoul's "대한민국 표준시").
var longZones = map[string][4]string{
	"UTC":                 {"협정 세계시", "", "Coordinated Universal Time", ""},
	"Asia/Seoul":          {"대한민국 표준시", "", "Korean Standard Time", ""},
	"Asia/Tokyo":          {"일본 표준시", "", "Japan Standard Time", ""},
	"Asia/Shanghai":       {"중국 표준시", "", "China Standard Time", ""},
	"Asia/Singapore":      {"싱가포르 표준시", "", "Singapore Standard Time", ""},
	"Asia/Kolkata":        {"인도 표준시", "", "India Standard Time", ""},
	"Europe/London":       {"그리니치 표준시", "영국 하계 표준시", "Greenwich Mean Time", "British Summer Time"},
	"Europe/Paris":        {"중부유럽 표준시", "중부유럽 하계 표준시", "Central European Standard Time", "Central European Summer Time"},
	"Europe/Berlin":       {"중부유럽 표준시", "중부유럽 하계 표준시", "Central European Standard Time", "Central European Summer Time"},
	"America/New_York":    {"미 동부 표준시", "미 동부 하계 표준시", "Eastern Standard Time", "Eastern Daylight Time"},
	"America/Chicago":     {"미 중부 표준시", "미 중부 하계 표준시", "Central Standard Time", "Central Daylight Time"},
	"America/Denver":      {"미 산악 표준시", "미 산지 하계 표준시", "Mountain Standard Time", "Mountain Daylight Time"},
	"America/Los_Angeles": {"미 태평양 표준시", "미 태평양 하계 표준시", "Pacific Standard Time", "Pacific Daylight Time"},
	"Australia/Sydney":    {"호주 동부 표준시", "호주 동부 하계 표준시", "Australian Eastern Standard Time", "Australian Eastern Daylight Time"},
}
