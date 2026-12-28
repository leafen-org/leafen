package platform

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
)

// An app that keeps files, or reads or opens a person's, is no use without
// the drive: installing one has the drive on too, for everyone, with a place
// on each person's start screen like any other. Its review and the question
// an agent's person is asked say so in a line before anything is installed,
// and that line is what the administrator says yes to, where they turned the
// drive off themselves too. Where the server's own setting keeps the drive
// off, nothing turns it on: the review says so instead, and the app is
// installed without. A version that comes by itself has no review, and leaves
// the drive as it is.

// needsDrive says whether an app uses the drive: a place there for its files,
// a person's drive read or changed, or its files opened.
func (manifest Manifest) needsDrive() bool {
	return manifest.Files != nil || manifest.Uses.Services[driveService] != "" || manifest.Drive != nil
}

// driveFor is what an install does to the drive the app needs, as its review
// says it (packageAbout's drive): "" where it is on or the app needs none.
func (service *Service) driveFor(manifest Manifest) account.ServiceStanding {
	if !manifest.needsDrive() || service.checks.ServiceStanding == nil {
		return account.ServiceIsOn
	}
	return service.checks.ServiceStanding(driveService)
}

// driveComes turns the drive on for an app just installed, and says beside
// the install's answer what came of it: on, still coming, or why it stays off
// — the app is installed all the same, and keeps files once the drive is on.
func (service *Service) driveComes(ctx context.Context, manifest Manifest, by string, beside map[string]any) {
	if service.driveFor(manifest) != account.ServiceTurnsOn || service.checks.TurnOnService == nil {
		return
	}
	off := account.ServiceStaysOff{}
	switch err := service.checks.TurnOnService(ctx, driveService, by); {
	case err == nil:
		beside["drive"] = "on"
	case errors.Is(err, account.ErrServiceComing):
		beside["drive"] = "coming"
	case errors.As(err, &off):
		beside["drive"], beside["driveCause"], beside["driveSaid"] = "off", off.Cause, off.Why
	default:
		beside["drive"], beside["driveSaid"] = "off", "The drive stays off."
	}
}
