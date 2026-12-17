package app

import "leafen.org/leafen/internal/devicecode"

// typedCodeKeys reads a code typed with a Korean keyboard on back as the keys
// pressed, for every field a person copies a code into
// (devicecode.TypedKeys).
func typedCodeKeys(typed string) string { return devicecode.TypedKeys(typed) }
