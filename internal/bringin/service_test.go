package bringin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// boards is a small service that fills the promise: a board of cards, one
// with a button that sends outside, one with another site's picture, and
// files. What it does here is what every service is to do.
type boards struct {
	boards map[string]*board
	places []Place
}

type board struct {
	Title string           `json:"title"`
	Cards []map[string]any `json:"cards"`
	Files []boardFile      `json:"files,omitempty"`

	hidden, gone bool
	// changes counts what was changed of it, and less how often less of it could be had.
	changes, less int
	held          map[string]*boardHeld
}

type boardFile struct{ Name, Bytes string }

type boardHeld struct {
	Value any
	To    string
	State HeldState
	card  int
	field string
}

const boardKind = "boards.board"

func (service *boards) promise() Service {
	return Service{
		Kinds: []Kind{{ID: boardKind, Version: 2, Reads: []int{1}, Placed: true, Follows: true}},
		Offer: service.offer, Stands: service.stands, Pack: service.pack, Places: service.find, Look: service.look,
		Bring: service.bring, Held: service.held, Open: service.open, Close: service.shut, Undo: service.undo,
	}
}

func (service *boards) offer(_ context.Context, _ account.Identity, thing Thing, _, public bool) (Offer, error) {
	one := service.boards[thing.ID]
	if one == nil || public {
		return Offer{}, &Refusal{Code: "BOARD_GONE"}
	}
	offer := Offer{Title: one.Title, Goes: Contents{Counts: []Count{{Of: "cards", N: len(one.Cards)}}}, Shape: true}
	for _, card := range one.Cards {
		if who, _ := card["who"].(string); who != "" {
			offer.Roles = append(offer.Roles, OfferedRole{Role: Role{ID: "r1", Name: "Lead"}, UserID: who})
		}
	}
	return offer, nil
}

// stands tells by what the board counts of its own changes, never by reading it.
func (service *boards) stands(_ context.Context, _ account.Identity, thing Thing) (Standing, error) {
	one := service.boards[thing.ID]
	if one == nil || one.gone {
		return Standing{}, &Refusal{Code: "BOARD_GONE"}
	}
	return Standing{Reach: fmt.Sprint(one.less), Mark: fmt.Sprint(one.less, one.changes)}, nil
}

func (service *boards) pack(_ context.Context, packing Packing) (Packed, error) {
	from := service.boards[packing.Thing.ID]
	if packing.Public {
		return Packed{}, &Refusal{Code: "BOARD_NOT_PUBLIC"}
	}
	part := board{Title: from.Title, Files: from.Files}
	for _, card := range from.Cards {
		card = maps.Clone(card)
		if who, _ := card["who"].(string); who != "" {
			card["who"] = AsRole(packing.Role(who))
		}
		if _, sends := card["hook"]; sends {
			card["hook"] = ""
		}
		if packing.ShapeOnly {
			delete(card, "text")
		}
		part.Cards = append(part.Cards, card)
	}
	err := json.NewEncoder(packing.Out).Encode(part)
	return Packed{Version: 2, NeedsLeafen: "1.0.2", Title: from.Title, Holds: Contents{Counts: []Count{{Of: "cards", N: len(part.Cards)}}}}, err
}

func (service *boards) find(_ context.Context, _ account.Identity, kind, words string) ([]Place, error) {
	if kind != boardKind {
		return nil, fmt.Errorf("places asked of %s", kind)
	}
	return slices.DeleteFunc(slices.Clone(service.places), func(place Place) bool { return !strings.Contains(place.Name, words) }), nil
}

func readBoard(open func() (Opened, error)) (*board, error) {
	from, err := open()
	if err != nil {
		return nil, err
	}
	defer from.Close()
	part := &board{}
	return part, json.NewDecoder(io.NewSectionReader(from, 0, from.Size())).Decode(part)
}

