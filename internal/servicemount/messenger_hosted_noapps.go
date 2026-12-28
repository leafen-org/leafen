//go:build leafen_noapps

package servicemount

import "leafen.org/leafen/leafen-messenger/messenger"

// useHosting gives the messenger no runner: a build without apps runs no code
// it is handed, so no app's functions run on the server.
func useHosting(*messenger.Service) {}
