package app

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/commandline"
)

// cloudflared for the administrator's own tunnel: the one set or on the
// path, or else the pinned release fetched once, and running it
// (server_tunnel.go keeps it running).

// The cloudflared release fetched when none is installed: one version, each
// file pinned by its SHA-256 — GitHub's digest of the release file, which
// Cloudflare's release notes list too for the Linux and Windows files; for
// the macOS archives the notes list the program inside instead (each of the
// 2026.11.2 files was fetched and measured) — checked before anything of it
// is written or run. Raising it is a line of
// the release checklist: the new tag, and each file's digest from the
// release (gh api repos/cloudflare/cloudflared/releases/tags/<tag> --jq
// '.assets[] | .name+" "+.digest').
var (
	cloudflaredPinnedVersion = "2026.11.2"
	cloudflaredReleaseBase   = "https://github.com/cloudflare/cloudflared/releases/download"
	cloudflaredPinnedFiles   = map[string]string{
		"cloudflared-linux-amd64":       "56f13335143ec0e22772963290683a84a04114a35ec64cbc794a4d39ff9bb8cf",
		"cloudflared-linux-arm64":       "04a7b7f08bce85d56b26ffe1fdbfbb21a074495a363d16f0783c40e25b5c5281",
		"cloudflared-linux-arm":         "d219494581180764c6d2454409691bb06879d01b43cdeae12476070a7e4e4762",
		"cloudflared-linux-386":         "6bfb8ee3731194223d9a07f4a70f52c203525db5cccccbd55647a0d3c01641b1",
		"cloudflared-darwin-amd64.tgz":  "6153d9ec629174882a3adbff2f7dc5a24b4f3bdd7ccc38eaa84fba26eb890311",
		"cloudflared-darwin-arm64.tgz":  "f6d58eeec91ad1ec5fd1f7e4a587303772929b2625be5d24068033851c36ff55",
		"cloudflared-windows-amd64.exe": "555b46c85582461d189cac30d14ad05480d612613801be9f110b8ce08c5b2113",
		"cloudflared-windows-386.exe":   "272154d4b8a83a2a9bd55502ab27e721838c42772396751eb5a5fc4739c9f23a",
	}
)

// cloudflaredLocalName is the name the fetched program keeps in the data folder.
func cloudflaredLocalName() string {
	if runtime.GOOS == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
}

// cloudflaredPath finds cloudflared: the one LEAFEN_CLOUDFLARED names or the
// path holds, which the administrator put there and runs as it is; else the
// copy fetched before, while it is still the pinned version and unchanged;
// else the pinned release, fetched now.
func cloudflaredPath(ctx context.Context, app core.App) (string, error) {
	if explicit := strings.TrimSpace(os.Getenv("LEAFEN_CLOUDFLARED")); explicit != "" {
		return explicit, nil
	}
	if found, err := exec.LookPath("cloudflared"); err == nil {
		return found, nil
	}
	local := filepath.Join(app.DataDir(), "bin", cloudflaredLocalName())
	if cloudflaredFetchedIntact(local) {
		return local, nil
	}
	return local, downloadCloudflared(ctx, local)
}

// cloudflaredFetchedIntact says whether the copy fetched before is the
// pinned version and unchanged since, as its record beside it says: the
// version and the SHA-256 of the program written. A copy with no record — a
// release before the pin fetched the latest — or another version is fetched
// again.
func cloudflaredFetchedIntact(local string) bool {
	record, err := os.ReadFile(local + ".sha256")
	if err != nil {
		return false
	}
	version, sum, found := strings.Cut(strings.TrimSpace(string(record)), " ")
	if !found || version != cloudflaredPinnedVersion {
		return false
	}
	program, err := os.ReadFile(local)
	if err != nil {
		return false
	}
	current := sha256.Sum256(program)
	return hex.EncodeToString(current[:]) == sum
}

// downloadCloudflared fetches the pinned release's file for this computer,
// refuses it unless its SHA-256 is the one pinned, and only then writes the
// program at target with its record. The fetch goes by the default
// transport, through the outside connections switch (outward_connections.go).
func downloadCloudflared(ctx context.Context, target string) error {
	asset := cloudflaredAsset()
	want := cloudflaredPinnedFiles[asset]
	if asset == "" || want == "" {
		return fmt.Errorf("no cloudflared release for %s/%s; put cloudflared on the PATH", runtime.GOOS, runtime.GOARCH)
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, cloudflaredReleaseBase+"/"+cloudflaredPinnedVersion+"/"+asset, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("cloudflared %s couldn't be fetched (%d)", cloudflaredPinnedVersion, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, serverTunnelBinaryMaxBytes+1))
	if err != nil || len(body) > serverTunnelBinaryMaxBytes {
		return errors.New("the release file is too large")
	}
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("the file fetched isn't cloudflared %s: its SHA-256 isn't the one pinned for it", cloudflaredPinnedVersion)
	}
	if strings.HasSuffix(asset, ".tgz") {
		if body, err = cloudflaredFromArchive(body); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	temporary := target + ".part"
	if err := os.WriteFile(temporary, body, 0o755); err != nil {
		return err
	}
	if err := os.Rename(temporary, target); err != nil {
		return err
	}
	written := sha256.Sum256(body)
	return os.WriteFile(target+".sha256", []byte(cloudflaredPinnedVersion+" "+hex.EncodeToString(written[:])+"\n"), 0o644)
}

