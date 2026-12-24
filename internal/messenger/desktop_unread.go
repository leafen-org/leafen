package messenger

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// unreadOf is how many items of a person's Activity wait unread, as the
// Activity tab's badge counts them, by the kinds they chose to see there:
// the desktop apps add it to the count on their icon. A person the messenger
// doesn't know has none.
func (service *Service) unreadOf(ctx context.Context, account string) (int, error) {
	data := service.Data()
	if data == nil {
		return 0, nil
	}
	var user int64
	err := data.DB().QueryRowContext(ctx, `SELECT pk FROM users WHERE account_id = ?`, account).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return data.UnreadActivity(ctx, user, time.Now())
}
