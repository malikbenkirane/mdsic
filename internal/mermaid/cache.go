package mermaid

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Cache renders mermaid diagrams through a persistent on-disk cache keyed
// by a hash of everything the output depends on: the diagram source, the
// embedded mmdc config, and the mmdc version.
type Cache struct {
	Dir string

	mmdcVersion string
	probed      bool
	probeMu     sync.Mutex
}

// version lazily runs `mmdc --version` once per cache.
func (c *Cache) version() (string, error) {
	c.probeMu.Lock()
	defer c.probeMu.Unlock()
	if c.probed {
		return c.mmdcVersion, nil
	}
	var out bytes.Buffer
	cmd := exec.Command("mmdc", "--version")
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("mermaid cache: probe mmdc version: %w", err)
	}
	c.mmdcVersion = strings.TrimSpace(out.String())
	c.probed = true
	return c.mmdcVersion, nil
}

// Key hashes code, the embedded config, and the mmdc version.
func (c *Cache) Key(code []byte) (string, error) {
	version, err := c.version()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write(code)
	h.Write([]byte{0})
	h.Write(config)
	h.Write([]byte{0})
	h.Write([]byte(version))
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Lookup returns the cached SVG for key; empty files count as misses.
// Leftover tmp-*.svg files (interrupted stores) are never served.
func (c *Cache) Lookup(key string) ([]byte, bool) {
	if strings.HasPrefix(key, "tmp-") {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(c.Dir, key+".svg"))
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, true
}

// Store writes svg into the cache atomically: a temp file in the same
// directory, then a rename over <key>.svg. Concurrent writers may duplicate
// the work; identical source under an identical key produces identical
// bytes, so last-writer-wins is safe.
func (c *Cache) Store(key string, svg []byte) error {
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return fmt.Errorf("mermaid cache: mkdir %s: %w", c.Dir, err)
	}
	tmp, err := os.CreateTemp(c.Dir, "tmp-*.svg")
	if err != nil {
		return fmt.Errorf("mermaid cache: temp file: %w", err)
	}
	name := tmp.Name()
	defer func() {
		err = os.Remove(name)
	}()
	if _, err = tmp.Write(svg); err != nil {
		return fmt.Errorf("mermaid cache: write: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("mermaid cache: close: %w", err)
	}
	if err = os.Rename(name, filepath.Join(c.Dir, key+".svg")); err != nil {
		return fmt.Errorf("mermaid cache: rename: %w", err)
	}
	return err
}

// CompileCached renders code through the cache. ignore skips lookup and
// store but still returns the key (workspace filenames stay hash-named).
// Failures (*Failure) are returned untouched and nothing is stored: a fixed
// source or fixed environment must succeed on the next run without ceremony.
func (c *Cache) CompileCached(code []byte, ignore bool) (key string, svg []byte, err error) {
	key, err = c.Key(code)
	if err != nil {
		return "", nil, err
	}
	if !ignore {
		if b, ok := c.Lookup(key); ok {
			return key, b, nil
		}
	 fmt.Fprintf(os.Stderr, "DBG-CC miss\n")
	}
	var buf bytes.Buffer
	if err := Compile(bytes.NewReader(code), &buf); err != nil {
		return "", nil, err
	}
	svg = buf.Bytes()
	if !ignore {
		if stErr := c.Store(key, svg); stErr != nil {
			return key, svg, fmt.Errorf("mermaid cache: store: %w", stErr)
		}
	}
	return key, svg, nil
}

// UserDir returns the shared cache location: os.UserCacheDir()/mdsic/mermaid.
// Not test-redirectable on macOS — tests inject Cache.Dir instead.
func UserDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("mermaid cache: resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "mdsic", "mermaid"), nil
}

// Prune deletes every regular file in dir and returns how many it removed
// and how many bytes they held. Subdirectories are skipped; a missing dir
// is a no-op.
func Prune(dir string) (n int, size int64, err error) {
	entries, derr := os.ReadDir(dir)
	if os.IsNotExist(derr) {
		return 0, 0, nil
	}
	if derr != nil {
		return 0, 0, fmt.Errorf("mermaid cache: prune %s: %w", dir, derr)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, iErr := e.Info()
		if iErr != nil {
			return n, size, fmt.Errorf("mermaid cache: prune stat %s: %w", e.Name(), iErr)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if rErr := os.Remove(filepath.Join(dir, e.Name())); rErr != nil {
			return n, size, fmt.Errorf("mermaid cache: prune remove %s: %w", e.Name(), rErr)
		}
		n++
		size += info.Size()
	}
	return n, size, nil
}
