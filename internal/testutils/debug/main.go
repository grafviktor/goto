package main //nolint:godot

import (
	"os"

	testutils "github.com/grafviktor/goto/internal/testutils"
)

// This command is only required for debugging testutils.
//
// Usage:
//
//	go run ./internal/testutils/debug sleep
//	go run ./internal/testutils/debug printf $'AAA\nBBB\n'
//	go run ./internal/testutils/debug shell
func main() {
	os.Exit(testutils.RunHelper(os.Args[1:]))
}