func (service *boards) look(_ context.Context, looking Looking) (Contents, error) {
	part, err := readBoard(looking.Open)
	if err != nil {
		return Contents{}, err
	}
	contents := Contents{Counts: []Count{{Of: "cards", N: len(part.Cards)}}, Shut: map[HeldWhat]int{}}
	for index, file := range part.Files {
		why, err := Risky(file.Name, strings.NewReader(file.Bytes), int64(len(file.Bytes)))
		if err != nil {
			return Contents{}, err
		}
		if why != "" {
			contents.Risky = append(contents.Risky, RiskyFile{ID: fmt.Sprint(index), Name: ShownName(file.Name), Bytes: int64(len(file.Bytes)), Why: why})
		}
	}
	for _, card := range part.Cards {
		Shut(card, nil, func([]string, string) any { contents.Shut[HeldFrame]++; return nil })
	}
	return contents, nil
}

// bring makes the board hidden, a card a turn, and shows it at its end.
func (service *boards) bring(ctx context.Context, bringing Bringing) (Turn, error) {
	part, err := readBoard(bringing.Open)
	if err != nil {
		return Turn{}, err
	}
	id := fmt.Sprintf("%s-%d", bringing.ID, bringing.Part.N)
	at := 0
	if bringing.State != nil {
		if err := json.Unmarshal(bringing.State, &at); err != nil {
			return Turn{}, err
		}
	}
	if at == 0 {
		looked, err := service.look(ctx, Looking{Open: bringing.Open})
		if err != nil {
			return Turn{}, err
		}
		made := &board{Title: part.Title, hidden: true, held: map[string]*boardHeld{}}
		for index, file := range part.Files {
			chosen := slices.Contains(bringing.Take, fmt.Sprint(index))
			if chosen || !slices.ContainsFunc(looked.Risky, func(one RiskyFile) bool { return one.ID == fmt.Sprint(index) }) {
				made.Files = append(made.Files, boardFile{ShownName(file.Name), file.Bytes})
			}
		}
		service.boards[id] = made
	}
	made := service.boards[id]
	if at < len(part.Cards) {
		card := Shut(part.Cards[at], nil, func(path []string, address string) any {
			name := fmt.Sprintf("%s-%d-%s", id, at, strings.Join(path, "."))
			if _, kept := made.held[name]; !kept {
				made.held[name] = &boardHeld{Value: address, To: address, State: HeldShut, card: at, field: path[0]}
			}
			return map[string]any{"held": name}
		}).(map[string]any)
		if who, _ := card["who"].(string); who != "" {
			card["who"] = bringing.People[RoleOf(who)]
		}
		// The same turn again gives what it gave.
		made.Cards = append(made.Cards[:at:at], card)
		state, _ := json.Marshal(at + 1)
		return Turn{State: state, Done: at + 1, Total: len(part.Cards)}, nil
	}
	made.hidden = false
	return Turn{Done: at, Total: at, End: &Brought{N: bringing.Part.N, Kind: bringing.Part.Kind, Opens: "/boards/" + id, Ref: json.RawMessage(`"` + id + `"`)}}, nil
}

func (service *boards) of(brought Brought) *board {
	id := ""
	_ = json.Unmarshal(brought.Ref, &id)
	return service.boards[id]
}

func (service *boards) held(_ context.Context, _ account.Identity, _ string, brought Brought) ([]Held, error) {
	held := []Held{}
	for _, id := range slices.Sorted(maps.Keys(service.of(brought).held)) {
		one := service.of(brought).held[id]
		held = append(held, Held{ID: id, What: HeldFrame, State: one.State, To: []string{one.To}, Same: 1})
	}
	return held, nil
}

func (service *boards) turn(brought Brought, held []string, state HeldState) error {
	for _, id := range held {
		one := service.of(brought).held[id]
		if one == nil {
			return &Refusal{Code: "HELD_GONE"}
		}
		one.State = state
	}
	return nil
}

