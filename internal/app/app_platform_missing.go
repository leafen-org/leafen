package app

// Why this server's build has no app platform, so the screens say it where
// the apps would be: "store" — the Mac App Store edition, whose apps come
// with the app downloaded from Leafen; "" — it has the platform, or was
// built without it for another reason.
func appPlatformMissingReason() string {
	if !appPlatformAvailable && appStoreEdition {
		return "store"
	}
	return ""
}
