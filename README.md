# Draft

![draft-logo](https://github.com/user-attachments/assets/bfa3d186-5576-4d85-9366-61cbe792e8f8)

A CLI tool to scaffold services, Lambda functions, and domain layers for Draftea Backend Services. Draft generates standardized project structures following best practices for serverless applications built with Go.

---

## Table of Contents

- [Requirements](#requirements)
- [Installation](#installation)
- [Usage](#usage)
  - [Creating a Service](#creating-a-service)
  - [Creating a Lambda Function](#creating-a-lambda-function)
  - [Creating a Domain Layer](#creating-a-domain-layer)
  - [Mock Generation](#mock-generation)
  - [Invoking Lambdas Locally](#invoking-lambdas-locally)
  - [Deploying Services](#deploying-services)
  - [Local Development](#local-development)
  - [WorkOS API Access Tokens](#workos-api-access-tokens)
  - [Sentry Management](#sentry-management)
  - [Database Tunnel Management](#database-tunnel-management)
  - [Global Flags](#global-flags)
- [Development](#development)
  - [Project Structure](#project-structure)
  - [Architecture Overview](#architecture-overview)
  - [Adding a New Command](#adding-a-new-command)
  - [Template System](#template-system)
  - [Development Workflow](#development-workflow)
  - [Code Standards](#code-standards)
- [Contributing](#contributing)
- [License](#license)

---

## Requirements

- **Go**: 1.23.x or higher
- **Task**: For running development commands (optional)
- **Husky**: For git hooks (optional)
- **AWS CLI**: Required for `db:connect` commands (`aws` in PATH)
- **Session Manager Plugin**: Required for SSM port-forwarding tunnels ([installation guide](https://docs.aws.amazon.com/systems-manager/latest/userguide/session-manager-working-with-install-plugin.html))

## Installation

Install Draft globally using Go:

```bash
go install github.com/Drafteame/draft@latest
```

Verify the installation:

```bash
draft --version
```

---

## Usage

### Creating a Service

Create a new serverless service with boilerplate code, configuration files, and initial Lambda functions. New services are deployed with draft-deploy; services created with `-l` (legacy path) keep the Serverless Framework layout.

#### Basic Usage

Navigate to the service folder in your monorepo and run:

```bash
draft new:service
```

This launches an interactive form to configure your service:

![Screenshot 2024-11-18 at 5 52 52 p m](https://github.com/user-attachments/assets/bdf7d12c-2b6e-4b40-bfc7-2dbfb20abb16)

#### Flags

```bash
# Specify working directory
draft new:service -w path/to/project

# Create in legacy path structure (for main-api or game-engine)
draft new:service -l path/to/legacy/service

# Use Uber Dig for dependency injection
draft new:service --use-dig

# Disable TTY mode (useful in CI/CD)
draft new:service -t=false
```

#### What Gets Created

- `service.pkl` - draft-deploy service configuration (role, environment, layers, optional HTTP API)
- `PklProject` - Pkl dependencies (`jumpship`, `jumpshipshared`, `jumpshiptemplates`)
- `deploy.yml` - Deploy definition (`type: draft-deploy`, the feature stage is skipped)
- `config/app/` - Application configuration
- `cmd/` - Initial Lambda function with its `lambda-config.pkl`
- `deps.go` - Dependency injection setup

With `-l`, `serverless.yml`, `package.json` (installed with pnpm), `pnpm-workspace.yaml` (security `overrides`, denied dependency build scripts), `config/sls/` and a `lambda-config.yml` per Lambda are created instead.

Before the first deploy, set the collector config layer version of each stage in `otelConfigLayerVersions` (`service.pkl`): there is no shared layer yet and a stage without a version fails to evaluate.

---

### Creating a Lambda Function

Add a new Lambda function to an existing service.

#### Basic Usage

Navigate to your project root and run:

```bash
draft new:lambda
```

![Screenshot 2024-11-18 at 5 54 17 p m](https://github.com/user-attachments/assets/902a4e37-af2b-44b1-8851-0b98619c1aed)

#### Lambda Types

Draft supports multiple Lambda trigger types:

| Type | Description | Use Case |
|------|-------------|----------|
| **HTTP** | API Gateway triggered | REST APIs, webhooks |
| **Cron** | EventBridge scheduled | Periodic tasks, cleanup jobs |
| **SQS** | SQS queue processing | Async processing, decoupling |
| **SNS+SQS** | SNS topic + SQS queue | Pub/sub with queue buffering |
| **Plain** | Generic event source | Custom event sources |
| **Custom** | User-defined type | Custom event sources with specific paths |

#### Flags

```bash
# Specify working directory
draft new:lambda -w path/to/project

# Create in legacy path structure
draft new:lambda -l path/to/legacy/service

# Use Uber Dig for dependency injection
draft new:lambda --use-dig
```

#### What Gets Created

For an HTTP Lambda:
- `cmd/http/<lambda-name>/main.go` - Lambda entry point
- `cmd/http/<lambda-name>/handler/` - Business logic
- `cmd/http/<lambda-name>/handler/dtos/` - Request/response models
- `cmd/http/<lambda-name>/handler/worker/` - Core processing logic
- `cmd/http/<lambda-name>/lambda-config.pkl` - Lambda-specific config (`lambda-config.yml` in Serverless services)

In a draft-deploy service (it has a `service.pkl`) functions are discovered by the `cmd/**/lambda-config.pkl` glob, so `service.pkl` is only edited when the first HTTP Lambda declares the HTTP API.

---

### Creating a Domain Layer

Generate a complete domain layer following Domain-Driven Design principles with support for both interactive and non-interactive modes.

#### Basic Usage

**Interactive Mode** (prompts for all values):
```bash
draft new:domain
```

**Non-Interactive Mode** (CI/CD friendly):
```bash
# Postgres domain
draft new:domain \
  --domain-path users \
  --db-type postgres \
  --table-name public.users \
  --db-prefix usr \
  --db-name general

# DynamoDB domain
draft new:domain \
  --domain-path products \
  --db-type dynamo \
  --table-name ProductsTable
```

**Mixed Mode** (some flags, some prompts):
```bash
draft new:domain --domain-path orders --db-type postgres
# Prompts only for table-name, db-prefix, and db-name
```

#### Database Support

Draft supports multiple database backends:

| Database | Features |
|----------|----------|
| **Postgres** | Full CRUD, search with filters/pagination, repository builders, DAOs, domain models |
| **DynamoDB** | Simplified repository pattern, optimized for NoSQL |

#### Database Configuration

For Postgres domains, available databases are **dynamically loaded** from `.local-migrate-config.yml`:

1. Reads `migrations.databases` from project root configuration
2. Filters out test databases (`group: 'test'`)
3. Presents remaining databases as options
4. Converts database names to PascalCase for provider functions

**Example**: If `.local-migrate-config.yml` contains:
```yaml
migrations:
  databases:
    general:
      folder: 'postgres'
    general_test:
      group: 'test'  # This will be filtered out
    user_preferences:
      folder: 'user-preferences'
    games_core:
      folder: 'games-core'
```

The command will:
- Show options: `General`, `User Preferences`, `Games Core`
- Generate provider calls: `ProvideGeneral`, `ProvideUserPreferences`, `ProvideGamesCore`

#### Flags

| Flag | Short | Description | Example |
|------|-------|-------------|---------|
| `--domain-path` | `-p` | Path to domain folder | `users`, `auth/sessions` |
| `--db-type` | | Database type | `postgres`, `dynamo` |
| `--table-name` | | Database table name | `public.users`, `ProductsTable` |
| `--db-prefix` | | ID prefix for Postgres (3 chars) | `usr`, `ord`, `prd` |
| `--db-name` | | Database name (from config) | `general`, `user_preferences` |
| `--working-dir` | `-w` | Working directory | `path/to/project` |

**Note**: The `--db-name` flag accepts snake_case database names as they appear in `.local-migrate-config.yml`. The tool automatically converts them to PascalCase for provider function names.

#### What Gets Created (Postgres)

```
domains/<domain-name>/
├── domain/
│   ├── domain.go          # Domain models
│   ├── errors.go          # Domain-specific errors
│   └── options/           # Search, filter, pagination options
├── service/
│   ├── interfaces.go      # Service interfaces
│   ├── service.go         # Service implementation
│   ├── create.go          # Create operation
│   ├── get.go             # Get operation
│   ├── update.go          # Update operation
│   ├── delete.go          # Delete operation
│   ├── search.go          # Search with filters
│   ├── search_one.go      # Search single record
│   ├── provide.go         # Dependency injection
│   └── *_test.go          # Unit tests
└── repository/
    ├── interfaces.go      # Repository interfaces
    ├── repository.go      # Repository implementation
    ├── create.go          # Create operation
    ├── get.go             # Get operation
    ├── update.go          # Update operation
    ├── delete.go          # Delete operation
    ├── search.go          # Search with filters
    ├── search_one.go      # Search single record
    ├── provide.go         # Dependency injection
    ├── builders/          # Query builders
    ├── daos/              # Data access objects
    └── *_test.go          # Unit tests
```

#### What Gets Created (DynamoDB)

```
domains/<domain-name>/
├── service/
│   ├── interfaces.go
│   ├── service.go
│   └── provider.go
└── repository/
    ├── interfaces.go
    ├── repository.go
    └── provider.go
```

---

### Mock Generation

Generate mock implementations for interfaces across your codebase using [Mockery](https://github.com/vektra/mockery) with configuration merging support.

#### Overview

The `mockery` command enables concurrent mock generation by merging a base configuration (`.mockery.base.yml`) with package-specific configurations (`.mockery.pkg.yml`). This pattern allows you to:
- Define common settings once in a base config
- Override or extend settings per package
- Generate mocks for multiple packages concurrently
- Track progress and errors for each package

#### Basic Usage

```bash
# Generate mocks for all .mockery.pkg.yml files in the project
draft mockery

# Generate mocks for specific package configs
draft mockery services/user/.mockery.pkg.yml services/auth/.mockery.pkg.yml

# Run with custom concurrency (default: 5)
draft mockery --jobs-num 10

# Dry run - validate configs without executing mockery
draft mockery --dry

# Run only for packages with modified files (git diff with main)
draft mockery --git-mod

# Combine flags for targeted validation in CI/CD
draft mockery --git-mod --dry --jobs-num 10
```

#### Configuration Files

**Base Configuration** (`.mockery.base.yml`)
```yaml
# Shared settings applied to all packages
with-expecter: true
dir: "{{.InterfaceDirRelative}}/mocks"
mockname: "Mock{{.InterfaceName}}"
filename: "mock_{{.InterfaceName}}.go"
outpkg: mocks
```

**Package Configuration** (`services/user/.mockery.pkg.yml`)
```yaml
# Package-specific settings
packages:
  github.com/myorg/myrepo/services/user/domain:
    config:
      all: true
      dir: services/user/domain/mocks
      filename: "mock_{{.InterfaceName}}.go"
      inpackage: false
```

The command will:
1. Load base config from `.mockery.base.yml`
2. Merge it with each `.mockery.pkg.yml` file (package config takes precedence)
3. Create temporary merged configs (`.mockery.tmp.*.yml`)
4. Execute mockery concurrently for each package
5. Clean up temporary files
6. Report success/failure statistics

#### Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--jobs-num` | `-j` | Number of concurrent mockery jobs | `5` |

#### Example Output

```
✓ [✓] [ 3 / 5] services/auth (2.34s)
✗ [✗] [ 4 / 5] services/payment (1.12s)
✓ [✓] [ 5 / 5] services/user (3.45s)

✗ Failed: 1/5 packages (8.91s)
Failed packages:
  • services/payment/.mockery.pkg.yml
    mockery failed: interface NotFound not found
```

#### Integration with `new:domain`

When creating domains with `draft new:domain`, mocks are automatically generated:
- Creates `.mockery.pkg.yml` files for service and repository packages
- Calls the mockery action directly (reuses `internal/actions/mockery`)
- Runs concurrently with `jobsNum=2` for service and repository
- Provides progress reporting and error handling
- Supports cancellation with Ctrl+C
- Mocks are placed in `domain/service/mocks` and `domain/repository/mocks`

The domain command benefits from the same mockery infrastructure used by the standalone `draft mockery` command, including concurrent execution, progress tracking, and proper error handling.

---

### Invoking Lambdas Locally

Test Lambda functions locally without deploying to AWS.

#### Basic Usage

```bash
# Simple invocation (useful for HTTP Lambdas)
draft invoke path/to/lambda

# With event data inline
draft invoke --body '{"key": "value"}' path/to/lambda

# With event data from file
draft invoke --body-file event.json path/to/lambda
```

#### Example Event File

```json
{
  "httpMethod": "POST",
  "path": "/api/users",
  "body": "{\"name\":\"John Doe\"}",
  "headers": {
    "Content-Type": "application/json"
  }
}
```

---

### Deploying Services

`draft deploy:<stage>` and `draft deploy:func:<stage>` (stages `dev` and `feature`; `deploy:prod` for services) deploy services by name or path without changing directories. The command picks the deploy tool from `deploy.type` in the service's `deploy.yml`, evaluated for the command's stage:

| `deploy.type` for the stage | `deploy:<stage>` | `deploy:func:<stage>` |
|---|---|---|
| absent, empty, or no entry for the stage | Serverless from this machine (unchanged) | Serverless (unchanged) |
| `serverless-go` | Serverless from this machine (unchanged) | Serverless (unchanged) |
| `draft-deploy` | dispatches the "Manual deploy (V3)" workflow of `Drafteame/api` | dispatches the same workflow with `functions` |
| anything else | error, nothing is deployed | error, nothing is deployed |

`deploy.type` is either a string (`type: serverless-go`) or a map by stage (`type: { dev: draft-deploy, feature: serverless-go, prod: serverless-go }`), resolved like CI does.

A service name is found in a `serverless.yml` (`service:`) or a `service.pkl` (`name = "..."`); if both declare it, `deploy.yml` decides which one is used.

```bash
draft deploy:dev usertracking            # tool chosen from deploy.yml
draft deploy:dev usertracking --watch    # draft-deploy service: follow the workflow run and exit with its code
draft deploy:dev usertracking --safe     # draft-deploy service: safe_deploy (dev watches CloudWatch for 60 s after 100% and rolls back on an error)
draft deploy:dev usertracking --dry-run  # draft-deploy service: print the resolved function config in the run, deploy nothing
draft deploy:dev usertracking --strategy gradual --steps 5,20,50,75   # draft-deploy service: this run only
draft deploy:func:dev usertracking fn1 fn2   # draft-deploy service: V3 with functions=fn1,fn2
draft deploy:dev usertracking --yes      # draft-deploy service: do not ask before replacing a recent version of someone else
draft deploy:func:dev gamestats fn1 fn2 # Serverless: sls package + update; draft-deploy: V3 with those functions
```

draft-deploy services are not deployed from a laptop: their recoverable mode needs a CI run (the run id owns the deploy lease). `draft deploy:<stage>` runs `gh workflow run deploy_manual_v3.yml --repo Drafteame/api --ref main` with `stage`, `version` (the current branch) and `service` (`deploy.envs.SERVICE_NAME` of the `deploy.yml`, which can differ from the name in `service.pkl`), plus only the flags you set, prints the link to the run and, with `--watch`, follows it with `gh run watch` and ends with its exit code.

Before dispatching, `draft` reads (read only, `draft-deploy status --json` with the dev profile, state table `draft_deploy_state` and bucket `draft-deploy-packages-<stage>`) who has the service live. If that release was deployed, or rolled back, in the last 2 hours by someone else or from another branch, it asks `<service> in <stage> is running <branch> from <actor>, deployed <N> min ago. Overwrite? [y/N]` (a recent rollback adds `rolled back by <who> <N> min ago`, or `rolled back automatically` when the run did it itself) and dispatches only on `y`. It does not ask when the running release is from `main` (what merges deploy), unless it was rolled back in the last 2 hours; an unknown (empty) branch is asked about. When the actor is a bot (`aviator-app[bot]` merges to `main`), the question names the pull request of the running commit instead (`running main (<PR url> by <person>)`, from `gh api repos/Drafteame/api/commits/<sha>/pulls`). When the PR author is a bot too (Software Factory PRs are opened as `drafter-engineer[bot]`), the person is the login of the `Solicitado por: @<login>` line of the PR body, else its first assignee, else the bot; if `gh` fails or the commit has no pull request the text keeps the bot, and the deploy is never blocked by this lookup. If the status cannot be read (for example `draft-deploy` is not installed) it warns and asks anyway. The check needs `draft-deploy` v0.17.0 or newer: older versions do not report who has the service live in `status --json`. `--yes` skips the check and the question. A `--dry-run` replaces nothing, so it neither reads the status nor asks.

**Generally you do not need any of the optional flags**: unset, they are not sent and `service.pkl` and the draft-deploy defaults apply. A flag you set overrides that value for this run only, and draft-deploy validates it (prod, for example, does not accept `--strategy direct`):

| Flag | Workflow input |
|---|---|
| `--functions a,b` (`deploy:func` takes them as arguments) | `functions` |
| `--strategy`, `--steps`, `--step-seconds`, `--bake-seconds`, `--watch-seconds` | `strategy`, `steps`, `step_seconds`, `bake_seconds`, `watch_seconds` |
| `--error-threshold`, `--min-invocations`, `--evaluation-seconds`, `--metrics-delay-seconds`, `--traffic-lookback-seconds` | `error_threshold`, `min_invocations`, `evaluation_seconds`, `metrics_delay_seconds`, `traffic_lookback_seconds` |
| `--concurrency`, `--keep-versions`, `--wait-busy`, `--allow-older`, `--reason` | `concurrency`, `keep_versions`, `wait_busy`, `allow_older`, `reason` |
| `--safe`, `--dry-run` | `safe_deploy`, `dry_run` |

All of them apply only to draft-deploy services: with a Serverless service they are an error and nothing runs. draft-deploy deploys functions of a service one at a time and refuses a function scope for a service with HTTP API routes.

- Before dispatching, `origin` must be `Drafteame/api`, the branch must be pushed and the local HEAD must be what `origin` has; uncommitted changes (tracked files) or unpushed commits are an error and nothing is dispatched.
- Needs `gh`, authenticated with access to `Drafteame/api`.
- `deploy:func` of a draft-deploy service is refused: the workflow deploys the whole service. Use `draft deploy:<stage> <service>`.
- `deploy:prod` of a draft-deploy service is refused: prod is deployed only by CI (tag), with a progressive rollout. Serverless services keep their current prod behavior.

Serverless services (`deploy:<stage>` and `deploy:func:<stage>`):
- Dependencies are installed with `pnpm install` when the service has a `pnpm-lock.yaml`, with `npm install` otherwise (skipped without `package.json`).
- With `serverless.pkl` and `PklProject`, `STAGE=<stage> pkl eval -f json -o serverless.json --project-dir . serverless.pkl` renders the config and sls runs with `--config serverless.json`. Without them, `serverless.yml` is used as before.
- `deploy:func` uploads the zip to the `ServerlessDeploymentBucket` of the stack (`<service>-<stage>`) under `manual-deploy/<function>/<timestamp>.zip`, updates the function from S3, deletes the object and waits for `function-updated` before publishing the version and moving the alias.

---

### Local Development

Set up and manage local development environment.

#### Setup Local Environment

```bash
draft local:setup
```

This creates:
- Docker Compose configuration
- Local database setup
- Environment variables

#### Database Migrations

```bash
# Run migrations up
draft local:migrate:up

# Rollback migrations
draft local:migrate:down

# Force migration version
draft local:migrate:force <version>
```

---

### WorkOS API Access Tokens

Sign in with Google and obtain an API access token for the selected environment:

```bash
draft auth:token dev
draft auth:token prod
# Short alias:
draft token dev
```

Draft opens the system browser, receives the authorization code on a loopback callback,
and exchanges it with WorkOS using PKCE (S256). The token retains the permissions of the
signed-in account; signing in does not grant administrative access. This command does
not require Node.js, AWS credentials, an API key, or a client secret.

The default copies the token to the clipboard without printing it. On Linux, install
`wl-copy`, `xclip`, or `xsel`; macOS uses `pbcopy`, and Windows uses PowerShell.
For scripts, request explicit token output:

```bash
draft token dev --raw                     # Only the token goes to stdout
draft token prod --raw --copy             # Also copy it to the clipboard
draft token dev --claims                  # Inspect claims on stderr (not signature verification)
draft token dev --no-browser              # Open the printed login URL manually
draft token dev --timeout 5m
```

Login progress and optional claims go to stderr. Tokens, refresh tokens, and PKCE
verifiers are never written to configuration or token-cache files. Refresh tokens
returned by WorkOS are ignored; rerun the command when a token expires. Clipboard
failure produces an error with instructions to rerun using `--raw`, without exposing
the token automatically.

#### WorkOS setup

In **each WorkOS environment**, register this redirect URI, preserving other redirects:

```text
http://127.0.0.1:3001/callback
```

Google OAuth must be enabled. Production uses `127.0.0.1`, not `localhost`. The loopback
listener accepts only the `/callback` GET route, checks a random OAuth `state`, and
accepts one authorization response per run. Login times out after ten minutes.
If port 3001 is occupied, stop the other local login helper or choose `--port 3002`
and register `http://127.0.0.1:3002/callback` in WorkOS first.

#### Public client configuration

The Draftea dev/prod public client IDs are included as defaults. Override settings using
**command flags > environment variables > local TOML > built-in defaults**. Auth reads
only its section of `~/.draftea/draft/config.toml`; it does not initialize Sentry or AWS.
No `.env` files are loaded by this command.

```toml
[auth.workos.dev]
client_id = "client_..."
provider = "GoogleOAuth"
port = 3001

[auth.workos.prod]
client_id = "client_..."
provider = "GoogleOAuth"
port = 3001
```

| Setting | Environment variable | Flag |
|---------|----------------------|------|
| Public client ID | `DRAFT_WORKOS_CLIENT_ID` | `--client-id` |
| Provider | `DRAFT_WORKOS_PROVIDER` | `--provider` |
| Callback port | `DRAFT_WORKOS_PORT` | `--port` |
| HTTPS authorization URL | `DRAFT_WORKOS_AUTH_URL` | `--auth-url` |
| HTTPS token exchange URL | `DRAFT_WORKOS_TOKEN_URL` | `--token-url` |

The provider defaults to `GoogleOAuth`; use `--provider authkit` for the hosted AuthKit
screen. Only configure endpoints you trust: the token exchange endpoint receives the
authorization code and PKCE verifier. Endpoint overrides require HTTPS, and exchange
requests never follow redirects.

Reference: [WorkOS authorization URL and PKCE](https://workos.com/docs/reference/authkit/authentication/get-authorization-url).

---

### Sentry Management

Manage Sentry projects for error tracking.

#### Create Sentry Project

```bash
draft sentry:project:create
```

#### Delete Sentry Project

```bash
draft sentry:project:delete
```

---

### Database Tunnel Management

Manage SSM port-forwarding tunnels to remote databases. Tunnels are opened via AWS Session Manager, connecting your local machine to RDS (Postgres), ElastiCache (Redis), or DocumentDB (MongoDB) instances in private subnets.

#### Prerequisites

- AWS CLI configured with the appropriate profiles
- [Session Manager Plugin](https://docs.aws.amazon.com/systems-manager/latest/userguide/session-manager-working-with-install-plugin.html) installed
- Config file at `~/.draft/dbconnect.yml` (see [Config File Format](#config-file-format) below)

#### Subcommands

| Command | Description |
|---------|-------------|
| `draft db:connect list` | List all available connections from config |
| `draft db:connect status` | Show status of active tunnels |
| `draft db:connect start <type> <name>` | Open a tunnel to a database (postgres also gets an RDS IAM auth token in `.pgpass`) |
| `draft db:connect stop [type] [name]` | Close one or more tunnels |

#### List Available Connections

```bash
draft db:connect list
```

Displays a table of all connections that can be derived from the config file by combining every service with every environment:

```
ENV   TYPE      NAME            SERVERLESS   HOST                                                      REMOTE PORT   LOCAL PORT
-----------------------------------------------------------------------------------------------------------------------------------
dev   mongo     main-dev        -            draftea-dev-maincluster.cluster-xxx.docdb.com             27017         56200
dev   postgres  turbo-dev       -            turbo-dev.cluster-xxx.rds.amazonaws.com                   5432          56024
prod  postgres  turbo-prod      -            turbo-prod.cluster-xxx.rds.amazonaws.com                  5432          56011
dev   redis     api-cache-dev   yes          api-cache-dev-xxxxxx.serverless.use2.cache.amazonaws.com  6379          56150
...
```

The `SERVERLESS` column marks ElastiCache Serverless instances. Entries with an invalid config (for example a serverless instance in an environment without `cache_serverless`) are skipped with a warning.

#### Check Tunnel Status

```bash
draft db:connect status
```

Shows all tunnels that have been started, including whether the process is still alive:

```
TYPE      NAME        STATUS   PID     ADDRESS
---------------------------------------------------------
postgres  turbo-dev   up       60452   localhost:56024
redis     turbo-dev   down     -       -
```

Dead tunnels (e.g. killed by idle timeout) are automatically cleaned up from state on the next `status` or `start` call.

#### Start a Tunnel

```bash
# Start with the port defined in config
draft db:connect start postgres turbo-dev

# Start with a custom local port
draft db:connect start postgres turbo-dev --port 15432
```

The connection name must end with `-dev` or `-prod`. The tunnel runs as a background process; the command returns once the port is confirmed to be listening (up to 10 seconds).

The output of `aws ssm start-session` / `session-manager-plugin` is written to `~/.draft/dbconnect-logs/<type>_<name>.log`. If the session ends or times out before the local port is available, the end of that log is shown in the error. For example, a `no such host` from the bastion shows up there.

**ElastiCache Serverless:** serverless caches require TLS. When you start a tunnel to a Redis instance marked `serverless`, draft prints the command to connect:

```bash
  Connect : redis-cli -p 56150 --tls --insecure
```

`--insecure` is needed because the certificate is issued for `*.serverless.<region>.cache.amazonaws.com` while the client connects to `localhost`.

#### Flags

| Flag | Short | Description |
|------|-------|-------------|
| `--port` | `-p` | Override the local port for this connection |

#### Connect to Postgres with IAM Authentication

Postgres tunnels go to the **RDS Proxy with IAM authentication** of the service (`proxy-{service}-{env}-iam`), which only accepts short-lived IAM tokens, never passwords. `draft` generates the token with the profile, region, proxy host and remote port already resolved from `dbconnect.yml`, and writes it to the PostgreSQL password file so `psql` (and any libpq client) picks it up without copying anything by hand. There is nothing to enable: every `start postgres` does it.

```bash
# Open the tunnel and issue a token in one go
draft db:connect start postgres turbo-dev

# Same command while the tunnel is up: only refreshes the token
draft db:connect start postgres turbo-dev
```

After `start`, draft prints the user the token was issued for:

```
  IAM user: name.lastname@draftea.com
  Refresh : draft db:connect start postgres turbo-dev
```

Then connect with any libpq client without a password, for example:

```bash
psql "host=localhost port=56024 user=name.lastname@draftea.com dbname=postgres sslmode=require"
```

**About the 15 minutes:** the token is a password with an expiry, not a session. RDS accepts it only for logins made within 15 minutes of generating it. A connection opened in time stays open as long as you want. If you close `psql` and reopen it later, or open a second client, and the token has expired, the login fails; run `start` again to get a fresh one. The tunnel is never restarted.

How it works:

- The token is signed for the **proxy hostname and remote port**, but the client connects to `localhost:<local_port>`. The entry written is `localhost:<local_port>:*:<user>:<token>`, with `:` and `\` escaped as libpq requires.
- The password file is `$PGPASSFILE` if set, otherwise `~/.pgpass`. Only the line for that `localhost:<port>` + user is replaced; every other entry is left as is. The file is written with `0600` permissions.
- `stop` removes the entry for that tunnel. If `DRAFTEA_EMAIL` changed since the tunnel was started, `start` replaces the previous user's entry.
- The proxy requires SSL. Over the tunnel use `sslmode=require`; `verify-full` fails because the certificate is not issued for `localhost`.

**Requirements on the AWS side:** the service must have its IAM proxy (`proxy-{service}-{env}-iam`) with your email registered as a database user, and your AWS profile needs `rds-db:connect` on that proxy and user.

**Which user is used:** the postgres user is always your Draftea email, read from the `DRAFTEA_EMAIL` environment variable; there is no flag to override it. home-manager exports it from the `drafteaEmail` field of `~/.config/nix-modules/user/identity.nix`; set it once with `hms-set-email name.lastname@draftea.com`. If it is missing, `start postgres` fails before opening anything and tells you to run that command.

#### Stop Tunnels

```bash
# Stop a specific tunnel
draft db:connect stop postgres turbo-dev

# Stop all tunnels of a given type
draft db:connect stop postgres

# Stop all active tunnels
draft db:connect stop --all
```

#### Config File Format

Create `~/.draft/dbconnect.yml`:

```yaml
defaults:
  postgres:
    remote_port: 5432
  redis:
    remote_port: 6379
  mongo:
    remote_port: 27017

environments:
  dev:
    bastion:
      target: i-0xxxxxxxxxxxxxxxxx   # EC2 instance ID of the bastion
      profile: my-aws-dev-profile
      region: us-east-2
    clusters:
      rds:   xxxxxxxxxx.us-east-2.rds.amazonaws.com      # RDS cluster suffix
      cache: xxxxxx.0001.use2.cache.amazonaws.com         # ElastiCache suffix
      cache_serverless: xxxxxx.serverless.use2.cache.amazonaws.com  # ElastiCache Serverless suffix
      docdb: xxxxxxxxxx.us-east-2.docdb.amazonaws.com    # DocumentDB suffix

  prod:
    bastion:
      target: i-0yyyyyyyyyyyyyyyyy
      profile: my-aws-prod-profile
      region: us-east-2
    clusters:
      rds:   yyyyyyyyyy.us-east-2.rds.amazonaws.com
      cache: yyyyyy.0001.use2.cache.amazonaws.com
      cache_serverless: yyyyyy.serverless.use2.cache.amazonaws.com
      docdb: yyyyyyyyyy.us-east-2.docdb.amazonaws.com

connections:
  postgres:
    instances:
      - name: my-service
        local_ports:
          dev: 56000
          prod: 56001

  redis:
    instances:
      - name: my-cache
        local_ports:
          dev: 56100
          prod: 56101
      - name: api-cache
        serverless: true            # ElastiCache Serverless (redis only)
        local_ports:
          dev: 56150
          prod: 56151
      - name: dev-only-cache
        serverless: true
        local_ports:                # only listed for the envs that have a port
          dev: 56160

  mongo:
    instances:
      - name: main
        local_ports:
          dev: 56200
          prod: 56201
```

**Host construction per engine:**

| Type | Pattern |
|------|---------|
| `postgres` | `proxy-{service}-{env}-iam.proxy-{clusters.rds}` (RDS Proxy with IAM auth) |
| `redis` | `{service}-{env}.{clusters.cache}` |
| `redis` (`serverless`) | `{service}-{env}-{clusters.cache_serverless}` (dash before the cluster id, not a dot) |
| `mongo` | `draftea-{env}-maincluster.cluster-{clusters.docdb}` |

**`serverless` flag:** optional bool, defaults to `false`. `serverless: true` applies to every environment the instance defines in `local_ports`; an environment without a local port is not listed. Serverless is never auto-detected, so you have to set it in the config.

- A serverless instance requires `environments.<env>.clusters.cache_serverless`. If that field is missing, `start` fails with a clear error and `list` skips the entry with a warning.
- `serverless` is only valid for `redis`. Setting it on a `postgres` or `mongo` instance is a validation error: `start` fails and `list` skips the entry with a warning.

#### Runtime State

Active tunnels are persisted in `~/.draft/dbconnect.state.json`. This file is managed automatically — you do not need to edit it manually. When a tunnel dies (e.g. AWS idle timeout), the state file is **not** updated automatically; the stale entry is cleaned up the next time you run `status` or `start`. Postgres tunnels also record the user the IAM token was issued for so `stop` can remove the matching `.pgpass` entry.

---

### Global Flags

These flags are available for all commands:

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--working-dir` | `-w` | Working directory for the command | Current directory |
| `--debug` | `-d` | Enable debug mode with verbose logging | `false` |
| `--tty` | `-t` | Enable TTY mode for interactive prompts | `true` |

#### Example

```bash
draft new:lambda -w /path/to/project -d -t=false
```

---

## Development

### Project Structure

```
draft/
├── cmd/
│   ├── main.go                    # Application entry point
│   └── commands/                  # Cobra command definitions
│       ├── root.go                # Root command with global flags
│       ├── newservice/            # Service creation command
│       ├── newlambda/             # Lambda creation command
│       ├── newdomain/             # Domain creation command
│       ├── mockery/               # Mock generation command
│       ├── local/                 # Local development commands
│       ├── sentry/                # Sentry management commands
│       └── internal/common/       # Shared command utilities
├── internal/
│   ├── actions/                   # Business logic for commands
│   │   ├── newservice/            # Service creation logic
│   │   ├── newlambda/             # Lambda creation logic
│   │   ├── newdomain/             # Domain creation logic
│   │   ├── mockery/               # Mock generation logic
│   │   ├── local/                 # Local development logic
│   │   └── sentry/                # Sentry management logic
│   ├── forms/                     # Interactive CLI forms
│   │   ├── newservice/            # Service configuration forms
│   │   ├── newlambda/             # Lambda configuration forms
│   │   └── newdomain/             # Domain configuration forms
│   ├── templates/                 # Code generation templates
│   │   ├── templates.go           # Template loading infrastructure
│   │   ├── service_templates.go   # Service templates
│   │   ├── lambda_*.go            # Lambda type templates
│   │   ├── domains_*.go           # Domain templates
│   │   └── tmpl/                  # Embedded template files
│   │       ├── sls/               # Serverless templates
│   │       └── domain/            # Domain templates
│   ├── dtos/                      # Data transfer objects
│   │   ├── service_input.go       # Service configuration
│   │   ├── lambda_input.go        # Lambda configuration
│   │   ├── domain_input.go        # Domain configuration
│   │   └── file_entry.go          # File creation DTO
│   ├── data/                      # Global state and constants
│   │   ├── flags.go               # Global CLI flags
│   │   ├── meta.go                # Project metadata
│   │   ├── tags.go                # Template placeholder tags
│   │   ├── database.go            # Database type constants
│   │   └── paths.go               # Common path constants
│   └── pkg/                       # Reusable utilities
│       ├── files/                 # File I/O operations
│       ├── dirs/                  # Directory operations
│       ├── exec/                  # Command execution
│       ├── inputs/                # Form input helpers
│       ├── log/                   # Logging utilities
│       ├── format/                # Code formatting
│       ├── constants/             # Shared constants
│       ├── migrateconfig/         # Database config utilities
│       └── ...                    # Other utilities
├── Taskfile.yml                   # Task runner configuration
├── go.mod                         # Go module definition
└── README.md                      # This file
```

---

### Architecture Overview

Draft follows a layered architecture with clear separation of concerns:

```
┌─────────────────────────────────────────────┐
│             Command Layer                    │
│         (cmd/commands/*)                    │
│  - Parse flags                               │
│  - Call forms                                │
│  - Execute actions                           │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│              Forms Layer                     │
│         (internal/forms/*)                  │
│  - Interactive prompts                       │
│  - Input validation                          │
│  - Populate DTOs                             │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│             Action Layer                     │
│         (internal/actions/*)                │
│  - Business logic                            │
│  - Lifecycle: preCreate → exec → postCreate │
│  - File generation                           │
└─────────────────────────────────────────────┘
                    ↓
┌─────────────────────────────────────────────┐
│            Template Layer                    │
│         (internal/templates/*)              │
│  - Embedded templates                        │
│  - Template loading                          │
│  - Content generation                        │
└─────────────────────────────────────────────┘
```

#### Key Patterns

1. **Action Lifecycle**: All creation actions follow a 3-phase lifecycle:
   - `preCreate()` - Validation and setup
   - `exec()` - Core file creation logic
   - `postCreate()` - Formatting and cleanup

2. **Template Embedding**: Templates are embedded at compile time using `//go:embed`

3. **Functional Options**: Forms use functional options pattern for flexibility

4. **Type-Based Dispatch**: Lambda and domain types use switch statements on type strings

---

### Adding a New Command

Follow these steps to add a new command to Draft:

#### 1. Create Command Structure

Create a new directory under `cmd/commands/`:

```bash
mkdir -p cmd/commands/mynewcommand
```

#### 2. Define the Command

Create `cmd/commands/mynewcommand/mynewcommand.go`:

```go
package mynewcommand

import (
    "github.com/spf13/cobra"
    "github.com/Drafteame/draft/cmd/commands/internal/common"
    "github.com/Drafteame/draft/internal/actions/mynewcommand"
    "github.com/Drafteame/draft/internal/data"
    "github.com/Drafteame/draft/internal/dtos"
    "github.com/Drafteame/draft/internal/forms/mynewcommand"
    "github.com/Drafteame/draft/internal/pkg/log"
)

var myNewCommandCmd = &cobra.Command{
    Use:   "my:new:command",
    Short: "Brief description of the command",
    Long:  "Detailed description of what the command does",
    Run:   run,
}

func init() {
    // Add command-specific flags
    myNewCommandCmd.Flags().Bool("my-flag", false, "Description of flag")
}

func run(cmd *cobra.Command, _ []string) {
    // Change to working directory if specified
    common.ChDir(cmd)

    // Load project metadata
    data.LoadMeta()

    // Extract flags
    myFlag := common.GetBoolFlag(cmd, "my-flag")

    // Create input DTO
    input := dtos.MyNewCommandInput{
        MyFlag: myFlag,
    }

    // Run form to collect user input
    if err := mynewcommand.GetForm(&input); err != nil {
        log.Exitf(1, "failed to collect input: %s", err.Error())
    }

    // Execute action
    if err := mynewcommand.New(input).Exec(); err != nil {
        log.Exitf(1, "failed to execute command: %s", err.Error())
    }

    log.Success("Command completed successfully")
}

func GetCmd() *cobra.Command {
    return myNewCommandCmd
}
```

#### 3. Register the Command

Add to `cmd/commands/root.go`:

```go
import (
    "github.com/Drafteame/draft/cmd/commands/mynewcommand"
)

func init() {
    // ... existing commands ...
    rootCmd.AddCommand(mynewcommand.GetCmd())
}
```

#### 4. Create DTO

Create `internal/dtos/mynewcommand_input.go`:

```go
package dtos

type MyNewCommandInput struct {
    PackageName string
    MyFlag      bool
    // Add fields needed for your command
}
```

#### 5. Create Form

Create `internal/forms/mynewcommand/mynewcommand.go`:

```go
package mynewcommand

import (
    "github.com/Drafteame/draft/internal/data"
    "github.com/Drafteame/draft/internal/dtos"
    "github.com/Drafteame/draft/internal/pkg/inputs"
)

func GetForm(input *dtos.MyNewCommandInput) error {
    input.PackageName = data.Meta.PackageName

    // Add form fields
    err := inputs.Text("Field Name:",
        inputs.WithValue(&input.FieldName),
        inputs.WithDescription[string]("Help text"),
        inputs.WithValidation(func(val string) error {
            if val == "" {
                return errors.New("field cannot be empty")
            }
            return nil
        }),
    )

    return err
}
```

#### 6. Create Action

Create `internal/actions/mynewcommand/mynewcommand.go`:

```go
package mynewcommand

import (
    "github.com/Drafteame/draft/internal/dtos"
)

type MyNewCommand struct {
    input dtos.MyNewCommandInput
}

func New(input dtos.MyNewCommandInput) *MyNewCommand {
    return &MyNewCommand{
        input: input,
    }
}

func (m *MyNewCommand) Exec() error {
    if err := m.preCreate(); err != nil {
        return err
    }

    if err := m.exec(); err != nil {
        return err
    }

    return m.postCreate()
}

func (m *MyNewCommand) preCreate() error {
    // Validation and setup
    return nil
}

func (m *MyNewCommand) exec() error {
    // Core logic
    return nil
}

func (m *MyNewCommand) postCreate() error {
    // Cleanup and formatting
    return nil
}
```

#### 7. Add Templates (if needed)

If your command generates files, create templates:

1. Create template directory: `internal/templates/tmpl/mycommand/`
2. Add template files with `.tmpl` extension
3. Create template loader in `internal/templates/`

---

### Template System

#### Creating Templates

Templates use Go's `text/template` syntax:

```go
// File: internal/templates/tmpl/mycommand/file.go.tmpl
package {{.PackageName}}

// Generated with Draft
func {{.FunctionName}}() {
    // Your code here
}
```

#### Loading Templates

Create a template loader:

```go
//go:embed tmpl/mycommand
var myCommandTemplates embed.FS

func loadMyCommandTemplate(data any) ([]byte, error) {
    name := "mycommand/file.go"
    path := "tmpl/mycommand/file.go.tmpl"
    return loadTemplate(name, path, data, myCommandTemplates)
}
```

#### Using Templates in Actions

```go
func (m *MyNewCommand) exec() error {
    content, err := templates.LoadMyCommandTemplate(m.input)
    if err != nil {
        return err
    }

    return files.Create("output/file.go", content)
}
```

---

### Development Workflow

#### Prerequisites

Install development dependencies:

```bash
# Install Task runner
go install github.com/go-task/task/v3/cmd/task@latest

# Install Husky for git hooks
task hooks
```

#### Common Tasks

```bash
# Format code
task format

# Run linters
task lint

# Install git hooks
task hooks
```

#### Building

```bash
# Install locally
go install

# Build for specific platform
GOOS=linux GOARCH=amd64 go build -o draft-linux

# Build for all platforms (uses goreleaser)
goreleaser build --snapshot --clean
```

#### Testing

Currently, there is no test suite. When adding tests:

```bash
# Run all tests
go test ./...

# Run tests with coverage
go test -cover ./...

# Run tests for specific package
go test ./internal/actions/newlambda/...
```

---

### Code Standards

#### Linting

The project uses `revive` and `go vet`:

```bash
task lint
```

Configuration is in `revive.toml`.

#### Code Formatting

Use `goimports-reviser` for imports and formatting:

```bash
task format
```

#### Commit Messages

Follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add new lambda type
fix: correct directory creation bug
docs: update README with examples
refactor: extract common flag helpers
chore: update dependencies
```

Enforced by Commitizen (`.cz.toml`) and git hooks.

#### Pull Requests

PR titles must follow conventional commit format:

```
feat(lambda): add support for custom event sources
fix(domain): correct postgres template paths
docs: improve development guide in README
```

Enforced by `.github/workflows/pull_request.yml`.

---

## Contributing

We welcome contributions! Please follow these guidelines:

1. **Fork the repository**
2. **Create a feature branch**: `git checkout -b feat/my-new-feature`
3. **Make your changes** following the code standards
4. **Run linters**: `task lint`
5. **Format code**: `task format`
6. **Commit with conventional commits**: `git commit -m "feat: add new feature"`
7. **Push to your fork**: `git push origin feat/my-new-feature`
8. **Open a Pull Request**

### Development Setup

```bash
# Clone the repository
git clone https://github.com/Drafteame/draft.git
cd draft

# Install dependencies
go mod download

# Install git hooks
task hooks

# Build and install locally
go install

# Verify installation
draft --version
```

---

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

Copyright (c) 2025 Draftea

---

## Support

For issues, questions, or contributions:

- **GitHub Issues**: [https://github.com/Drafteame/draft/issues](https://github.com/Drafteame/draft/issues)
- **Documentation**: See `CLAUDE.md` for detailed architecture information

---

**Built with ❤️ by the Draftea team**
