package main

import (
	"os"

	testutils "github.com/grafviktor/goto/internal/testutils"
)

// This command is only required for debugging testutils.
//
// Usage:
//
//	go run ./internal/testutils/debug mock-printf $'AAA\nBBB\n'
//	go run ./internal/testutils/debug mock-shell
func main() {
	os.Exit(testutils.RunHelper(os.Args[1:]))
}