func cloudflaredFromArchive(archive []byte) ([]byte, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	reader := tar.NewReader(unzipped)
	for {
		header, err := reader.Next()
		if err != nil {
			return nil, errors.New("the release archive holds no cloudflared")
		}
		if filepath.Base(header.Name) == "cloudflared" && header.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(reader, serverTunnelBinaryMaxBytes))
		}
	}
}

// runOnce runs cloudflared until it exits, saying why it did. cloudflared
// and Tailscale reach their own services outside, so neither starts while
// the server's outside connections are off; the administrator's own address
// is served here and starts.
func (tunnel *serverTunnel) runOnce(ctx context.Context, settings serverTunnelSettings, token string) tunnelFailure {
	if settings.Mode != serverTunnelOwnAddress && outwardConnectionsOff() {
		return failedTunnel(tunnelFailureOutwardOff, errOutwardConnectionsOff.Error()+".")
	}
	if settings.Mode == serverTunnelTailscale {
		return tunnel.runTailscale(ctx)
	}
	if settings.Mode == serverTunnelOwnAddress {
		return tunnel.runOwnAddressTLS(ctx, settings)
	}
	binary, err := cloudflaredPath(ctx, tunnel.app)
	if err != nil {
		return failedTunnel(tunnelFailureProgram, "cloudflared couldn't be found or fetched: "+err.Error())
	}
	args := []string{"tunnel", "--no-autoupdate"}
	if settings.Mode == serverTunnelQuick {
		// A quick tunnel comes in at the door, where the address it hands
		// on is believed (server_tunnel_door.go).
		door, err := tunnelDoorOf(tunnel.app, tunnel.localURL)
		if err != nil {
			return failedTunnel(tunnelFailureDoor, "The tunnel's door couldn't be opened: "+err.Error())
		}
		args = append(args, "--url", door)
	} else {
		args = append(args, "run")
	}
	// The program ends with this run, one a defect ended too: the next starts its own.
	running, end := context.WithCancel(ctx)
	defer end()
	command := exec.CommandContext(running, binary, args...)
	// The token goes in the environment, never on the command line others see.
	command.Env = append(os.Environ(), "TUNNEL_TOKEN="+token)
	output, err := command.StderrPipe()
	if err != nil {
		return failedTunnel(tunnelFailureProgram, err.Error())
	}
	command.Stdout = command.Stderr
	commandline.NoConsoleWindow(command)
	if err := command.Start(); err != nil {
		return failedTunnel(tunnelFailureProgram, "cloudflared didn't start: "+err.Error())
	}
	last := ""
	// The address it answers at once a connection is up: a tunnel of the
	// administrator's own its address, a quick tunnel the one it names, open
	// at once (server_tunnel_cloudflared_connections.go).
	address := ""
	if settings.Mode == serverTunnelToken {
		address = settings.Address
	}
	connections := cloudflaredConnections{}
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 64<<10), 64<<10)
	for scanner.Scan() {
		line := scanner.Text()
		// The last line that says what went wrong (server_tunnel_cloudflared_reason.go).
		if reason := cloudflaredStopReason(line, token); reason != "" {
			last = reason
		}
		if settings.Mode == serverTunnelQuick && address == "" {
			if found := quickTunnelAddress.FindString(line); found != "" {
				address = found
				tunnel.set(serverTunnelStateOn, found, noTunnelFailure)
				serverBackgroundOf(tunnel.app).behind("quick tunnel address", func() { noteQuickTunnelAddress(tunnel.app, found) })
			}
		}
		switch {
		case !connections.read(line) || address == "":
		case connections.open():
			// A tunnel of one's own connected is its address answering only
			// once Cloudflare's route leads here: that is checked as an own
			// address is (server_address_tls.go).
			checks := settings.Mode == serverTunnelToken && !tunnel.on(address)
			tunnel.set(serverTunnelStateOn, address, noTunnelFailure)
			if checks {
				tunnel.checkAddressSoon(address)
			}
		default:
			// Every connection dropped; cloudflared gets one back by itself.
			reason := last
			if reason == "" {
				reason = "cloudflared lost its connections to Cloudflare."
			}
			tunnel.setDropped(offlineFailure(failedTunnel(tunnelFailureDropped, reason), lookTunnelNetwork()))
		}
	}
	err = command.Wait()
	if last == "" && err != nil {
		last = "cloudflared stopped: " + err.Error()
	}
	if last == "" {
		last = "cloudflared stopped."
	}
	return failedTunnel(tunnelFailureStopped, last)
}

// cloudflaredAsset is the official release file for this computer.
func cloudflaredAsset() string {
	return cloudflaredAssetFor(runtime.GOOS, runtime.GOARCH)
}

// cloudflaredAssetFor is the official release file that runs on a system and
// processor, "" where none does.
func cloudflaredAssetFor(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "linux/amd64", "linux/arm64", "linux/arm", "linux/386":
		return "cloudflared-linux-" + goarch
	case "darwin/amd64", "darwin/arm64":
		return "cloudflared-darwin-" + goarch + ".tgz"
	case "windows/amd64", "windows/386":
		return "cloudflared-windows-" + goarch + ".exe"
	case "windows/arm64":
		// Cloudflare makes no Windows build for Arm; Windows 11 on Arm runs
		// the x64 one as it runs any x64 program (2026-12-02: an office's
		// Arm PC couldn't open a quick tunnel, "no cloudflared release").
		return "cloudflared-windows-amd64.exe"
	}
	return ""
}

// on says whether the tunnel is open at address already.
func (tunnel *serverTunnel) on(address string) bool {
	tunnel.mu.Lock()
	defer tunnel.mu.Unlock()
	return tunnel.state == serverTunnelStateOn && tunnel.url == address
}
