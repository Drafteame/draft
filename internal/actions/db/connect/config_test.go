package connect

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const testConfigYAML = `
defaults:
  postgres: { remote_port: 5432 }
  redis:    { remote_port: 6379 }
  mongo:    { remote_port: 27017 }

environments:
  dev:
    bastion: { target: i-dev, profile: dev-profile, region: us-east-2 }
    clusters:
      rds:              aaa.us-east-2.rds.amazonaws.com
      cache:            6erhpv.0001.use2.cache.amazonaws.com
      cache_serverless: 6erhpv.serverless.use2.cache.amazonaws.com
      docdb:            ccc.us-east-2.docdb.amazonaws.com
  prod:
    bastion: { target: i-prod, profile: prod-profile, region: us-east-2 }
    clusters:
      rds:   ddd.us-east-2.rds.amazonaws.com
      cache: kct7ey.0001.use2.cache.amazonaws.com
      docdb: fff.us-east-2.docdb.amazonaws.com

connections:
  postgres:
    instances:
      - name: turbo
        local_ports: { dev: 56000, prod: 56011 }
      - name: bad-pg
        serverless: true
        local_ports: { dev: 56002 }
      - name: bad-pg-memdb
        memorydb: true
        local_ports: { dev: 56003 }
  redis:
    instances:
      - name: turbo-cache
        local_ports: { dev: 56100, prod: 56101 }
      - name: api-cache
        serverless: true
        local_ports: { dev: 56150, prod: 56151 }
      - name: dev-only-cache
        serverless: true
        local_ports: { dev: 56160 }
      - name: osb-validation-state
        memorydb: true
        local_ports: { dev: 56170, prod: 56171 }
      - name: both-cache
        serverless: true
        memorydb: true
        local_ports: { dev: 56172 }
  mongo:
    instances:
      - name: main
        local_ports: { dev: 56200, prod: 56201 }
`

func loadTestConfig(t *testing.T) ConnConfig {
	t.Helper()

	var cfg ConnConfig
	require.NoError(t, yaml.Unmarshal([]byte(testConfigYAML), &cfg))

	return cfg
}

func TestResolveConnection(t *testing.T) {
	cfg := loadTestConfig(t)

	tests := []struct {
		name           string
		dbType         string
		connName       string
		wantHost       string
		wantServerless bool
		wantMemoryDB   bool
		wantSecret     string
		wantRemotePort int
		wantLocalPort  int
		wantErr        string
	}{
		{
			name:           "postgres unchanged",
			dbType:         "postgres",
			connName:       "turbo-dev",
			wantHost:       "proxy-turbo-dev-iam.proxy-aaa.us-east-2.rds.amazonaws.com",
			wantRemotePort: 5432,
			wantLocalPort:  56000,
		},
		{
			name:           "mongo unchanged",
			dbType:         "mongo",
			connName:       "main-prod",
			wantHost:       "draftea-prod-maincluster.cluster-fff.us-east-2.docdb.amazonaws.com",
			wantRemotePort: 27017,
			wantLocalPort:  56201,
		},
		{
			name:           "redis regular",
			dbType:         "redis",
			connName:       "turbo-cache-dev",
			wantHost:       "turbo-cache-dev.6erhpv.0001.use2.cache.amazonaws.com",
			wantRemotePort: 6379,
			wantLocalPort:  56100,
		},
		{
			name:           "redis serverless",
			dbType:         "redis",
			connName:       "api-cache-dev",
			wantHost:       "api-cache-dev-6erhpv.serverless.use2.cache.amazonaws.com",
			wantServerless: true,
			wantRemotePort: 6379,
			wantLocalPort:  56150,
		},
		{
			name:           "redis memorydb: host left to the secret",
			dbType:         "redis",
			connName:       "osb-validation-state-dev",
			wantMemoryDB:   true,
			wantSecret:     "memorydb-osb-validation-state-dev",
			wantRemotePort: 6379,
			wantLocalPort:  56170,
		},
		{
			name:           "redis memorydb needs no cluster suffix",
			dbType:         "redis",
			connName:       "osb-validation-state-prod",
			wantMemoryDB:   true,
			wantSecret:     "memorydb-osb-validation-state-prod",
			wantRemotePort: 6379,
			wantLocalPort:  56171,
		},
		{
			name:     "memorydb on postgres is rejected",
			dbType:   "postgres",
			connName: "bad-pg-memdb-dev",
			wantErr:  `postgres service "bad-pg-memdb" has memorydb set, but memorydb is only supported for redis`,
		},
		{
			name:     "serverless and memorydb together are rejected",
			dbType:   "redis",
			connName: "both-cache-dev",
			wantErr:  `redis service "both-cache" has both serverless and memorydb set: use only one`,
		},
		{
			name:     "redis serverless without cache_serverless",
			dbType:   "redis",
			connName: "api-cache-prod",
			wantErr:  `redis service "api-cache" is marked serverless but environments.prod.clusters.cache_serverless is not set`,
		},
		{
			name:     "redis serverless without local port reports missing port first",
			dbType:   "redis",
			connName: "dev-only-cache-prod",
			wantErr:  `no local_port defined for env "prod" in service "redis"/dev-only-cache`,
		},
		{
			name:     "serverless on postgres is rejected",
			dbType:   "postgres",
			connName: "bad-pg-dev",
			wantErr:  `postgres service "bad-pg" has serverless set, but serverless is only supported for redis`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := cfg.ResolveConnection(tt.dbType, tt.connName)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantHost, got.Host)
			assert.Equal(t, tt.wantServerless, got.Serverless)
			assert.Equal(t, tt.wantMemoryDB, got.MemoryDB)
			assert.Equal(t, tt.wantSecret, got.Secret)
			assert.Equal(t, tt.wantRemotePort, got.RemotePort)
			assert.Equal(t, tt.wantLocalPort, got.LocalPort)
		})
	}
}

