package drive

import "context"

// AccountChanged takes up an account's new name in the drive as soon as the
// server saves it (app.Service's AccountChanged): the name its files' people,
// activity and comments show others, which the drive otherwise took up at
// the person's next call. A new address waits for that call, which takes the
// shares waiting for it too.
func (service *Service) AccountChanged(ctx context.Context, userID string) {
	if !service.ready() {
		return
	}
	service.api.Renamed(ctx, userID)
}
