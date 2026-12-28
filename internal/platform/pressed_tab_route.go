package platform

import "net/http"

// pressedTab sends a tab an app's page outside opens in on to where its page's
// request may go (internal/pressedtabs): GET /a/<slug>/_/outside/<tab>.
func (service *Service) pressedTab(response http.ResponseWriter, request *http.Request) {
	service.tabs.Serve(response, request, request.PathValue("slug"), request.PathValue("tab"))
}
