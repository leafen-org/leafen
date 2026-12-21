package messenger

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// An export's canvases brought in, when its files are: each one's words
// fetched from where Slack keeps them (canvases.json gives the address, its
// HTML read as Markdown, import_canvas_words.go), opened to the
// conversations it was shared in that came, and at the top of those whose
// lines say it was a tab there. Its ID stays where nothing here has it, so
// the lines that name it still do. Its comments don't come: Slack's export
// holds only the first line of each thread, what was commented on.

// mostCanvasPage is how large a canvas's HTML may come.
const mostCanvasPage = 8 << 20

// canvases brings in the export's canvases not brought before.
func (imports *importer) canvases(ctx context.Context, data *store.Store, one store.Import, export *slackexport.Export, carry *carrier) error {
	canvases, err := export.Canvases()
	if err != nil {
		return err
	}
	for _, canvas := range canvases {
		if err := ctx.Err(); err != nil {
			return err
		}
		var brought string
		if err := data.Write(ctx, func(writer *store.Writer) (err error) {
			brought, err = writer.Brought(one.SourceTeam, canvas.ID)
			return err
		}); err != nil {
			return err
		}
		if brought != "" {
			carry.canvasIDs[canvas.ID] = brought
			continue
		}
		// One whose words won't come, or can't be read, stays out, as a file
		// that won't come stays a name.
		page, err := imports.fetchPage(ctx, canvas.Download)
		if err != nil {
			continue
		}
		markdown, err := canvasMarkdown(bytes.NewReader(page), func(slack string) string { return carry.users[slack].ID })
		if err != nil {
			continue
		}
		blocks, err := canvasdoc.FromMarkdown(markdown, canvasdoc.Places{})
		if err != nil {
			continue
		}
		title, err := canvasdoc.Line(canvas.Title, canvasdoc.Places{})
		if err != nil {
			continue
		}
		state, err := canvasdoc.New(canvasdoc.Canvas{Title: title, Blocks: blocks})
		if err != nil {
			return err
		}
		owner := carry.users[canvas.User].PK
		if owner == 0 {
			owner = one.CreatedBy
		}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			file, err := writer.ImportedCanvas(canvas.ID, owner, one.Org, canvasdoc.TitleText(title), state, canvasdoc.Words(blocks), time.Unix(canvas.Created, 0), one.ID)
			if err != nil {
				return err
			}
			for _, share := range canvas.Shares {
				if made, ok := carry.channels[share.Channel]; ok {
					if err := writer.GrantFile(file.PK, store.FileGrant{Conversation: made.PK, Access: "write"}); err != nil {
						return err
					}
				}
			}
			carry.canvasIDs[canvas.ID] = file.ID
			return writer.Bring(one.SourceTeam, canvas.ID, "file", file.ID, one.ID)
		}); err != nil {
			return err
		}
	}
	return nil
}

// canvasTabs puts each canvas brought at the top of the conversations
// whose lines say it was a tab there.
func (imports *importer) canvasTabs(ctx context.Context, data *store.Store, one store.Import, carry *carrier) error {
	if len(carry.canvasIDs) == 0 {
		return nil
	}
	lines, err := data.CanvasLines(ctx, one.ID)
	if err != nil {
		return err
	}
	for _, id := range carry.canvasIDs {
		in := lines[id]
		if len(in) == 0 {
			continue
		}
		tabs, err := data.CanvasTabs(ctx, id)
		if err != nil {
			return err
		}
		for _, conversation := range in {
			if slices.ContainsFunc(tabs, func(tab store.CanvasTab) bool { return tab.Conversation == conversation }) {
				continue
			}
			tab, err := tabID()
			if err != nil {
				return err
			}
			if err := data.Write(ctx, func(writer *store.Writer) error {
				_, err := writer.AddTab(tab, conversation, "canvas", id, "", one.CreatedBy, imports.web.now())
				return err
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// fetchPage is a page Slack keeps (a canvas's HTML), by the address an
// export gives, as its files are fetched.
func (imports *importer) fetchPage(ctx context.Context, address string) ([]byte, error) {
	parsed, err := url.Parse(address)
	if err != nil || !slackHost(parsed) {
		return nil, errNotFetched
	}
	ctx, cancel := context.WithTimeout(ctx, oldFileWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	client := *imports.web.appClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 5 || !slackHost(next.URL) {
			return errNotFetched
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	// A page that isn't the canvas's download is Slack asking for a sign-in.
	if response.StatusCode != http.StatusOK || !strings.Contains(response.Header.Get("Content-Disposition"), "attachment") {
		return nil, errNotFetched
	}
	page, err := io.ReadAll(io.LimitReader(response.Body, mostCanvasPage+1))
	if err != nil || len(page) > mostCanvasPage {
		return nil, errNotFetched
	}
	return page, nil
}
