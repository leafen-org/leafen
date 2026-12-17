package app

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerCoverImageRoutes(event *core.ServeEvent) {
	provider := newUnsplashCoverProvider()
	event.Router.GET(apiRoot+coverImageSearchPath, func(request *core.RequestEvent) error {
		if _, ok := authenticatedUser(request); !ok {
			return apiError(request, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		text := strings.TrimSpace(request.Request.URL.Query().Get("query"))
		page := 1
		if raw := request.Request.URL.Query().Get("page"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed == math.MaxInt {
				return apiError(request, http.StatusBadRequest, errorCodeCoverImageInvalid, refusalMessage("Check the image search.",
					fmt.Sprintf("page is the number of a page of pictures, from 1, not %.80q", raw)))
			}
			page = parsed
		}
		if len([]rune(text)) > coverImageSearchQueryRunes {
			return apiError(request, http.StatusBadRequest, errorCodeCoverImageInvalid, refusalMessage("Check the image search.",
				fmt.Sprintf("query has at most %d characters", coverImageSearchQueryRunes)))
		}
		// The pictures' server answers in its own time; nothing is kept.
		giveTurnsBack(request.Request)
		output, err := provider.search(request.Request.Context(), text, page)
		if err != nil {
			return coverImageRouteError(request, err)
		}
		request.Response.Header().Set("Cache-Control", "no-store")
		return request.JSON(http.StatusOK, output)
	})
	event.Router.POST(apiRoot+coverImageSelectionPath, func(request *core.RequestEvent) error {
		if _, ok := authenticatedUser(request); !ok {
			return apiError(request, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		id := request.Request.PathValue("photoId")
		if !unsplashPhotoID.MatchString(id) {
			return apiError(request, http.StatusBadRequest, errorCodeCoverImageInvalid, refusalMessage("Check the photo.",
				"the photo ID in the path is one the image search gave"))
		}
		// The pictures' server answers in its own time; nothing is kept.
		giveTurnsBack(request.Request)
		output, err := provider.selectPhoto(request.Request.Context(), id)
		if err != nil {
			return coverImageRouteError(request, err)
		}
		request.Response.Header().Set("Cache-Control", "no-store")
		return request.JSON(http.StatusOK, output)
	})
}

// coverImageSearchOffMessage says why photo search answers nothing on a
// server without an Unsplash access key, how its operator turns it on, and
// what gives a page a cover meanwhile: an image's own address, or the
// bundled gallery's.
const coverImageSearchOffMessage = "Photo search is off on this server: its operator hasn't given it an Unsplash access key " +
	"(" + unsplashAccessKeyEnv + ", then a restart). Give the page a cover by an image's own address instead — " +
	"notion-update-page's cover, or the cover's external url in the Notion-compatible API — or pick one from the cover gallery."

func coverImageRouteError(event *core.RequestEvent, err error) error {
	status, code, message := http.StatusBadGateway, errorCodeCoverImageFailed, "Couldn't load the photos. Try again."
	if errors.Is(err, errCoverProviderUnavailable) {
		status, code, message = http.StatusServiceUnavailable, errorCodeCoverImageUnavailable, coverImageSearchOffMessage
	} else if errors.Is(err, errCoverProviderRateLimited) {
		status, code, message = http.StatusTooManyRequests, errorCodeCoverImageRateLimited, "Image search reached its rate limit. Try again later."
	}
	return apiError(event, status, code, message)
}
