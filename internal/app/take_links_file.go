package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// The writing of a take link's file (bringin.Write), of the parts each
// thing's service writes, held to what may not leave this server
// (take_links_private.go).

// madeTakeLink is a link's file as it was made: what it hashes to, what it
// says of itself, the link's roles by then and whose each is, and how its
// things stood just before it was begun.
type madeTakeLink struct {
	key, sha256 string
	about       bringin.About
	named       []bringin.Role
	roleOf      map[string]string
	standing    takeStanding
	began       time.Time
}

func takeLinkFolder(app core.App) string { return filepath.Join(app.DataDir(), takeLinkDirectory) }

// makeTakeLinkFile writes a link's file whole and answers what it is.
func makeTakeLinkFile(ctx context.Context, app core.App, link storedTakeLink, began time.Time) (madeTakeLink, error) {
	made := madeTakeLink{roleOf: map[string]string{}}
	things, err := link.things()
	if err != nil {
		return made, err
	}
	if made.named, err = link.roles(); err != nil {
		return made, err
	}
	if err := json.Unmarshal([]byte(link.RoleOfJSON), &made.roleOf); err != nil {
		return made, err
	}
	by, err := takeLinkIdentity(app, link.Owner)
	if err != nil {
		return made, err
	}
	private, err := takePrivate(app)
	if err != nil {
		return made, err
	}
	folder := takeLinkFolder(app)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return made, err
	}
	// On the data folder's own disk, for the file to be moved into place
	// whole, and in no backup.
	place := dataDiskWorkFolder(app.DataDir())
	if err := os.MkdirAll(place, 0o700); err != nil {
		return made, err
	}
	work, err := os.MkdirTemp(place, takeLinkWorkPrefix+link.ID+"-")
	if err != nil {
		return made, err
	}
	defer os.RemoveAll(work)

	public := link.Follows == takeLinkWithSite
	language, err := serverTextLanguage(app, link.Owner, nil)
	// dropped read: the name of someone met since the link was made; unread, it is in English
	if err != nil {
		language = accountLanguageEn
	}
	roles := &takeRolesGiven{linkID: link.ID, named: made.named, of: made.roleOf, given: map[string]bool{}, unnamed: mcpWords{"사람 %d", "Person %d"}.in(language)}
	roles.offered = func() map[string]string {
		called := map[string]string{}
		// Where they are in it names them; without it a number does.
		if _, offered, err := takeOffers(ctx, by, things, link.ShapeOnly, public); err == nil {
			for _, role := range offered {
				called[role.UserID] = role.Name
			}
		}
		return called
	}
	about := bringin.About{Leafen: ReleaseVersion(), Share: link.ShareID, Made: began.UTC().Truncate(time.Second), Title: link.Title, Words: link.Words, ShapeOnly: link.ShapeOnly}
	for index, thing := range things {
		part, err := packTakePart(ctx, app, work, private, packedThing{by: by, thing: thing, n: index + 1, shapeOnly: link.ShapeOnly, public: public, role: roles.role})
		if err != nil {
			return made, err
		}
		if about.NeedsLeafen == "" || NewerReleaseVersion(part.NeedsLeafen, about.NeedsLeafen) {
			about.NeedsLeafen = part.NeedsLeafen
		}
		about.Parts = append(about.Parts, part)
	}
	about.Roles, made.named = roles.used(), roles.named
	path := ""
	if path, made.sha256, made.about, err = joinTakeFile(ctx, app, work, about, private); err != nil {
		return made, err
	}
	made.key = link.ID + "-" + made.sha256 + bringin.Extension
	return made, os.Rename(path, filepath.Join(folder, made.key))
}

type packedThing struct {
	by                account.Identity
	thing             bringin.Thing
	n                 int
	shapeOnly, public bool
	role              func(userID string) string
}

