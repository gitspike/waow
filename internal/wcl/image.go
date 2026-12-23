package wcl

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ImageHost has the pictures that the Warcraft Logs site shows. It needs no key.
var ImageHost = "https://assets.rpglogs.com/img/warcraft/"

var imagePath = regexp.MustCompile(`^(abilities|bosses)/[a-z0-9_-]+\.jpg$`)

// Image gives a JPEG from the image host, such as "bosses/3347-icon.jpg". It keeps a copy in
// <cache>/images, so each picture is read once. The path is checked because it comes from a log.
func Image(cacheDir, path string) ([]byte, error) {
	path = strings.ToLower(path)
	if !imagePath.MatchString(path) {
		return nil, Errorf("not an image path: %q", path)
	}
	file := filepath.Join(cacheDir, "images", strings.ReplaceAll(path, "/", "_"))
	if b, err := os.ReadFile(file); err == nil {
		return b, nil
	}
	c := http.Client{Timeout: 4 * time.Second}
	r, err := c.Get(ImageHost + path)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<18))
	if err != nil {
		return nil, err
	}
	if r.StatusCode != http.StatusOK || !bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) {
		return nil, Errorf("no image at %s (HTTP %d)", path, r.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err == nil {
		_ = os.WriteFile(file, b, 0o644)
	}
	return b, nil
}
