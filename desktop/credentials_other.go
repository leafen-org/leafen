//go:build !darwin && !windows

package main

// Android's window keeps its sign-ins and its list of other servers with the
// app's own Keystore store (LeafenCredentials.java); other systems keep none.
func platformSecretStore() secretStore { return nil }

func sharedSecretStore() secretStore { return nil }

func accountListStore() accountStore { return nil }
