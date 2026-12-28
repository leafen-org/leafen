package platform

import (
	"context"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/account"
)

const hookAdminTakes = `This takes {"app": "app:<slug>", "remove": "<a webhook's ID>"}, {"app", "removeAll": true} or {"app", "administrators": true}.`

// adminHooks is what the server's administrator does about the webhooks people
// gave an app: removes one or all of them, or keeps giving them to the
// administrators alone, those there staying.
func (service *Service) adminHooks(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App            string `json:"app"`
		Remove         string `json:"remove"`
		RemoveAll      bool   `json:"removeAll"`
		Administrators *bool  `json:"administrators"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Remove == "" && !asked.RemoveAll && asked.Administrators == nil {
		refuse(response, http.StatusBadRequest, "hook_address_invalid", hookAdminTakes)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	ctx, err := request.Context(), error(nil)
	switch {
	case asked.Remove != "":
		err = service.adminDropsHook(ctx, app, asked.Remove, identity.UserID)
	case asked.RemoveAll:
		err = service.adminDropsHooks(ctx, app, identity.UserID)
	default:
		err = service.setAdministratorsAlone(ctx, app, *asked.Administrators, identity.UserID)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "hook_address_unsaved", "It wasn't saved.")
		return
	}
	service.answerConnections(response, ctx, app, identity, nil)
}

func (service *Service) adminDropsHook(ctx context.Context, app *installed, id, by string) error {
	hook, err := service.hookNamed(ctx, app.manifest.ID, id)
	if err == errHookNotFound {
		nothingChanged(ctx)
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := service.records().ExecContext(ctx, `DELETE FROM hook_addresses WHERE id = ? AND app_id = ?`, id, app.manifest.ID); err != nil {
		return err
	}
	service.notedHook(ctx, by, app, hook, true, false)
	return nil
}

func (service *Service) adminDropsHooks(ctx context.Context, app *installed, by string) error {
	gone, err := service.records().ExecContext(ctx, `DELETE FROM hook_addresses WHERE app_id = ?`, app.manifest.ID)
	if err != nil {
		return err
	}
	count, _ := gone.RowsAffected()
	service.turned(ctx, by, account.Administered{What: account.AppHookAddressesRemoved, App: app.audited(), From: "0", To: strconv.FormatInt(count, 10)})
	return nil
}

func (service *Service) setAdministratorsAlone(ctx context.Context, app *installed, alone bool, by string) error {
	was, err := service.administratorsAlone(ctx, app.manifest.ID)
	if err != nil {
		return err
	}
	if _, err := service.records().ExecContext(ctx, `INSERT INTO hook_policy (app_id, administrators, set_by, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (app_id) DO UPDATE SET administrators = excluded.administrators, set_by = excluded.set_by, set_at = excluded.set_at`,
		app.manifest.ID, alone, by, stamp(appNow())); err != nil {
		return err
	}
	service.turned(ctx, by, account.Administered{What: account.AppHookAdministrators, App: app.audited(), From: onOff(was), To: onOff(alone)})
	return nil
}
