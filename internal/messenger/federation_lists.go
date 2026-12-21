package messenger

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A list of a shared channel is written out by the server that keeps it. Its
// copy's people download it from their own server, at an address of its own,
// signed for whoever asked: as it is opened the host is asked anew, as them,
// so it gives the list as it is then, and nothing to one who may no longer
// read it.

const listDownloadMethod = "slackLists.download.get"

// hostListAddress is where someone here downloads a list another server
// keeps, which named it address there.
func (w *web) hostListAddress(ctx context.Context, me caller, call *slackapi.Call, address string) (string, error) {
	there, err := url.Parse(address)
	if err != nil || address == "" {
		return "", slackapi.Refuse("remote_unreachable")
	}
	format, err := exportFormat(call)
	if err != nil {
		return "", err
	}
	title := strings.TrimSuffix(path.Base(there.Path), "."+format)
	return w.listAddress(ctx, arg(call, "list_id"), title, me.user.ID, format, flag(call, "include_archived"), exportWith(call))
}

// serveHostList writes out a list its host keeps, for the one its address
// here was signed for.
func (w *web) serveHostList(response http.ResponseWriter, request *http.Request, server, list, name, format string) {
	ctx, query, data := request.Context(), request.URL.Query(), w.service.Data()
	known, err := data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		http.Error(response, "list_not_found", http.StatusNotFound)
		return
	}
	bytes, err := w.hostList(ctx, data, known, query.Get("as"), map[string]any{"list_id": list, "job_id": exportJob, "format": format, "include_archived": query.Get("archived") == "1",
		"include_threads": strings.Contains(query.Get("with"), "t"), "include_attachments": strings.Contains(query.Get("with"), "f")})
	if refusal := (*slackapi.Error)(nil); asRefusal(err, &refusal) && (refusal.Code == plainHere || refusal.Code == plainThere) {
		plainServed(response, refusal.Code)
		return
	} else if asRefusal(err, &refusal) {
		http.Error(response, "list_not_found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(response, "remote_unreachable", http.StatusBadGateway)
		return
	}
	defer bytes.Close()
	exportHead(response.Header(), name, format)
	_, _ = io.Copy(response, bytes)
}

// hostList asks a list's host for it, as someone here.
func (w *web) hostList(ctx context.Context, data *store.Store, host store.RemoteServer, who string, args map[string]any) (io.ReadCloser, error) {
	names, err := data.NamesOf(ctx, []string{who})
	if err != nil {
		return nil, err
	}
	answer, err := w.federate(ctx, data, host.Address, "api.call", map[string]any{"method": listDownloadMethod, "args": args, "user": map[string]any{"id": who, "name": names[who]}})
	if err != nil {
		return nil, err
	}
	// Only a path on the host's own address.
	place := mcpArg(answer, "download_url")
	if !strings.HasPrefix(place, "/") || strings.HasPrefix(place, "//") {
		return nil, slackapi.Refuse("list_not_found")
	}
	asked, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(host.Address, strings.TrimSuffix(Prefix, "/"))+place, nil)
	if err != nil {
		return nil, err
	}
	answered, err := w.clientFor(ctx, data, host.Address).Do(asked)
	if err != nil {
		return nil, err
	}
	if answered.StatusCode != http.StatusOK {
		answered.Body.Close()
		return nil, slackapi.Refuse("list_not_found")
	}
	return answered.Body, nil
}
