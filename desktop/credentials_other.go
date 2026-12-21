//go:build android

package main

// Android's window keeps its sign-ins and its list of other servers with the
// app's own Keystore store (LeafenCredentials.java); other systems keep none.
func systemSecretStore() secretStore { return nil }

func systemSharedSecretStore() secretStore { return nil }

func systemAccountListStore() accountStore { return nil }
