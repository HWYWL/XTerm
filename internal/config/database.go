package config

// The database servers reached with a SQL console: their host fields are
// the address and login, and DatabaseSettings.Name is the database or
// schema it opens on.
const (
	ProtocolMySQL     = "mysql" // MySQL and MariaDB
	ProtocolTiDB      = "tidb"
	ProtocolOceanBase = "oceanbase"
	ProtocolPostgres  = "postgres"
	ProtocolSQLServer = "sqlserver"
	ProtocolOracle    = "oracle"
	ProtocolSQLite    = "sqlite"
	ProtocolPresto    = "presto"
	ProtocolHive      = "hive"
	ProtocolMongo     = "mongodb"
)

// DatabaseSettings are the fields of a database host besides its address
// and login: the database to open, and any extra connection parameters.
type DatabaseSettings struct {
	Name string `json:"name,omitempty"`
	// Params are the driver's own connection parameters, as key=value
	// pairs joined by &, added to the connection string.
	Params string `json:"params,omitempty"`
}

// IsMySQL and IsPostgres tell whether h speaks their SQL dialect: MySQL
// and MariaDB, TiDB and OceanBase say MySQL; PostgreSQL and the others
// that follow it say PostgreSQL.
func (h *Host) IsMySQL() bool {
	if h == nil {
		return false
	}
	switch h.Protocol {
	case ProtocolMySQL, ProtocolTiDB, ProtocolOceanBase:
		return true
	}
	return false
}

func (h *Host) IsPostgres() bool { return h != nil && h.Protocol == ProtocolPostgres }

func (h *Host) IsSQLServer() bool { return h != nil && h.Protocol == ProtocolSQLServer }
func (h *Host) IsOracle() bool    { return h != nil && h.Protocol == ProtocolOracle }
func (h *Host) IsSQLite() bool    { return h != nil && h.Protocol == ProtocolSQLite }
func (h *Host) IsPresto() bool    { return h != nil && h.Protocol == ProtocolPresto }
func (h *Host) IsHive() bool      { return h != nil && h.Protocol == ProtocolHive }
func (h *Host) IsMongo() bool     { return h != nil && h.Protocol == ProtocolMongo }

// IsDatabase tells whether h is a database host.
func (h *Host) IsDatabase() bool {
	return h.IsMySQL() || h.IsPostgres() || h.IsSQLServer() || h.IsOracle() ||
		h.IsSQLite() || h.IsPresto() || h.IsHive() || h.IsMongo()
}

// DatabaseConfig is the host's database settings.
func (h *Host) DatabaseConfig() DatabaseSettings {
	if h == nil || h.Database == nil {
		return DatabaseSettings{}
	}
	return *h.Database
}

// DatabaseName is the database the console opens.
func (h *Host) DatabaseName() string { return h.DatabaseConfig().Name }

// DatabaseParams are the host's extra connection parameters.
func (h *Host) DatabaseParams() string { return h.DatabaseConfig().Params }

// DatabasePort is the server's port, its engine's default when unset.
func (h *Host) DatabasePort() int {
	if h == nil {
		return 3306
	}
	if h.Port != 0 {
		return h.Port
	}
	return DatabaseDefaultPort(h.Protocol)
}

// DatabaseDefaultPort is the port a database engine listens on until the
// user gives another.
func DatabaseDefaultPort(protocol string) int {
	switch protocol {
	case ProtocolPostgres:
		return 5432
	case ProtocolSQLServer:
		return 1433
	case ProtocolTiDB:
		return 4000
	case ProtocolOceanBase:
		return 2881
	case ProtocolOracle:
		return 1521
	case ProtocolSQLite:
		return 0
	case ProtocolPresto:
		return 8080
	case ProtocolHive:
		return 10000
	case ProtocolMongo:
		return 27017
	default:
		return 3306
	}
}
