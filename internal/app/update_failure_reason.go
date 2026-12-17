package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"
)

// Why an update didn't finish, said without sending anyone to the server's
// log: almost nobody who must dig a reason out of a log goes on, and the
// failed-update page had said its reason was in the server log.
// The page a browser gets at the address, health's failed answer and the
// apps' card give a reason in a few words, read from the noted failure
// (schema_migration_failure.go) and safe for whoever opens the address: a
// kind, never the error's own text, which can name the server's paths and
// tables. The whole of it — the error as it came, the build, the schemas,
// the way back — is what `leafen update-failure` prints on the server, which
// the page names with where to run it, where a NAS or a desktop shows it,
// and the words to ask an agent. The desktop app's program serving a folder
// names no command — its path, and the folder's, are no words for whoever
// opens the address —: the terminal window it runs in shows the whole
// reason, and an agent on that computer can say it.

// The kinds of reason an update failure is told by.
const (
	updateFailureNoRoom  = "no-room"
	updateFailureNoWrite = "no-write"
	updateFailureNoCopy  = "no-copy"
	updateFailureShape   = "shape"
	updateFailureStep    = "step"
)

// updateFailureReasonWords are the reasons' words, English and Korean.
var updateFailureReasonWords = map[string][2]string{
	updateFailureNoRoom:  {"There wasn’t enough room on the server’s disk for the update.", "서버 디스크에 업데이트할 공간이 모자랐습니다."},
	updateFailureNoWrite: {"The server couldn’t write to its data folder.", "서버가 데이터 폴더에 쓰지 못했습니다."},
	updateFailureNoCopy:  {"The server couldn’t keep a copy of the data before updating it.", "서버가 업데이트 전에 데이터 사본을 남기지 못했습니다."},
	updateFailureShape:   {"The data wasn’t in the shape this update expects.", "데이터가 이번 업데이트가 예상한 모양이 아니었습니다."},
	updateFailureStep:    {"A step of the update stopped with an error.", "업데이트의 한 단계가 오류로 멈췄습니다."},
}

// updateFailureWhyWords say where the whole reason is, as the server runs,
// a sentence a line: the command first, then where a NAS or a desktop shows
// it, then the words to ask an agent.
var updateFailureWhyWords = map[string][2][]string{
	"container": {{
		"The whole reason: run docker compose exec leafen leafen update-failure in the folder of compose.yaml (docker exec <container> leafen update-failure for another container).",
		"Synology’s Container Manager (Container → the Leafen container → Log) and Docker Desktop (Containers → the Leafen container → Logs) show it too, in the line starting “leafen: the update to”.",
		"Or ask an agent that runs the server: “Why didn’t Leafen’s update finish?”",
	}, {
		"전체 이유: compose.yaml이 있는 폴더에서 docker compose exec leafen leafen update-failure를 실행하세요(다른 컨테이너는 docker exec 〈컨테이너 이름〉 leafen update-failure).",
		"시놀로지 Container Manager(컨테이너 → 리펜 컨테이너 → 로그)와 Docker Desktop(Containers → 리펜 컨테이너 → Logs)에서는 “leafen: the update to”로 시작하는 줄에 나옵니다.",
		"서버를 다루는 에이전트에게 “리펜 업데이트가 왜 멈췄는지 알려줘”라고 해도 됩니다.",
	}},
	"desktop": {{
		"The whole reason is in the terminal window this Leafen runs in, in the line starting “leafen: the update to”.",
		"Or ask an agent on that computer: “Why didn’t Leafen’s update finish?”",
	}, {
		"전체 이유는 이 리펜을 실행한 터미널 창에서 “leafen: the update to”로 시작하는 줄에 나옵니다.",
		"그 컴퓨터의 에이전트에게 “리펜 업데이트가 왜 멈췄는지 알려줘”라고 해도 됩니다.",
	}},
	"server": {{
		"The whole reason: run leafen update-failure --dir <its data folder> on the server.",
		"Or ask an agent that runs the server: “Why didn’t Leafen’s update finish?”",
	}, {
		"전체 이유: 서버에서 leafen update-failure --dir 〈데이터 폴더〉를 실행하세요.",
		"서버를 다루는 에이전트에게 “리펜 업데이트가 왜 멈췄는지 알려줘”라고 해도 됩니다.",
	}},
}

