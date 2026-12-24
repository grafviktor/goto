package sessionmanager

import (
	"os"
	"testing"

	testutils "github.com/grafviktor/goto/internal/testutils"
)

func TestMain(m *testing.M) {
	testutils.RunHelperProcessIfRequested()
	os.Exit(m.Run())
}
