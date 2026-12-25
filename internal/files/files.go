// Package files reads and writes the app's small JSON files.
package files

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// WriteJSON replaces the file in one step, so a crash can't leave half of it.
func WriteJSON(path string, v any) error {
	data, err := JSON(v)
	if err != nil {
		return err
	}
	return Write(path, data)
}

// JSON is v as it is written to a file.
func JSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	return append(data, '\n'), err
}

// Write replaces the file in one step, and waits until it is safe from a power cut. Only the user can read it.
func Write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		dir.Sync() // the new name too; Windows can't, and doesn't need it
		dir.Close()
	}
	return nil
}

// ReadJSON fills v from the file, and leaves it alone if there is none. A file that can't be understood is
// renamed to <path>.broken; v may be half filled then.
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return errors.Join(fmt.Errorf("%s: %w; kept as %s.broken", path, err, filepath.Base(path)), os.Rename(path, path+".broken"))
	}
	return nil
}
