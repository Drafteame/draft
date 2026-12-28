# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Draft is a CLI tool for generating service and Lambda folder structures for Draftea Backend Services. It scaffolds serverless applications with Go, creating standardized project structures including Lambda functions, domains, configuration files, and service boilerplate.

## Core Commands

### Development
```bash
# Format code
task format

# Lint code
task lint

# Install git hooks
task hooks
```

### Building
The project uses `go install` for distribution. Build artifacts are managed in `.bin/` directories (ignored by git).

### Testing
Run `go test ./...`. Tests exist for templates (`internal/templates`), db:connect (`internal/actions/db/connect`: config resolution, tunnel probe, IAM token, MemoryDB secret) and AWS helpers (`internal/pkg/aws`).

### Running Draft Commands
```bash
# Create a new service (run from monorepo service folder)
draft new:service
draft new:service -w path/to/project
draft new:service -l path/to/legacy/service

# Create a new Lambda (run from monorepo root)
draft new:lambda
draft new:lambda -w path/to/project

# Create a new domain
draft new:domain

# Invoke a Lambda locally
draft invoke path/to/lambda
draft invoke --body '{"key": "value"}' path/to/lambda
draft invoke --body-file path/to/body.json path/to/lambda

# Local development commands
draft local:setup
draft local:migrate:up
draft local:migrate:down
draft local:migrate:force

# Sentry project management
draft sentry:project:create
draft sentry:project:delete

# Database SSM tunnel management
draft db:connect list                                 # List all configured connections
draft db:connect status                              # Show active tunnels and their status
draft db:connect start <type> <name>                 # Start a tunnel (type: postgres, redis, mongo)
draft db:connect start postgres turbo-dev            # Connect to turbo postgres in dev
draft db:connect start postgres turbo-prod --port 5540  # Connect with local port override
draft db:connect start postgres turbo-dev            # Postgres also gets an RDS IAM auth token into .pgpass (re-run to refresh)
draft db:connect start redis osb-validation-state-dev  # MemoryDB (memorydb: true): host/port/user from its secret, prints the redis-cli command
draft db:connect stop postgres turbo-dev             # Stop a specific tunnel
draft db:connect stop postgres                       # Stop all postgres tunnels
draft db:connect stop --all                          # Stop all active tunnels

# Deploy services (tool chosen from deploy.type in the service deploy.yml)
draft deploy:dev <service|path>                         # serverless-go/absent -> npm run deploy; draft-deploy -> dispatches the "Manual deploy (V3)" workflow of Drafteame/api
draft deploy:dev <service> --watch                      # draft-deploy only: follow the run with gh run watch, exit with its code
draft deploy:dev <service> --safe                       # draft-deploy only: safe_deploy (error on Serverless services)
draft deploy:dev <service> --dry-run --steps 5,50 ...   # draft-deploy only: optional V3 parameters, generally not needed (see README)
draft deploy:dev <service> --yes                        # draft-deploy only: skip the "Overwrite?" question
draft deploy:func:dev <service|path> <fn> [fn...]       # serverless-go/absent -> sls package + update-function-code; draft-deploy -> dispatches V3 with `functions`

# Mockery mock generation
draft mockery                                           # Run mockery for all .mockery.pkg.yml files
draft mockery path/to/.mockery.pkg.yml                 # Run mockery for specific package configs
draft mockery --jobs-num 5                             # Run with custom concurrent job limit (default: 5)
draft mockery --dry                                    # Dry run - validate configs without executing mockery
draft mockery --git-mod                                # Run only for packages with modified files (git diff)
draft mockery --git-mod --dry --jobs-num 10           # Combine flags for targeted validation
```

### Global Flags
- `-w, --working-dir`: Specify working directory
- `-d, --debug`: Enable debug mode
- `-t, --tty`: TTY mode (default: true)

### Service and Lambda Specific Flags
- `--use-dig`: Use Uber Dig for dependency injection instead of default pattern
- `-l, --legacy-path`: Path to legacy service (use legacy folder structure)

## Architecture

