// Package releases is a small store for files that are handed out, above all
// the builds of the phone app: anyone may download, only the upload key may
// write, and only an admin sees the key or deletes.
package releases

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"home-v4/backend/services/db"
	"home-v4/backend/services/storage"
)

//go:embed schema.sql
var Schema string

const (
	area        = "public"
	maxName     = 120
	maxFileSize = 512 * 1024 * 1024
	maxTotal    = 4 * 1024 * 1024 * 1024
	maxFiles    = 200
	idBytes     = 8
	keyBytes    = 16
)

var (
	ErrInvalidName = errors.New("invalid file name")
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("wrong upload key")
	ErrTooLarge    = errors.New("file too large")
	ErrFull        = errors.New("store full")
)

type File struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	CreatedAt   string `json:"created_at"`
	Downloads   int64  `json:"downloads"`
}

func cleanName(raw string) string {
	name := path.Base(strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/")))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == '/' || r == 0x7f {
			return -1
		}
		return r
	}, name)

	if name == "." || name == ".." {
		return ""
	}
	if utf8.RuneCountInString(name) > maxName {
		runes := []rune(name)
		name = string(runes[len(runes)-maxName:])
	}

	return name
}

func List() ([]File, error) {
	rows, err := db.DB.Query(
		`SELECT id, name, size, content_type, created_at, downloads
			FROM public_files ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := []File{}
	for rows.Next() {
		var file File
		if err := rows.Scan(&file.ID, &file.Name, &file.Size, &file.ContentType,
			&file.CreatedAt, &file.Downloads); err != nil {
			return nil, err
		}
		files = append(files, file)
	}

	return files, rows.Err()
}

func usage() (count, bytes int64, err error) {
	err = db.DB.QueryRow(
		"SELECT count(*), coalesce(sum(size), 0) FROM public_files",
	).Scan(&count, &bytes)

	return count, bytes, err
}

func Open(id string) (*File, *os.File, error) {
	var file File

	err := db.DB.QueryRow(
		`SELECT id, name, size, content_type, created_at, downloads
			FROM public_files WHERE id = ?`, id,
	).Scan(&file.ID, &file.Name, &file.Size, &file.ContentType,
		&file.CreatedAt, &file.Downloads)
	if err != nil {
		return nil, nil, ErrNotFound
	}

	handle, err := storage.Open(path.Join(area, id))
	if err != nil {
		return nil, nil, ErrNotFound
	}

	if _, err := db.DB.Exec(
		"UPDATE public_files SET downloads = downloads + 1 WHERE id = ?", id,
	); err != nil {
		handle.Close()
		return nil, nil, err
	}

	return &file, handle, nil
}

// Upload stores a file under the upload key. A name that is already there is
// replaced, so publishing the same build again does not leave two of it.
func Upload(key, name string, body io.Reader) (*File, error) {
	if ok, err := keyMatches(key); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}

	clean := cleanName(name)
	if clean == "" {
		return nil, ErrInvalidName
	}

	count, used, err := usage()
	if err != nil {
		return nil, err
	}
	if count >= maxFiles || used >= maxTotal {
		return nil, ErrFull
	}

	raw := make([]byte, idBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(raw)

	room := min(maxTotal-used, int64(maxFileSize))
	counted := &countingReader{reader: io.LimitReader(body, room+1), limit: room}
	if err := storage.Write(path.Join(area, id), counted); err != nil {
		storage.Remove(path.Join(area, id))
		return nil, err
	}
	if counted.over {
		storage.Remove(path.Join(area, id))
		return nil, ErrTooLarge
	}

	file := File{
		ID:          id,
		Name:        clean,
		Size:        counted.read,
		ContentType: contentType(clean),
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	if _, err := db.DB.Exec(
		`INSERT INTO public_files (id, name, size, content_type, created_at)
			VALUES (?, ?, ?, ?, ?)`,
		file.ID, file.Name, file.Size, file.ContentType, file.CreatedAt,
	); err != nil {
		storage.Remove(path.Join(area, id))
		return nil, err
	}

	replaceOlder(file.ID, file.Name)
	return &file, nil
}

// replaceOlder drops earlier files of the same name. It runs after the new
// one is stored, so a failed upload never costs the previous file.
func replaceOlder(keep, name string) {
	rows, err := db.DB.Query("SELECT id FROM public_files WHERE name = ? AND id != ?", name, keep)
	if err != nil {
		return
	}

	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()

	for _, id := range ids {
		Delete(id)
	}
}

func Delete(id string) error {
	result, err := db.DB.Exec("DELETE FROM public_files WHERE id = ?", id)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}

	return storage.Remove(path.Join(area, id))
}

func contentType(name string) string {
	if strings.EqualFold(path.Ext(name), ".apk") {
		return "application/vnd.android.package-archive"
	}
	if found := mime.TypeByExtension(strings.ToLower(path.Ext(name))); found != "" {
		return found
	}

	return "application/octet-stream"
}

type countingReader struct {
	reader io.Reader
	limit  int64
	read   int64
	over   bool
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	c.read += int64(n)
	if c.read > c.limit {
		c.over = true
		return n, io.EOF
	}

	return n, err
}

// Key returns the upload key, making one the first time it is asked for.
func Key() (string, error) {
	var key string
	if err := db.DB.QueryRow(
		"SELECT upload_key FROM public_store WHERE id = 1",
	).Scan(&key); err != nil {
		return "", err
	}

	if key == "" {
		return RotateKey()
	}

	return key, nil
}

func RotateKey() (string, error) {
	raw := make([]byte, keyBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw)

	// uploads_open belonged to the public store; the release store never
	// takes a file without the key, so it is switched off for good here
	if _, err := db.DB.Exec(
		`UPDATE public_store SET upload_key = ?, uploads_open = 0,
			updated_at = datetime('now') WHERE id = 1`,
		key,
	); err != nil {
		return "", err
	}

	return key, nil
}

func keyMatches(given string) (bool, error) {
	given = strings.TrimSpace(given)
	if given == "" {
		return false, nil
	}

	key, err := Key()
	if err != nil {
		return false, err
	}

	return subtle.ConstantTimeCompare([]byte(given), []byte(key)) == 1, nil
}
