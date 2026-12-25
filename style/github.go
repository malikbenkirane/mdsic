package style

import (
	_ "embed"
)

//go:embed github-markdown.css
var Github string

// Mermaid is the committed classic-script IIFE rendering fenced
// mermaid diagrams client-side at view time (see style/bundle/README.md
// for the build recipe and version pins).
//
//go:embed mermaid-bundle-12.3.0.js
var Mermaid string
