package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// The certificate of a server the administrator gave an app the address of
// (settings), where no one this server knows signed it: a server of a home's
// or a company's own. It is kept beside the address, for the place it was
// given for and no other: the app's calls and sockets that go by that address
// trust it there (outbound.Trust), and another of the app's addresses, and
// another app at the same one, don't. A place of its own with each says so
// even where an address was changed by a Leafen from before there were any.

// certificateAt follows a setting's key in app_settings, for the certificate given for its
// address: no key of a manifest's has a colon.
const certificateAt = ":certificate"

// keptCertificate is a certificate as it is kept: For is the place it was given for (whereOf).
type keptCertificate struct {
	For string `json:"for"`
	PEM string `json:"pem"`
}

// certificateView is a certificate given for an address, as the administrator sees it.
type certificateView struct {
	Certificates []outbound.Shown `json:"certificates"`
	// Why is why it vouches for no server there any more, "" while it may: "expired", "early", "names".
	Why string `json:"why,omitempty"`
}

// trusted are the certificates given for an address, nil for none: values
// are what the administrator gave the app (settingValues).
func (manifest Manifest) trusted(key string, values map[string]string) outbound.Trust {
	kept := keptCertificate{}
	if values[key] == "" || json.Unmarshal([]byte(values[key+certificateAt]), &kept) != nil || kept.For != whereOf(manifest.settingOrLine(key), values[key]) {
		return nil
	}
	trust, no := outbound.ReadTrust(kept.PEM)
	if no != nil {
		return nil
	}
	return trust
}

// meetsByTLS says the app reaches an address by TLS, where a certificate says anything.
func (manifest Manifest) meetsByTLS(setting settingPart, value string) bool {
	if setting.Type == settingURL {
		at, err := url.Parse(value)
		return err == nil && at.Scheme == "https"
	}
	for _, socket := range partOf(manifest.Network).Sockets {
		if key, named := outbound.SettingName(socket.Host); named && key == setting.Key && socket.TLS {
			return true
		}
	}
	return false
}

// hostOf is the host an address names.
func hostOf(setting settingPart, value string) string {
	if setting.Type != settingURL {
		host, _, _ := outbound.ParseSettingAddress(value, setting.DefaultPort)
		return host
	}
	at, err := url.Parse(value)
	if err != nil {
		return ""
	}
	return strings.ToLower(at.Hostname())
}

// certificateOf is the certificate given for an address as the administrator sees it, nil for none.
func (manifest Manifest) certificateOf(setting settingPart, values map[string]string) *certificateView {
	trust := manifest.trusted(setting.Key, values)
	if len(trust) == 0 {
		return nil
	}
	view := &certificateView{Certificates: trust.Shown()}
	if no := trust.Fits(hostOf(setting, values[setting.Key]), appNow()); no != nil {
		view.Why = no.Why
	}
	return view
}

// adminCertificate gives an address the administrator set the certificate to
// trust there, or takes it back with "":
// {"app": "app:<slug>", "key": "…", "certificate": "-----BEGIN CERTIFICATE-----…"}.
func (service *Service) adminCertificate(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App         string `json:"app"`
		Key         string `json:"key"`
		Certificate string `json:"certificate"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		if request.ContentLength > outbound.TrustBytes {
			refuseAs(response, certificateRefusal(&outbound.Untrusted{Why: outbound.TrustSize}))
			return
		}
		refuse(response, http.StatusBadRequest, "certificate_invalid",
			`A certificate takes {"app": "app:<slug>", "key": "<the address's>", "certificate": "-----BEGIN CERTIFICATE-----…"}, "" to take it back.`)
		return
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	ctx := request.Context()
	values, err := service.settingValues(ctx, app.manifest.ID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "certificate_unsaved", "The certificate wasn't saved.")
		return
	}
	setting := app.manifest.settingOrLine(asked.Key)
	if list, _, line := strings.Cut(setting.Key, listAt); line {
		values = linesIn(list, values)
	}
	if setting.Key == "" || setting.Type == settingAddresses {
		refuse(response, http.StatusBadRequest, "setting_invalid", "The app declares no such setting.")
		return
	}
	address, before, text := values[setting.Key], app.manifest.trusted(setting.Key, values).Text(), strings.TrimSpace(asked.Certificate)
	trust := outbound.Trust(nil)
	if text != "" {
		if address == "" {
			refuse(response, http.StatusConflict, "certificate_no_address", "The address isn't set yet: set it first, then the certificate to trust there.")
			return
		}
		if !app.manifest.meetsByTLS(setting, address) {
			refuse(response, http.StatusConflict, "certificate_no_tls", "The app reaches this address without TLS, so there is no certificate to trust there.")
			return
		}
		no := (*outbound.Untrusted)(nil)
		if trust, no = outbound.ReadTrust(text); no == nil {
			no = trust.Fits(hostOf(setting, address), appNow())
		}
		if no != nil {
			refuseAs(response, certificateRefusal(no))
			return
		}
	}
	if trust.Text() == before {
		nothingChanged(ctx)
	} else {
		if err := service.keepCertificate(ctx, app, setting, address, trust, identity.UserID); err != nil {
			refuse(response, http.StatusInternalServerError, "certificate_unsaved", "The certificate wasn't saved.")
			return
		}
		service.notedGiven(ctx, identity.UserID, account.AppCertificate, app, calledIn(setting.Name, setting.Key), before != "", len(trust) > 0)
		if before != "" {
			endTrusted(app, hostOf(setting, address))
		}
	}
	service.answerConnections(response, ctx, app, identity, nil)
}

// certificateRefusal is why what was pasted isn't taken, with what a window says it by in any language.
func certificateRefusal(no *outbound.Untrusted) *account.AppRefusal {
	refused := refusalBody("certificate_"+no.Why, no.Error()+".")
	if !no.Date.IsZero() {
		refused["date"] = no.Date.UTC().Format(time.RFC3339)
	}
	if no.Why == outbound.TrustNames {
		refused["names"] = append([]string{}, no.Names...)
	}
	return &account.AppRefusal{Status: http.StatusBadRequest, Body: refused}
}

// keepCertificate keeps the certificates given for an address, or none any more.
func (service *Service) keepCertificate(ctx context.Context, app *installed, setting settingPart, address string, trust outbound.Trust, by string) error {
	if len(trust) == 0 {
		_, err := service.db.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND key = ?`, app.manifest.ID, setting.Key+certificateAt)
		return err
	}
	kept, err := json.Marshal(keptCertificate{For: whereOf(setting, address), PEM: trust.Text()})
	if err != nil {
		return errors.New("the certificate couldn't be written")
	}
	return keepAdministered(ctx, service.db, app.manifest.ID, setting.Key+certificateAt, string(kept), by)
}

// endTrusted ends what an app has open at a host as a certificate it was let
// in by is taken back, or another put in its place: a run that never ends keeps its socket as long.
func endTrusted(app *installed, host string) {
	outbound.Cut(func(open outbound.Underway) bool {
		return open.Owner == outsideOwner(app.manifest.ID) && strings.EqualFold(open.Host, host)
	})
}
