package ids

import (
	"strings"
	"testing"
)

func TestAccountIDsRoundTrip(t *testing.T) {
	id := OfAccount("a1b2c3d4e5f6g7h")
	if id != "UA1B2C3D4E5F6G7H" {
		t.Fatalf("OfAccount = %q", id)
	}
	account, ok := Account(id)
	if !ok || account != "a1b2c3d4e5f6g7h" {
		t.Fatalf("Account(%q) = %q, %v", id, account, ok)
	}
	if _, ok := Account("C0123456789"); ok {
		t.Fatal("a channel's ID read as a person's")
	}
	if _, ok := Account("U"); ok {
		t.Fatal("a bare letter read as a person's ID")
	}
}

func TestNewIDsHaveTheirKindAndShape(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id, err := New(Channel)
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 1+randomLength || id[0] != 'C' || strings.Trim(id[1:], alphabet) != "" {
			t.Fatalf("New(Channel) = %q", id)
		}
		if seen[id] {
			t.Fatalf("New(Channel) made %q twice", id)
		}
		seen[id] = true
	}
	bot, err := New(User)
	if err != nil || bot[0] != 'U' || len(bot) != 1+randomLength {
		t.Fatalf("New(User) for a bot's user = %q, %v", bot, err)
	}
	if _, err := New(Kind('Z')); err == nil {
		t.Fatal("New made an ID of no kind")
	}
}
