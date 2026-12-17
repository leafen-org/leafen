package messenger

import (
	"context"
)

// Line is the messenger's line among the server's services on the server's
// page: where "Open" goes, its mark, how many people use it and the bytes it
// keeps. The server's entry hands it on as the page's own (app.ServiceLine),
// and the server names it as it names the service (app.Service's Names).
type Line struct {
	ID, Name, Path, Icon string
	People, StorageBytes int64
}

// Lines are the messenger's lines for an administrator (userID): one, while
// its file is open; none while it is under maintenance or the server hasn't
// opened it.
func (service *Service) Lines(ctx context.Context, userID string) []Line {
	data := service.Data()
	if data == nil {
		return nil
	}
	people, bytes, err := data.Usage(ctx)
	if err != nil {
		return nil
	}
	return []Line{{ID: Name, Path: Prefix, Icon: "/service-icons/messenger-64.png", People: people, StorageBytes: bytes}}
}
