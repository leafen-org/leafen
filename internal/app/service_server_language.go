package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A service may ready what a server set up in a language will want — the
// drive's office editors the fonts files in that language draw with, which
// it reads from their makers ahead of the first such file opened — as the
// first setup settles the server's language: the language its administrator
// chose as they set it up (saveSetupLanguage), the screen's, a command's or
// an agent's start's alike. The setup goes on at once: each service is told
// apart from it, and nothing it does there is waited on. A service that
// doesn't answer now isn't told, nor
// any when the administrator follows their device's language, which leaves
// the server none of its own (serverLanguageCode).

// tellServicesServerLanguage tells each service that answers the server's
// language, each on its own, one that panics only logged.
func tellServicesServerLanguage(app core.App, language string) {
	if language == "" || language == accountLanguageSystem {
		return
	}
	for _, service := range servicesOn() {
		tellServiceServerLanguage(app, service, language)
	}
}

// tellServiceServerLanguage tells one service, as it is turned on after the
// setup too (followServicesOn).
func tellServiceServerLanguage(app core.App, service Service, language string) {
	if service.ServerLanguage == nil || language == "" || language == accountLanguageSystem {
		return
	}
	go runGuarded(app, service.Name+" told the server's language", func() {
		if service.Answers == nil || service.Answers(context.Background()) {
			service.ServerLanguage(language)
		}
	})
}
