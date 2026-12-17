package directory

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory/store"
)

// CustomDirectory is a part of the organization a unit's people find
// instead of everyone (the setting directory.visibility): the people of some
// of the company's groups, and those groups.
type CustomDirectory struct {
	ID, Name string
	// Groups are the IDs of its groups.
	Groups []string
}

// mostCustomDirectories is how many an organization keeps, as Google's.
const mostCustomDirectories = 100

// The refusals of a change to the custom directories.
var (
	ErrNoCustomDirectory   = errors.New("directory: no such custom directory")
	ErrCustomDirectoryName = errors.New("directory: a custom directory needs a name no other has")
	ErrCustomDirectories   = errors.New("directory: an organization keeps up to 100 custom directories")
)

func (current *held) customDirectory(id string) (CustomDirectory, bool) {
	at := slices.IndexFunc(current.custom, func(custom CustomDirectory) bool { return custom.ID == id })
	if at < 0 {
		return CustomDirectory{}, false
	}
	return current.custom[at], true
}

// CustomDirectories are the organization's custom directories, by name.
func (directory *Directory) CustomDirectories(ctx context.Context) ([]CustomDirectory, error) {
	current, err := directory.now(ctx)
	if err != nil {
		return nil, err
	}
	return current.custom, nil
}

// PutCustomDirectory makes a custom directory, with no ID, or writes the
// name and groups of the one its ID names, and answers it.
func (directory *Directory) PutCustomDirectory(ctx context.Context, wanted CustomDirectory) (CustomDirectory, error) {
	wanted.Name = strings.TrimSpace(wanted.Name)
	err := directory.change(ctx, func(current *held) error {
		act := "CHANGE_CUSTOM_DIRECTORY"
		if wanted.ID == "" {
			act = "CREATE_CUSTOM_DIRECTORY"
			if len(current.custom) >= mostCustomDirectories {
				return ErrCustomDirectories
			}
			wanted.ID = newID()
		} else if _, found := current.customDirectory(wanted.ID); !found {
			return ErrNoCustomDirectory
		}
		if wanted.Name == "" || slices.ContainsFunc(current.custom, func(custom CustomDirectory) bool {
			return custom.ID != wanted.ID && strings.EqualFold(custom.Name, wanted.Name)
		}) {
			return ErrCustomDirectoryName
		}
		ctx := telling(ctx, Did(domainSettings, act, "CUSTOM_DIRECTORY_NAME", wanted.Name))
		return directory.write(ctx, func(data *store.Store) error {
			return data.PutCustomDirectory(ctx, current.organization.ID, store.CustomDirectory{ID: wanted.ID, Name: wanted.Name, Created: stamp(), Groups: wanted.Groups})
		})
	})
	return wanted, err
}

// RemoveCustomDirectory removes a custom directory no unit's visibility
// names any more.
func (directory *Directory) RemoveCustomDirectory(ctx context.Context, id string) error {
	return directory.change(ctx, func(current *held) error {
		custom, found := current.customDirectory(id)
		if !found {
			return ErrNoCustomDirectory
		}
		for _, setting := range current.setList {
			if setting.Type == visibility && setting.Value.Word("visibility") == visibleCustom && setting.Value.Word("customDirectory") == id {
				return Held{Kind: heldCustom, What: []string{"org units that find people by it"}}
			}
		}
		ctx := telling(ctx, Did(domainSettings, "DELETE_CUSTOM_DIRECTORY", "CUSTOM_DIRECTORY_NAME", custom.Name))
		return directory.write(ctx, func(data *store.Store) error { return data.RemoveCustomDirectory(ctx, id) })
	})
}
