// Package testutils_test contains fake system utilities for unit tests.
// They simulate standard Unix commands even on Windows, which keeps the tests
// consistent across operating systems.
// Code logic was borrowed from go standar library. See here:
// https://github.com/golang/go/blob/56ebf80e57db9f61981fc0636fc6419dc6f68eda/src/os/exec/exec_test.go#L174-L185
package testutils_test

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

const (
	helperProcessMarker = "goto-test-helper"

	helperCommandPrintf = "mock-printf"
	helperCommandShell  = "mock-shell"
)

// RunHelperProcessIfRequested must be called at the beginning of TestMain.
//
// Packages which use testutils must define:
//
//	func TestMain(m *testing.M) {
//		testutils.RunHelperProcessIfRequested()
//		os.Exit(m.Run())
//	}
//
// When the test binary is invoked as a helper process, for example:
//
//	./session.test -- goto-test-helper mock-shell
//
// it runs the requested helper command instead of the tests and then exits.
// Otherwise it returns and the tests run as usual. The test binary is therefore
// both the test runner and a fake system utility.
func RunHelperProcessIfRequested() {
	args := argsAfterDoubleDash(os.Args)
	if len(args) == 0 || args[0] != helperProcessMarker {
		return
	}

	os.Exit(RunHelper(args[1:]))
}

// RunHelper runs the helper command given in args and returns the process exit code.
// It is used by the test binary and by the debug command in internal/testutils/debug.
func RunHelper(args []string) int {
	if len(args) == 0 {
		return 1
	}

	switch args[0] {
	case helperCommandPrintf:
		return printf(args[1:])
	case helperCommandShell:
		shell()
	default:
		_, _ = fmt.Fprintf(os.Stderr, "unknown helper command %q\n", args[0])
		return 1
	}

	return 0
}

// Command returns the executable and arguments of a helper process which behaves
// like a simple command-line application.
//
// Usage example:
//
//	shellCommand := testutils.Command("mock-shell")
//	m, err := session.New(80, 24, constant.ProcessTypeSSHConnect, logger, shellCommand...)
//
//	printfCommand := testutils.Command("mock-printf", "AAA\nBBB\n")
//	m, err := session.New(80, 24, constant.ProcessTypeSSHConnect, logger, printfCommand...)
func Command(name string, args ...string) []string {
	executable, err := os.Executable()
	if err != nil {
		panic(fmt.Sprintf("cannot locate the test executable: %v", err))
	}

	command := []string{executable, "--", helperProcessMarker, name}

	return append(command, args...)
}

// CommandLine returns a quoted command line string for a helper process, which can be
// passed to utils.BuildProcess. All parts are quoted, so the path to the test executable
// and arguments with spaces are preserved when the command line is split into arguments.
//
// Given:
//
//	name = "mock-printf"
//	args = []string{"mock\n"}
//
// It returns:
//
//	`"/path/to/test.test" "--" "goto-test-helper" "mock-printf" "mock\n"`
func CommandLine(name string, args ...string) string {
	command := Command(name, args...)
	for i, arg := range command {
		command[i] = `"` + arg + `"`
	}

	return strings.Join(command, " ")
}

func argsAfterDoubleDash(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			return args[i+1:]
		}
	}

	return nil
}

// printf writes its argument to stdout and then behaves like an interactive shell.
// It keeps the process alive so tests can inspect a running session, and exits when stdin closes.
func printf(args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "mock-printf: not enough arguments")
		return 1
	}

	if len(args) > 1 {
		_, _ = fmt.Fprintln(os.Stderr, "mock-printf: too many arguments")
		return 1
	}

	_, _ = os.Stdout.WriteString(args[0])
	shell()

	return 0
}

// shell emulates the shell behavior the tests need: it echoes typed bytes and exits on the "exit" line.
func shell() {
	reader := bufio.NewReader(os.Stdin)
	var line strings.Builder
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return
		}

		_, _ = os.Stdout.Write([]byte{b})
		if b == '\n' {
			if strings.TrimSpace(line.String()) == "exit" {
				return
			}

			line.Reset()
			continue
		}

		line.WriteByte(b)
	}
}
