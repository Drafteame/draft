package connect

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Drafteame/draft/internal/pkg/files"
)

const configFileName = "dbconnect.yml"

func configFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not determine home directory: %w", err)
	}

	return filepath.Join(home, ".draft", configFileName), nil
}

func loadConfig() (ConnConfig, error) {
	path, err := configFilePath()
	if err != nil {
		return ConnConfig{}, err
	}

	if !files.Exists(path) {
		return ConnConfig{}, fmt.Errorf("config file not found: %s", path)
	}

	var cfg ConnConfig
	if err := files.LoadYAML(path, &cfg); err != nil {
		return ConnConfig{}, fmt.Errorf("failed to parse config: %w", err)
	}

	return cfg, nil
}

// ResolveConnection builds a ResolvedConnection from (dbType, name) where
// name = "{service}-{env}", e.g. "turbo-dev" or "turbo-prod".
func (cfg ConnConfig) ResolveConnection(dbType, name string) (ResolvedConnection, error) {
	service, env, err := splitServiceEnv(name)
	if err != nil {
		return ResolvedConnection{}, err
	}

	envCfg, ok := cfg.Environments[env]
	if !ok {
		return ResolvedConnection{}, fmt.Errorf("environment %q not found in config (available: %s)",
			env, joinKeys(cfg.Environments))
	}

	typeConfig, ok := cfg.Connections[dbType]
	if !ok {
		return ResolvedConnection{}, fmt.Errorf("unknown DB type %q (supported: postgres, redis, mongo)", dbType)
	}

	svc := findService(typeConfig.Instances, service)
	if svc == nil {
		return ResolvedConnection{}, fmt.Errorf("service %q not found in %s connections", service, dbType)
	}

	localPort, ok := svc.LocalPorts[env]
	if !ok {
		return ResolvedConnection{}, fmt.Errorf("no local_port defined for env %q in service %q/%s", env, dbType, service)
	}

	if err := validateInstance(dbType, svc); err != nil {
		return ResolvedConnection{}, err
	}

	resolved := ResolvedConnection{
		DBType:     dbType,
		Name:       name,
		Service:    service,
		Env:        env,
		Bastion:    envCfg.Bastion,
		RemotePort: cfg.Defaults[dbType].RemotePort,
		LocalPort:  localPort,
		Serverless: svc.isServerlessRedis(dbType),
	}

	// A MemoryDB host is not derived from the config: Start reads it, with the
	// port and the ACL user, from the connection secret (resolveMemoryDB).
	if svc.isMemoryDB(dbType) {
		resolved.MemoryDB = true
		resolved.Secret = memoryDBSecretName(service, env)

		return resolved, nil
	}

	host, err := buildHost(dbType, svc, env, envCfg.Clusters)
	if err != nil {
		return ResolvedConnection{}, err
	}

	resolved.Host = host

	return resolved, nil
}

// splitServiceEnv splits "turbo-dev" → ("turbo", "dev") and "turbo-prod" → ("turbo", "prod").
func splitServiceEnv(name string) (service, env string, err error) {
	if strings.HasSuffix(name, "-dev") {
		return strings.TrimSuffix(name, "-dev"), "dev", nil
	}

	if strings.HasSuffix(name, "-prod") {
		return strings.TrimSuffix(name, "-prod"), "prod", nil
	}

	return "", "", fmt.Errorf("connection name %q must end with -dev or -prod", name)
}

// buildHost constructs the remote host string for the given db type, service instance, and environment.
//
// PostgreSQL        : proxy-{service}-{env}-iam.proxy-{clusters.rds}   (RDS Proxy with IAM auth)
// Redis             : {service}-{env}.{clusters.cache}
// Redis (serverless): {service}-{env}-{clusters.cache_serverless}
// MongoDB           : draftea-{env}-maincluster.cluster-{clusters.docdb}
//
// MemoryDB instances have no host here: it is read from their connection
// secret (see resolveMemoryDB), so asking for one is an error.
func buildHost(dbType string, svc *ServiceConfig, env string, clusters ClustersConfig) (string, error) {
	if err := validateInstance(dbType, svc); err != nil {
		return "", err
	}

	switch dbType {
	case "postgres":
		return fmt.Sprintf("proxy-%s-%s-iam.proxy-%s", svc.Name, env, clusters.RDS), nil
	case "redis":
		if svc.MemoryDB {
			return "", fmt.Errorf("redis service %q is MemoryDB: its host is read from the secret %s",
				svc.Name, memoryDBSecretName(svc.Name, env))
		}

		if !svc.Serverless {
			return fmt.Sprintf("%s-%s.%s", svc.Name, env, clusters.Cache), nil
		}

		if clusters.CacheServerless == "" {
			return "", fmt.Errorf("redis service %q is marked serverless but environments.%s.clusters.cache_serverless is not set",
				svc.Name, env)
		}

		return fmt.Sprintf("%s-%s-%s", svc.Name, env, clusters.CacheServerless), nil
	case "mongo":
		return fmt.Sprintf("draftea-%s-maincluster.cluster-%s", env, clusters.DocDB), nil
	default:
		return "", fmt.Errorf("unknown DB type: %s", dbType)
	}
}

// validateInstance rejects instance flags that do not apply: serverless and
// memorydb are only valid for redis, and an instance is one or the other.
func validateInstance(dbType string, svc *ServiceConfig) error {
	if dbType != "redis" && svc.Serverless {
		return fmt.Errorf("%s service %q has serverless set, but serverless is only supported for redis", dbType, svc.Name)
	}

	if dbType != "redis" && svc.MemoryDB {
		return fmt.Errorf("%s service %q has memorydb set, but memorydb is only supported for redis", dbType, svc.Name)
	}

	if svc.Serverless && svc.MemoryDB {
		return fmt.Errorf("redis service %q has both serverless and memorydb set: use only one", svc.Name)
	}

	return nil
}

// displayHost is the host list shows. list does not call AWS, so for a
// MemoryDB instance it shows the secret the host is read from on start.
func displayHost(dbType string, svc *ServiceConfig, env string, clusters ClustersConfig) (string, error) {
	if err := validateInstance(dbType, svc); err != nil {
		return "", err
	}

	if svc.isMemoryDB(dbType) {
		return "secret:" + memoryDBSecretName(svc.Name, env), nil
	}

	return buildHost(dbType, svc, env, clusters)
}

func findService(services []ServiceConfig, name string) *ServiceConfig {
	for i := range services {
		if services[i].Name == name {
			return &services[i]
		}
	}

	return nil
}

func joinKeys[V any](m map[string]V) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	return strings.Join(keys, ", ")
}
