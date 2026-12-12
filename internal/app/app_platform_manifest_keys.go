//go:build !leafen_noapps

package app

func appManifestEventByKey(manifest appManifest, key string) (appManifestEvent, bool) {
	for _, event := range manifest.Events {
		if event.Key == key {
			return event, true
		}
	}
	return appManifestEvent{}, false
}
func appManifestScheduleByKey(manifest appManifest, key string) (appManifestSchedule, bool) {
	for _, schedule := range manifest.Schedules {
		if schedule.Key == key {
			return schedule, true
		}
	}
	return appManifestSchedule{}, false
}

func appManifestEndpointByKey(manifest appManifest, key string) (appManifestEndpoint, bool) {
	for _, endpoint := range manifest.Endpoints {
		if endpoint.Key == key {
			return endpoint, true
		}
	}
	return appManifestEndpoint{}, false
}
