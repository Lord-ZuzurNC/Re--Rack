package db

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// MigrateBuildingNames keeps the oldest spelling of each name, gives the
// remaining buildings unused suffixes, and installs the index atomically.
func MigrateBuildingNames(gdb *gorm.DB) error {
	return gdb.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("LOCK TABLE buildings IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
				return err
			}
		}
		const index = "idx_buildings_name_folded"
		if tx.Migrator().HasIndex("buildings", index) {
			return nil
		}
		var duplicates []struct {
			ID   uint
			Name string
		}
		if err := tx.Raw(`
			SELECT id, name FROM (
				SELECT id, name, row_number() OVER (PARTITION BY lower(trim(name)) ORDER BY id) AS copy
				FROM buildings
			) AS ranked WHERE copy > 1 ORDER BY id
		`).Scan(&duplicates).Error; err != nil {
			return err
		}
		for _, b := range duplicates {
			for n := 2; ; n++ {
				name := fmt.Sprintf("%s (%d)", strings.TrimSpace(b.Name), n)
				var found int64
				if err := tx.Table("buildings").Where("lower(trim(name)) = lower(trim(?))", name).Count(&found).Error; err != nil {
					return err
				}
				if found != 0 {
					continue
				}
				if err := tx.Table("buildings").Where("id = ?", b.ID).Update("name", name).Error; err != nil {
					return err
				}
				break
			}
		}
		return tx.Exec("CREATE UNIQUE INDEX " + index + " ON buildings (lower(trim(name)))").Error
	})
}
