package mermaid

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
)

// Cache renders mermaid diagrams through a persistent on-disk cache keyed
// by a hash of everything the output depends on: the diagram source, the
// embedded mmdc config, and the mmdc version.
type Cache struct {
	Dir string

	mmdcVersion string
	probed      bool
}

// version lazily runs `mmdc --version` once per cache.
func (c *Cache) version() (string, error) {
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
