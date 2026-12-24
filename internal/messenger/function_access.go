package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who may use an app's function as a step of their workflows, as an app's
// makers say it (functions.distributions.permissions.*, by a configuration
// token of someone who looks after the app) and its organization's
// administrators over them (admin.functions.*): everyone, those who look after
// the app, people, workspaces and organizations named, or, by an administrator,
// no one. Workflow Builder lists a function only to those both let; a function
// nobody spoke of is everyone's.

func (w *web) registerFunctionAccess(api *slackapi.API) {
	api.Handle("functions.distributions.permissions.list", reading(w.distributionList))
	api.Handle("functions.distributions.permissions.set", changing(w.distributionChange("set")))
	api.Handle("functions.distributions.permissions.add", changing(w.distributionChange("add")))
	api.Handle("functions.distributions.permissions.remove", changing(w.distributionChange("remove")))
	api.Handle("admin.functions.list", reading(w.adminFunctions))
	api.Handle("admin.functions.permissions.lookup", reading(w.adminFunctionAccess))
	api.Handle("admin.functions.permissions.set", changing(w.adminFunctionAccessSet))
	api.Handle(functionsWorkflowsStepsListMethod, reading(w.functionSteps))
	api.Handle(functionsWorkflowsStepsResponsesExportMethod, changing(w.functionResponses))
}

// whom is whom something reaches.
type whom struct {
	Type  string   `json:"type"`
	Users []string `json:"user_ids,omitempty"`
	Teams []string `json:"team_ids,omitempty"`
	Orgs  []string `json:"org_ids,omitempty"`
}

// functionAccess is what was said of a function: by its makers, and by an
// administrator.
type functionAccess struct {
	Distribution *whom `json:"distribution,omitempty"`
	Admin        *whom `json:"allowed_by_admin,omitempty"`
}

// aFunction is one of an app's functions.
type aFunction struct {
	app      store.App
	manifest appdoc.Manifest
	callback string
	function appdoc.Function
	access   functionAccess
}

// functionID is the ID of an app's function or workflow, as the Web API names
// one: Fn and ten letters and digits, the same for as long as the app has it.
func functionID(app, callback string) string { return hashedID("Fn", 10, app, callback) }

// hashedID is an ID in Slack's shape that what it is of always gives the same:
// a prefix and as many letters and digits as asked, of at most 32.
func hashedID(prefix string, length int, of ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(of, "\x00")))
	id := []byte(prefix)
	for _, b := range sum[:length] {
		id = append(id, idLetters[int(b)%len(idLetters)])
	}
	return string(id)
}

const idLetters = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func (one aFunction) id() string { return functionID(one.app.ID, one.callback) }

// distribution is whom its makers let use it: everyone unless they said.
func (one aFunction) distribution() whom {
	if one.access.Distribution != nil {
		return *one.access.Distribution
	}
	return whom{Type: "everyone"}
}

// functionsOf are an app's functions, with what was said of them.
func functionsOf(ctx context.Context, data *store.Store, app store.App) ([]aFunction, error) {
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	said, err := data.FunctionAccess(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	list := []aFunction{}
	for callback, function := range manifest.Functions {
		one := aFunction{app: app, manifest: manifest, callback: callback, function: function}
		if access := said[callback]; access != "" {
			_ = json.Unmarshal([]byte(access), &one.access)
		}
		list = append(list, one)
	}
	slices.SortFunc(list, func(a, b aFunction) int { return strings.Compare(a.callback, b.callback) })
	return list, nil
}

// functionNamed is the function a call names: by its ID (function_id), or
// by its callback and its app's ID.
func (w *web) functionNamed(ctx context.Context, me caller, call *slackapi.Call, idArg, callbackArg, appArg string) (aFunction, error) {
	id, callback, appID := arg(call, idArg), arg(call, callbackArg), arg(call, appArg)
	var apps []store.App
	if id == "" {
		if callback == "" || appID == "" {
			return aFunction{}, slackapi.Refuse("function_not_found")
		}
		app, err := me.data.AppByID(ctx, appID)
		if err != nil || app.Deleted || app.Org != me.workspace.Org {
			return aFunction{}, slackapi.Refuse("app_not_found")
		}
		apps = []store.App{app}
	} else {
		var err error
		if apps, err = me.data.Apps(ctx, me.workspace.Org); err != nil {
			return aFunction{}, err
		}
	}
	for _, app := range apps {
		list, err := functionsOf(ctx, me.data, app)
		if err != nil {
			return aFunction{}, err
		}
		for _, one := range list {
			if id != "" && one.id() == id || id == "" && one.callback == callback {
				return one, nil
			}
		}
	}
	return aFunction{}, slackapi.Refuse("function_not_found")
}

// reaches says whether whom is said reaches someone.
func (w *web) reaches(ctx context.Context, me caller, said whom, app string) bool {
	switch said.Type {
	case "everyone", "system":
		return true
	case "app_collaborators":
		look, err := me.data.Collaborators(ctx, app)
		return err == nil && slices.Contains(look, me.user.PK)
	case "named_entities":
		return slices.Contains(said.Users, me.user.ID) || slices.Contains(said.Teams, me.workspace.ID) || slices.Contains(said.Orgs, me.workspace.Org)
	}
	return false
}

// usable says whether someone may make a step of a function in a workflow.
func (w *web) usable(ctx context.Context, me caller, one aFunction) bool {
	if !w.reaches(ctx, me, one.distribution(), one.app.ID) {
		return false
	}
	return one.access.Admin == nil || w.reaches(ctx, me, *one.access.Admin, one.app.ID)
}

// usableStep says whether someone may make a step of an app's function.
func (w *web) usableStep(ctx context.Context, me caller, app store.App, callback string) bool {
	said, err := me.data.FunctionAccessOf(ctx, app.ID, callback)
	if err != nil || said == "" {
		return err == nil
	}
	one := aFunction{app: app, callback: callback}
	_ = json.Unmarshal([]byte(said), &one.access)
	return w.usable(ctx, me, one)
}

// looksAfter is the function a makers' call names, by someone who may change
// its app (mayTend).
func (w *web) looksAfter(ctx context.Context, call *slackapi.Call) (caller, aFunction, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return me, aFunction{}, err
	}
	one, err := w.functionNamed(ctx, me, call, "function_id", "function_callback_id", "function_app_id")
	if err != nil {
		return me, one, err
	}
	if err := mayTend(me.data.Standings(ctx, one.app.ID, me.user.PK)); err != nil {
		return me, one, errorsAs(err, "no_permission", "access_denied")
	}
	return me, one, nil
}

