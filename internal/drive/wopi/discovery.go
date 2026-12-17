package wopi

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"leafen.org/leafen/internal/netproxy"
)

// Discovery is what a WOPI editor's server says it opens
// (/hosting/discovery): by a file's ending and what is done with it —
// "edit", "view" — the address of the page that does.
type Discovery struct {
	actions map[string]map[string]string
}

const (
	discoveryPath = "/hosting/discovery"
	discoveryWait = 15 * time.Second
	discoveryMost = 4 << 20
)

// discoveryClient asks an editor's server for its discovery: an address the
// server's administrator gave, on their own network as often as not.
var discoveryClient = &http.Client{Timeout: discoveryWait, Transport: &http.Transport{Proxy: netproxy.ForRequest, DisableKeepAlives: true}}

// EditorAddress reads the address an administrator gives an editor's server
// by: http or https, with no name or password in it, its discovery's path
// left out.
func EditorAddress(text string) (string, error) {
	address, err := url.Parse(strings.TrimSpace(text))
	if err != nil || address.Scheme != "http" && address.Scheme != "https" || address.Host == "" || address.User != nil {
		return "", errors.New("an editor's address is one such as https://office.example.com")
	}
	address.RawQuery, address.Fragment = "", ""
	return strings.TrimSuffix(strings.TrimSuffix(address.String(), "/"), discoveryPath), nil
}

// Discover asks an editor's server what it opens.
func Discover(ctx context.Context, address string) (*Discovery, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address+discoveryPath, nil)
	if err != nil {
		return nil, err
	}
	response, err := discoveryClient.Do(request)
	var asked *url.Error
	if errors.As(err, &asked) {
		// What went wrong, without the address it is told beside.
		err = asked.Err
	}
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("it answered %d", response.StatusCode)
	}
	return readDiscovery(io.LimitReader(response.Body, discoveryMost))
}

func readDiscovery(from io.Reader) (*Discovery, error) {
	var said struct {
		XMLName xml.Name `xml:"wopi-discovery"`
		Zones   []struct {
			Name string `xml:"name,attr"`
			Apps []struct {
				Actions []struct {
					Name    string `xml:"name,attr"`
					Ext     string `xml:"ext,attr"`
					Address string `xml:"urlsrc,attr"`
				} `xml:"action"`
			} `xml:"app"`
		} `xml:"net-zone"`
	}
	if err := xml.NewDecoder(from).Decode(&said); err != nil {
		return nil, errors.New("it isn't a WOPI editor's discovery")
	}
	found := &Discovery{actions: map[string]map[string]string{}}
	for _, zone := range said.Zones {
		for _, app := range zone.Apps {
			for _, action := range app.Actions {
				ending, name := strings.ToLower(action.Ext), strings.ToLower(action.Name)
				page, err := url.Parse(placeholder.ReplaceAllString(action.Address, ""))
				if ending == "" || err != nil || page.Scheme != "http" && page.Scheme != "https" {
					continue
				}
				if found.actions[ending] == nil {
					found.actions[ending] = map[string]string{}
				}
				// The zones say the same of each network, the first the one to take.
				if _, there := found.actions[ending][name]; !there {
					found.actions[ending][name] = action.Address
				}
			}
		}
	}
	if len(found.actions) == 0 {
		return nil, errors.New("it opens no files")
	}
	return found, nil
}

// Opens says whether the editor has a page for files of an ending.
func (found *Discovery) Opens(ending string) bool {
	of := found.actions[strings.ToLower(ending)]
	return of["edit"] != "" || of["view"] != ""
}

// placeholder is a part of an action's address its host fills in or leaves out: <ui=UI_LLCC&>.
var placeholder = regexp.MustCompile(`<([a-zA-Z_]+)=([A-Z_]+)(&?)>`)

// Page is the address the editor's page for a file is opened at: for
// changing it where write, else for reading it, in a language ("ko-KR").
// source is the file's address on this host, as the editor's server reaches it.
func (found *Discovery) Page(ending string, write bool, source, language string) (string, bool) {
	of := found.actions[strings.ToLower(ending)]
	address := of["edit"]
	if !write && of["view"] != "" || address == "" {
		address = of["view"]
	}
	if address == "" {
		return "", false
	}
	given := false
	address = placeholder.ReplaceAllStringFunc(address, func(part string) string {
		fields := placeholder.FindStringSubmatch(part)
		switch fields[2] {
		case "UI_LLCC", "DC_LLCC":
			return fields[1] + "=" + url.QueryEscape(language) + fields[3]
		case "WOPI_SOURCE":
			given = true
			return fields[1] + "=" + url.QueryEscape(source) + fields[3]
		}
		return ""
	})
	if given {
		return strings.TrimSuffix(address, "&"), true
	}
	switch {
	case !strings.Contains(address, "?"):
		address += "?"
	case !strings.HasSuffix(address, "?") && !strings.HasSuffix(address, "&"):
		address += "&"
	}
	return address + "WOPISrc=" + url.QueryEscape(source) + "&lang=" + url.QueryEscape(language), true
}
