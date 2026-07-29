package api

import (
	_ "embed"
)

//go:embed ui/index.html
var html_home []byte

//go:embed ui/preview.html
var preview_home []byte

//go:embed ui/filehelper.html
var filehelper_home []byte

//go:embed ui/library.html
var library_home []byte

//go:embed ui/library.css
var library_css []byte

//go:embed ui/library.js
var library_js []byte

type Assets struct {
	HTMLHome       []byte
	HTMLPreview    []byte
	HTMLFilehelper []byte
	HTMLLibrary    []byte
	CSSLibrary     []byte
	JSLibrary      []byte
}

var files = &Assets{
	HTMLHome:       html_home,
	HTMLPreview:    preview_home,
	HTMLFilehelper: filehelper_home,
	HTMLLibrary:    library_home,
	CSSLibrary:     library_css,
	JSLibrary:      library_js,
}