### Command Structure
Commands are registered in `main.go` using Cobra. Each command lives in `cmd/commands/` with its own subdirectory:
- `newservice` - Service scaffolding
- `newlambda` - Lambda scaffolding
- `newdomain` - Domain layer scaffolding
- `mockery` - Mockery mock generation with merged base and package configs
- `local/invoke` - Local Lambda invocation
- `local/migrate/*` - Database migration commands
- `sentry/project/create` - Sentry project creation
- `sentry/project/delete` - Sentry project deletion
- `config` - Configuration management
- `db/connect` - SSM port-forwarding tunnel management (subcommands: `list`, `status`, `start`, `stop`)

### Action Layer
The `internal/actions/` directory contains the business logic for each command. All creation actions follow a consistent 3-phase lifecycle:

1. **preCreate()** - Pre-execution hooks (e.g., Sentry project setup for new services)
2. **exec()** - Core logic with type-specific switch statements for lambda types or database types
3. **postCreate()** - Post-execution tasks (code formatting, file updates, running external tools)

Key action patterns:
- `New(input)` factory function creates action instances with input DTOs from forms
- `Exec()` orchestrates the entire lifecycle: preCreate → exec → postCreate
- Actions interact with template system to generate files, then manipulate existing files in postCreate

### Template System
Templates are embedded at compile time using `//go:embed` in `internal/templates/`. Template types:
- **Serverless templates** (`tmpl/sls/`): Service boilerplate, Lambda functions (HTTP, Cron, SQS, SNS+SQS, Plain, Custom)
- **Domain templates** (`tmpl/domain/`): Domain-driven design layers (domain, service, repository with Postgres and DynamoDB support)

Templates use Go's `text/template` and are loaded via `loadTemplate()` helper. Template factories return `[]byte` after rendering with data context from input DTOs.

### Lambda Types
The tool generates different Lambda structures based on trigger type:
- **HTTP**: API Gateway triggered, includes routing and DTOs
- **Cron**: EventBridge scheduled execution
- **SQS**: Queue-based processing with idempotency
- **SNS+SQS**: Combined SNS topic and SQS queue processing
- **Plain**: Generic Lambda for custom event sources
- **Custom**: User-defined custom event sources with configurable type path and optional idempotency

### Domain Generation
When creating domains with `draft new:domain`, the tool supports both interactive and non-interactive modes:

**Interactive Mode** (default):
- Domain path (automatically prefixed with `domains/` if not present)
- Database type selection (Postgres or DynamoDB)
- Database-specific configuration (table names, prefixes, etc.)
- For Postgres: Database selection from `.local-migrate-config.yml`

**Non-Interactive Mode** (CLI flags):
- `--domain-path, -p`: Domain folder path
- `--db-type`: Database type (postgres or dynamo)
- `--table-name`: Database table name
- `--db-prefix`: ID prefix for Postgres (3 characters)
- `--db-name`: Database name for Postgres (loaded from config)

**Database Configuration**:
For Postgres domains, available databases are dynamically loaded from `.local-migrate-config.yml`:
- Reads `migrations.databases` configuration
- Filters out test databases (`group: 'test'`)
- Converts snake_case names to PascalCase for provider functions
  - Example: `user_preferences` → `ProvideUserPreferences`
  - Example: `games_core` → `ProvideGamesCore`

Domain structure varies by database type:
- **Postgres**: Full CRUD with service layer, repository layer, builders, DAOs, providers, and domain models with search/filter capabilities
- **DynamoDB**: Simplified structure with repository and service layers optimized for NoSQL patterns

### Project Detection and Name Normalization
`internal/project/` contains utilities for:
- Extracting Go module names from `go.mod` via `GetPackage()` - stored in `data.Meta.PackageName`
- `NormalizeServiceName()` - Converts to kebab-case for folder names (e.g., "My Service" → "my-service")
- `NormalizeServicePackage()` - Converts to snake_case for Go package names (e.g., "My Service" → "my_service")
- Locating services in monorepos

