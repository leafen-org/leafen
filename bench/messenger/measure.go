package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	mathrand "math/rand/v2"
	"os"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/store"
)

// sample is one measured read: how long it took and how large its answer
// would be in the Web API's JSON.
type sample struct {
	took  time.Duration
	bytes int
	found int
}

// measured is one kind of read, measured several times.
type measured struct {
	Name    string  `json:"name"`
	Runs    int     `json:"runs"`
	FirstMS float64 `json:"firstMs"`
	MedMS   float64 `json:"medianMs"`
	P90MS   float64 `json:"p90Ms"`
	MaxMS   float64 `json:"maxMs"`
	Bytes   int     `json:"medianBytes"`
	Found   int     `json:"medianFound"`
	// NetMS is the median plus one round trip and the answer's bytes over
	// the network given (-rtt, -mbps).
	NetMS float64 `json:"withNetworkMs"`
}

func measureCommand(args []string) error {
	flags := flag.NewFlagSet("measure", flag.ExitOnError)
	file := flags.String("file", "", "the messenger file make wrote")
	runs := flags.Int("runs", 15, "how many times each read runs")
	rtt := flags.Float64("rtt", 100, "the network's round trip in milliseconds, added to each read")
	mbps := flags.Float64("mbps", 20, "the network's speed in megabits a second, for each answer's bytes")
	wait := flags.Duration("start-after", 0, "wait this long before reading (to slow the process down first)")
	out := flags.String("json", "", "also write the results to this file")
	_ = flags.Parse(args)
	if *file == "" {
		return errors.New("measure needs -file")
	}
	if _, err := os.Stat(*file); err != nil {
		return err
	}
	fmt.Printf("pid %d\n", os.Getpid())
	time.Sleep(*wait)
	ctx := context.Background()
	data, err := store.Open(ctx, *file)
	if err != nil {
		return err
	}
	defer data.Close()
	look, err := sql.Open("sqlite", "file:"+*file+"?mode=ro")
	if err != nil {
		return err
	}
	defer look.Close()
	random := mathrand.New(mathrand.NewPCG(5, 5))
	var messages, people int64
	if err := look.QueryRow(`SELECT max(id), (SELECT count(*) FROM users WHERE kind = 'person') FROM messages`).
		Scan(&messages, &people); err != nil {
		return err
	}
	fmt.Printf("%d messages, %d people\n", messages, people)
	words := vocabulary()
	results := []measured{}
	add := func(name string, run func(i int) (sample, error)) error {
		samples := []sample{}
		for i := range *runs {
			s, err := run(i)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			samples = append(samples, s)
		}
		result := summarize(name, samples, *rtt, *mbps)
		fmt.Printf("%-44s first %7.1f  median %7.1f  p90 %7.1f  max %7.1f ms  %7d B  found %4d  with network %7.1f ms\n",
			result.Name, result.FirstMS, result.MedMS, result.P90MS, result.MaxMS, result.Bytes, result.Found, result.NetMS)
		results = append(results, result)
		return nil
	}
	// A conversation as people open them: the one a random message is in,
	// so the busy ones come up as often as they are used.
	busy := func() (int64, int64, error) {
		var conversation, ts int64
		err := look.QueryRow(`SELECT conversation, ts FROM messages WHERE id >= ? ORDER BY id LIMIT 1`,
			1+random.Int64N(messages)).Scan(&conversation, &ts)
		return conversation, ts, err
	}
	if err := add("open a conversation (newest 50)", func(int) (sample, error) {
		conversation, _, err := busy()
		if err != nil {
			return sample{}, err
		}
		return timed(func() ([]store.Stored, error) {
			page, _, err := data.History(ctx, conversation, store.Range{}, 50)
			return page, err
		})
	}); err != nil {
		return err
	}
	if err := add("old messages (50 before a random past time)", func(int) (sample, error) {
		conversation, ts, err := busy()
		if err != nil {
			return sample{}, err
		}
		return timed(func() ([]store.Stored, error) {
			page, _, err := data.History(ctx, conversation, store.Range{Before: ts}, 50)
			return page, err
		})
	}); err != nil {
		return err
	}
	viewer := func() int64 {
		var pk int64
		_ = look.QueryRow(`SELECT pk FROM users WHERE account_id = ?`, accountID(1+random.IntN(int(people)-1))).Scan(&pk)
		return pk
	}
	for _, order := range []string{store.SearchRecent, store.SearchRelevant} {
		for _, rank := range []int{2, 20, 200, 2000, 20000} {
			word := words[rank]
			if err := add(fmt.Sprintf("search %s, word of rank %d", order, rank), func(int) (sample, error) {
				query := store.Query{Words: []string{word}, Order: order, Limit: 20}
				reader := viewer()
				return timed(func() ([]store.Stored, error) { return data.Search(ctx, reader, query) })
			}); err != nil {
				return err
			}
		}
		pair := []string{words[10], words[300]}
		if err := add(fmt.Sprintf("search %s, two words (ranks 10, 300)", order), func(int) (sample, error) {
			reader := viewer()
			return timed(func() ([]store.Stored, error) {
				return data.Search(ctx, reader, store.Query{Words: pair, Order: order, Limit: 20})
			})
		}); err != nil {
			return err
		}
	}
	for _, away := range []bool{false, true} {
		name := "unread counts, a person at work"
		if away {
			name = "unread counts, back from two weeks away"
		}
		if err := add(name, func(int) (sample, error) {
			person := 1 + random.IntN(int(people)-1)
			if away {
				person = 10 * (random.IntN(int(people)/10-1) + 1)
			} else if person%10 == 0 {
				person++
			}
			var pk int64
			if err := look.QueryRow(`SELECT pk FROM users WHERE account_id = ?`, accountID(person)).Scan(&pk); err != nil {
				return sample{}, err
			}
			began := time.Now()
			unreads, err := data.Unreads(ctx, pk)
			took := time.Since(began)
			encoded, _ := json.Marshal(unreads)
			return sample{took: took, bytes: len(encoded), found: len(unreads)}, err
		}); err != nil {
			return err
		}
	}
	if *out != "" {
		encoded, _ := json.MarshalIndent(map[string]any{"messages": messages, "people": people, "results": results}, "", "  ")
		return os.WriteFile(*out, encoded, 0o644)
	}
	return nil
}

