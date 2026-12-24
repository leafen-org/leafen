package app

import "leafen.org/leafen/internal/appengine/machinecode"

// appCompiledCode is where page plugins keep the machine code their modules
// compile to, by the plugin's install, until it is removed (removeAppInstall).
var appCompiledCode = machinecode.Compiled{Folder: "app-engine"}

// appCompiledCodeIn is the folder an app's package keeps its compiled code
// in, or "" when there is none to give.
func appCompiledCodeIn(dataDir, installID, packageHash string) string {
	if dataDir == "" {
		return ""
	}
	return appCompiledCode.In(leafenTempDir(dataDir), installID, packageHash)
}

// forgetAppCompiledCode lets an app's compiled code go with the app.
func forgetAppCompiledCode(dataDir, installID string) {
	if dataDir != "" {
		appCompiledCode.Forget(leafenTempDir(dataDir), installID)
	}
}