func TestBuildHost(t *testing.T) {
	clusters := ClustersConfig{
		RDS:             "aaa.rds.amazonaws.com",
		Cache:           "6erhpv.0001.use2.cache.amazonaws.com",
		CacheServerless: "6erhpv.serverless.use2.cache.amazonaws.com",
		DocDB:           "ccc.docdb.amazonaws.com",
	}

	tests := []struct {
		name     string
		dbType   string
		svc      ServiceConfig
		clusters ClustersConfig
		want     string
		wantErr  bool
	}{
		{
			name:     "postgres",
			dbType:   "postgres",
			svc:      ServiceConfig{Name: "turbo"},
			clusters: clusters,
			want:     "proxy-turbo-dev-iam.proxy-aaa.rds.amazonaws.com",
		},
		{
			name:     "mongo",
			dbType:   "mongo",
			svc:      ServiceConfig{Name: "main"},
			clusters: clusters,
			want:     "draftea-dev-maincluster.cluster-ccc.docdb.amazonaws.com",
		},
		{
			name:     "redis regular",
			dbType:   "redis",
			svc:      ServiceConfig{Name: "turbo"},
			clusters: clusters,
			want:     "turbo-dev.6erhpv.0001.use2.cache.amazonaws.com",
		},
		{
			name:     "redis serverless",
			dbType:   "redis",
			svc:      ServiceConfig{Name: "api-cache", Serverless: true},
			clusters: clusters,
			want:     "api-cache-dev-6erhpv.serverless.use2.cache.amazonaws.com",
		},
		{
			name:     "redis serverless missing suffix",
			dbType:   "redis",
			svc:      ServiceConfig{Name: "api-cache", Serverless: true},
			clusters: ClustersConfig{Cache: clusters.Cache},
			wantErr:  true,
		},
		{
			name:     "redis memorydb has no host in the config",
			dbType:   "redis",
			svc:      ServiceConfig{Name: "osb-validation-state", MemoryDB: true},
			clusters: clusters,
			wantErr:  true,
		},
		{
			name:     "postgres memorydb rejected",
			dbType:   "postgres",
			svc:      ServiceConfig{Name: "turbo", MemoryDB: true},
			clusters: clusters,
			wantErr:  true,
		},
		{
			name:     "mongo serverless rejected",
			dbType:   "mongo",
			svc:      ServiceConfig{Name: "main", Serverless: true},
			clusters: clusters,
			wantErr:  true,
		},
		{
			name:     "unknown type",
			dbType:   "mysql",
			svc:      ServiceConfig{Name: "x"},
			clusters: clusters,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildHost(tt.dbType, &tt.svc, "dev", tt.clusters)

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDisplayHost(t *testing.T) {
	clusters := ClustersConfig{Cache: "6erhpv.0001.use2.cache.amazonaws.com"}

	tests := []struct {
		name    string
		dbType  string
		svc     ServiceConfig
		want    string
		wantErr string
	}{
		{
			name:   "memorydb shows the secret the host is read from",
			dbType: "redis",
			svc:    ServiceConfig{Name: "osb-validation-state", MemoryDB: true},
			want:   "secret:memorydb-osb-validation-state-dev",
		},
		{
			name:   "regular redis shows the built host",
			dbType: "redis",
			svc:    ServiceConfig{Name: "turbo"},
			want:   "turbo-dev.6erhpv.0001.use2.cache.amazonaws.com",
		},
		{
			name:    "invalid flags are an error",
			dbType:  "redis",
			svc:     ServiceConfig{Name: "both", Serverless: true, MemoryDB: true},
			wantErr: `redis service "both" has both serverless and memorydb set: use only one`,
		},
		{
			name:    "memorydb on mongo is an error",
			dbType:  "mongo",
			svc:     ServiceConfig{Name: "main", MemoryDB: true},
			wantErr: `mongo service "main" has memorydb set, but memorydb is only supported for redis`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := displayHost(tt.dbType, &tt.svc, "dev", clusters)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestServiceKind(t *testing.T) {
	assert.Equal(t, "-", ServiceConfig{}.kind("redis"))
	assert.Equal(t, "serverless", ServiceConfig{Serverless: true}.kind("redis"))
	assert.Equal(t, "memorydb", ServiceConfig{MemoryDB: true}.kind("redis"))
	assert.Equal(t, "-", ServiceConfig{MemoryDB: true}.kind("postgres"))
}
