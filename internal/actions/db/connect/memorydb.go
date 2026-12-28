package connect

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Drafteame/draft/internal/pkg/aws"
)

// getSecretString reads a Secrets Manager secret; a variable so tests can stub it.
var getSecretString = aws.GetSecretString

// memoryDBSecretName is the connection secret of a MemoryDB cluster as the
// infra-draftea/aws/memorydb Terraform module names it: the cluster is
// {service}-{env} and its secret memorydb-{service}-{env}.
func memoryDBSecretName(service, env string) string {
	return fmt.Sprintf("memorydb-%s-%s", service, env)
}

// memoryDBConnection is the part of the connection secret draft uses. The
// secret also holds PASS, which is deliberately not decoded: draft never keeps
// the password, the printed connect command reads it into redis-cli itself.
type memoryDBConnection struct {
	Addr string `json:"ADDR"`
	Port string `json:"PORT"`
	User string `json:"USER"`
}

// resolveMemoryDB reads the connection secret of a MemoryDB cluster with the
// bastion profile and region, and returns the connection with Host and
// RemotePort taken from it, plus the ACL user. The user is empty for clusters
// without credentials (open-access). An empty PORT keeps the default port.
func resolveMemoryDB(resolved ResolvedConnection) (ResolvedConnection, string, error) {
	raw, err := getSecretString(context.Background(), aws.SecretInput{
		Profile:  resolved.Bastion.Profile,
		Region:   resolved.Bastion.Region,
		SecretID: resolved.Secret,
	})
	if err != nil {
		return ResolvedConnection{}, "", err
	}

	var conn memoryDBConnection

	// The decoding error is not wrapped: it can quote part of the secret.
	if err := json.Unmarshal([]byte(raw), &conn); err != nil {
		return ResolvedConnection{}, "", fmt.Errorf("secret %s is not a JSON object with string ADDR, PORT and USER",
			resolved.Secret)
	}

	if conn.Addr == "" {
		return ResolvedConnection{}, "", fmt.Errorf("secret %s has no ADDR", resolved.Secret)
	}

	if conn.Port != "" {
		port, err := strconv.Atoi(conn.Port)
		if err != nil || port <= 0 || port > 65535 {
			return ResolvedConnection{}, "", fmt.Errorf("secret %s has an invalid PORT %q", resolved.Secret, conn.Port)
		}

		resolved.RemotePort = port
	}

	resolved.Host = conn.Addr

	return resolved, conn.User, nil
}

// memoryDBConnectCommand is the redis-cli command start prints for a MemoryDB
// tunnel. MemoryDB requires TLS and its certificate is issued for the AWS
// host, not localhost, hence --insecure (as for ElastiCache Serverless). With
// an ACL user, the command reads the password from the secret itself and hands
// it to redis-cli in REDISCLI_AUTH: it is never printed and never appears in
// redis-cli's arguments.
func memoryDBConnectCommand(resolved ResolvedConnection, localPort int, user string) string {
	cli := fmt.Sprintf("redis-cli -p %d --tls --insecure", localPort)
	if user == "" {
		return cli
	}

	return fmt.Sprintf(`REDISCLI_AUTH="$(aws secretsmanager get-secret-value --profile %s --region %s --secret-id %s `+
		`--query SecretString --output text | jq -r .PASS)" %s --user %s`,
		shellArg(resolved.Bastion.Profile), shellArg(resolved.Bastion.Region), shellArg(resolved.Secret),
		cli, shellArg(user))
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9._@:/=+-]+$`)

// shellArg quotes s for a POSIX shell unless it only has characters that need
// no quoting.
func shellArg(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}

	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
