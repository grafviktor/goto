package root

import (
	"os"
	"testing"

	testutils "github.com/grafviktor/goto/internal/testutils"
	"github.com/grafviktor/goto/internal/ui/message"
)

func TestMain(m *testing.M) {
	testutils.RunHelperProcessIfRequested()
	useMockSSHCommands()
	os.Exit(m.Run())
}

// useMockSSHCommands replaces real ssh commands in root tests with a helper process.
// The helper prints a mock prompt and then waits for input, like an interactive SSH session.
// This keeps tests independent of a local SSH server and prevents ssh from hanging on
// host-key or password prompts when a session is closed during cleanup.
func useMockSSHCommands() {
	mockCommand := testutils.CommandLine("mock-printf", "mock\n")

	buildSSHConnectCommand = func(message.RunProcessSSHConnect) string {
		return mockCommand
	}
	buildSSHLoadConfigCommand = func(message.RunProcessSSHLoadConfig) string {
		return mockCommand
	}
	buildSSHCopyIDCommand = func(message.RunProcessSSHCopyID) string {
		return mockCommand
	}
}
