package main

// The web vault of 2026 sends an account's master password hash, its key
// and their settings in two parts, beside the older flat fields.

type authPart struct {
	Kdf  kdfPart `json:"kdf"`
	Hash string  `json:"masterPasswordAuthenticationHash"`
}

type unlockPart struct {
	Key string `json:"masterKeyWrappedUserKey"`
}

func (part *unlockPart) key() string {
	if part == nil {
		return ""
	}
	return part.Key
}

// kdfPart is a key's settings as those parts carry them.
type kdfPart struct {
	Type        int64  `json:"kdfType"`
	Iterations  int64  `json:"iterations"`
	Memory      *int64 `json:"memory"`
	Parallelism *int64 `json:"parallelism"`
}
