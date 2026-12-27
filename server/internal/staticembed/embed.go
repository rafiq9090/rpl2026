package staticembed

import (
	"bytes"
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

func FS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return distFS
	}
	return sub
}

// SplitIndexHTML splits index.html around <!--OG_META_PLACEHOLDER--> once at startup.
func SplitIndexHTML() (prefix, suffix []byte) {
	raw, err := fs.ReadFile(FS(), "index.html")
	if err != nil {
		return []byte("<!doctype html><html><head>"), []byte("</head><body><div id='root'></div></body></html>")
	}
	marker := []byte("<!--OG_META_PLACEHOLDER-->")
	idx := bytes.Index(raw, marker)
	if idx < 0 {
		return raw, nil
	}
	return raw[:idx], raw[idx+len(marker):]
}
