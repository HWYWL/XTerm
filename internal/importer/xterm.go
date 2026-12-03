package importer

import (
	"path/filepath"
	"strings"

	"finallyshell/internal/config"
)

// XTerm is the JSON file the app exports its connections to: the document
// hosts.json holds, with its folders and live hosts, and no passwords
// (the credential store keeps those).
const XTerm Kind = "xterm"

var xtermReader = &Reader{Kind: XTerm, Extensions: []string{"json"}, Read: ReadXTerm}

// ReadXTerm reads an export of the app's own connections.
func ReadXTerm(path string) (*Source, error) {
	text, err := ReadText(path)
	if err != nil {
		return nil, err
	}
	store, _, err := config.ParseHosts([]byte(text))
	if err != nil {
		return nil, err
	}
	src := &Source{Kind: XTerm, Path: path}
	byID := make(map[string]*config.Folder, len(store.Folders))
	for _, f := range store.Folders {
		byID[f.ID] = f
	}
	paths := map[string][]string{}
	var folderPath func(id string) []string
	folderPath = func(id string) []string {
		if p, ok := paths[id]; ok {
			return p
		}
		f := byID[id]
		if f == nil {
			return nil
		}
		p := append(folderPath(f.Parent), strings.TrimSpace(f.Name))
		paths[id] = p
		return p
	}
	file := filepath.Base(path)
	for _, h := range store.Hosts {
		if h.Deleted() {
			continue
		}
		host := *h
		host.ID, host.Folder = "", ""
		src.Entries = append(src.Entries, &Entry{File: At(file, 0), Host: &host, Folder: folderPath(h.Folder)})
	}
	if len(src.Entries) == 0 {
		return nil, ErrNoConnections
	}
	sortSource(src)
	return src, nil
}
