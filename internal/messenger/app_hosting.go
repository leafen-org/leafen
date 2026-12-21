package messenger

import "leafen.org/leafen/internal/messenger/slackapi"

// What an app's makers and a server-run app's code call: configuration
// tokens, the datastores a server-run app keeps, who may use an app's
// functions, what its functions did, what starts the workflows it brings,
// and deploying a server-run app's code.
func (w *web) registerAppHosting(api *slackapi.API) {
	w.registerConfigTokens(api)
	w.registerDatastores(api)
	w.registerFunctionAccess(api)
	w.registerAppActivities(api)
	w.registerAppTriggers(api)
	w.registerAppAuth(api)
	w.registerHostedDeploys(api)
	w.registerHostedLogin(api)
	w.registerAppTooling(api)
}
