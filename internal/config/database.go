package config

// ProtocolMySQL and ProtocolPostgres are database servers reached with a
// SQL console: their host fields are the address and login, and the
// database is the schema it opens on.
const (
	ProtocolMySQL    = "mysql"
	ProtocolPostgres = "postgres"
)

// DatabaseSettings are the fields of a database host besides its address
// and login: the database to open.
type DatabaseSettings struct {
	Name string `json:"name,omitempty"`
}

// IsMySQL, IsPostgres and IsDatabase tell what kind of host h is; false
// for nil.
func (h *Host) IsMySQL() bool    { return h != nil && h.Protocol == ProtocolMySQL }
func (h *Host) IsPostgres() bool { return h != nil && h.Protocol == ProtocolPostgres }
func (h *Host) IsDatabase() bool { return h.IsMySQL() || h.IsPostgres() }

// DatabaseConfig is the host's database settings.
func (h *Host) DatabaseConfig() DatabaseSettings {
	if h == nil || h.Database == nil {
		return DatabaseSettings{}
	}
	return *h.Database
}

// DatabaseName is the database the console opens.
func (h *Host) DatabaseName() string { return h.DatabaseConfig().Name }

// DatabasePort is the server's port, its protocol's default when unset.
func (h *Host) DatabasePort() int {
	if h == nil || h.Port == 0 {
		if h != nil && h.IsPostgres() {
			return 5432
		}
		return 3306
	}
	return h.Port
}
