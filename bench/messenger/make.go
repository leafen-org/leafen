package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	mathrand "math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// company is the synthetic company make writes and measure reads back.
type company struct {
	people   []store.User
	channels []channel
	// of are the conversations each person is in, by their index.
	of [][]int
}

type channel struct {
	made    store.Made
	kind    string
	members []int64
	// parents are the newest messages one may reply to.
	parents []int64
}

// accountID is the synthetic account of the person at an index.
func accountID(person int) string {
	return fmt.Sprintf("bench%010d", person)
}

func makeCommand(args []string) error {
	flags := flag.NewFlagSet("make", flag.ExitOnError)
	file := flags.String("file", "", "the messenger file to make (must not exist)")
	people := flags.Int("people", 300, "people in the company")
	days := flags.Int("days", 1825, "days of messages, ending today")
	perDay := flags.Float64("per-day", 100, "messages each person sends a day")
	keepFree := flags.Float64("keep-free", 100, "stop when the file's disk has less than this many GiB free (as df -h shows)")
	seed := flags.Uint64("seed", 1, "the random seed")
	_ = flags.Parse(args)
	if *file == "" {
		return errors.New("make needs -file")
	}
	if _, err := os.Stat(*file); err == nil {
		return fmt.Errorf("%s exists; make writes a new file", *file)
	}
	ctx := context.Background()
	data, err := store.Open(ctx, *file)
	if err != nil {
		return err
	}
	defer data.Close()
	random := mathrand.New(mathrand.NewPCG(*seed, 99))
	start := time.Now().AddDate(0, 0, -*days).Truncate(24 * time.Hour)
	built, err := buildCompany(ctx, data, random, *people, start)
	if err != nil {
		return err
	}
	words := newSentences(random)
	total, began := 0, time.Now()
	for day := range *days {
		date := start.AddDate(0, 0, day)
		count := int(float64(*people) * *perDay * (0.7 + 0.6*random.Float64()))
		times := make([]time.Time, count)
		for i := range times {
			times[i] = date.Add(9*time.Hour + time.Duration(random.Int64N(int64(10*time.Hour))))
		}
		slices.SortFunc(times, func(a, b time.Time) int { return a.Compare(b) })
		if err := data.Write(ctx, func(w *store.Writer) error {
			for _, at := range times {
				if err := post(w, built, random, words, at); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		total += count
		if day%20 == 0 {
			free, err := freeGiB(filepath.Dir(*file))
			if err != nil {
				return err
			}
			size := fileGB(*file)
			fmt.Printf("day %d/%d %s: %d messages, %.2f GB file, %.1f GiB free, %.0f/s\n", day, *days, date.Format("2006-01-02"),
				total, size, free, float64(total)/time.Since(began).Seconds())
			if free < *keepFree {
				fmt.Printf("stopping: under %.0f GiB free; the file holds the days up to %s\n", *keepFree, date.Format("2006-01-02"))
				break
			}
		}
	}
	if err := readAlmostAll(ctx, data, built, random); err != nil {
		return err
	}
	fmt.Printf("made %d messages in %s, %.2f GB\n", total, time.Since(began).Round(time.Second), fileGB(*file))
	return nil
}

// buildCompany makes the organization, its workspace, its people and their
// conversations: the general channel with everyone, public and private
// channels of every size, direct messages with the people each works with,
// and group direct messages.
func buildCompany(ctx context.Context, data *store.Store, random *mathrand.Rand, people int, at time.Time) (*company, error) {
	built := &company{of: make([][]int, people)}
	err := data.Write(ctx, func(w *store.Writer) error {
		org, err := w.Organization("Synthetic Company", at)
		if err != nil {
			return err
		}
		workspace, err := w.Workspace(org, "Synthetic", "synthetic", at)
		if err != nil {
			return err
		}
		for i := range people {
			user, err := w.Person(accountID(i), at)
			if err != nil {
				return err
			}
			role := "member"
			if i == 0 {
				role = "primary_owner"
			}
			if err := w.JoinOrganization(org, user.PK, role, at); err != nil {
				return err
			}
			if err := w.JoinWorkspace(workspace, user.PK, role, at); err != nil {
				return err
			}
			built.people = append(built.people, user)
		}
		add := func(kind, name string, members []int, general bool) error {
			pks := make([]int64, len(members))
			for i, member := range members {
				pks[i] = built.people[member].PK
			}
			var workspaces []string
			if kind == "public" || kind == "private" {
				workspaces = []string{workspace}
			}
			made, err := w.Conversation(store.Conversation{Kind: kind, Org: org, Workspaces: workspaces, Name: name,
				General: general, CreatedBy: pks[0], At: at, Members: pks})
			if err != nil {
				return err
			}
			for _, member := range members {
				built.of[member] = append(built.of[member], len(built.channels))
			}
			built.channels = append(built.channels, channel{made: made, kind: kind, members: pks})
			return nil
		}
		everyone := make([]int, people)
		for i := range everyone {
			everyone[i] = i
		}
		if err := add("public", "general", everyone, true); err != nil {
			return err
		}
		for i := range people * 13 / 10 {
			if err := add("public", fmt.Sprintf("channel-%d", i), pick(random, people, groupSize(random, people)), false); err != nil {
				return err
			}
		}
		for i := range people * 4 / 10 {
			if err := add("private", fmt.Sprintf("private-%d", i), pick(random, people, groupSize(random, people)), false); err != nil {
				return err
			}
		}
		pairs := map[[2]int]bool{}
		for person := range people {
			for range 8 {
				other := random.IntN(people)
				pair := [2]int{min(person, other), max(person, other)}
				if other == person || pairs[pair] {
					continue
				}
				pairs[pair] = true
				if err := add("im", "", []int{pair[0], pair[1]}, false); err != nil {
					return err
				}
			}
		}
		for range people {
			if err := add("mpim", "", pick(random, people, 3+random.IntN(5)), false); err != nil {
				return err
			}
		}
		return nil
	})
	return built, err
}

// groupSize is a channel's size: most are small, some take in much of the
// company.
func groupSize(random *mathrand.Rand, people int) int {
	size := int(3 * float64(people/3) * random.Float64() * random.Float64() * random.Float64())
	return max(3, min(people, size))
}

func pick(random *mathrand.Rand, people, count int) []int {
	return random.Perm(people)[:min(count, people)]
}

// post sends one message at a time from someone into one of their
// conversations — more often a direct message, then a channel — as a reply
// to a recent message one time in five, with reactions one time in twelve.
func post(w *store.Writer, built *company, random *mathrand.Rand, words *sentences, at time.Time) error {
	person := random.IntN(len(built.people))
	mine := built.of[person]
	if len(mine) == 0 {
		return nil
	}
	c := &built.channels[mine[random.IntN(len(mine))]]
	message := store.Message{Conversation: c.made.PK, User: built.people[person].PK, Text: words.next(), At: at,
		ClientMsgID: clientMsgID()}
	if len(c.parents) > 0 && random.IntN(5) == 0 {
		message.ThreadTS = c.parents[random.IntN(len(c.parents))]
		message.Broadcast = random.IntN(40) == 0
	}
	ts, err := w.Post(message)
	if err != nil {
		return err
	}
	if message.ThreadTS == 0 {
		c.parents = append(c.parents, ts)
		if len(c.parents) > 20 {
			c.parents = c.parents[1:]
		}
	}
	if random.IntN(12) == 0 {
		for range 1 + random.IntN(3) {
			name := []string{"thumbsup", "eyes", "white_check_mark", "tada", "pray", "joy"}[random.IntN(6)]
			if err := w.React(c.made.PK, ts, name, c.members[random.IntN(len(c.members))], at); err != nil {
				return err
			}
		}
	}
	return nil
}

func clientMsgID() string {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	text := hex.EncodeToString(raw[:])
	return text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:]
}

// readAlmostAll leaves everyone having read their conversations up to a
// little before the end — a few messages unread each — and one person in ten
// back from two weeks away.
func readAlmostAll(ctx context.Context, data *store.Store, built *company, random *mathrand.Rand) error {
	return data.Write(ctx, func(w *store.Writer) error {
		for person, mine := range built.of {
			away := person%10 == 0
			positions := []store.ReadPosition{}
			for _, index := range mine {
				c := built.channels[index]
				page, _, err := data.History(ctx, c.made.PK, store.Range{}, 30)
				if err != nil || len(page) == 0 {
					continue
				}
				read := page[0].TS
				if away {
					read -= (14 * 24 * time.Hour).Microseconds()
				} else if back := random.IntN(len(page) + 10); back < len(page) {
					read = page[back].TS
				}
				positions = append(positions, store.ReadPosition{Conversation: c.made.PK, User: built.people[person].PK, TS: read})
			}
			if err := w.ReadUpTo(positions); err != nil {
				return err
			}
		}
		return nil
	})
}

func fileGB(file string) float64 {
	size := int64(0)
	for _, name := range []string{file, file + "-wal"} {
		if info, err := os.Stat(name); err == nil {
			size += info.Size()
		}
	}
	return float64(size) / 1e9
}
