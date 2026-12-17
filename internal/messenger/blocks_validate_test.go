package messenger

import "testing"

// blocks.validate answers as the test Slack does: ok alone for right blocks,
// invalid_blocks with each thing wrong at its place, and invalid_arguments
// unless exactly one of blocks, message or view is given.
func TestBlocksValidate(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	right := ok(t, call(t, routes, admin, "blocks.validate", map[string]string{"blocks": `[{"type":"divider"}]`}), "right")
	if len(right) != 1 {
		t.Fatalf("right blocks: %v", right)
	}
	wrong := call(t, routes, admin, "blocks.validate", map[string]string{"blocks": `[{"type":"section","text":{"type":"plain_text2","text":"x"}}]`})
	errs, _ := wrong["errors"].([]any)
	if wrong["error"] != "invalid_blocks" || len(errs) == 0 || errs[0].(map[string]any)["code"] != "failed_constraint" || errs[0].(map[string]any)["pointer"] == "" {
		t.Fatalf("wrong blocks: %v", wrong)
	}
	if got := call(t, routes, admin, "blocks.validate", map[string]string{"view": `{"type":"modal","title":{"type":"plain_text","text":"T"},"blocks":[{"type":"bogus"}]}`}); got["error"] != "invalid_view" {
		t.Fatalf("a wrong view: %v", got)
	}
	if got := call(t, routes, admin, "blocks.validate", map[string]string{}); got["error"] != "invalid_arguments" {
		t.Fatalf("nothing: %v", got)
	}
}
