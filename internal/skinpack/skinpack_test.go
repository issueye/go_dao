package skinpack

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseAndLoadDir(t *testing.T) {
	pk, err := Parse([]byte(`{"id":"demo","names":{"zh":"演示"},"light":{"paper":"#ffffff"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if pk.Name() != "演示" || pk.Look.Round != 1 {
		t.Fatalf("pk = %+v", pk)
	}
	if _, err := Parse([]byte(`{"id":"Bad!"}`)); err == nil {
		t.Fatal("bad id should fail")
	}
	if _, err := Parse([]byte(`{"id":"empty"}`)); err == nil {
		t.Fatal("no palette should fail")
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.json"), []byte(`{"id":"a","dark":{"paper":"#000000"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "b.json"), []byte(`nope`), 0o644)
	packs, errs := LoadDir(dir)
	if len(packs) != 1 || len(errs) != 1 {
		t.Fatalf("packs=%d errs=%v", len(packs), errs)
	}
}
