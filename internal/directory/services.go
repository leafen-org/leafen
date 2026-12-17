package directory

import "context"

// Service is what a service of the family tells the directory of itself.
type Service struct {
	// Name is the service's name among the server's services ("drive").
	Name string
	// Settings are the settings an administrator may set for it on a unit or
	// a group.
	Settings []Setting
	// Holds names what of the service's is still in a unit, in the words a
	// refusal to remove the unit says it by ("shared drives"), "" for
	// nothing. The directory asks it just before a unit goes.
	Holds func(ctx context.Context, unit string) (string, error)
}

// Serve adds a service of the family, as the service is made. Its settings'
// types are its own: one another service named is refused.
func (directory *Directory) Serve(service Service) {
	directory.serving.Lock()
	defer directory.serving.Unlock()
	for _, setting := range service.Settings {
		if _, taken := directory.settings[setting.Type]; taken {
			panic("directory: " + service.Name + " names the setting " + setting.Type + ", which another service did")
		}
		directory.settings[setting.Type] = setting
	}
	directory.services = append(directory.services, service)
	// What a unit goes by is worked out with the settings' defaults.
	directory.held.Store(nil)
}

func (directory *Directory) servicesNow() []Service {
	directory.serving.RLock()
	defer directory.serving.RUnlock()
	return directory.services[:len(directory.services):len(directory.services)]
}

// The words of a service's status.
const (
	statusField = "serviceState"
	statusOn    = "ENABLED"
	statusOff   = "DISABLED"
)

// Status is the setting that turns a service on and off, of the type given:
// on until an administrator turns it off.
func Status(settingType string) Setting {
	return Setting{Type: settingType, Defaults: Values{statusField: statusOn}, Words: map[string][]string{statusField: {statusOn, statusOff}}, OnlyOn: true}
}

// On says whether the values of a service's status have it on.
func (values Values) On() bool { return values.Word(statusField) == statusOn }
