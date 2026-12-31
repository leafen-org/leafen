package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"
)

const notionAPIBaseURLEnvironment = "LEAFEN_NOTION_API_BASE_URL"

type notionProviderClient struct {
	baseURL      string
	token        string
	client       *http.Client
	admission    *notionProviderAdmissionOwner
	connectionID string
	// A read someone waits for (awaited, the import scope) asks again once
	// the wait Notion asks for has passed rather than handing it back, as long
	// as it leaves time for an answer (waitsOut).
	waitOutRateLimit bool
}

type notionProviderFileObject struct {
	Type string `json:"type"`
	Name string `json:"name"`
	File struct {
		URL        string `json:"url"`
		ExpiryTime string `json:"expiry_time"`
	} `json:"file"`
	External struct {
		URL string `json:"url"`
	} `json:"external"`
	Caption []notionProviderRichText `json:"caption"`
}

type notionProviderObject struct {
	Object      string `json:"object"`
	ID          string `json:"id"`
	Type        string `json:"type"`
	HasChildren bool   `json:"has_children"`
	IsArchived  bool   `json:"is_archived"`
	IsLocked    bool   `json:"is_locked"`
	IsInline    *bool  `json:"is_inline,omitempty"`
	// "wiki" for a wiki (notion_import_wiki.go).
	DatabaseType string `json:"database_type,omitempty"`
	// What holds it; a data source names its database here.
	Parent      notionProviderParent `json:"parent"`
	CreatedTime string               `json:"created_time,omitempty"`
	// When Notion last changed it, for a migration run again.
	LastEditedTime string `json:"last_edited_time,omitempty"`
	// Who made it and who last changed it, which an imported row keeps.
	CreatedBy    *notionProviderUser               `json:"created_by,omitempty"`
	LastEditedBy *notionProviderUser               `json:"last_edited_by,omitempty"`
	Title        []notionProviderRichText          `json:"title"`
	Description  []notionProviderRichText          `json:"description"`
	Icon         json.RawMessage                   `json:"icon"`
	Cover        json.RawMessage                   `json:"cover"`
	Properties   map[string]notionProviderProperty `json:"properties"`
	Payload      json.RawMessage                   `json:"-"`
	// A bundle's block's size, which Notion's API doesn't tell (notion_bundle_frame_sizes.go).
	Size *notionBlockSize `json:"leafen_size,omitempty"`
	// And what else its workspace keeps of it (notion_bundle_block_settings.go);
	// told is the answer where a bundle tells anything Notion's form doesn't.
	Kept *notionBundleBlock `json:"leafen_block,omitempty"`
	told json.RawMessage
	// A block in a shape the import can't read, reported where it stood.
	Unreadable bool `json:"-"`
	Paragraph  struct {
		RichText []notionProviderRichText `json:"rich_text"`
	} `json:"paragraph"`
	Template struct {
		RichText []notionProviderRichText `json:"rich_text"`
	} `json:"template"`
	Table struct {
		TableWidth      int  `json:"table_width"`
		HasColumnHeader bool `json:"has_column_header"`
		HasRowHeader    bool `json:"has_row_header"`
		// Its merged cells, which its rows take (notion_import_table_merged_cells.go).
		MergedCells []notionProviderMergedCell `json:"merged_cells"`
	} `json:"table"`
	TableRow struct {
		Cells [][]notionProviderRichText `json:"cells"`
	} `json:"table_row"`
	ChildDatabase struct {
		Title string `json:"title"`
	} `json:"child_database"`
	ChildPage struct {
		Title string `json:"title"`
	} `json:"child_page"`
	File     notionProviderFileObject `json:"file"`
	PDF      notionProviderFileObject `json:"pdf"`
	Bookmark struct {
		URL     string                   `json:"url"`
		Caption []notionProviderRichText `json:"caption"`
	} `json:"bookmark"`
	LinkPreview struct {
		URL string `json:"url"`
	} `json:"link_preview"`
}

type notionProviderPage struct {
	Results    []notionProviderObject `json:"results"`
	HasMore    bool                   `json:"has_more"`
	NextCursor *string                `json:"next_cursor"`
}

