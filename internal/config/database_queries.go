package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// DatabaseQueriesFile is where the database console keeps the query tabs
// and their SQL after the app quits: databasequeries.json in Dir(), keyed
// by host ID. It is this device's own.
const DatabaseQueriesFile = "databasequeries.json"

// DatabaseQueryTab is one query tab as it was left: its name, its SQL and
// the page size, with the object its definition belongs to, if any.
type DatabaseQueryTab struct {
	Name       string `json:"name,omitempty"`
	SQL        string `json:"sql,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	ObjectKind int    `json:"objectKind,omitempty"`
	ObjectName string `json:"objectName,omitempty"`
}

// DatabaseQueryTabs is a connection's query tabs and the one chosen.
type DatabaseQueryTabs struct {
	Tabs   []DatabaseQueryTab `json:"tabs,omitempty"`
	Active int                `json:"active,omitempty"`
}

func databaseQueriesPath() string { return filepath.Join(Dir(), DatabaseQueriesFile) }

// LoadDatabaseQueries reads the database console's tabs: an empty map
// when there is no file yet.
func LoadDatabaseQueries() (map[string]DatabaseQueryTabs, error) {
	data, err := os.ReadFile(databaseQueriesPath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]DatabaseQueryTabs{}, nil
	}
	if err != nil {
		return map[string]DatabaseQueryTabs{}, err
	}
	out := map[string]DatabaseQueryTabs{}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]DatabaseQueryTabs{}, err
	}
	return out, nil
}

// SaveDatabaseQueries writes the tabs, replacing the file at once.
func SaveDatabaseQueries(tabs map[string]DatabaseQueryTabs) error {
	data, err := json.MarshalIndent(tabs, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(databaseQueriesPath(), data)
}