// reasonKind is the kind of reason the failure is told by.
func (failure *updateFailure) reasonKind() string {
	text := strings.ToLower(failure.Error)
	switch {
	case strings.Contains(text, "no space left"), strings.Contains(text, "disk is full"), strings.Contains(text, "not enough space"),
		strings.Contains(text, "disk quota"):
		return updateFailureNoRoom
	case strings.Contains(text, "permission denied"), strings.Contains(text, "read-only file system"), strings.Contains(text, "readonly database"):
		return updateFailureNoWrite
	case failure.Code == errorCodeSchemaMigrationRecoveryFailed:
		return updateFailureNoCopy
	case failure.Code == errorCodeSchemaMigrationHistoryInvalid:
		return updateFailureShape
	}
	return updateFailureStep
}

// reason is the failure's reason in a few words, English (0) or Korean (1).
func (failure *updateFailure) reason(language int) string {
	return updateFailureReasonWords[failure.reasonKind()][language]
}

// whereWhy says where the whole reason is, as the server runs, a sentence a line.
func (failure *updateFailure) whereWhy(language int) []string {
	switch {
	case failure.runs == administratorBackupRestoreContainer:
		return updateFailureWhyWords["container"][language]
	case typedDesktopProgram != "":
		return updateFailureWhyWords["desktop"][language]
	}
	return updateFailureWhyWords["server"][language]
}

// updateFailureCommand prints the failed update noted in the data folder:
// the one thing to paste where the page or the app says the update didn't
// finish. It opens no database: the server that waits on the failure holds
// the folder.
func updateFailureCommand(pb *pocketbase.PocketBase) *cobra.Command {
	return &cobra.Command{Use: "update-failure", Args: cobra.NoArgs, SilenceUsage: true,
		Short: "Say why Leafen's last update of this data didn't finish, and how to go back",
		Long: "Reads the failure a start noted in the data folder (backups/migrations/leafen_update_failed.json) and prints the update, " +
			"its reason in full and the way back. With Docker: docker compose exec leafen leafen update-failure",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return writeUpdateFailure(cmd.OutOrStdout(), pb.DataDir())
		}}
}

func writeUpdateFailure(out io.Writer, dataDir string) error {
	raw, err := os.ReadFile(updateFailurePath(dataDir))
	// A service's file that didn't update leaves that service under
	// maintenance while the rest serves (update_failure_services.go).
	services := serviceUpdateFailures(dataDir)
	if errors.Is(err, fs.ErrNotExist) {
		if !holdsServerData(dataDir) {
			return noServerDataError(dataDir)
		}
		if len(services) == 0 {
			fmt.Fprintln(out, "No update of this data is noted as failed: the last one finished, or a newer version is trying it again. "+
				"If Leafen still says its update didn't finish, it couldn't note it in the data folder — a full disk, or a folder it can't "+
				"write to — and the page at its address says why in a few words.")
		}
		return writeServiceUpdateFailures(out, dataDir, services)
	} else if err != nil {
		return err
	}
	failure := &updateFailure{}
	if err := json.Unmarshal(raw, failure); err != nil {
		return fmt.Errorf("the failed update's note couldn't be read: %w", err)
	}
	failure.runs = administratorBackupRestoreServer
	if runningInContainer() || strings.TrimSpace(os.Getenv(containerRuntimeEnvironment)) == "1" {
		failure.runs = administratorBackupRestoreContainer
	}
	fmt.Fprintf(out, "Leafen's update to %s didn't finish (data schema %d to %d), at %s.\n", failure.Build, failure.FromSchema, failure.ToSchema, failure.FailedAt)
	fmt.Fprintf(out, "Why: %s\n  %s: %s\n", failure.reason(0), failure.Code, failure.Error)
	fmt.Fprintln(out, failure.wayBack(0))
	return writeServiceUpdateFailures(out, dataDir, services)
}