func notionProviderContinuationCursor(current string, page notionProviderPage) (string, error) {
	if !page.HasMore {
		return "", nil
	}
	if page.NextCursor == nil || *page.NextCursor == "" || *page.NextCursor == current {
		return "", errors.New(errorCodeNotionImportProviderFailed)
	}
	return *page.NextCursor, nil
}

func notionProviderPageResults(page notionProviderPage) ([]notionProviderObject, error) {
	if len(page.Results) > notionImportProviderPageItems {
		return nil, errors.New(errorCodeNotionImportProviderFailed)
	}
	return page.Results, nil
}

func newNotionProviderClient(token string) notionProviderClient {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv(notionAPIBaseURLEnvironment)), "/")
	if baseURL == "" {
		baseURL = "https://api.notion.com"
	}
	return notionProviderClient{
		baseURL: baseURL,
		token:   token,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (r *durableJobRunner) notionProviderClient(connectionID, token string) notionProviderClient {
	client := notionSourceClient(r.app, connectionID, token)
	client.admission = r.notionProviderAdmission
	client.connectionID = connectionID
	return client
}

func (client notionProviderClient) validate(ctx context.Context) error {
	_, err := client.connectionName(ctx)
	return err
}

// connectionName asks Notion who the token is (GET /v1/users/me) and names
// the connection by what it answers (notionConnectionNamed).
func (client notionProviderClient) connectionName(ctx context.Context) (string, error) {
	var me struct {
		Name string `json:"name"`
		Bot  struct {
			WorkspaceName string `json:"workspace_name"`
		} `json:"bot"`
	}
	if err := client.request(ctx, http.MethodGet, "/v1/users/me", nil, &me); err != nil {
		return "", err
	}
	name := notionConnectionNamed(me.Name, me.Bot.WorkspaceName)
	if runes := []rune(name); len(runes) > 255 {
		name = string(runes[:255])
	}
	return name, nil
}

func (client notionProviderClient) page(ctx context.Context, id string) (notionProviderObject, error) {
	var page notionProviderObject
	err := client.request(ctx, http.MethodGet, "/v1/pages/"+url.PathEscape(id), nil, &page)
	return page, err
}

func (client notionProviderClient) block(ctx context.Context, id string) (notionProviderObject, error) {
	var block notionProviderObject
	err := client.request(ctx, http.MethodGet, "/v1/blocks/"+url.PathEscape(id), nil, &block)
	return block, err
}

func (client notionProviderClient) children(ctx context.Context, id string, cursor string) (notionProviderPage, error) {
	query := url.Values{"page_size": []string{fmt.Sprint(notionImportProviderPageItems)}}
	if cursor != "" {
		query.Set("start_cursor", cursor)
	}
	var page notionProviderPage
	err := client.request(ctx, http.MethodGet, "/v1/blocks/"+url.PathEscape(id)+"/children?"+query.Encode(), nil, &page)
	return page, err
}

func (client notionProviderClient) database(ctx context.Context, id string) (notionProviderObject, error) {
	var database notionProviderObject
	err := client.request(ctx, http.MethodGet, "/v1/databases/"+url.PathEscape(id), nil, &database)
	return database, err
}

func (client notionProviderClient) databaseRows(ctx context.Context, id string, cursor string) (notionProviderPage, error) {
	payload := map[string]any{"page_size": notionImportProviderPageItems}
	if cursor != "" {
		payload["start_cursor"] = cursor
	}
	var page notionProviderPage
	err := client.request(ctx, http.MethodPost, "/v1/databases/"+url.PathEscape(id)+"/query", payload, &page)
	return page, err
}

// answersNow says whether what the client reads answers at all just now,
// whatever it says: that this server's own line out isn't down. It is called
// anew, its name asked for too, not over a connection kept from before.
func (client notionProviderClient) answersNow(ctx context.Context) bool {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	ctx, cancel := context.WithTimeout(ctx, notionFileConnectTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, client.baseURL+"/", nil)
	if err != nil {
		return false
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		return false
	}
	_ = response.Body.Close()
	return true
}

func (client notionProviderClient) request(ctx context.Context, method string, path string, payload any, target any) error {
	return client.requestVersion(ctx, "2022-06-28", method, path, payload, target)
}

// A failure that may pass is tried again after these waits, each try going
// through the connection's pace again. Notion asking to wait and saying how
// long goes back to the caller, which waits without holding a worker — or, in
// a read someone waits for, is waited out here (waitsOut).
var notionProviderRetryWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

func (client notionProviderClient) requestVersion(
	ctx context.Context, version, method, path string, payload any, target any,
) error {
	var encoded []byte
	if payload != nil {
		var err error
		if encoded, err = json.Marshal(payload); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		err := client.requestOnce(ctx, version, method, path, encoded, target)
		var limited *notionProviderRateLimitError
		if errors.As(err, &limited) && client.waitsOut(ctx, limited.retryAt) {
			reflect.ValueOf(target).Elem().SetZero()
			attempt--
			continue
		}
		if err == nil || attempt == len(notionProviderRetryWaits) || errors.As(err, &limited) || !notionProviderMayPass(err) {
			return err
		}
		timer := time.NewTimer(notionProviderRetryWaits[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
		reflect.ValueOf(target).Elem().SetZero()
	}
}

func (client notionProviderClient) requestOnce(
	ctx context.Context, version, method, path string, encoded []byte, target any,
) error {
	var body io.Reader
	if encoded != nil {
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, client.baseURL+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("Notion-Version", version)
	if encoded != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	var admissionLane *notionProviderAdmissionLane
	var releaseAdmission func()
	if client.paced() {
		admissionLane, releaseAdmission, err = client.admission.acquire(ctx, client.connectionID, func(until time.Time) bool {
			return client.outlasted(ctx, until)
		})
		if err != nil {
			return err
		}
		defer releaseAdmission()
	}
	response, err := client.client.Do(request)
	if err != nil {
		return notionProviderTimedOut(ctx, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		answer, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if retryAt, ok := notionProviderAskedToWaitUntil(client.now(), response.StatusCode, response.Header, answer); ok {
			if admissionLane != nil {
				client.admission.noteRetryAfter(admissionLane, retryAt)
				client.admission.noteBudgetLimit(client.connectionID, response.StatusCode, answer)
			}
			return &notionProviderRateLimitError{retryAt: retryAt}
		}
		return &notionProviderStatusError{
			status: response.StatusCode, blocked: notionProviderAnswerBlocked(response.StatusCode, answer),
			missing: notionProviderAnswerMissing(response.StatusCode, answer),
		}
	}
	decoder := json.NewDecoder(composedReader(io.LimitReader(response.Body, 16<<20))) // stored composed (composed_text.go)
	if err := decoder.Decode(target); err != nil {
		return notionProviderTimedOut(ctx, err)
	}
	return ctx.Err()
}

// notionObjectTitle is a page's title or a database's or data source's name
// as Notion keeps it: its spaces, tabs and line breaks where they are, its
// ends too (seen 2026-11-13 through Notion's API and app). A name of spaces
// alone leaves a database or data source unnamed, as Notion's does; a page's
// title stays as written.
func notionObjectTitle(object notionProviderObject) string {
	title := ""
	if len(object.Title) > 0 {
		title = notionProviderPlainTitle(object.Title)
	} else {
		for _, property := range object.Properties {
			parts, err := notionProviderRichTextParts(property.Title)
			if err == nil && len(parts) > 0 {
				title = notionProviderPlainTitle(parts)
				break
			}
		}
	}
	if object.Object != "page" && strings.TrimSpace(title) == "" {
		return ""
	}
	return title
}

// notionProviderPlainTitle is a title's whole text: a bold word or a mention
// in it makes it several parts.
func notionProviderPlainTitle(parts []notionProviderRichText) string {
	title := strings.Builder{}
	for _, part := range parts {
		title.WriteString(part.PlainText)
	}
	return title.String()
}

func notionProviderRichTextParts(raw json.RawMessage) ([]notionProviderRichText, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, nil
	}
	var parts []notionProviderRichText
	err := json.Unmarshal(raw, &parts)
	return parts, err
}

func notionParagraphText(object notionProviderObject) string {
	parts := make([]string, 0, len(object.Paragraph.RichText))
	for _, part := range object.Paragraph.RichText {
		parts = append(parts, part.PlainText)
	}
	return strings.Join(parts, "")
}
