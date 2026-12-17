package messenger

import (
	"context"
	"testing"
)

// The messenger's line on the server's page of services counts its people
// and its bytes, under its own address.
func TestServiceLines(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	lines := service.Lines(context.Background(), admin)
	if len(lines) != 1 || lines[0].ID != "messenger" || lines[0].Path != "/messenger/" || lines[0].People != 2 || lines[0].StorageBytes <= 0 {
		t.Fatalf("lines: %+v", lines)
	}
}
