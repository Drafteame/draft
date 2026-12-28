package connect

import "time"

// ConnConfig is the top-level structure of the YAML config file (~/.draft/dbconnect.yml).
type ConnConfig struct {
	Defaults     map[string]DefaultConfig  `yaml:"defaults"`
	Environments map[string]EnvConfig      `yaml:"environments"`
	Connections  map[string]ConnTypeConfig `yaml:"connections"`
}

// DefaultConfig holds per-type defaults (e.g. remote port).
type DefaultConfig struct {
	RemotePort int `yaml:"remote_port"`
}

// EnvConfig holds the bastion and cluster suffixes for one environment.
type EnvConfig struct {
	Bastion  BastionConfig  `yaml:"bastion"`
	Clusters ClustersConfig `yaml:"clusters"`
}

// BastionConfig holds the SSM bastion access parameters.
type BastionConfig struct {
	Target  string `yaml:"target"`
	Profile string `yaml:"profile"`
	Region  string `yaml:"region"`
}

// ClustersConfig holds the host-suffix fragments for each engine in one environment.
type ClustersConfig struct {
	RDS   string `yaml:"rds"`
	Cache string `yaml:"cache"`
	// CacheServerless is the host suffix for ElastiCache Serverless caches,
	// e.g. "6erhpv.serverless.use2.cache.amazonaws.com".
	CacheServerless string `yaml:"cache_serverless"`
	DocDB           string `yaml:"docdb"`
}

// ConnTypeConfig holds the instance list for one DB type.
type ConnTypeConfig struct {
	Instances []ServiceConfig `yaml:"instances"`
}

// ServiceConfig is a single instance entry inside a DB type.
// LocalPorts maps environment name → local port, e.g. {"dev": 56000, "prod": 56011}.
// Serverless marks a Redis instance as ElastiCache Serverless in every environment (only valid for redis).
// MemoryDB marks a Redis instance as a MemoryDB cluster in every environment (only valid for redis):
// its host, port and ACL user are read from its connection secret when the tunnel starts.
type ServiceConfig struct {
	Name       string         `yaml:"name"`
	Serverless bool           `yaml:"serverless"`
	MemoryDB   bool           `yaml:"memorydb"`
	LocalPorts map[string]int `yaml:"local_ports"`
}

// isServerlessRedis reports whether the instance is an ElastiCache Serverless redis.
func (s ServiceConfig) isServerlessRedis(dbType string) bool {
	return dbType == "redis" && s.Serverless
}

// isMemoryDB reports whether the instance is a MemoryDB cluster.
func (s ServiceConfig) isMemoryDB(dbType string) bool {
	return dbType == "redis" && s.MemoryDB
}

// kind labels the instance in list: "serverless", "memorydb" or "-".
func (s ServiceConfig) kind(dbType string) string {
	switch {
	case s.isServerlessRedis(dbType):
		return "serverless"
	case s.isMemoryDB(dbType):
		return "memorydb"
	default:
		return "-"
	}
}

// ResolvedConnection contains all values needed to open an SSM tunnel,
// computed at runtime from (dbType, name) where name = "{service}-{env}".
type ResolvedConnection struct {
	DBType     string
	Name       string // full CLI name, e.g. "turbo-dev"
	Service    string // e.g. "turbo"
	Env        string // "dev" or "prod"
	Bastion    BastionConfig
	Host       string
	RemotePort int
	LocalPort  int
	Serverless bool // true for ElastiCache Serverless redis instances (TLS required)
	// MemoryDB is true for MemoryDB clusters (TLS and, unless open-access, an
	// ACL user required). Host and RemotePort are only known once
	// resolveMemoryDB has read Secret.
	MemoryDB bool
	Secret   string // MemoryDB connection secret, e.g. "memorydb-osb-validation-state-dev"
}

// RuntimeState holds the persisted state of active tunnels.
type RuntimeState struct {
	Connections map[string]RuntimeEntry `json:"connections"`
}

// RuntimeEntry holds runtime metadata for an active tunnel.
type RuntimeEntry struct {
	DBType     string    `json:"db_type"`
	Name       string    `json:"name"`
	Env        string    `json:"env"`
	PID        int       `json:"pid"`
	LocalPort  int       `json:"local_port"`
	RemotePort int       `json:"remote_port"`
	Host       string    `json:"host"`
	StartedAt  time.Time `json:"started_at"`
	IAMUser    string    `json:"iam_user,omitempty"`
}

// runtimeKey builds the state map key for a given type+name.
func runtimeKey(dbType, name string) string {
	return dbType + ":" + name
}
