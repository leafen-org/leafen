package messenger

import (
	"encoding/json"
	"testing"
)

// cardAuthorsOf are the author IDs of a message's cards, by their texts.
func cardAuthorsOf(t *testing.T, message map[string]any) map[string]any {
	t.Helper()
	found := map[string]any{}
	for _, one := range message["attachments"].([]any) {
		card := one.(map[string]any)
		found[card["text"].(string)] = card["author_id"]
	}
	return found
}

// Whom a card from another server names as the author of what it forwards
// is one of that server's people, by the ID they go by here: an ID there
// that is someone else's here — the same by chance, or named on purpose —
// is never drawn as them, whichever way the card goes.
func TestForeignCardAuthorIsTheirs(t *testing.T) {
	s := newSharing(t, "cards-authors")
	s.share()
	// Both servers have an administrator of the same account, so the same ID:
	// A's goes by another one on B.
	adminA := s.onA("auth.test", nil)["user_id"].(string)
	adminB := ok(t, callAt(t, s.atB, lineAdmin, "ada@a.test", "auth.test", nil), "auth.test on B")["user_id"].(string)
	if adminA != adminB {
		t.Fatalf("the same ID on both: %s %s", adminA, adminB)
	}
	source := s.onA("conversations.create", map[string]string{"name": "a-own"})["channel"].(map[string]any)["id"].(string)
	original := s.onA("chat.postMessage", map[string]string{"channel": source, "text": "Synthetic original"})["ts"].(string)
	s.post("Synthetic hello")
	forwarded := s.onA("chat.shareMessage", map[string]string{"channel": source, "timestamp": original, "share_channel": s.channel, "text": "Synthetic forward"})["ts"].(string)
	var there map[string]any
	eventually(t, "the forward on B", func() bool { there = s.found(true, forwarded); return there != nil })
	author, _ := cardAuthorsOf(t, there)["Synthetic original"].(string)
	if author == "" || author == adminB {
		t.Fatalf("A's administrator's card on B names %q (B's own administrator is %s)", author, adminB)
	}
	if people := s.onB("users.info", map[string]string{"user": author})["user"].(map[string]any); people["real_name"] == nil {
		t.Fatalf("the author on B: %v", people)
	}
	// A host's card naming someone of B, or someone never met, names nobody.
	memberB := s.onB("auth.test", nil)["user_id"].(string)
	pk, err := s.b.Data().ConversationPK(t.Context(), s.channel)
	if err != nil {
		t.Fatal(err)
	}
	host, err := s.b.web.hostOf(t.Context(), s.b.Data(), pk, serverOf(t, s.a))
	if err != nil {
		t.Fatal(err)
	}
	host.yours = []string{memberB}
	theirs := []any{
		map[string]any{"text": "of B's member", "is_share": true, "author_id": memberB, "author_name": "Forged"},
		map[string]any{"text": "of B's administrator", "is_share": true, "author_id": "UNEVERMET0000001", "author_name": "Forged"},
	}
	_, attachments, _ := host.dress(t.Context(), map[string]any{"attachments": theirs})
	var cards []map[string]any
	if err := json.Unmarshal([]byte(attachments), &cards); err != nil || len(cards) != 2 {
		t.Fatalf("the host's cards: %s", attachments)
	}
	for _, card := range cards {
		if card["author_id"] != nil || card["author_name"] != "Forged" {
			t.Fatalf("a host's card naming someone not its own: %v", card)
		}
	}
	// B's card naming someone of A: on A it names nobody; B's own person, as
	// they go by on A.
	cards2, _ := json.Marshal([]map[string]any{{"text": "of A's third", "author_id": "UTHIRD00000000003", "author_name": "Forged"}, {"text": "of B's member", "author_id": memberB, "author_name": "Mo"}})
	posted := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic cards", "attachments": string(cards2)})["ts"].(string)
	var onA map[string]any
	eventually(t, "B's cards on A", func() bool { onA = s.found(false, posted); return onA != nil })
	authors := cardAuthorsOf(t, onA)
	if authors["of A's third"] != nil {
		t.Fatalf("B's card naming A's own person: %v", onA["attachments"])
	}
	if mo, _ := authors["of B's member"].(string); mo == "" {
		t.Fatalf("B's own person on A: %v", onA["attachments"])
	}
}
