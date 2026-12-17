package media

import (
	"context"
	"net/http"

	"github.com/twitchtv/twirp"
)

// withWord carries a word for LiveKit in a call's header.
func withWord(ctx context.Context, token string) (context.Context, error) {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+token)
	return twirp.WithHTTPRequestHeaders(ctx, header)
}
