package app

import (
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/outbound"
)

// Why something wasn't brought in, as its person hears it: in words of the
// questions' catalog (internal/meant), with a code a screen may tell it by. A
// failure of no kind here says only that it wasn't, and the log has the rest.

var (
	errBringInFailed   = errors.New("it wasn't imported")
	errBringInNotFound = errors.New("no such import of theirs")
	errBringInNotTaken = errors.New("the page isn't one its owner lets others take")
	errBringInFileLost = errors.New("the file isn't here any more")
	// errBringInFileChanged is a file that isn't the one its person was shown.
	errBringInFileChanged = errors.New("the link gives another file now than the one that was shown")
	errBringInWaited      = errors.New("what this part needs didn't come")
	// errBringInListedChanged is a file at the address the reviewed list has that isn't the one it signed.
	errBringInListedChanged = errors.New("the file isn't the one Leafen reviewed")
)

// bringInNowhere is what went wrong at a Leafen, by where it was looked for.
type bringInNowhere struct {
	origin string
	error
}

func (nowhere bringInNowhere) Unwrap() error { return nowhere.error }

// bringInUnknown is a part of a kind, or of a version of one, this server doesn't have.
type bringInUnknown struct{ needs string }

func (bringInUnknown) Error() string { return "the part is of a kind this server doesn't have" }

// bringInRoomShort is a disk without the room for a file, in bytes.
type bringInRoomShort struct{ needs, left int64 }

func (bringInRoomShort) Error() string { return "the data folder's disk has no room for it" }

// bringInFailure is what a failure says to the person.
func bringInFailure(cause error) keptBringInSaid {
	var refusal *bringin.Refusal
	var said *outbound.LeafenSaid
	var nowhere bringInNowhere
	var unknown bringInUnknown
	var room bringInRoomShort
	switch {
	case errors.As(cause, &refusal):
		return keptBringInSaid{refusal.Code, refusal.Why}
	case errors.Is(cause, errBringInNotTaken):
		return keptBringInSaid{errorCodeBringInNotAllowed, meant.ImportNotAllowed}
	case errors.As(cause, &said):
		switch {
		case said.Moved != "":
			return keptBringInSaid{errorCodeBringInMoved, meant.ImportMoved(meant.Name(said.Moved))}
		case said.Code == errorCodeTakeLinkPacking:
			return keptBringInSaid{errorCodeBringInBusy, meant.ImportStillMade}
		case said.Status == http.StatusTooManyRequests:
			return keptBringInSaid{errorCodeBringInBusy, meant.ImportBusy}
		case said.Status >= 500:
			return keptBringInSaid{errorCodeBringInFailed, meant.ImportOtherFailed}
		}
		return keptBringInSaid{errorCodeBringInGone, meant.ImportGone}
	case errors.Is(cause, outbound.ErrNoLeafen) && errors.As(cause, &nowhere) && onTailnet(nowhere.origin):
		return keptBringInSaid{errorCodeBringInNoLeafen, meant.ImportNoLeafenTailnet}
	case errors.Is(cause, outbound.ErrNoLeafen):
		return keptBringInSaid{errorCodeBringInNoLeafen, meant.ImportNoLeafen}
	case errors.Is(cause, outbound.ErrOwnComputer):
		return keptBringInSaid{errorCodeBringInOwnComputer, meant.ImportOwnComputer}
	case errors.Is(cause, errOutwardConnectionsOff):
		return keptBringInSaid{errorCodeBringInNoOutside, meant.ImportNoOutside}
	case errors.Is(cause, outbound.ErrBrokeOff):
		return keptBringInSaid{errorCodeBringInBrokeOff, meant.ImportBrokeOff}
	case errors.Is(cause, outbound.ErrNotFile):
		return keptBringInSaid{errorCodeBringInNoFile, meant.ImportIsPage}
	case errors.Is(cause, outbound.ErrNoFile):
		return keptBringInSaid{errorCodeBringInNoFile, meant.ImportNoFile}
	case errors.Is(cause, errBringInFileLarger):
		return keptBringInSaid{errorCodeBringInTooLarge, meant.ImportLarger}
	case errors.As(cause, &room):
		return keptBringInSaid{errorCodeBringInNoRoom, meant.ImportNoRoom(meant.Name(bringInBytes(room.left)), meant.Name(bringInBytes(room.needs)))}
	case errors.Is(cause, errBringInNoRoom):
		return keptBringInSaid{errorCodeBringInNoRoom, meant.ImportNoRoomLeft}
	case errors.Is(cause, errBringInFileDamaged), errors.Is(cause, outbound.ErrLeafenLong):
		return keptBringInSaid{bringin.CodeDamaged, meant.ShareDamaged}
	case errors.As(cause, &unknown):
		if version := leafenNeeded(unknown.needs); version != "" {
			return keptBringInSaid{errorCodeBringInUnknown, meant.ImportKindNewer(meant.Name(version))}
		}
		return keptBringInSaid{errorCodeBringInUnknown, meant.ImportKindUnknown}
	case errors.Is(cause, errBringInListedChanged):
		return keptBringInSaid{errorCodeBringInGone, meant.SharedGone}
	case errors.Is(cause, errBringInWaited):
		return keptBringInSaid{errorCodeBringInWaited, meant.ImportWaited}
	case errors.Is(cause, errBringInFileLost), errors.Is(cause, errBringInFileChanged):
		return keptBringInSaid{errorCodeBringInFileLost, meant.ImportFileLost}
	}
	return keptBringInSaid{errorCodeBringInFailed, meant.ImportFailed}
}

// onTailnet says whether an address is a tailnet's, by its name or its number.
func onTailnet(origin string) bool {
	at, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.HasSuffix(at.Hostname(), ".ts.net") {
		return true
	}
	address, err := netip.ParseAddr(at.Hostname())
	return err == nil && (netip.MustParsePrefix("100.64.0.0/10").Contains(address) || netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(address))
}

// bringInBytes is a size as people read it: 2.2GB.
func bringInBytes(bytes int64) string {
	size, unit := float64(max(bytes, 0)), 0
	units := []string{"B", "KB", "MB", "GB", "TB"}
	for ; size >= 1000 && unit < len(units)-1; unit++ {
		size /= 1000
	}
	digits := 1
	if unit == 0 || size >= 100 {
		digits = 0
	}
	return strings.TrimSuffix(strconv.FormatFloat(size, 'f', digits, 64), ".0") + units[unit]
}
