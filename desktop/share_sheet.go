package main

import (
	"encoding/json"
	"errors"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ShareSheet hands words from the window to the phone's share sheet, so the
// person sends them on — to their computer, a chat, a note — as any phone
// app does: the agent connection's text goes to the computer an agent runs
// on this way. Android's window has no share of its own, and the iPhone's
// asks for the press itself, which a text still being made has let go by.
// A computer's app has no share sheet; it refuses, and the window copies.
type ShareSheet struct{}

func newShareSheet() *ShareSheet { return &ShareSheet{} }

// errNoShareSheet refuses where the device has no share sheet.
var errNoShareSheet = errors.New("this device has no share sheet")

// Text opens the share sheet with the text.
func (*ShareSheet) Text(text string) error {
	if runtime.GOOS != "ios" && runtime.GOOS != "android" {
		return errNoShareSheet
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("nothing to share")
	}
	payload, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	application.Mobile.Share(string(payload))
	return nil
}
