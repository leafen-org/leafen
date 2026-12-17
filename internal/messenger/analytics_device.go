package messenger

import (
	"net/http"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// fromDevice carries the kind of device a request came from — a phone's on
// Android or iOS, else a computer's — to the day's use it writes, as
// Slack's analytics count active days by desktop, Android and iOS.
func fromDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		next.ServeHTTP(response, request.WithContext(store.WithClient(request.Context(), deviceOf(request.UserAgent()))))
	})
}

func deviceOf(agent string) int {
	switch {
	case strings.Contains(agent, "Android"):
		return store.ClientAndroid
	case strings.Contains(agent, "iPhone") || strings.Contains(agent, "iPad") || strings.Contains(agent, "iOS"):
		return store.ClientIOS
	}
	return store.ClientDesktop
}