// timed runs a read of messages and sizes its answer as the Web API would
// write those messages.
func timed(read func() ([]store.Stored, error)) (sample, error) {
	began := time.Now()
	page, err := read()
	took := time.Since(began)
	if err != nil {
		return sample{}, err
	}
	encoded, _ := json.Marshal(map[string]any{"ok": true, "messages": slackShaped(page)})
	return sample{took: took, bytes: len(encoded), found: len(page)}, nil
}

// slackShaped is a page as the Web API's message objects, with their rich
// text block, for its size.
func slackShaped(page []store.Stored) []map[string]any {
	shaped := make([]map[string]any, 0, len(page))
	// make adds its people first, in order, so a person's number is one past
	// their index.
	user := func(pk int64) string { return ids.OfAccount(accountID(int(pk - 1))) }
	for _, message := range page {
		object := map[string]any{
			"type": "message", "user": user(message.User), "text": message.Text, "ts": store.TS(message.TS),
			"client_msg_id": message.ClientMsgID, "team": "T0123456789ABCDEF",
			"blocks": []any{map[string]any{"type": "rich_text", "block_id": "a1B2c", "elements": []any{
				map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": message.Text}}},
			}}},
		}
		if message.ThreadTS != 0 {
			object["thread_ts"] = store.TS(message.ThreadTS)
		}
		if message.ReplyCount > 0 {
			repliers := []string{}
			for _, pk := range message.ReplyUsers {
				repliers = append(repliers, user(pk))
			}
			object["reply_count"], object["reply_users"] = message.ReplyCount, repliers
			object["reply_users_count"], object["latest_reply"] = len(repliers), store.TS(message.LatestReply)
		}
		if len(message.Reactions) > 0 {
			reactions := []any{}
			for _, reaction := range message.Reactions {
				users := []string{}
				for _, pk := range reaction.Users {
					users = append(users, user(pk))
				}
				reactions = append(reactions, map[string]any{"name": reaction.Name, "users": users, "count": len(users)})
			}
			object["reactions"] = reactions
		}
		shaped = append(shaped, object)
	}
	return shaped
}

func summarize(name string, samples []sample, rtt, mbps float64) measured {
	result := measured{Name: name, Runs: len(samples)}
	if len(samples) == 0 {
		return result
	}
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	result.FirstMS = ms(samples[0].took)
	sorted := slices.Clone(samples)
	slices.SortFunc(sorted, func(a, b sample) int { return int(a.took - b.took) })
	median := sorted[len(sorted)/2]
	result.MedMS, result.P90MS, result.MaxMS = ms(median.took), ms(sorted[len(sorted)*9/10].took), ms(sorted[len(sorted)-1].took)
	bySize := slices.Clone(samples)
	slices.SortFunc(bySize, func(a, b sample) int { return a.bytes - b.bytes })
	result.Bytes = bySize[len(bySize)/2].bytes
	byFound := slices.Clone(samples)
	slices.SortFunc(byFound, func(a, b sample) int { return a.found - b.found })
	result.Found = byFound[len(byFound)/2].found
	result.NetMS = result.MedMS + rtt + float64(result.Bytes)*8/(mbps*1000)
	return result
}
