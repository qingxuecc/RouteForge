package maintenance

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

func TestRotateNetworkSecretsReencryptsEveryCredential(t *testing.T) {
	ctx := context.Background()
	databasePath, database, _ := maintenanceDB(t)
	directory := t.TempDir()
	oldPath, newPath := filepath.Join(directory, "old.key"), filepath.Join(directory, "new.key")
	oldKey, err := security.LoadOrCreateMasterKey(oldPath)
	mustDo(t, err)
	oldStore, err := security.NewSecretStore(oldKey)
	mustDo(t, err)
	secret, err := oldStore.Seal("wireguard:tunnel", []byte(`{"privateKey":"private"}`))
	mustDo(t, err)
	mustDo(t, database.Exec(`INSERT INTO wireguard_tunnels(id,interface_name,listen_port,content,secret_key_id,secret_ciphertext) VALUES(?,?,?,?,?,?)`, "tunnel", "wg0", 51820, `{}`, secret.KeyID, secret.Ciphertext).Error)
	mustDo(t, closeDatabase(database))
	mustDo(t, os.Chmod(databasePath, 0o600))

	newID, err := RotateNetworkSecrets(ctx, databasePath, oldPath, newPath)
	mustDo(t, err)
	if newID == oldStore.KeyID() {
		t.Fatal("key ID did not change")
	}
	reopened, err := store.OpenSQLite(databasePath)
	mustDo(t, err)
	defer closeDatabase(reopened)
	var row encryptedSecretRow
	mustDo(t, reopened.Raw(`SELECT id,secret_key_id,secret_ciphertext FROM wireguard_tunnels WHERE id='tunnel'`).Scan(&row).Error)
	newKey, err := security.LoadMasterKey(newPath)
	mustDo(t, err)
	newStore, err := security.NewSecretStore(newKey)
	mustDo(t, err)
	plain, err := newStore.Open("wireguard:tunnel", domain.EncryptedSecret{KeyID: row.KeyID, Ciphertext: row.Ciphertext})
	if err != nil || string(plain) != `{"privateKey":"private"}` {
		t.Fatalf("plaintext=%q err=%v", plain, err)
	}
}