// reachObject answers whom a function's makers let use it, with each person
// named as the Web API names them.
func (w *web) reachObject(ctx context.Context, me caller, one aFunction) (slackapi.Result, error) {
	said := one.distribution()
	var pks []int64
	switch said.Type {
	case "app_collaborators":
		look, err := me.data.Collaborators(ctx, one.app.ID)
		if err != nil {
			return nil, err
		}
		pks = look
	case "named_entities":
		for _, id := range said.Users {
			if person, err := me.data.PersonByID(ctx, me.workspace, id); err == nil {
				pks = append(pks, person.PK)
			}
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	users := []map[string]any{}
	for _, pk := range pks {
		if person, ok := people[pk]; ok {
			users = append(users, map[string]any{"user_id": person.ID, "username": handleOf(person), "email": person.Profile.Email})
		}
	}
	answer := slackapi.Result{"permission_type": said.Type, "distribution_type": said.Type, "users": users}
	if said.Type == "named_entities" {
		answer["team_ids"], answer["org_ids"] = cmpList(said.Teams), cmpList(said.Orgs)
	}
	return answer, nil
}

func cmpList(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (w *web) distributionList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.looksAfter(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.reachObject(ctx, me, one)
}

// namedPeople are the people of user_ids, each one of the organization.
func (w *web) namedPeople(ctx context.Context, me caller, call *slackapi.Call) ([]string, error) {
	given := listed(call, "user_ids")
	for _, id := range given {
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err != nil || !person.Here() {
			return nil, slackapi.Refuse("user_not_found")
		}
	}
	return given, nil
}

func (w *web) distributionChange(how string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, one, err := w.looksAfter(ctx, call)
		if err != nil {
			return nil, err
		}
		users, err := w.namedPeople(ctx, me, call)
		if err != nil {
			return nil, err
		}
		said := one.distribution()
		switch how {
		case "set":
			kind := arg(call, "permission_type")
			if kind == "" {
				return nil, slackapi.Refuse("permission_type_required")
			}
			if !slices.Contains([]string{"everyone", "app_collaborators", "named_entities", "system"}, kind) {
				return nil, slackapi.Refuse("invalid_permission_type")
			}
			said = whom{Type: kind}
			if kind == "named_entities" {
				said.Users, said.Teams, said.Orgs = users, listed(call, "team_ids"), listed(call, "org_ids")
				if len(said.Teams) > 50 || len(said.Orgs) > 50 {
					return nil, slackapi.Refuse("invalid_named_entities")
				}
			}
		default:
			if said.Type != "named_entities" {
				return nil, slackapi.Refuse("invalid_permission_type")
			}
			for _, id := range users {
				at := slices.Index(said.Users, id)
				if how == "add" && at < 0 {
					said.Users = append(said.Users, id)
				} else if how == "remove" && at >= 0 {
					said.Users = slices.Delete(said.Users, at, at+1)
				}
			}
		}
		one.access.Distribution = &said
		if err := w.keepFunctionAccess(ctx, me, one); err != nil {
			return nil, err
		}
		return w.reachObject(ctx, me, one)
	}
}

func (w *web) keepFunctionAccess(ctx context.Context, me caller, one aFunction) error {
	kept, err := json.Marshal(one.access)
	if err != nil {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetFunctionAccess(one.id(), one.app.ID, one.callback, one.function.Title, string(kept))
	})
}

// functionObject is a function as admin.functions.list answers it.
func adminFunctionObject(one aFunction) map[string]any {
	parameters := func(list appdoc.Parameters) []map[string]any {
		objects := []map[string]any{}
		for _, p := range list {
			objects = append(objects, map[string]any{"name": p.Name, "type": p.Type, "title": p.Title, "description": p.Description, "is_required": p.Required})
		}
		return objects
	}
	return map[string]any{"id": one.id(), "callback_id": one.callback, "title": one.function.Title, "description": one.function.Description, "type": "app",
		"app_id": one.app.ID, "input_parameters": parameters(one.function.Inputs), "output_parameters": parameters(one.function.Outputs),
		"date_created": one.app.CreatedAt, "date_updated": one.app.UpdatedAt, "date_deleted": 0}
}

func (w *web) adminFunctions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	apps := listed(call, "app_ids")
	if len(apps) > 50 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	every := flag(call, "include_non_distributed_functions")
	all := []map[string]any{}
	for _, id := range apps {
		app, err := me.data.AppByID(ctx, id)
		if err != nil || app.Deleted || app.Org != me.workspace.Org {
			continue
		}
		if sees, err := administers(ctx, me, app.ID); err != nil {
			return nil, err
		} else if !sees {
			continue
		}
		list, err := functionsOf(ctx, me.data, app)
		if err != nil {
			return nil, err
		}
		for _, one := range list {
			// Not yet given to anyone beyond those who look after the app.
			if !every && one.distribution().Type == "app_collaborators" {
				continue
			}
			all = append(all, adminFunctionObject(one))
		}
	}
	most := 100
	if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
		most = min(given, 1000)
	}
	from, _ := strconv.Atoi(arg(call, "cursor"))
	from = min(max(from, 0), len(all))
	page, next := all[from:min(from+most, len(all))], ""
	if from+most < len(all) {
		next = strconv.Itoa(from + most)
	}
	return slackapi.Result{"functions": page, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

func (w *web) adminFunctionAccess(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	asked := listed(call, "function_ids")
	if len(asked) > 1000 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	permissions, wrong := map[string]any{}, map[string]any{}
	for _, id := range asked {
		one, err := w.functionNamed(ctx, me, &slackapi.Call{Args: map[string]any{"function_id": id}}, "function_id", "", "")
		if err == nil {
			if sees, unread := administers(ctx, me, one.app.ID); unread != nil {
				return nil, unread
			} else if !sees {
				err = slackapi.Refuse("function_not_found")
			}
		}
		if err != nil {
			wrong[id] = "function_not_found"
			continue
		}
		said := one.distribution()
		allowed := whom{Type: "everyone"}
		if one.access.Admin != nil {
			allowed = *one.access.Admin
		}
		permissions[id] = map[string]any{"distribution": map[string]any{"type": said.Type, "user_ids": cmpList(said.Users)},
			"allowed_by_admin": map[string]any{"type": allowed.Type, "user_ids": cmpList(allowed.Users)},
			"allowed_entities": map[string]any{"type": said.Type, "user_ids": cmpList(said.Users), "team_ids": cmpList(said.Teams), "org_ids": cmpList(said.Orgs), "channel_ids": []string{}}}
	}
	return slackapi.Result{"permissions": permissions, "errors": wrong}, nil
}

// adminAccessGiven is the function an administrator's call names, and whom
// it says may use it.
func (w *web) adminAccessGiven(ctx context.Context, me caller, call *slackapi.Call) (aFunction, whom, error) {
	one, err := w.functionNamed(ctx, me, call, "function_id", "", "")
	if err != nil {
		return one, whom{}, err
	}
	kind := cmpOr(arg(call, "visibility"), "everyone")
	if !slices.Contains([]string{"everyone", "app_collaborators", "named_entities", "no_one"}, kind) {
		return one, whom{}, slackapi.Refuse("invalid_visibility")
	}
	allowed := whom{Type: kind}
	if kind == "named_entities" {
		if allowed.Users, err = w.namedPeople(ctx, me, call); err != nil {
			return one, allowed, err
		}
		if len(allowed.Users) == 0 || len(allowed.Users) > 200 {
			return one, allowed, slackapi.Refuse("invalid_arguments")
		}
	}
	return one, allowed, nil
}

func (w *web) adminFunctionAccessSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one, allowed, err := w.adminAccessGiven(ctx, me, call)
	if err == nil {
		// Said once for every workspace the app is in.
		err = maySayForAll(ctx, me, one.app)
	}
	if err != nil {
		return nil, err
	}
	one.access.Admin = &allowed
	if err := w.keepFunctionAccess(ctx, me, one); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}
