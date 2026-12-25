package api

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/ewilazarus/chyron/internal/files"
)

// Token returns the password for other machines, and makes one the first time.
func Token(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if token := strings.TrimSpace(string(b)); len(token) >= 16 {
		return token, nil
	}
	return ReplaceToken(path)
}

// ReplaceToken makes a new password. The old one stops working.
func ReplaceToken(path string) (string, error) {
	token := rand.Text()
	if err := files.Write(path, []byte(token+"\n")); err != nil {
		return "", err
	}
	return token, nil
}
