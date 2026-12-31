package app

import (
	"testing"

	"leafen.org/leafen/internal/bringin"
)

// What came in with a part Leafen reviewed is turned on with no one asked only
// where it sends nothing outside, and that is known before it runs.
func TestReviewedThingsOpenUnaskedOnlyWhereTheySendNothingOut(t *testing.T) {
	for _, each := range []struct {
		thing bringin.Held
		opens bool
	}{
		{bringin.Held{What: bringin.HeldAutomation, State: bringin.HeldShut}, true},
		{bringin.Held{What: bringin.HeldFrame, State: bringin.HeldShut, To: []string{"https://example.test/"}}, true},
		{bringin.Held{What: bringin.HeldAutomation, State: bringin.HeldShut, To: []string{"https://example.test/x?d={{trigger.text}}"}}, false},
		{bringin.Held{What: bringin.HeldAutomation, State: bringin.HeldShut, Unsaid: true}, false},
		{bringin.Held{What: bringin.HeldSends, State: bringin.HeldShut, To: []string{"https://example.test/hook"}}, false},
		{bringin.Held{What: bringin.HeldAutomation, State: bringin.HeldBarred}, false},
		{bringin.Held{What: bringin.HeldSends, State: bringin.HeldBlank}, false},
	} {
		if opens := opensReviewed(each.thing); opens != each.opens {
			t.Errorf("%+v: opened %v", each.thing, opens)
		}
	}
}
