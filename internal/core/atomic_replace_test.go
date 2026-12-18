package core

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// errInjectedRename stands in for the Windows handle-sharing failures
// (antivirus, indexer, another process holding the file) that make os.Rename
// return an error in the field. Tests inject it through fsRename so the failure
// is deterministic on CI instead of relying on exclusive file handles.
var errInjectedRename = errors.New("injected rename failure: file is held by another process")

// stubRename installs a fsRename that returns errInjectedRename for every call
// matching fail and delegates to the real os.Rename otherwise. The production
// function is restored on cleanup.
func stubRename(t *testing.T, fail func(from, to string) bool) {
	t.Helper()
	prev := fsRename
	t.Cleanup(func() { fsRename = prev })
	fsRename = func(from, to string) error {
		if fail(from, to) {
			return errInjectedRename
		}
		return os.Rename(from, to)
	}
}

// stubRemove installs a fsRemove that always fails, for the "backup could not be
// deleted" branch. The production function is restored on cleanup.
func stubRemove(t *testing.T) {
	t.Helper()
	prev := fsRemove
	t.Cleanup(func() { fsRemove = prev })
	fsRemove = func(string) error {
		return errors.New("injected remove failure: backup is locked")
	}
}

// installOf reports whether from is one of the temporary files being installed
// as dest. Both temporary patterns are covered: state saving uses
// ".vessel-state-*.tmp" while artifacts use a bare ".vessel-export-*" name, so
// the predicate cannot rely on a ".tmp" suffix. The parked backup is excluded
// on purpose: tests keep the restore step working and only break the install.
func installOf(from, to, dest string) bool {
	if filepath.Dir(to) != filepath.Dir(dest) || filepath.Base(to) != filepath.Base(dest) {
		return false
	}
	if from == dest || strings.HasSuffix(from, backupSuffix) {
		return false
	}
	return strings.HasPrefix(filepath.Base(from), ".")
}

// leftovers lists directory entries matching any of the patterns, i.e. the
// temporary and backup files the replacement protocol may leave behind.
func leftovers(t *testing.T, dir string, patterns ...string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	var out []string
	for _, e := range entries {
		for _, pattern := range patterns {
			if ok, err := filepath.Match(pattern, e.Name()); err == nil && ok {
				out = append(out, e.Name())
				break
			}
		}
	}
	return out
}

// TestStoreSaveKeepsOldStateWhenInstallFails proves the defect that motivated
// the rewrite: when the rename of the new file is refused, Save must report an
// error and leave the previous state.json byte-for-byte intact instead of
// deleting it first. Only tmp -> state.json fails; dest -> backup and the
// restore of the backup are allowed, so the old bytes come back to dest.
func TestStoreSaveKeepsOldStateWhenInstallFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace", "state.json")
	s := NewStore(path)

	old := DefaultState()
	old.Appearance = "dark"
	old.Machines = []MachineSpec{{ID: "m-old", Name: "old-node", MemoryMB: 384}}
	if err := s.Save(old); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read state before failure: %v", err)
	}

	// Only the install of the new file fails: the direct rename and every later
	// rename onto state.json from the temporary file. dest -> backup still works.
	stubRename(t, func(from, to string) bool { return installOf(from, to, path) })

	next := DefaultState()
	next.Appearance = "light"
	next.Machines = []MachineSpec{{ID: "m-new", Name: "new-node", MemoryMB: 512}}
	saveErr := s.Save(next)
	if saveErr == nil {
		t.Fatal("Save reported success although the rename was refused")
	}
	if !errors.Is(saveErr, errInjectedRename) {
		t.Fatalf("Save error does not wrap the rename failure: %v", saveErr)
	}

	after, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("old state.json disappeared after a failed save: %v", readErr)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("old state.json was modified by a failed save:\nwant %s\ngot  %s", before, after)
	}
	loaded, loadErr := s.Load()
	if loadErr != nil {
		t.Fatalf("old state.json is no longer loadable: %v", loadErr)
	}
	if loaded.Appearance != "dark" || len(loaded.Machines) != 1 || loaded.Machines[0].Name != "old-node" {
		t.Fatalf("old state content changed: %+v", loaded)
	}
	// The restored file must not leave a backup or temporary copy behind.
	if left := leftovers(t, filepath.Dir(path), "*.bak*", ".vessel-state-*.tmp"); len(left) != 0 {
		t.Fatalf("failed save leaked temp/backup files: %v", left)
	}
}

