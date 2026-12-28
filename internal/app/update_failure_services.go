package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"leafen.org/leafen/internal/datafiles"
)

// A service's file that didn't update at a start leaves that service alone
// under maintenance while the rest of the server serves (datafiles.Upgrade),
// so `leafen update-failure` says it beside the documents' own: the note the
// start left of it, read without opening anything, the reason in a few
// words, the error as it came, and the way back. The server's page says the
// same of it in Restore and move (backup_restore_service_screen.go).

// serviceUpdateReasonWords are the words of the kinds a service's file fails
// by that the documents' update doesn't.
var serviceUpdateReasonWords = map[string]string{
	datafiles.FailureNewer: "A newer Leafen already updated this data, so this one doesn't open it.",
}

// serviceUpdateReason is a kind's reason in a few words.
func serviceUpdateReason(kind string) string {
	if reason := serviceUpdateReasonWords[kind]; reason != "" {
		return reason
	}
	if reason := updateFailureReasonWords[kind][0]; reason != "" {
		return reason
	}
	return updateFailureReasonWords[updateFailureStep][0]
}

// serviceUpdateFailures are the notes of the services' files the last start
// couldn't update or open, in the order the services registered.
func serviceUpdateFailures(dataDir string) []datafiles.Failure {
	failures := []datafiles.Failure{}
	for _, file := range datafiles.Services() {
		// dropped read: a note that can't be read is one nothing can be said of
		if failure, found, err := datafiles.ReadFailure(serviceUpgradesFolder(dataDir), file.Service); err == nil && found {
			failures = append(failures, failure)
		}
	}
	return failures
}

// writeServiceUpdateFailures prints each service's failed update.
func writeServiceUpdateFailures(out io.Writer, dataDir string, failures []datafiles.Failure) error {
	for _, failure := range failures {
		fmt.Fprintf(out, "\nThe update of %s's data (%s, step %d to %d) didn't finish, at %s: %s is under maintenance, and the rest of the server serves.\n",
			failure.Service, failure.File, failure.From, failure.To, failure.FailedAt.Format("2006-01-02 15:04:05Z07:00"), failure.Service)
		fmt.Fprintf(out, "Why: %s\n  %s\n", serviceUpdateReason(failure.Kind), failure.Error)
		way := []string{"Once its cause is fixed, starting the server again tries the update again."}
		if copies := serviceUpgradeCopies(dataDir, failure.Service); copies != "" {
			way = append(way, "Its file as it was before its last updates is kept in "+copies+".")
		}
		way = append(way, "Or put "+failure.Service+"'s data alone back from a backup: Server admin → Restore and move, "+
			"or leafen restore-service "+failure.Service+" --input <backup> with the server stopped.")
		fmt.Fprintln(out, strings.Join(way, " "))
	}
	return nil
}

// serviceUpgradeCopies is the folder that keeps a service's file from before
// its last upgrades, "" when it holds none.
func serviceUpgradeCopies(dataDir, service string) string {
	folder := filepath.Join(serviceUpgradesFolder(dataDir), service)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".db") && !strings.HasPrefix(entry.Name(), ".") {
			return folder
		}
	}
	return ""
}