### draft-deploy vs Serverless services
`new:service` generates a draft-deploy service (`ServiceFramework = "dd"`, templates in `internal/templates/tmpl/dd/`): `service.pkl`, `PklProject`, `deploy.yml` (`skip.feature: true` until the feature stage is defined), `deps.go`, `config/app/*` and a `cmd/<type>/<name>/lambda-config.pkl` per Lambda. No `serverless.yml`, `package.json` or `config/sls/*`. `-l` (legacy) keeps `ServiceFramework = "sls"`.
- `service.pkl` has the execution role as `resources.role` (managed by draft-deploy, trust `lambda.amazonaws.com`, the statements of `config/sls/lambda-role.yml` plus a `vpc-access` policy for the ENI permissions `AWSLambdaVPCAccessExecutionRole` gave), the environment, `otelConfigLayerVersions` (per stage, `throw` if missing) and, when needed, the HTTP API (`resources.httpApi` managed by draft-deploy + `httpApi` block, no `apiId`). The custom domain is `api-origin.<stage>.draftea.com` (`httpDomains`); stages without an entry get no mapping.
- `new:lambda` picks the layout by file: `service.pkl` present → writes `lambda-config.pkl` (functions are found by glob, `deps.go` is still edited; an HTTP lambda declares the HTTP API in `service.pkl` through `data.NextPklResourceTag` / `data.NextPklHTTPAPITag` if it is not there); otherwise the Serverless path (`serverless.yml` + `lambda-config.yml`).
- Reserved concurrency (`medium.http`) becomes `conc.resolve(stg, "medium", "http")` from `jumpshipshared`, only for prod (never 0).
- Verify generated PKL with `pkl project resolve` + `STAGE=<stage> pkl eval -f json --project-dir <service> <service>/service.pkl` against the `config/pkl` of the monorepo.

### Legacy vs Modern Structure
The tool supports two folder structures:
- **Modern**: `cmd/<lambda-type>/<lambda-name>/`
- **Legacy**: `<lambda-type>/<lambda-name>/`

Determined by the `-l` flag or interactive prompts.

### Build System
`internal/pkg/build/` compiles all Lambda functions in parallel:
- Searches for `main.go` files in `cmd/` folders
- Builds with `-tags local -ldflags="-s -w"` for local development
- Outputs binaries to `.bin/` structure mirroring source paths
- Uses goroutine pools limited by CPU count

### Forms and User Input
`internal/forms/` provides interactive CLI prompts using `charmbracelet/huh` with functional options pattern:
- Multi-step forms for service/lambda/domain creation (e.g., baseForm → frameDetails → type-specific forms)
- Input validation and conditional fields based on previous selections
- Support for TTY and non-TTY modes (CI/CD compatibility)
- Generic options pattern: `inputs.Text()`, `inputs.Select()`, `inputs.Confirm()` with `WithDescription`, `WithValue`, `WithValidation`, etc.

### Mockery Command
The `draft mockery` command provides concurrent mock generation with configuration merging:
- **Base Config**: Loads shared settings from `.mockery.base.yml` at project root
- **Package Configs**: Searches for or accepts specific `.mockery.pkg.yml` files in service directories
- **Config Merging**: Deep merges base and package configs (package settings take precedence)
- **Concurrent Execution**: Runs mockery jobs in parallel with configurable concurrency (`--jobs-num` flag, default: 5)
  - Semaphore acquired BEFORE spawning goroutines for proper concurrency control
  - Real-time progress updates with spinner showing completed/total packages
- **Temporary Files**: Creates temporary merged config files (`.mockery.tmp.*.yml`) that are automatically cleaned up
- **Progress Reporting**: Shows real-time progress with spinner and execution statistics
- **Error Handling**: Continues execution on failures, reports all errors at the end, exits with code 1 if any failed
- **Dry Run Mode** (`--dry`): Validates and prepares all configs without executing mockery commands
  - Useful for CI/CD pipelines to verify configuration correctness
  - Completes significantly faster than actual execution
- **Git Diff Mode** (`--git-mod`): Only processes packages with modified files
  - Compares `HEAD` with `origin/main` (or `origin/master` as fallback)
  - Extracts directories from modified files and searches for `.mockery.pkg.yml` in those directories and parents
  - Automatically deduplicates found configs
  - Cannot be combined with explicit config file paths
- **Graceful Cancellation**: Handles Ctrl+C (SIGINT) and SIGTERM signals
  - Stops spawning new goroutines immediately
  - Waits for running tasks to complete gracefully
  - Cleans up all temporary files via defer
  - Displays cancellation summary with completed/cancelled counts
  - Context propagated from `main.go` through Cobra commands