// TestStoreSaveKeepsOldStateInBackupWhenRestoreFails covers the two-level
// failure: the new file cannot be installed and the backup cannot be moved
// back. The old bytes must then still be readable in the backup whose name the
// returned error reports.
func TestStoreSaveKeepsOldStateInBackupWhenRestoreFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace", "state.json")
	s := NewStore(path)

	old := DefaultState()
	old.Machines = []MachineSpec{{ID: "m-old", Name: "old-node", MemoryMB: 384}}
	if err := s.Save(old); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read state before failure: %v", err)
	}

	// Everything that would put a file at state.json fails: the direct rename,
	// the install of the new file and the restore of the backup.
	stubRename(t, func(from, to string) bool {
		return filepath.Dir(to) == filepath.Dir(path) && filepath.Base(to) == filepath.Base(path)
	})

	next := DefaultState()
	next.Machines = []MachineSpec{{ID: "m-new", Name: "new-node", MemoryMB: 512}}
	saveErr := s.Save(next)
	if saveErr == nil {
		t.Fatal("Save reported success although no file could be installed")
	}
	if !errors.Is(saveErr, errInjectedRename) {
		t.Fatalf("Save error does not wrap the rename failure: %v", saveErr)
	}

	// The old bytes must survive somewhere: at dest when only the install failed,
	// otherwise in the backup named by the error.
	_, statErr := os.Stat(path)
	if statErr == nil {
		after, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read state after failed save: %v", readErr)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("state.json was modified by a failed save: %q != %q", before, after)
		}
	} else {
		if !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("unexpected stat error: %v", statErr)
		}
		backups := leftovers(t, filepath.Dir(path), "*.bak*")
		if len(backups) != 1 {
			t.Fatalf("backup count = %d, want 1 (%v)", len(backups), backups)
		}
		backupRaw, readErr := os.ReadFile(filepath.Join(filepath.Dir(path), backups[0]))
		if readErr != nil {
			t.Fatalf("read backup: %v", readErr)
		}
		if !bytes.Equal(before, backupRaw) {
			t.Fatalf("backup does not hold the old state:\nwant %s\ngot  %s", before, backupRaw)
		}
		if !strings.Contains(saveErr.Error(), backups[0]) {
			t.Fatalf("error does not name the backup %q: %v", backups[0], saveErr)
		}
	}
	if tmps := leftovers(t, filepath.Dir(path), ".vessel-state-*.tmp"); len(tmps) != 0 {
		t.Fatalf("failed save leaked temp files: %v", tmps)
	}
}

// TestStoreSaveRoundTripLeavesNoBackup is the success path on an existing file:
// Save replaces state.json, Load reads the same State back and the directory
// keeps no backup or temporary file.
func TestStoreSaveRoundTripLeavesNoBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace", "state.json")
	s := NewStore(path)

	st := DefaultState()
	st.Appearance = "dark"
	st.Machines = []MachineSpec{{
		ID: "m-rt", Name: "round-trip", MemoryMB: 512, NetworkID: DefaultNetworkID,
		Aliases: []string{"rt", "db"},
		Egress:  []EgressRule{{ID: "r", Effect: "allow", Host: "example.com", Ports: []int{443}}},
		Ports:   []PortSpec{{ID: "p", Proto: "tcp", HostIP: "127.0.0.1", GuestPort: 8080}},
	}}
	// The first save creates the file, the second replaces an existing one.
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if got.Appearance != "dark" || len(got.Machines) != 1 {
		t.Fatalf("round trip lost data: %+v", got)
	}
	m := got.Machines[0]
	if m.Name != "round-trip" || m.MemoryMB != 512 || m.Aliases[1] != "db" ||
		m.Egress[0].Ports[0] != 443 || m.Ports[0].GuestPort != 8080 {
		t.Fatalf("round trip changed the machine: %+v", m)
	}

	if left := leftovers(t, filepath.Dir(path), "*.bak*", ".vessel-state-*.tmp"); len(left) != 0 {
		t.Fatalf("successful save left temp/backup files: %v", left)
	}
}

// TestStoreSaveFallsBackWithoutLosingData checks the happy variant of the
// fallback: the direct rename is refused, but parking the old file and
// installing the new one works, so Save succeeds with the new state.
func TestStoreSaveFallsBackWithoutLosingData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace", "state.json")
	s := NewStore(path)

	old := DefaultState()
	old.Appearance = "dark"
	if err := s.Save(old); err != nil {
		t.Fatal(err)
	}

	// Fail only the very first install attempt, emulating a transient lock.
	attempts := 0
	stubRename(t, func(from, to string) bool {
		if !installOf(from, to, path) {
			return false
		}
		attempts++
		return attempts == 1
	})

	next := DefaultState()
	next.Appearance = "light"
	next.Machines = []MachineSpec{{ID: "m-fb", Name: "fallback-node", MemoryMB: 512}}
	if err := s.Save(next); err != nil {
		t.Fatalf("Save should fall back and succeed: %v", err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load after fallback save: %v", err)
	}
	if got.Appearance != "light" || len(got.Machines) != 1 || got.Machines[0].Name != "fallback-node" {
		t.Fatalf("fallback save did not install the new state: %+v", got)
	}
	if left := leftovers(t, filepath.Dir(path), "*.bak*", ".vessel-state-*.tmp"); len(left) != 0 {
		t.Fatalf("fallback save left temp/backup files: %v", left)
	}
}

