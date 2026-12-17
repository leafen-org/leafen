package messenger

import (
	"context"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/delivery"
)

// An invitation by email is mailed with who invites, the channel and its
// link; one taken back is mailed no more.
func TestConnectMail(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "partners")
	invited := ok(t, call(t, routes, admin, "conversations.inviteShared", map[string]string{"channel": channel, "emails": "partner@other.test"}), "invite")
	letter, err := service.connectLetter(context.Background(), delivery.Queued{ID: connectItem + invited["invite_id"].(string), Address: "partner@other.test"}, time.Now())
	if err != nil || letter.Write == nil {
		t.Fatalf("the letter: %v %v", letter, err)
	}
	mail, err := letter.Write(context.Background())
	if err != nil || !strings.Contains(mail.Subject, "#partners") || !strings.Contains(mail.Plain, invited["url"].(string)) || mail.Action.URL != invited["url"] {
		t.Fatalf("the mail: %+v %v", mail, err)
	}
	gone, _ := service.connectLetter(context.Background(), delivery.Queued{ID: connectItem + "Inothing", Address: "x@y.test"}, time.Now())
	if gone.Skip[connectItem+"Inothing"] == "" {
		t.Fatalf("one not there: %+v", gone)
	}
}
