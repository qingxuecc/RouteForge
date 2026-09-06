package store

import (
	"errors"
	"strings"

	gormsqlite "github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var ErrGenerationConflict = errors.New("generation conflict")
var ErrNotFound = errors.New("not found")
var ErrChangeSetStateConflict = errors.New("changeset state conflict")
var ErrActiveChangeSet = errors.New("another changeset is active")
var ErrConfirmationExpired = errors.New("changeset confirmation deadline expired")
var ErrSessionMismatch = errors.New("changeset belongs to another management session")
var ErrAlreadyInitialized = errors.New("administrator account is already initialized")
var ErrCredentialConflict = errors.New("administrator credentials changed concurrently")
var ErrDefaultSegment = errors.New("the default LAN segment cannot be deleted")

type SQLiteRepository struct{ db *gorm.DB }

// OpenSQLite creates the project's GORM connection with a pure-Go SQLite
// dialect. Serializing the connection is intentional: configuration writes
// are short transactions and must not race around the generation guard.
func OpenSQLite(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(gormsqlite.Open(withSQLitePragmas(dsn)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db, nil
}

func withSQLitePragmas(dsn string) string {
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	return dsn + separator + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
}

func NewSQLiteRepository(db *gorm.DB) *SQLiteRepository { return &SQLiteRepository{db: db} }
