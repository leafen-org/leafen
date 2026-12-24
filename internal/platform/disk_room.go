package platform

// The apps stop taking what is new before the server is short of disk space
// for its people: under the apps' line (the server's to say:
// account.Checks.AppsDiskLow) nothing new is kept of theirs — rows put in or
// changed by their SQL, files, what changes a kept room's document, what they
// set to do later, webhooks —, which answers disk_low, while everything still
// reads, and what is there can still be taken away, which is how room comes
// back. The platform's own notes of what it did go on, or it would do it twice.

// diskLow says the disk the server's data is on is under the apps' line.
func (service *Service) diskLow() bool {
	return service.checks.AppsDiskLow != nil && service.checks.AppsDiskLow(false)
}

// filesDiskLow says the disk stored files are on is, which may be another.
func (service *Service) filesDiskLow() bool {
	return service.checks.AppsDiskLow != nil && service.checks.AppsDiskLow(true)
}

// errDiskLow is something new not kept for it.
var errDiskLow = saysNo(reasonDiskLow, "The server is short of disk space: nothing new is kept until there is room, though everything still reads and can be deleted.")