// packTakePart has a thing's service write its part to a file of its own,
// held to what may not leave.
func packTakePart(ctx context.Context, app core.App, work string, private *bringin.Private, of packedThing) (bringin.Part, error) {
	service, known := bringInOf(of.thing.Kind)
	if !known || !service.On {
		return bringin.Part{}, refuse(errTakeLinkInvalid, "%.80q isn't a kind this server shares now", of.thing.Kind)
	}
	// Asked again: what may be shared, and whether it can go without its
	// content, is as it is now.
	offer, err := service.Offer(ctx, of.by, of.thing, of.shapeOnly, of.public)
	if err != nil {
		return bringin.Part{}, err
	}
	file, err := os.OpenFile(takePartPath(work, of.n), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return bringin.Part{}, err
	}
	defer file.Close()
	packed, err := service.Pack(ctx, bringin.Packing{By: of.by, Thing: of.thing, ShapeOnly: of.shapeOnly && offer.Shape, Public: of.public,
		Out: private.Watch(&takeWriter{ctx: ctx, app: app, to: file, hash: sha256.New()}, offer.Title), Role: of.role})
	if err == nil {
		err = file.Close()
	}
	return bringin.Part{N: of.n, Kind: service.Kind.ID, Version: packed.Version, NeedsLeafen: packed.NeedsLeafen, Title: packed.Title, Needs: packed.Needs,
		Holds: packed.Holds}, err
}

func takePartPath(work string, n int) string {
	return filepath.Join(work, strings.ReplaceAll(fmt.Sprintf(bringin.PartEntry, n), "/", "-"))
}

// takeWriter counts and hashes what goes to a file, stops with its context,
// and looks at the room the disk has left as it goes.
type takeWriter struct {
	ctx    context.Context
	app    core.App
	to     io.Writer
	hash   hash.Hash
	bytes  int64
	looked int64
}

func (writer *takeWriter) Write(data []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, err
	}
	if writer.bytes == 0 || writer.bytes-writer.looked >= takeLinkDiskStep {
		if err := requireDataDiskRoom(writer.app, takeLinkDiskStep); err != nil {
			return 0, err
		}
		writer.looked = writer.bytes
	}
	n, err := writer.to.Write(data)
	writer.hash.Write(data[:n])
	writer.bytes += int64(n)
	return n, err
}

// joinTakeFile writes the file of its parts, and answers where it is, what it
// hashes to and what it says of itself. Each part is read twice (bringin.Write),
// and its own file goes once it is in.
func joinTakeFile(ctx context.Context, app core.App, work string, about bringin.About, private *bringin.Private) (path, digest string, said bringin.About, err error) {
	path = filepath.Join(work, "file")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", "", said, err
	}
	defer file.Close()
	counted, read := &takeWriter{ctx: ctx, app: app, to: file, hash: sha256.New()}, map[int]int{}
	if said, err = bringin.Write(ctx, counted, about, private, func(n int) (io.ReadCloser, error) {
		part, err := os.Open(takePartPath(work, n))
		if read[n]++; err != nil || read[n] < 2 {
			return part, err
		}
		return takePartRead{part}, nil
	}); err != nil {
		return "", "", said, err
	}
	return path, hex.EncodeToString(counted.hash.Sum(nil)), said, errors.Join(file.Sync(), file.Close())
}

// takePartRead is a part's own file read for the last time, which goes as it is closed.
type takePartRead struct{ *os.File }

func (part takePartRead) Close() error { return errors.Join(part.File.Close(), os.Remove(part.Name())) }

// openTakeLinkFile opens the file a link gives, checked to be the one it was made as.
func openTakeLinkFile(app core.App, gift takeLinkGift) (*os.File, error) {
	if !takeLinkFilePattern.MatchString(gift.Key) || !strings.HasPrefix(gift.Key, gift.Link.ID+"-") {
		return nil, os.ErrNotExist
	}
	file, err := os.Open(filepath.Join(takeLinkFolder(app), gift.Key))
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() != gift.Bytes) {
		err = os.ErrNotExist
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func removeTakeLinkFile(app core.App, key string) error {
	if !takeLinkFilePattern.MatchString(key) {
		return nil
	}
	err := os.Remove(filepath.Join(takeLinkFolder(app), key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
