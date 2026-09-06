package maintenance

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func backupFixture(t *testing.T) string {
	t.Helper()
	path, _, _ := maintenanceDB(t)
	backup, err := Inspect(context.Background(), path, filepath.Join(t.TempDir(), "backups"))
	if err != nil {
		t.Fatal(err)
	}
	return backup
}

func editManifest(t *testing.T, path string, edit func(*Manifest)) {
	t.Helper()
	manifest, err := readManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	edit(&manifest)
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".json", data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestManifestVerifiesAllStateTablesAndPrivateFiles(t *testing.T) {
	path := backupFixture(t)
	manifest, err := Verify(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != 9 || manifest.Generation != 0 || len(manifest.Tables) != 17 || manifest.Tables["network_settings"] != 1 || manifest.Tables["admin_accounts"] != 0 || manifest.Tables["network_segments"] != 1 || manifest.Tables["wireguard_tunnels"] != 0 || manifest.Tables["network_ipv6"] != 1 || manifest.Tables["uplinks"] != 0 || manifest.Tables["wan_groups"] != 0 || manifest.Tables["routing_policies"] != 0 || manifest.Tables["qos_policies"] != 0 || manifest.Tables["traffic_rules"] != 0 {
		t.Fatalf("manifest=%+v", manifest)
	}
	if info, err := os.Stat(path + ".json"); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("manifest permission: %v %v", info, err)
	}
	if err := noSidecars(path); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRejectsInvalidBackups(t *testing.T) {
	tests := map[string]func(*testing.T, string){
		"missing generation": func(t *testing.T, p string) {
			data, err := os.ReadFile(p + ".json")
			mustDo(t, err)
			var fields map[string]json.RawMessage
			mustDo(t, json.Unmarshal(data, &fields))
			delete(fields, "generation")
			data, err = json.Marshal(fields)
			mustDo(t, err)
			mustDo(t, os.WriteFile(p+".json", data, 0600))
		},
		"missing manifest": func(t *testing.T, p string) { mustDo(t, os.Remove(p+".json")) },
		"wrong generation": func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { m.Generation++ }) },
		"wrong counts":     func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { m.Tables["changesets"]++ }) },
		"missing table":    func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { delete(m.Tables, "snapshots") }) },
		"future schema":    func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { m.SchemaVersion = 99 }) },
		"future format":    func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { m.FormatVersion++ }) },
		"wrong scope":      func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { m.Scope = "host" }) },
		"wrong size":       func(t *testing.T, p string) { editManifest(t, p, func(m *Manifest) { m.Size++ }) },
		"public database":  func(t *testing.T, p string) { mustDo(t, os.Chmod(p, 0644)) },
		"public manifest":  func(t *testing.T, p string) { mustDo(t, os.Chmod(p+".json", 0644)) },
		"wal":              func(t *testing.T, p string) { mustDo(t, os.WriteFile(p+"-wal", nil, 0600)) },
		"shm":              func(t *testing.T, p string) { mustDo(t, os.WriteFile(p+"-shm", nil, 0600)) },
		"journal":          func(t *testing.T, p string) { mustDo(t, os.WriteFile(p+"-journal", nil, 0600)) },
		"database symlink": func(t *testing.T, p string) {
			mustDo(t, os.Rename(p, p+".original"))
			mustDo(t, os.Symlink(p+".original", p))
		},
		"manifest symlink": func(t *testing.T, p string) {
			mustDo(t, os.Rename(p+".json", p+".original"))
			mustDo(t, os.Symlink(p+".original", p+".json"))
		},
		"trailing JSON": func(t *testing.T, p string) {
			file, err := os.OpenFile(p+".json", os.O_APPEND|os.O_WRONLY, 0)
			mustDo(t, err)
			_, err = file.WriteString("{}")
			mustDo(t, err)
			mustDo(t, file.Close())
		},
		"checksum": func(t *testing.T, p string) {
			file, err := os.OpenFile(p, os.O_WRONLY, 0)
			mustDo(t, err)
			_, err = file.WriteAt([]byte{255}, 100)
			mustDo(t, err)
			mustDo(t, file.Close())
		},
	}
	for name, modify := range tests {
		t.Run(name, func(t *testing.T) {
			path := backupFixture(t)
			modify(t, path)
			if _, err := Verify(context.Background(), path); err == nil {
				t.Fatal("invalid backup accepted")
			}
		})
	}
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