func (service *boards) open(_ context.Context, _ account.Identity, _ string, brought Brought, held []string) error {
	return service.turn(brought, held, HeldOpen)
}

func (service *boards) shut(_ context.Context, _ account.Identity, _ string, brought Brought, held []string) error {
	return service.turn(brought, held, HeldShut)
}

func (service *boards) undo(_ context.Context, _ string, _ string, brought Brought, state json.RawMessage) (Turn, error) {
	one := service.of(brought)
	one.gone = true
	return Turn{Done: 1, Total: 1, End: &brought}, nil
}

// reaches are the addresses a screen that shows the board would reach by itself.
func (one *board) reaches() []string {
	reached := []string{}
	for _, card := range one.Cards {
		for _, value := range card {
			if stands, is := value.(map[string]any); is {
				if held := one.held[fmt.Sprint(stands["held"])]; held != nil && held.State == HeldOpen {
					reached = append(reached, held.To)
				}
			}
		}
		Shut(card, nil, func(_ []string, address string) any { reached = append(reached, address); return nil })
	}
	return reached
}

type openedPart struct{ *io.SectionReader }

func (openedPart) Close() error { return nil }

// carry takes a board from one service to another as a server does, asking for every turn twice.
func carry(t *testing.T, from, to Service, thing Thing, private *Private, take ...string) (Brought, []byte) {
	t.Helper()
	ctx, someone := context.Background(), account.Identity{}
	var part bytes.Buffer
	packed, err := from.Pack(ctx, Packing{By: someone, Thing: thing, Out: private.Watch(&part, "Board"), Role: func(string) string { return "r1" }})
	if err != nil {
		t.Fatal(err)
	}
	var written bytes.Buffer
	if _, err := Write(ctx, &written, About{Share: "sh_one", Title: packed.Title, NeedsLeafen: packed.NeedsLeafen, Roles: []Role{{ID: "r1", Name: "Lead"}},
		Parts: []Part{{Kind: thing.Kind, Version: packed.Version, Title: packed.Title, Holds: packed.Holds}}}, private, func(int) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(part.Bytes())), nil
	}); err != nil {
		t.Fatal(err)
	}
	file, err := OpenFile(bytes.NewReader(written.Bytes()), int64(written.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	places, err := to.Places(ctx, someone, thing.Kind, "")
	if err != nil {
		t.Fatal(err)
	}
	bringing := Bringing{ID: "bring-one", By: "someone", Part: file.About.Parts[0], Place: places[0].ID, People: map[string]string{"r1": "a person here"}, Take: take,
		Open: func() (Opened, error) { return openedPart{file.Part(1)}, nil }}
	for {
		first, err := to.Bring(ctx, bringing)
		if err != nil {
			t.Fatal(err)
		}
		again, err := to.Bring(ctx, bringing)
		if err != nil {
			t.Fatal(err)
		}
		one, _ := json.Marshal(first)
		if other, _ := json.Marshal(again); !bytes.Equal(one, other) {
			t.Fatalf("the same turn gave %s, then %s", one, other)
		}
		if first.End != nil {
			return *first.End, written.Bytes()
		}
		bringing.State = first.State
	}
}

func TestAServiceThatFillsThePromise(t *testing.T) {
	ctx, someone := context.Background(), account.Identity{}
	const secret, frame = "https://hooks.example.test/in/secret-path", "https://strange.example.test/picture.png"
	here := &boards{boards: map[string]*board{"one": {Title: "Club", Cards: []map[string]any{
		{"text": "See https://example.test", "who": someID}, {"hook": secret}, {"picture": frame}, {"text": "last"},
	}, Files: []boardFile{{"안내.pdf", pdfBytes}, {"영수증.pdf", windowsBytes()}}}}}
	there := &boards{boards: map[string]*board{}, places: []Place{{ID: "home", Name: "Home"}}}
	private := somePrivate()
	private.Add(PrivateSend, secret)

	offer, err := here.promise().Offer(ctx, someone, Thing{boardKind, "one"}, false, false)
	if err != nil || len(offer.Roles) != 1 || offer.Roles[0].UserID != someID {
		t.Fatalf("offered %+v, %v", offer, err)
	}
	before, err := here.promise().Stands(ctx, someone, Thing{boardKind, "one"})
	if err != nil {
		t.Fatal(err)
	}
	brought, file := carry(t, here.promise(), there.promise(), Thing{boardKind, "one"}, private)
	if again, err := here.promise().Stands(ctx, someone, Thing{boardKind, "one"}); err != nil || again != before {
		t.Fatalf("shared, it is said to have changed: %+v, %v", again, err)
	}
	for _, never := range []string{secret, someID} {
		if bytes.Contains(file, []byte(never)) {
			t.Fatalf("%s left", never)
		}
	}
	came := there.of(brought)
	if came.hidden || len(came.Cards) != 4 || came.Cards[0]["who"] != "a person here" || len(came.Files) != 1 || came.Files[0].Name != "안내.pdf" {
		t.Fatalf("came as %+v", came)
	}

	reaches := func(want ...string) {
		t.Helper()
		if reached := came.reaches(); !slices.Equal(reached, want) {
			t.Fatalf("reaches %v, not %v", reached, want)
		}
	}
	reaches()
	held, err := there.promise().Held(ctx, someone, "bring-one", brought)
	if err != nil || len(held) != 1 || held[0].State != HeldShut || held[0].To[0] != frame {
		t.Fatalf("held %+v, %v", held, err)
	}
	if err := there.promise().Open(ctx, someone, "bring-one", brought, []string{held[0].ID}); err != nil {
		t.Fatal(err)
	}
	reaches(frame)
	if err := there.promise().Close(ctx, someone, "bring-one", brought, []string{held[0].ID}); err != nil {
		t.Fatal(err)
	}
	reaches()
	if turn, err := there.promise().Undo(ctx, "someone", "bring-one", brought, nil); err != nil || turn.End == nil || !came.gone {
		t.Fatalf("undone as %+v, %v", turn, err)
	}
	// What was shared stays as it was.
	if here.boards["one"].Cards[1]["hook"] != secret || here.boards["one"].Cards[0]["who"] != someID {
		t.Fatal("sharing changed what was shared")
	}
}

func TestARiskyFileComesOnlyAsItWasChosen(t *testing.T) {
	here := &boards{boards: map[string]*board{"one": {Title: "Club", Files: []boardFile{{"영수증.pdf", windowsBytes()}, {"설치.exe", "x"}}}}}
	there := &boards{boards: map[string]*board{}, places: []Place{{ID: "home", Name: "Home"}}}
	brought, _ := carry(t, here.promise(), there.promise(), Thing{boardKind, "one"}, NewPrivate(), "1")
	if files := there.of(brought).Files; len(files) != 1 || files[0].Name != "설치.exe" {
		t.Fatalf("came with %+v", files)
	}
}

// A service that forgets to take something out is stopped as it writes.
func TestAServiceThatForgetsIsStopped(t *testing.T) {
	var part bytes.Buffer
	here := &boards{boards: map[string]*board{"one": {Title: "Club", Cards: []map[string]any{{"madeBy": someID}}}}}
	_, err := here.promise().Pack(context.Background(), Packing{Thing: Thing{boardKind, "one"}, Out: somePrivate().Watch(&part, "Club"), Role: func(string) string { return "r1" }})
	if refused := (&Refusal{}); !errors.Is(err, ErrLeaves) || !errors.As(err, &refused) || refused.Code != CodeLeaves {
		t.Fatalf("it went on: %v", err)
	}
	if bytes.Contains(part.Bytes(), []byte(someID)) {
		t.Fatal("it was written before it stopped")
	}
}