Implementation in `internal/actions/mockery/`:
1. Validates inputs and finds/validates config files (via explicit paths, git diff, or directory walk)
2. Loads base configuration from `.mockery.base.yml`
3. Creates temporary merged configs for each package
4. Executes mockery concurrently with semaphore-based concurrency control
   - Monitors context for cancellation signals
   - Checks context before spawning each goroutine
   - Uses `select` on semaphore acquisition to respect cancellation
5. Cleans up temporary files and displays execution summary (or cancellation summary if interrupted)

The `new:domain` action integrates with the mockery action layer:
- Creates `.mockery.pkg.yml` files for service and repository packages
- Calls the mockery action directly (reuses `internal/actions/mockery`)
- Passes context for cancellation support
- Runs with jobsNum=2 for concurrent service and repository mock generation
- Benefits from progress reporting and error handling of the main mockery action

### Deploy Commands
`draft deploy:<stage>` / `draft deploy:func:<stage>` (`cmd/commands/deploy`, `internal/actions/deploy`) pick the tool per service from `deploy.type` in its `deploy.yml`, with the same semantics as CI (`deploy_type_of` in backend-ci): a string applies to every stage, a map is indexed by the command's stage, and absent/empty/missing-stage means Serverless. `serverless-go` is Serverless, `draft-deploy` is the draft-deploy CLI, any other value is an error before anything runs; an unparseable `deploy.yml` is also an error.

- `deploytype.go` resolves the type and reads `deploy.envs.SERVICE_NAME`; `resolve.go` finds services by name in `serverless.yml` (`service:`) and `service.pkl` (`name = "..."`, top-level literal), and when both match `deploy.yml` decides; `draftdeploy.go` holds the draft-deploy path.
- draft-deploy path: the recoverable mode of draft-deploy only runs in CI (the run id owns the lease and a takeover asks GitHub whether that run is alive), so `draft` never runs draft-deploy itself and never invents `GITHUB_RUN_ID`. It checks that `origin` is `Drafteame/api`, the tracked tree is clean, and `git ls-remote` shows the branch at the local HEAD, then runs `gh workflow run deploy_manual_v3.yml --repo Drafteame/api --ref main -f stage=<stage> -f version=<branch> -f service=<SERVICE_NAME>` plus one `-f <input>=<value>` per flag that is set (`DeployParams.inputs()`; empty values are never sent, so service.pkl and the engine defaults apply; `deploy:func` sends `functions=<a,b>`). Those flags apply only to draft-deploy services (a Serverless service is an error). The run link comes from the dispatch output, else from `gh run list` matched by the run-name (`Manual deploy V3: (<stage>) <service> <branch>[ [<functions>]][ (dry run)]`), with a bounded wait. `--dry-run` neither reads the status nor asks. `--watch` runs `gh run watch <id> --exit-status` and ends with its code (`ExitError`). Before the dispatch `confirmOverwrite` (`internal/actions/deploy/overwrite.go`) reads `draft-deploy status --json --service-name <svc> --stage <stage> --profile <profile> --state-table draft_deploy_state --package-bucket draft-deploy-packages-<stage>`; "recent" is max(`finishedAt`, `rolledBackAt`) within 2 h. It asks `Overwrite? [y/N]` when `live` is from another actor or branch (or has no actor), or when `rolledBackAt` is recent; it does not ask when `live.branch` is `main`, unless `rolledBackAt` is recent (an empty branch is asked about); when `live.actor` ends in `[bot]` and `live.releaseSha` is set, the text names the PR (`pullRequestOf`, `gh api repos/Drafteame/api/commits/<sha>/pulls`) picks the person with `pullRequestFilter` (the PR author; for a bot author the `Solicitado por: @<login>` line of the body, else the first assignee, else the bot) and falls back to the bot actor on any failure; an unreadable status warns and asks anyway; `--yes` skips everything. The status needs draft-deploy >= v0.17.0 (`live.actor`, `live.branch`, `finishedAt`, `rolledBackAt`). `--safe` adds `-f safe_deploy=true`.
- `deploy:prod` of a draft-deploy service is refused before any command runs, `deploy:func:prod` too (prod ships from CI with a progressive rollout; Serverless prod is unchanged).
- Serverless path (`serverless.go`): `pnpm install` if `pnpm-lock.yaml`, else `npm install` (skipped without `package.json`); with `serverless.pkl` + `PklProject` the config is rendered to `serverless.json` (`STAGE=<stage> pkl eval -f json -o serverless.json --project-dir . serverless.pkl`) and sls runs with `--config serverless.json` (`deploy:<stage>` calls `sls deploy` directly, keeping `ExtraSLSParams`); otherwise `serverless.yml` and `npm run deploy` as before. `deploy:func` uploads the zip to the stack's `ServerlessDeploymentBucket` (`manual-deploy/<fn>/<UTC timestamp>.zip`), `update-function-code --s3-bucket/--s3-key`, always `s3 rm`, then `wait function-updated`, publish and alias.
- Tests stub `runCmd`, `streamCmd`, `sleep` and `now`; they never run git or gh. Serverless tests stub `shell`, `shellStream` and `getAccountID`.