// TestWriteAtomicFileReplacesExistingTarget checks the artifact path with an
// already existing destination: the old bytes are replaced, the byte count is
// passed through and no .bak is parked.
func TestWriteAtomicFileReplacesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "image.img")
	if err := os.WriteFile(dest, []byte("old-image-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	want := []byte("new-image-bytes")
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		written, writeErr := w.Write(want)
		return int64(written), writeErr
	})
	if err != nil {
		t.Fatalf("writeAtomicFile over an existing target: %v", err)
	}
	if n != int64(len(want)) {
		t.Fatalf("writeAtomicFile returned %d bytes, want %d", n, len(want))
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("target content = %q, want %q", got, want)
	}
	if left := leftovers(t, dir, "*.bak*", ".vessel-export-*"); len(left) != 0 {
		t.Fatalf("successful write left temp/backup files: %v", left)
	}
}

// TestWriteAtomicFileKeepsOldTargetWhenWriteFails covers the artifact variant of
// "no data loss": when the fill fails midway the previous .img/.snap/.pack must
// be left untouched and the temporary file removed.
func TestWriteAtomicFileKeepsOldTargetWhenWriteFails(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "runtime.vesselpack")
	before := []byte("previous-package-bytes")
	if err := os.WriteFile(dest, before, 0o600); err != nil {
		t.Fatal(err)
	}

	fillErr := errors.New("injected fill failure: guest disk full")
	partial := []byte("partial-")
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		written, writeErr := w.Write(partial)
		if writeErr != nil {
			return 0, writeErr
		}
		// A real exporter fails after having written part of the artifact.
		return int64(written), fillErr
	})
	if !errors.Is(err, fillErr) {
		t.Fatalf("writeAtomicFile error = %v, want it to wrap %v", err, fillErr)
	}
	if n != int64(len(partial)) {
		t.Fatalf("byte count = %d, want %d", n, len(partial))
	}

	got, readErr := os.ReadFile(dest)
	if readErr != nil {
		t.Fatalf("old target disappeared after a failed write: %v", readErr)
	}
	if !bytes.Equal(got, before) {
		t.Fatalf("old target was modified by a failed write: %q", got)
	}
	if left := leftovers(t, dir, "*.bak*", ".vessel-export-*"); len(left) != 0 {
		t.Fatalf("failed write leaked temp/backup files: %v", left)
	}
}

// TestWriteAtomicFileKeepsOldTargetWhenRenameFails is the artifact variant of the
// Windows rename refusal: with an existing target, the export must report the
// failure and leave the old file byte-for-byte intact.
func TestWriteAtomicFileKeepsOldTargetWhenRenameFails(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "snapshot.snap")
	before := []byte("previous-snapshot-bytes")
	if err := os.WriteFile(dest, before, 0o600); err != nil {
		t.Fatal(err)
	}

	stubRename(t, func(from, to string) bool { return installOf(from, to, dest) })

	data := []byte("new-snapshot")
	n, err := writeAtomicFile(dest, func(w io.Writer) (int64, error) {
		written, writeErr := w.Write(data)
		return int64(written), writeErr
	})
	if err == nil {
		t.Fatal("writeAtomicFile reported success although every rename was refused")
	}
	if !errors.Is(err, errInjectedRename) {
		t.Fatalf("writeAtomicFile error does not wrap the rename failure: %v", err)
	}
	if n != int64(len(data)) {
		t.Fatalf("byte count = %d, want %d", n, len(data))
	}

	got, readErr := os.ReadFile(dest)
	if readErr != nil {
		t.Fatalf("old target disappeared after a failed export: %v", readErr)
	}
	if !bytes.Equal(got, before) {
		t.Fatalf("old target was modified by a failed export: %q", got)
	}
	if left := leftovers(t, dir, ".vessel-export-*"); len(left) != 0 {
		t.Fatalf("failed export leaked temp files: %v", left)
	}
}

// TestInstallTempFileReportsBackupRemovalFailure checks the third failure mode:
// the new file is installed but the stale backup cannot be deleted. The call
// must not report success, while the new content is already in place.
func TestInstallTempFileReportsBackupRemovalFailure(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "state.json")
	if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, ".vessel-state-x.tmp")
	if err := os.WriteFile(tmp, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	attempts := 0
	stubRename(t, func(from, to string) bool {
		if !installOf(from, to, dest) {
			return false
		}
		attempts++
		return attempts == 1
	})
	stubRemove(t)

	err := installTempFile(tmp, dest)
	if err == nil {
		t.Fatal("installTempFile hid the backup removal failure")
	}
	if !strings.Contains(err.Error(), backupSuffix) {
		t.Fatalf("error does not mention the backup: %v", err)
	}

	got, readErr := os.ReadFile(dest)
	if readErr != nil {
		t.Fatalf("new file is not installed: %v", readErr)
	}
	if string(got) != "new" {
		t.Fatalf("installed content = %q, want %q", got, "new")
	}
	if _, statErr := os.Stat(dest + backupSuffix); statErr != nil {
		t.Fatalf("backup %s should still exist: %v", dest+backupSuffix, statErr)
	}
}
