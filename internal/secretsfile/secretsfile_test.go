package secretsfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	if n, err := Load(filepath.Join(t.TempDir(), "missing")); n != 0 || err != nil {
		t.Fatalf("missing file: got %d, %v", n, err)
	}
	p := filepath.Join(t.TempDir(), "s.yaml")
	os.WriteFile(p, []byte(`{"SF_TEST_A":"x'y","SF_TEST_N":5}`), 0o600)
	n, err := Load(p)
	if err != nil || n != 2 || os.Getenv("SF_TEST_A") != "x'y" || os.Getenv("SF_TEST_N") != "5" {
		t.Fatalf("got %d, %v, %q", n, err, os.Getenv("SF_TEST_A"))
	}
	os.WriteFile(p, []byte(`not json`), 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("expected parse error")
	}
}