### DB Connect Command
`draft db:connect` manages SSM port-forwarding tunnels to remote databases. Unlike other commands it uses subcommands (not the flat `cmd:subcmd` pattern):

```
cmd/commands/db/connect/
  connect.go        ← parent cobra command, registers subcommands
  list/list.go      ← db:connect list
  status/status.go  ← db:connect status
  start/start.go    ← db:connect start <type> <name> [--port/-p]
  stop/stop.go      ← db:connect stop [type] [name] [--all]

internal/actions/db/connect/
  connect.go    ← shared types (ConnConfig, ResolvedConnection, RuntimeEntry, etc.)
  config.go     ← loadConfig(), ResolveConnection(), buildHost(), validateInstance(), displayHost(), splitServiceEnv()
  runtime.go    ← loadRuntimeState(), saveRuntimeState(), isProcessAlive()
  exec.go       ← launchTunnel(), waitForTunnel(), checkPortFree()
  list.go       ← List() — enumerates all type×instance×env combinations
  status.go     ← Status() — reads state, verifies PIDs live, cleans dead entries
  start.go      ← Start(StartInput) — resolves config, reads the MemoryDB secret, checks port, launches tunnel, optionally issues IAM token
  memorydb.go   ← memoryDBSecretName(), resolveMemoryDB() (secret via internal/pkg/aws/secretsmanager.go), memoryDBConnectCommand()
  stop.go       ← Stop(StopInput) — stopAll / stopByType / stopOne + killEntry() (removes .pgpass entry)
  iam.go        ← issueIAMToken(), refreshToken(), generateAuthToken() (SDK signer via internal/pkg/aws/rds.go), resolveIAMUser()
  pgpass.go     ← pgpassPath() ($PGPASSFILE or ~/.pgpass), upsertPgpassEntry(), removePgpassEntry(), escapePgpass()
```

