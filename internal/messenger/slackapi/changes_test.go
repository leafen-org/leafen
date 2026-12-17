package slackapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"leafen.org/leafen/internal/account"
)

// A Web API method changes what the messenger keeps unless it said it only
// reads, whichever way it comes; the screens change only by a method other
// than GET, HEAD or OPTIONS, and a canvas's live connection always may. A
// method that says neither isn't added.
func TestChanges(t *testing.T) {
	api := New(account.Checks{})
	run := func(context.Context, *Call) (Result, error) { return nil, nil }
	api.Handle("test.reads", Method{Effect: Reading, Run: run})
	api.Handle("test.changes", Method{Effect: Changing, Run: run})
	for name, changes := range map[string]bool{"test.reads": false, "auth.test": false, "test.changes": true, "test.nothere": true} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if Changes(httptest.NewRequest(method, "/messenger/api/"+name, nil)) != changes {
				t.Errorf("%s %s: a change is %v", method, name, !changes)
			}
		}
	}
	if Changes(httptest.NewRequest(http.MethodGet, "/messenger/", nil)) || !Changes(httptest.NewRequest(http.MethodPost, "/messenger/", nil)) ||
		!Changes(httptest.NewRequest(http.MethodGet, "/messenger/canvases/F0AAA", nil)) {
		t.Error("a screen's GET is no change, its POST is one, and a canvas's connection may be")
	}
	defer func() {
		if recover() == nil {
			t.Error("a method that says neither was added")
		}
	}()
	api.Handle("test.silent", Method{Run: run})
}
