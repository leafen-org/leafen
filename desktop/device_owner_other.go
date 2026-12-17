//go:build !darwin && !windows && !android

package main

// Another computer than a Mac or a Windows PC has no owner check here: the
// window says where else a code comes from. A phone app has no server of its
// own to sign its owner back in to.

func deviceOwnerCheckAvailable() bool { return false }

func checkDeviceOwner(string) deviceOwnerCheck { return deviceOwnerUnavailable }
