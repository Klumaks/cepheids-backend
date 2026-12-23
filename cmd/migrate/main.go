package main

import (
	"fmt"
	"log"

	"cepheids-backend/internal/app/ds"
	"cepheids-backend/internal/app/dsn"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	_ = godotenv.Load()
	db, err := gorm.Open(postgres.Open(dsn.FromEnv()), &gorm.Config{})
	if err != nil {
		log.Fatal("failed to connect database: ", err)
	}
	if err := db.Transaction(migrateCepheids); err != nil {
		log.Fatal(err)
	}
	log.Println("Cepheid schema migrated")
}

func migrateCepheids(tx *gorm.DB) error {
	if tx.Migrator().HasTable(&ds.SpectralClass{}) {
		if err := enforceCepheidFields(tx); err != nil {
			return err
		}
	}
	if err := tx.AutoMigrate(&ds.User{}, &ds.SpectralClass{}, &ds.Like{}); err != nil {
		return err
	}
	// Fail on existing duplicates rather than remove any user's data.
	if err := tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_spectral_class_observer_draft ON spectral_classes (creator_id) WHERE status = 'draft'").Error; err != nil {
		return fmt.Errorf("cannot enforce one draft per observer; inspect existing duplicate drafts: %w", err)
	}
	for _, statement := range []string{
		"CREATE INDEX IF NOT EXISTS idx_cepheid_published_slope ON spectral_classes (pl_slope) WHERE status = 'published'",
		"CREATE INDEX IF NOT EXISTS idx_cepheid_published_intercept ON spectral_classes (pl_intercept) WHERE status = 'published'",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func enforceCepheidFields(tx *gorm.DB) error {
	if err := tx.Exec("LOCK TABLE spectral_classes IN ACCESS EXCLUSIVE MODE").Error; err != nil {
		return err
	}
	var missingCreatedAt bool
	if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM spectral_classes WHERE created_at IS NULL)").Scan(&missingCreatedAt).Error; err != nil {
		return err
	}
	if missingCreatedAt {
		return fmt.Errorf("cannot enforce created_at NOT NULL: spectral_classes contains rows without a creation timestamp")
	}
	if err := tx.Exec(`
		UPDATE spectral_classes
		SET image_key = COALESCE(image_key, ''), video_key = COALESCE(video_key, '')
		WHERE image_key IS NULL OR video_key IS NULL
	`).Error; err != nil {
		return err
	}
	return tx.Exec(`
		ALTER TABLE spectral_classes
			ALTER COLUMN image_key SET DEFAULT '',
			ALTER COLUMN image_key SET NOT NULL,
			ALTER COLUMN video_key SET DEFAULT '',
			ALTER COLUMN video_key SET NOT NULL,
			ALTER COLUMN created_at SET NOT NULL
	`).Error
}
