package messenger

import "leafen.org/leafen/internal/messenger/slackapi"

// What an app's makers and a server-run app's code call: configuration
// tokens, the datastores a server-run app keeps, who may use an app's
// functions, and what its functions did.
func (w *web) registerAppHosting(api *slackapi.API) {
	w.registerConfigTokens(api)
	w.registerDatastores(api)
	w.registerFunctionAccess(api)
	w.registerAppActivities(api)
}
