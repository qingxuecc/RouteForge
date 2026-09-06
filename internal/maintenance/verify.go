package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"reflect"
)

// Verify checks a private copy so SQLite never recovers or modifies the input.
func Verify(ctx context.Context, path string) (Manifest, error) {
	stage, manifest, err := stageBackup(ctx, path, "")
	if stage != "" {
		removeStage(stage)
	}
	return manifest, err
}

// stageBackup hashes exactly the bytes copied, then checks the isolated image.
// Restore stages in the destination directory for same-filesystem atomic rename.
func stageBackup(ctx context.Context, path, directory string) (stage string, manifest Manifest, resultErr error) {
	manifest, err := readManifest(path)
	if err != nil {
		return "", Manifest{}, err
	}
	if err := noSidecars(path); err != nil {
		return "", Manifest{}, err
	}
	source, err := openPrivate(path)
	if err != nil {
		return "", Manifest{}, err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return "", Manifest{}, err
	}
	if info.Size() != manifest.Size {
		return "", Manifest{}, fmt.Errorf("backup size does not match manifest")
	}
	file, err := os.CreateTemp(directory, ".routeforge-restore-*.db")
	if err != nil {
		return "", Manifest{}, err
	}
	created := file.Name()
	defer func() {
		file.Close()
		if resultErr != nil {
			removeStage(created)
		}
	}()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, hash), contextReader{ctx, io.LimitReader(source, manifest.Size+1)})
	if err != nil {
		return "", Manifest{}, err
	}
	if n != manifest.Size || hex.EncodeToString(hash.Sum(nil)) != manifest.SHA256 {
		return "", Manifest{}, fmt.Errorf("backup checksum does not match manifest")
	}
	if err := file.Close(); err != nil {
		return "", Manifest{}, err
	}
	db, err := openDatabase(ctx, created, true)
	if err != nil {
		return "", Manifest{}, err
	}
	defer closeDatabase(db)
	if err := checkDatabase(db); err != nil {
		return "", Manifest{}, err
	}
	actual, err := databaseMetadata(db)
	if err != nil {
		return "", Manifest{}, err
	}
	if actual.SchemaVersion != manifest.SchemaVersion || actual.Generation != manifest.Generation || !reflect.DeepEqual(actual.Tables, manifest.Tables) || !reflect.DeepEqual(actual.SecretKeyIDs, manifest.SecretKeyIDs) {
		return "", Manifest{}, fmt.Errorf("backup metadata does not match manifest")
	}
	return created, manifest, nil
}

// Only private paths returned by CreateTemp are accepted here, never user paths.
func removeStage(path string) {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		os.Remove(path + suffix)
	}
}
