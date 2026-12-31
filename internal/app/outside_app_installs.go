//go:build !leafen_noapps

package app

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An installed app goes on by itself, and one whose own work reaches outside
// is a way out from then on. So an agent that read what came from outside has
// its person asked before it installs one, or a version of one, agrees for its
// person to what one may do, has one that was stopped or removed run again,
// gives one to more people, or gives one a value it sends there as its own,
// with every place it reaches told.

var (
	outsideSaysInstall = mcpWords{"밖의 이 주소들과 주고받는 앱을 설치합니다: ‘%s’ — %s", "Installs an app that sends to and reads from these addresses outside: “%s” — %s"}
	outsideSaysConsent = mcpWords{"밖의 이 주소들과 주고받는 앱이 내 이름으로 일하도록 동의합니다: ‘%s’ — %s",
		"Agrees that an app that sends to and reads from these addresses outside acts for you: “%s” — %s"}
	outsideSaysAppRuns = mcpWords{"밖의 이 주소들과 주고받는 앱이 다시 돌게 합니다: ‘%s’ — %s", "Has an app that sends to and reads from these addresses outside run again: “%s” — %s"}
	outsideSaysAppHas  = mcpWords{"앱이 밖의 이 주소들로 보내는 값을 넣습니다: ‘%s’ — %s", "Gives an app a value that it sends to these addresses outside: “%s” — %s"}
	outsideSaysAppOpen = mcpWords{"밖의 이 주소들과 주고받는 앱을 이 서버의 사람들이 쓰게 합니다: ‘%s’ — %s", "Has people of this server use an app that sends to and reads from these addresses outside: “%s” — %s"}
)

// reaches are the places outside an app's own work reaches, each as its
// permissions name it.
func (manifest appManifest) reaches() []string {
	places := []string{}
	for _, direct := range manifest.Network.Direct {
		places = append(places, direct.URL)
	}
	for _, relay := range manifest.Network.Relay {
		places = append(places, relay.URL)
	}
	for _, socket := range manifest.Network.Sockets {
		places = append(places, socket.Host+":"+strconv.Itoa(socket.Port))
	}
	for _, provider := range manifest.Network.OAuth {
		places = append(places, provider.AuthorizeURL, provider.TokenURL)
	}
	slices.Sort(places)
	return slices.Compact(places)
}

// appGoesTo is such an app installed, turned on or given to people, as says
// tells: every place it reaches, for one question. none where it reaches none,
// or where the agent read nothing from outside.
func appGoesTo(app core.App, packageHash string, says mcpWords) ([]outsideGoing, error) {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return nil, err
	}
	_, manifest, err := loadAppPackage(app, packageHash)
	if err != nil {
		return nil, err
	}
	places := manifest.reaches()
	if len(places) == 0 {
		return nil, nil
	}
	told := strings.Join(places, ", ")
	if len(places) > placesAskedMost || len(told) > placesSaidMost {
		return nil, errTooManyPlaces
	}
	name := saidWhole(appAgentName(manifest.Name, manifest.ID))
	return []outsideGoing{{Kind: outsideWeb, Tool: "app-install:" + packageHash, Places: places,
		Says: mcpWords{fmt.Sprintf(says[0], name, told), fmt.Sprintf(says[1], name, told)}}}, nil
}

// heldBeforeInstalling stops the call till its person says yes to that. true
// once answered.
func heldBeforeInstalling(event *core.RequestEvent, packageHash string, says mcpWords) (bool, error) {
	goings, err := appGoesTo(event.App, packageHash, says)
	if errors.Is(err, errTooManyPlaces) {
		return true, refusePlacesNamed(event, err)
	} else if err != nil {
		return false, err
	}
	return heldBeforeOutside(event, goings...)
}

// sayAppGoesTo has the question asked anyway of an installed app say it. true
// where there is more of it than can be said, answered.
func sayAppGoesTo(event *core.RequestEvent, packageHash string, says mcpWords) (bool, error) {
	goings, err := appGoesTo(event.App, packageHash, says)
	if errors.Is(err, errTooManyPlaces) {
		return true, refusePlacesNamed(event, err)
	}
	sayGoesTo(event, goings...)
	return false, err
}
