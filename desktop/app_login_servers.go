//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"encoding/json"
	"log"
	"os"
	"slices"
	"strconv"
	"sync"
)

// The servers their person said may have what an app's login comes back with,
// and a login was connected at by it (app_logins.go), each for the account they
// are logged in to there as: kept beside the app's data, by the server's address alone, scheme, host and port.

const appLoginServersFile = "app-login-servers.json"

type appLoginServer struct {
	Server string `json:"server"`
	User   string `json:"user"`
}

type rememberedServers struct{ mu sync.Mutex }

var appLoginServers rememberedServers

func (*rememberedServers) read() []appLoginServer {
	kept := []appLoginServer{}
	path, err := besideData(appLoginServersFile)
	if err != nil {
		return kept
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &kept) != nil {
		// Unread, each is asked about again.
		return nil
	}
	return kept
}

// remembers says whether a server was said yes to; one whose account isn't known never was.
func (servers *rememberedServers) remembers(origin, user string) bool {
	servers.mu.Lock()
	defer servers.mu.Unlock()
	return user != "" && slices.Contains(servers.read(), appLoginServer{Server: origin, User: user})
}

func (servers *rememberedServers) remember(origin, user string) {
	servers.mu.Lock()
	defer servers.mu.Unlock()
	kept := servers.read()
	if one := (appLoginServer{Server: origin, User: user}); user != "" && !slices.Contains(kept, one) {
		kept = append(kept, one)
	} else {
		return
	}
	path, err := besideData(appLoginServersFile)
	raw, wrong := json.Marshal(kept)
	if err != nil || wrong != nil {
		return
	}
	if err = os.WriteFile(path+".tmp", raw, 0o600); err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		log.Printf("app logins: the server said yes to isn't kept, and is asked about again: %v", err)
	}
}

func itoa(port int) string { return strconv.Itoa(port) }
