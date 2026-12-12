// Command fileurlmigrate converts legacy /static/files/ references to local://.
// It is read-only by default and writes a JSON backup before an applied migration.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
)

const (
	legacyPrefix = "/static/files/"
	localPrefix  = "local://"
)

var legacyReferencePattern = regexp.MustCompile(`(?:^|[\s"'(=])/static/files/[^\s"'<>),]+`)

type target struct {
	table     string
	column    string
	condition string
	args      []any
}

var targets = []target{
	{table: "file_assets", column: "url"},
	{table: "catalog_categories", column: "image_url"},
	{table: "catalog_product_images", column: "url"},
	{table: "catalog_product_translations", column: "description"},
	{table: "content_entries", column: "cover_image"},
	{table: "content_entries", column: "body"},
	{table: "salespeople", column: "avatar"},
	{table: "seo_page_metas", column: "og_image"},
	{table: "seo_page_metas", column: "structured_data"},
	{table: "marketing_templates", column: "body"},
	{table: "marketing_campaigns", column: "body"},
	{table: "admin_settings", column: "value", condition: " AND `key` IN (?, ?)", args: []any{"homepage.gallery.images", "homepage.gallery.videos"}},
}

type backupFile struct {
	CreatedAt    time.Time     `json:"created_at"`
	Database     string        `json:"database"`
	LegacyPrefix string        `json:"legacy_prefix"`
	NewPrefix    string        `json:"new_prefix"`
	Rows         []backupEntry `json:"rows"`
}

type backupEntry struct {
	Table    string `json:"table"`
	Column   string `json:"column"`
	ID       uint64 `json:"id"`
	OldValue string `json:"old_value"`
	NewValue string `json:"new_value"`
}

func main() {
	envPath := flag.String("env", ".env", "path to the backend .env file")
	apply := flag.Bool("apply", false, "apply the migration; without this flag only a preview is printed")
	backupPath := flag.String("backup", "", "backup JSON path; default: backups/file-url-migration-<timestamp>.json")
	flag.Parse()

	if err := godotenv.Load(*envPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		fatal("load env", err)
	}
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		fatal("configuration", errors.New("MYSQL_DSN is empty"))
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		fatal("open database", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		fatal("connect database", err)
	}

	databaseName, err := currentDatabase(ctx, db)
	if err != nil {
		fatal("read database name", err)
	}
	entries, counts, err := inspect(ctx, db)
	if err != nil {
		fatal("inspect migration", err)
	}
	fmt.Printf("Database: %s\n", databaseName)
	fmt.Printf("Conversion: %s... -> %s...\n", legacyPrefix, localPrefix)
	for _, item := range counts {
		fmt.Printf("  %-42s %d row(s)\n", item.Name, item.Count)
	}
	fmt.Printf("Total: %d row(s)\n", len(entries))
	if len(entries) == 0 {
		fmt.Println("No migration is required.")
		return
	}
	if !*apply {
		fmt.Println("Preview only. Run again with --apply to write changes.")
		return
	}

	path := *backupPath
	if path == "" {
		path = filepath.Join("backups", "file-url-migration-"+time.Now().Format("20060102-150405")+".json")
	}
	backup := backupFile{CreatedAt: time.Now(), Database: databaseName, LegacyPrefix: legacyPrefix, NewPrefix: localPrefix, Rows: entries}
	if err := writeBackup(path, backup); err != nil {
		fatal("write backup", err)
	}
	if err := migrate(ctx, db, entries); err != nil {
		fatal("apply migration", err)
	}
	fmt.Printf("Migration completed. Backup: %s\n", path)
}

type targetCount struct {
	Name  string
	Count int
}

func inspect(ctx context.Context, db *sql.DB) ([]backupEntry, []targetCount, error) {
	entries := make([]backupEntry, 0)
	counts := make([]targetCount, 0)
	for _, item := range targets {
		exists, err := columnExists(ctx, db, item.table, item.column)
		if err != nil {
			return nil, nil, err
		}
		if !exists {
			continue
		}
		query := fmt.Sprintf("SELECT `id`, `%s` FROM `%s` WHERE `%s` LIKE ?%s ORDER BY `id`", item.column, item.table, item.column, item.condition)
		args := append([]any{"%" + legacyPrefix + "%"}, item.args...)
		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, nil, fmt.Errorf("query %s.%s: %w", item.table, item.column, err)
		}
		count := 0
		for rows.Next() {
			var id uint64
			var oldValue sql.NullString
			if err := rows.Scan(&id, &oldValue); err != nil {
				rows.Close()
				return nil, nil, err
			}
			if !oldValue.Valid {
				continue
			}
			newValue := convert(oldValue.String)
			if newValue != oldValue.String {
				entries = append(entries, backupEntry{Table: item.table, Column: item.column, ID: id, OldValue: oldValue.String, NewValue: newValue})
				count++
			}
		}
		if err := rows.Close(); err != nil {
			return nil, nil, err
		}
		if count > 0 {
			counts = append(counts, targetCount{Name: item.table + "." + item.column, Count: count})
		}
	}
	return entries, counts, nil
}

func columnExists(ctx context.Context, db *sql.DB, table, column string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`, table, column).Scan(&count)
	return count > 0, err
}

func currentDatabase(ctx context.Context, db *sql.DB) (string, error) {
	var name string
	err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&name)
	return name, err
}

func convert(value string) string {
	return legacyReferencePattern.ReplaceAllStringFunc(value, func(match string) string {
		index := strings.Index(match, legacyPrefix)
		return match[:index] + localPrefix + match[index+len(legacyPrefix):]
	})
}

func writeBackup(path string, backup backupFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func migrate(ctx context.Context, db *sql.DB, entries []backupEntry) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, entry := range entries {
		query := fmt.Sprintf("UPDATE `%s` SET `%s` = ? WHERE `id` = ? AND `%s` = ?", entry.Table, entry.Column, entry.Column)
		result, err := tx.ExecContext(ctx, query, entry.NewValue, entry.ID, entry.OldValue)
		if err != nil {
			return fmt.Errorf("update %s.%s id=%d: %w", entry.Table, entry.Column, entry.ID, err)
		}
		rows, err := result.RowsAffected()
		if err != nil || rows != 1 {
			return fmt.Errorf("update %s.%s id=%d affected %d rows; data changed during migration", entry.Table, entry.Column, entry.ID, rows)
		}
	}
	return tx.Commit()
}

func fatal(step string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", step, err)
	os.Exit(1)
}
