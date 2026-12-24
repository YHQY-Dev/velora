package velora_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

func TestCELLAR(t *testing.T) {
	dir := os.Getenv("VELORA_VECTORS")
	if dir == "" {
		t.Skip("set VELORA_VECTORS")
	}
	for _, id := range []string{"03", "45", "61", "63", "64"} {
		t.Run(id, func(t *testing.T) {
			f, e := os.Open(filepath.Join(dir, id+".flac"))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if e := velora.VerifyFLAC(f); e != nil {
				t.Fatal(e)
			}
		})
	}
}
