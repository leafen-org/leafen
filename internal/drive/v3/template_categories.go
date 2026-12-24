package v3

import (
	"context"
	"net/http"
	"strings"
)

// The categories an organization begins with; a screen says them in its own
// language while they keep the names they came with.
var builtInCategories = map[string]string{
	"everyday": "Everyday documents", "plans": "Reports and plans", "agreements": "Agreements and forms",
	"notices": "Letters and notices", "money": "Budgets and accounts", "progress": "Checklists and progress",
	"schedules": "Schedules", "promotion": "Newsletters and promotion",
	// Those of a drive made before these.
	"contracts": "Contracts, onboarding and other forms", "basics": "Basics", "reports": "Reports and proposals",
	"brochures": "Brochures and newsletters", "finance": "Finance and accounting", "trackers": "Trackers",
	"calendars": "Calendars and schedules", "letters": "Letters",
}

func templateCategories(ctx context.Context, q querier) ([]templateCategoryWire, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name FROM template_categories ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []templateCategoryWire{}
	for rows.Next() {
		var one templateCategoryWire
		if err := rows.Scan(&one.ID, &one.Name); err != nil {
			return nil, err
		}
		if one.Name == "" {
			one.Name, one.BuiltIn = builtInCategories[one.ID], true
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

func categoryThere(ctx context.Context, q querier, id *string) error {
	if id == nil {
		return nil
	}
	var there bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM template_categories WHERE id = ?)`, *id).Scan(&there); err != nil {
		return err
	}
	if !there {
		return invalid("There is no template category " + *id + ".")
	}
	return nil
}

// createCategory, renameCategory and deleteCategory keep the gallery's
// categories, an administrator's to keep. A category taken away leaves its
// templates to another (moveTo), or with none.
func (api *API) createCategory(response http.ResponseWriter, request *http.Request, _ member) {
	name, ok := categoryName(response, request)
	if !ok {
		return
	}
	id := NewID()
	if _, err := api.store.DB().ExecContext(request.Context(), `INSERT INTO template_categories (id, name, position)
		SELECT ?, ?, COALESCE(MAX(position), 0) + 1 FROM template_categories`, id, name); err != nil {
		writeBackendError(response, err)
		return
	}
	api.tellLog(request.Context(), "CREATE_TEMPLATE_CATEGORY", "CATEGORY_NAME", name)
	writeFields(response, "*", templateCategoryWire{ID: id, Name: name})
}

func (api *API) renameCategory(response http.ResponseWriter, request *http.Request, _ member) {
	name, ok := categoryName(response, request)
	if !ok {
		return
	}
	id := request.PathValue("categoryId")
	was := api.categoryNamed(request.Context(), id)
	changed, err := api.store.DB().ExecContext(request.Context(), `UPDATE template_categories SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if n, _ := changed.RowsAffected(); n == 0 {
		writeError(response, http.StatusNotFound, "notFound", "Template category not found: "+id+".")
		return
	}
	api.tellLog(request.Context(), "CHANGE_TEMPLATE_CATEGORY", "CATEGORY_NAME", was, "NEW_VALUE", name)
	writeFields(response, "*", templateCategoryWire{ID: id, Name: name})
}

func (api *API) deleteCategory(response http.ResponseWriter, request *http.Request, _ member) {
	id := request.PathValue("categoryId")
	ctx := request.Context()
	var moveTo *string
	if given := request.URL.Query().Get("moveTo"); given != "" && given != id {
		moveTo = &given
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	if err := categoryThere(ctx, tx, moveTo); err != nil {
		writeFailure(response, err)
		return
	}
	was := api.categoryNamed(ctx, id)
	if _, err := tx.ExecContext(ctx, `UPDATE templates SET category_id = ? WHERE category_id = ?`, moveTo, id); err != nil {
		writeBackendError(response, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM template_categories WHERE id = ?`, id); err != nil {
		writeBackendError(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	if was != "" {
		api.tellLog(ctx, "DELETE_TEMPLATE_CATEGORY", "CATEGORY_NAME", was)
	}
	response.WriteHeader(http.StatusNoContent)
}

// categoryNamed is what the log calls a category: the name it was given, or
// the ID of one that has the name it came with; "" for none.
func (api *API) categoryNamed(ctx context.Context, id string) string {
	name := ""
	_ = api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(NULLIF(name, ''), id) FROM template_categories WHERE id = ?`, id).Scan(&name)
	return name
}

func categoryName(response http.ResponseWriter, request *http.Request) (string, bool) {
	var wanted templateCategoryNameWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return "", false
	}
	name := strings.TrimSpace(wanted.Name)
	if name == "" || len([]rune(name)) > 100 {
		writeInvalid(response, "A template category needs a name of up to 100 characters.")
		return "", false
	}
	return name, true
}