Key behaviors:
- **Subprocess isolation**: tunnel launched with `Setpgid=true` (own process group) so terminal doesn't hang and `stop` can kill the entire group including the Session Manager Plugin child
- **Liveness verification**: `start` polls every 300ms (up to 10s) until the local port accepts a TCP connection, then `confirmTunnel()` keeps that connection open: the plugin opens the port before the bastion has reached anything, so a wrong host or closed remote port only shows up afterwards. Postgres gets an `SSLRequest` probe: the one-byte reply is success and no reply within `tunnelSettleTimeout` (3s) is an error (unknown proxy names can hang instead of failing DNS). Other engines send nothing (TLS-only endpoints) and succeed after 3s of silence. EOF on the probe connection or the process exiting is always an error, with the session log tail
- **Lazy state cleanup**: dead entries (idle timeout, manual kill) are cleaned from state on next `status` or `start` call, together with their `.pgpass` entry — no background monitor needed
- **Session logs**: `aws ssm` stdout/stderr go to `~/.draft/dbconnect-logs/<type>_<name>.log` (a file, not a pipe, so the detached tunnel survives `draft` exiting); the log tail is embedded in startup errors
- **Connection name convention**: `{service}-{env}` (e.g. `turbo-dev`, `turbo-prod`) — `splitServiceEnv()` parses it back into service + env at resolution time
- **MemoryDB (redis instance with `memorydb: true`)**: the cluster comes from `infra-draftea/aws/memorydb`, which names it `{service}-{env}` and stores its connection in the secret `memorydb-{service}-{env}` (`ADDR`, `PORT`, `USER`, `PASS`, all strings). `ResolveConnection` leaves `Host` empty and sets `Secret`; `start` reads the secret (bastion profile/region, `getSecretString` is a package var stubbed in tests) before launching anything and takes `Host` from `ADDR`, `RemotePort` from `PORT` (empty keeps the default) and the ACL user from `USER`. `PASS` is never decoded and decoding errors never quote the secret. `start` prints `REDISCLI_AUTH="$(aws secretsmanager get-secret-value … | jq -r .PASS)" redis-cli -p <port> --tls --insecure --user <user>` (just `redis-cli -p <port> --tls --insecure` when `USER` is empty, open-access) and a `READONLY` hint: the cluster endpoint resolves to every node and a replica answers `MOVED` otherwise. `list` makes no AWS call and shows `secret:memorydb-{service}-{env}` as the host. Nothing extra on `stop`
- **IAM auth (postgres, always on)**: postgres tunnels target the RDS Proxy with IAM auth (`proxy-{service}-{env}-iam.proxy-{clusters.rds}`), which rejects passwords. `start` signs the token locally with the AWS SDK (`aws.GenerateRDSAuthToken` in `internal/pkg/aws/rds.go`, module `feature/rds/auth`) using the bastion profile/region, the proxy host and the remote port, then writes `localhost:<local_port>:*:<user>:<token>` to the password file (`:` and `\` escaped, file mode 0600). Tokens are valid for new logins during 15 minutes; `start` on an already running postgres tunnel only refreshes the token (`refreshToken()`); for other engines it is an error. The user is always `DRAFTEA_EMAIL` (exported by home-manager from `identity.nix`, set with `hms-set-email`); no override flag, no prompt, no config file fallback, by design. `RuntimeEntry.IAMUser` records the user so `stop` removes the entry. `generateRDSAuthToken` is a package var stubbed in tests

## Configuration Files

### Pkl Configuration
Services use Pkl (configuration language) for app config:
- `config/app/app.pkl` - Application configuration
- `config/app/modules.pkl` - Pkl module imports

### Serverless Framework
- `serverless.yml` - Service definition and Lambda configuration
- `lambda-config.yml` - Per-Lambda configuration files
- `config/sls/environment.yml` - Environment variables
- `config/sls/resources.yml` - Lambda roles and permissions

### Mockery Configuration
- `.mockery.yml` - Project-level mockery configuration (used by `new:domain` action)
- `.mockery.base.yml` - Base configuration for `draft mockery` command (shared settings)
- `.mockery.pkg.yml` - Package-specific mockery configurations (merged with base config by `draft mockery`)

### DB Connect Configuration
- `~/.draft/dbconnect.yml` - SSM tunnel definitions (global, not per-project)
- `~/.draft/dbconnect.state.json` - Runtime state: active PIDs, ports, timestamps (auto-managed)

The `dbconnect.yml` structure:
```yaml
defaults:          # remote port per engine type
environments:      # dev/prod bastions and cluster host suffixes
  dev:
    bastion: { target, profile, region }
    clusters: { rds, cache, cache_serverless, docdb }    # host suffix fragments
  prod: ...
connections:       # instances per engine type
  postgres:
    instances:
      - name: turbo
        local_ports: { dev: 56000, prod: 56011 }
  redis:
    instances:
      - name: api-cache
        serverless: true                 # redis only, applies to every env
        local_ports: { dev: 56150, prod: 56151 }
      - name: osb-validation-state
        memorydb: true                   # redis only; host/port/user from secret memorydb-{name}-{env}
        local_ports: { dev: 56160, prod: 56161 }
  mongo: ...
```

Host is built at runtime per engine:
- **Postgres**: `proxy-{name}-{env}-iam.proxy-{clusters.rds}` (RDS Proxy with IAM auth)
- **Redis**: `{name}-{env}.{clusters.cache}`
- **Redis (serverless)**: `{name}-{env}-{clusters.cache_serverless}` (error if `cache_serverless` is unset; `serverless` on postgres/mongo is a validation error)
- **Redis (MemoryDB)**: not built; `ADDR`/`PORT` of the secret `memorydb-{name}-{env}`, read on `start` (`memorydb` on postgres/mongo, or together with `serverless`, is a validation error)
- **MongoDB**: `draftea-{env}-maincluster.cluster-{clusters.docdb}`

## Code Standards

### Linting
- Uses `revive` with `revive.toml` configuration
- `go vet` for standard Go checks
- Enforced in CI via GitHub Actions

### Commit Conventions
- Commitizen for commit message formatting
- Commits must follow conventional commit format
- Enforced in PR checks (`.github/workflows/pull_request.yml`)
- PR titles must also follow conventional commit format

### Code Organization
- `internal/pkg/` contains reusable utilities (files, exec, crypto, AWS, build, log, dirs, etc.)
  - `internal/pkg/dirs/` provides directory operations including:
    - `Walk()` function that respects `.gitignore` patterns by default
    - Parses `.gitignore` from root directory and filters files/directories automatically
    - Supports rooted patterns (`/dist`), directory-only patterns (`node_modules/`), negation patterns (`!important.txt`), and glob patterns (`**/*.yml`)
    - Optional `skipGitignore` parameter to disable `.gitignore` filtering
    - Used by mockery command to automatically skip vendor, node_modules, and other ignored directories
  - `internal/pkg/migrateconfig/` provides database configuration utilities:
    - Reads and parses `.local-migrate-config.yml` from project root
    - Extracts `migrations.databases` configuration
    - Filters databases by group (excludes `group: 'test'`)
    - Provides `ToPascalCase()` for converting snake_case to PascalCase
    - Formats database names for display in forms
- `internal/dtos/` for data transfer objects passed between commands, forms, and actions
- `internal/data/` for global state (flags, metadata, placeholder tags)
- `cmd/commands/internal/common/` for command-level shared code
- `internal/project/` for project detection and name normalization

### Placeholder Tag System
The codebase uses placeholder comments to mark insertion points for incremental additions:
- `data.NextImportTag` (`//draft:next-import`) - Marks where to insert new imports in `deps.go`
- `data.NextLambdaImportTag` (`#draft:next-lambda-import`) - Marks where to insert new lambda references in `serverless.yml`
- `data.NextDbModelTag` (`//draft:next-db-model`) - Marks where to insert new database models in Postgres provider test migrations

Post-create hooks use string replacement to insert new content while preserving the tag for future additions. This pattern avoids AST parsing for file manipulation. The tags are defined in `internal/data/tags.go`.

## Nix Integration
The project uses Nix flakes (`flake.nix`) for:
- Version management of Nix modules
- Script `update-nix-hashes.sh` updates vendor hashes for the Nix flake
- `internal/pkg/nix-metadata/` checks Nix module versions on startup
- Nix metadata is stored in `$HOME/.config/.nix-metadata.json` containing system info, git user info, and version information
- The tool prompts for Nix module updates if version is outdated (checked every 24 hours, prompts every 2 hours if declined)

## Key Implementation Patterns

### Type-Based Dispatch
Lambda and domain creation use switch statements on type strings rather than polymorphism:
```go
switch nl.input.LambdaType {
case "plain": return nl.createPlain()
case "http":  return nl.createHttp()
// etc.
}
```

### Post-Create File Updates
New lambdas are added to existing files via string replacement:
1. `addToDepsGo()` - Inserts import into `deps.go` before placeholder tag
2. `addToServerlessYAML()` - Adds lambda reference to `serverless.yml`
3. `format()` - Runs goimports/gofmt on modified files
4. `restoreDepsTag()` - Re-adds placeholder tag for next insertion

New domains have a different post-create flow:
1. `postgresModels()` (Postgres only) - Adds domain DAOs to provider test migrations using `NextDbModelTag`
2. `mockery()` - Creates `.mockery.pkg.yml` files and runs mockery action to generate mocks
   - Reuses `internal/actions/mockery` for concurrent execution
   - Passes context for cancellation support
   - Runs with jobsNum=2 for service and repository
3. `format()` - Runs goimports/gofmt on generated files

### Global State Usage
Minimal global state in `internal/data/`:
- `data.Flags` - CLI flags (WorkingDir, Debug, TTY, NoSentry)
- `data.Meta` - Project metadata loaded from `go.mod` at startup
- Placeholder tag constants for file manipulation
