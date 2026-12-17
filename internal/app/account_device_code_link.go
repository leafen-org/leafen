package app

import "leafen.org/leafen/internal/devicecode"

// DeviceCodePage is the page, on this server, of a device code it gave: the
// page the app's window opens in this computer's browser at its own
// server's address (desktop/local_browser.go), which signs that browser in
// as a device of the code's account, going on at next there
// (devicecode.Page, the rule the apps open codes' pages by). Anything else
// is no code's page (false). A browser already logged in to the code's
// account goes straight to next and the code ends unused
// (account_device_code_retire.go).
func DeviceCodePage(code, next string) (string, bool) { return devicecode.Page(code, next) }
