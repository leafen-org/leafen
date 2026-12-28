package platform

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What the server's administrator sets of the apps' mail, for every app at
// once: how many go in a day, and whom the server says to ask — its name and
// how to reach it, which the end of an app's mail names, answers to one go
// to, and someone with no account is told. The contact can be given on a
// server that sends no mail too.

// maxContact bounds a contact's name, and how to reach it.
const maxContact = 200

// mailView is the apps' mail as the administration shows it.
type mailView struct {
	PerDay int `json:"perDay"`
	// Most is the highest PerDay may be set to.
	Most int `json:"most"`
	// Sent is how many went in the last 24 hours, or wait to go.
	Sent int `json:"sent"`
	// Left is how many there was no room for in them, that haven't gone since.
	Left int `json:"left"`
	// Near are the apps whose own day is near its end.
	Near        []appMailView `json:"near"`
	ContactName string        `json:"contactName"`
	Contact     string        `json:"contact"`
	// Set says the server has mail settings to send by.
	Set bool `json:"set"`
}

func (service *Service) mailOverview(ctx context.Context, language string) (mailView, error) {
	view := mailView{Most: mostMailsADay, Set: service.mailsGo(ctx)}
	errs := make([]error, 4)
	view.PerDay, errs[0] = service.mailsPerDay(ctx)
	apps, unread := service.mailsByApp(ctx, appNow())
	for _, each := range apps {
		view.Sent, view.Left = view.Sent+each.sent, view.Left+each.left
	}
	view.Near, errs[1] = service.appMailsViewed(apps, view.PerDay, language), unread
	view.ContactName, errs[2] = service.platformSetting(ctx, settingContactName)
	view.Contact, errs[3] = service.platformSetting(ctx, settingContact)
	return view, errors.Join(errs...)
}

// mailsGo says whether the server has mail settings to send by.
func (service *Service) mailsGo(ctx context.Context) bool {
	service.notices.mu.Lock()
	server := service.notices.server
	service.notices.mu.Unlock()
	if server == nil {
		return false
	}
	goes, err := server.Mails(ctx)
	return err == nil && goes
}

// adminMail sets what is given of {"perDay": 200, "contactName": "…",
// "contact": "…"}, and answers how they stand.
func (service *Service) adminMail(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		PerDay      *int    `json:"perDay"`
		ContactName *string `json:"contactName"`
		Contact     *string `json:"contact"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "mail_invalid", `The apps' mail takes {"perDay": 200, "contactName": "…", "contact": "…"}, any of them.`)
		return
	}
	set := map[string]string{}
	if asked.PerDay != nil {
		if *asked.PerDay < 0 || *asked.PerDay > mostMailsADay {
			refuse(response, http.StatusBadRequest, "mail_per_day_invalid", "The apps' mails a day are 0–"+strconv.Itoa(mostMailsADay)+".")
			return
		}
		if set[settingMailsADay] = strconv.Itoa(*asked.PerDay); *asked.PerDay == mailsADay {
			set[settingMailsADay] = ""
		}
	}
	for key, value := range map[string]*string{settingContactName: asked.ContactName, settingContact: asked.Contact} {
		if value == nil {
			continue
		}
		text := strings.Join(strings.Fields(*value), " ")
		if !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxContact {
			refuse(response, http.StatusBadRequest, "contact_invalid", "A contact's name, and how to reach it, are at most "+strconv.Itoa(maxContact)+" characters each.")
			return
		}
		set[key] = text
	}
	language := service.language(request.Context(), identity.UserID)
	before, unread := service.mailOverview(request.Context(), language)
	for key, value := range set {
		if err := service.setPlatformSetting(request.Context(), key, value, identity.UserID); err != nil {
			refuse(response, http.StatusInternalServerError, "mail_unkept", "It wasn't kept.")
			return
		}
	}
	view, err := service.mailOverview(request.Context(), language)
	service.notedMail(request.Context(), identity.UserID, before, view, errors.Join(unread, err))
	if err != nil {
		refuse(response, http.StatusInternalServerError, "mail_unread", "The apps' mail settings weren't read.")
		return
	}
	answer(response, map[string]any{"ok": true, "mail": view})
}
