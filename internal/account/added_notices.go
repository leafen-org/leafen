package account

// AddedNotice tells people that they were put in a workspace of a service's
// with nothing to accept (Checks.TellAdded): someone who hasn't opened the
// service would not know of it otherwise.
type AddedNotice struct {
	// Service is the service, as it registers itself.
	Service string
	// Key names this happening: each person is told once for it.
	Key string
	// Actor is the account that put them there, "" for no one: a company
	// group's connection did.
	Actor string
	// Name is the workspace's name, and Target where pressing the notice
	// goes, a path of the server's.
	Name, Target string
}
