package app

import "context"

// What a person reads as their agent turns a service on or off for everyone
// on the server (administrator_service_switches.go): the service by the name
// on their start screen, whether it is on now and will be, and what that does
// to everyone, as the screen's own question says it.

const administratorServiceSwitchOperation = "PUT /admin/services/{service}"

func init() {
	mcpActionNames[administratorServiceSwitchOperation] = mcpWords{"서버의 모두에게 서비스 켜기·끄기", "Turn a service on or off for everyone on the server"}
	mcpActionFieldNames["serviceOn"] = mcpWords{"켜기", "On"}
	mcpActionFieldAliases[administratorServiceSwitchOperation] = map[string]string{"on": "serviceOn"}
	mcpActionAskEffects[administratorServiceSwitchOperation] = mcpWords{
		"이 서버를 쓰는 모두에게 적용됩니다. 켜면 바로 켜지고, 오피스를 켜면 드라이브도 함께 켜집니다. 끄면 서버가 다시 시작하면서 모두의 시작 화면에서 사라지지만 " +
			"자료는 지워지지 않고, 다시 켜면 그대로 돌아옵니다. 드라이브를 끄면 오피스도 함께 꺼집니다. 에이전트가 할 때는 언제나 사람에게 묻습니다.",
		"It applies to everyone on this server. Turned on, the service is there at once, and the office brings the drive on with it. Turned off, it leaves " +
			"everyone’s start screen as the server restarts; nothing in it is deleted, and turned on again it comes back as it was. Turning the drive off turns " +
			"the office off too. An agent doing it always asks you."}
	// What the service's status is now, or will be at the next start where a change waits for it.
	mcpActionCurrentReads[administratorServiceSwitchOperation] = func(read func(string) map[string]any, values map[string]string, _ map[string]any) map[string]any {
		line := mcpActionListItem(read("/admin/services")["items"], "id", values["service"])
		if line == nil {
			return nil
		}
		state, waits := line["next"].(string)
		if !waits {
			state, _ = line["state"].(string)
		}
		return map[string]any{"on": state == administratorServiceRunning}
	}
	nativeOperationNotes[nativeOperationShape(administratorServiceSwitchOperation)] = "For everyone on the server, whose person is asked first. On, it is there " +
		"when this answers — or, where its data takes long to bring up to date (202, turning in its line), once GET /admin/services says running —, and the " +
		"office brings the drive on with it. Off, it goes as the server restarts: its data stays, and it comes back as it was once on again; the office goes " +
		"off with the drive, which it runs on. A new server begins with the pages alone, neverOn in the others’ lines. To take an app off one person’s own start screen " +
		"alone, PATCH " + accountStartScreenPath + " with hide; to remove an installed app for everyone, the tool platform-admin-remove-app."
	for _, id := range []string{"GET " + accountStartScreenPath, "PATCH " + accountStartScreenPath} {
		nativeOperationNotes[nativeOperationShape(id)] = "The start screen is the person’s own: its order and what they hid change for them alone, on every device " +
			"of theirs, and a hidden app still opens and works. An id is a service’s name (pages, messenger, drive, office) or app:<slug> for an installed app. " +
			"To turn a service off for everyone, " + administratorServiceSwitchOperation + "."
	}
}

// serviceKnown is the name a person calls a mounted service by, false for a
// name no service has.
func (namer *mcpActionNamer) serviceKnown(id string) (string, bool) {
	for _, service := range mountedServices {
		if service.Name == id {
			return serviceNameFor(context.Background(), namer.app, id, namer.personID), true
		}
	}
	return "", false
}
