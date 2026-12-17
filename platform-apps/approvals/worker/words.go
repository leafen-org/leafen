//go:build wasip1

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The notices' words, in the language the person they go to last opened the
// app in; who the sender is goes in the title, what it is about in the text.

type saying struct{ korean, english string }

var (
	saidSent      = saying{"%s님이 결재를 올렸습니다", "%s asks for your approval"}
	saidApproved  = saying{"%s님이 승인했습니다", "%s approved your request"}
	saidRejected  = saying{"%s님이 반려했습니다", "%s rejected your request"}
	saidWithdrawn = saying{"%s님이 결재를 회수했습니다", "%s withdrew a request"}
	saidWaiting   = saying{"결재 대기 %d건", "%d requests wait for you"}
	saidOne       = saying{"결재 대기 1건", "1 request waits for you"}
	saidStuck     = saying{"%s님이 지금 결재할 수 없습니다", "%s can’t decide your request now"}
	saidWithdraw  = saying{"%s · 회수해서 다른 결재자에게 올리세요.", "%s · Withdraw it and send it to someone else."}
	// The same of several, how many in the title.
	saidStuckAll    = saying{"%s님이 지금 결재할 수 없는 요청 %d건", "%s can’t decide %d of your requests now"}
	saidWithdrawAll = saying{"%s · 회수해서 다른 결재자에게 올리세요.", "%s · Withdraw them and send them to someone else."}
)

func (said saying) in(language string) string {
	if strings.HasPrefix(language, "ko") {
		return said.korean
	}
	return said.english
}

// What an agent's person is asked before it sends or withdraws a request.
var (
	saidAsks      = saying{"%s님에게 결재 올리기", "Ask %s for approval"}
	saidTitle     = saying{"제목: %s", "Title: %s"}
	saidAmount    = saying{"금액: %s", "Amount: %s"}
	saidReason    = saying{"사유: %s", "Reason: %s"}
	saidPlace     = saying{"워크스페이스: %s", "Workspace: %s"}
	saidTakesBack = saying{"‘%s’ 회수", "Withdraw ‘%s’"}
	saidToldTo    = saying{"%s님에게 회수를 알립니다", "%s is told it was withdrawn"}
)

func (said saying) with(language, value string) string {
	return fmt.Sprintf(said.in(language), strings.Join(strings.Fields(value), " "))
}

// languageOf is the language a person's notices are in, the sender's where
// they never opened the app.
func languageOf(person, sender string) string {
	for _, each := range []string{person, sender} {
		found, err := rows(`SELECT language FROM people WHERE person = ?`, each)
		if err == nil && len(found) == 1 {
			language := ""
			if json.Unmarshal(found[0][0], &language) == nil && language != "" {
				return language
			}
		}
	}
	return ""
}

// sum is a request's amount in words of a notice, "" for none.
func (item request) sum(language string) string {
	if item.Amount == 0 {
		return ""
	}
	whole, part := math.Modf(item.Amount)
	digits := strconv.FormatFloat(whole, 'f', 0, 64)
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	if part != 0 {
		_, rest, _ := strings.Cut(strconv.FormatFloat(item.Amount, 'f', -1, 64), ".")
		digits += "." + rest
	}
	switch {
	case item.Currency == "":
		return digits
	case item.Currency == "KRW" && strings.HasPrefix(language, "ko"):
		return digits + "원"
	}
	return digits + " " + item.Currency
}

func short(text string, most int) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > most {
		return string(runes[:most-1]) + "…"
	}
	return text
}

// tellOf tells a person what was done to a request, by whom; that they
// aren't told is no reason to undo it.
func tellOf(said saying, to, by, byName string, item request, opens string) {
	language := languageOf(to, by)
	parts := []string{short(item.Title, 120)}
	for _, part := range []string{item.sum(language), short(item.Note, 200)} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	_ = tell(to, short(fmt.Sprintf(said.in(language), byName), 120), strings.Join(parts, " · "), opens)
}
