## v1.34.0 (2026-12-16)


- chore(ci): update vendor hash for version 1.34.0
- feat(deploy): dispatch Manual deploy V3 with draft-deploy parameters and functions (#235)

## v1.33.0 (2026-12-15)


- chore(ci): update vendor hash for version 1.33.0
- feat(deploy): sls deploy parity with the api scripts and scaffold for draft-deploy [DEV-1064] [DEV-1145] (#234)

## v1.32.0 (2026-12-15)


- chore(ci): update vendor hash for version 1.32.0
- feat(deploy): name the requester when the pull request is a bot's [DEV-1064] (#233)

## v1.31.0 (2026-12-15)


- chore(ci): update vendor hash for version 1.31.0
- feat(deploy): name the pull request instead of a bot in the overwrite question [DEV-1064] (#232)

## v1.30.0 (2026-12-15)


- chore(ci): update vendor hash for version 1.30.0
- feat(deploy): add --safe and ask before replacing a recent deploy of someone else [DEV-1064] (#231)

## v1.29.0 (2026-12-14)


- chore(ci): update vendor hash for version 1.29.0
- feat(deploy): choose the deploy tool from deploy.type in deploy.yml [DEV-1144] (#229)

## v1.28.0 (2026-11-25)


- chore(ci): update vendor hash for version 1.28.0
- feat(db-connect): postgres tunnels through the IAM RDS Proxy with the token in .pgpass (#228)

## v1.27.0 (2026-10-06)


- chore(ci): update vendor hash for version 1.27.0
- feat(db-connect): support ElastiCache Serverless redis instances (#225)
- Co-authored-by: Gabriel Bursztein <gabrielbursztein94@gmail.com>
Co-authored-by: Claude Opus 5.5 <noreply@anthropic.com>

## v1.26.1 (2026-10-06)


- chore(ci): update vendor hash for version 1.26.1
- fix(deploy): use service-local sls binary in deploy:func commands (#224)

## v1.26.0 (2026-07-23)


- chore(ci): update vendor hash for version 1.26.0
- feat: enforce otel-only tracing in service and lambda scaffolding [DEV-590] (#205)
- chore(deps): bump golang.org/x/crypto from 0.44.0 to 0.45.0 (#176)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Nicolás García <58498506+negarciacamilo@users.noreply.github.com>

## v1.25.3 (2026-07-23)


- chore(ci): update vendor hash for version 1.25.3
- chore(deps): bump github.com/getsentry/sentry-go from 0.38.0 to 0.40.0 (#183)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ssm from 1.67.2 to 1.67.5 (#184)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Nicolás García <58498506+negarciacamilo@users.noreply.github.com>
- chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.20 to 1.32.3 (#185)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
- chore(deps): bump github.com/spf13/cobra from 1.10.1 to 1.10.2 (#186)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Nicolás García <58498506+negarciacamilo@users.noreply.github.com>

## v1.25.2 (2026-07-23)


- chore(ci): update vendor hash for version 1.25.2
- chore(deps): bump aws-actions/configure-aws-credentials from 5 to 6 (#192)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
- chore(deps): bump goreleaser/goreleaser-action from 6 to 7 (#193)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
- chore(deps): bump ad-m/github-push-action from 0.8.0 to 1.1.0 (#199)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>

## v1.25.1 (2026-07-16)


- chore(ci): update vendor hash for version 1.25.1
- fix: wait for final postgres server (#204)
- Co-authored-by: Cursor <cursoragent@cursor.com>

## v1.25.0 (2026-05-18)


- chore(ci): update vendor hash for version 1.25.0
- feat: add OpenTelemetry-aware scaffolding to new:lambda, new:service and new:domain [DEV-542] (#203)
- Co-authored-by: github-actions[bot] <github-actions[bot]@users.noreply.github.com>

## v1.24.0 (2026-05-18)


- chore(ci): update vendor hash for version 1.24.0
- feat: [DEV-536] publish version and update alias after function deploy (#202)
- Co-authored-by: Claude Sonnet 4.6 <noreply@anthropic.com>

## v1.23.1 (2026-04-16)


- chore(ci): update vendor hash for version 1.23.1
- chore: add SyncSecretsDry flag to skip secrets sync in prod deployments (#200)

## v1.23.0 (2026-04-09)


- chore(ci): update vendor hash for version 1.23.0
- feat: support multiple functions in deploy:func commands (#198)
- Co-authored-by: Ariel Santos <ariel.santos@draftea.com>

## v1.22.0 (2026-04-09)


- chore(ci): update vendor hash for version 1.22.0
- feat: [DEV-477] deploy commands (#197)
- Co-authored-by: Ariel Santos <ariel.santos@draftea.com>

## v1.21.2 (2026-03-11)


- chore(ci): update vendor hash for version 1.21.2
- chore: [PLA-224] add dbconnect command for SSM port-forwarding tunnels (#196)
- Co-authored-by: Ariel Santos <ariel.santos@draftea.com>

## v1.21.1 (2026-02-25)


- chore(ci): update vendor hash for version 1.21.1
- refactor: change build strategy to merge (#195)

## v1.21.0 (2026-02-25)


- chore(ci): update vendor hash for version 1.21.0
- feat: no TTY option for mockery (#194)

## v1.20.1 (2026-01-30)


- chore(ci): update vendor hash for version 1.20.1
- chore: [DEV-411] update service templates (#191)
- Co-authored-by: Ariel Santos <ariel.santos@draftea.com>

## v1.20.0 (2026-01-29)


- chore(ci): update vendor hash for version 1.20.0
- feat: enhance formatting functions to support dynamic paths for code generation [DEV-409] (#190)
- ci: bump actions/checkout from 5 to 6 (#177)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>

## v1.19.2 (2026-01-21)


- chore(ci): update vendor hash for version 1.19.2
- chore: run init.sql on migrate up command (#189)

## v1.19.1 (2026-01-21)


- chore(ci): update vendor hash for version 1.19.1
- chore: improve draft new service command (#188)

## v1.19.0 (2026-01-16)


- chore(ci): update vendor hash for version 1.19.0
- feat: enhance new:domain with dynamic database config and CLI flags (#187)
- Co-authored-by: Claude Sonnet 4.5 <noreply@anthropic.com>

## v1.18.0 (2025-11-17)


- chore(ci): update vendor hash for version 1.18.0
- feat: mockery command (#171)
- Co-authored-by: Eduardo Aguilar <dante.aguilar41@gmail.com>

## v1.17.2 (2025-11-14)


- chore(ci): update vendor hash for version 1.17.2
- fix: sqs lambda templates (#172)
- ci: bump actions/setup-python from 5 to 6 (#137)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>
- ci: bump actions/setup-go from 5 to 6 (#136)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>
- ci: bump actions/checkout from 4 to 5 (#128)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>

## v1.17.1 (2025-11-11)


- chore(ci): update vendor hash for version 1.17.1
- chore: complete code refactor (#163)

## v1.17.0 (2025-11-11)


- chore(ci): update vendor hash for version 1.17.0
- feat: add support for DynamoDB in new domain creation (scaffolding only) (#157)

## v1.16.1 (2025-11-11)


- chore(ci): update vendor hash for version 1.16.1
- chore: save (#162)
- ci: add job to upload artifact (#161)

## v1.16.0 (2025-11-10)


- chore(ci): update vendor hash for version 1.16.0
- feat: custom lambda (#158)

## v1.15.4 (2025-11-10)


- chore(ci): update vendor hash for version 1.15.4
- fix: postgres domain (#159)

## v1.15.3 (2025-11-07)


- chore(ci): update vendor hash for version 1.15.3
- chore: [pla-206] command improvements (#154)

## v1.15.2 (2025-11-07)


- chore(ci): update vendor hash for version 1.15.2
- chore: [PLA-205] get sentry token to create sentry project (#153)

## v1.15.1 (2025-11-06)


- chore(ci): update vendor hash for version 1.15.1
- chore: adjust app.pkl template to load global config (#156)

## v1.15.0 (2025-11-06)


- chore(ci): update vendor hash for version 1.15.0
- feat: add sentry project create command (#155)

## v1.14.3 (2025-11-05)


- chore(ci): update vendor hash for version 1.14.3
- chore: flag port is added (#152)

## v1.14.2 (2025-09-18)


- chore(ci): update vendor hash for version 1.14.2
- chore: [DEV-108] add new lambda structure (#140)

## v1.14.1 (2025-09-15)


- chore(ci): update vendor hash for version 1.14.1
- fix: update postgres container name in health check (#145)

## v1.14.0 (2025-08-20)


- chore(ci): update vendor hash for version 1.14.0
- feat: add proper log package for all commands (#134)
- Co-authored-by: Copilot <175728472+Copilot@users.noreply.github.com>

## v1.13.1 (2025-08-19)


- chore(ci): update vendor hash for version 1.13.1
- fix: embed pkl process (#133)

## v1.13.0 (2025-08-19)


- chore(ci): update vendor hash for version 1.13.0
- feat: automatic local body (#129)

## v1.12.1 (2025-05-29)


- chore(ci): update vendor hash for version 1.12.1
- deps: upgrade (#101)

## v1.12.0 (2025-05-22)


- chore(ci): update vendor hash for version 1.12.0
- feat: [DEV-2] [DEV-3] add migrate force and migrate down (#100)

## v1.11.2 (2025-05-08)


- chore(ci): update vendor hash for version 1.11.2
- fix: remove deprecated git token flow (#99)

## v1.11.1 (2025-03-27)


- chore(ci): update vendor hash for version 1.11.1
- chore: bypass docker executions on local setup (#86)

## v1.11.0 (2025-03-27)


- chore(ci): update vendor hash for version 1.11.0
- feat: add commands for local setup data (#85)

## v1.10.1 (2025-03-26)


- chore(ci): update vendor hash for version 1.10.1
- refactor: migrate up (#84)

## v1.10.0 (2025-03-26)


- chore(ci): update vendor hash for version 1.10.0
- feat: migrate all (#83)
- ci: bump cachix/install-nix-action from 25 to 31 (#71)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>

## v1.9.1 (2025-03-26)


- chore(ci): update vendor hash for version 1.9.1
- fix: [PLA-59] wrong integration with new injection providers (#78)
- Co-authored-by: Copilot <175728472+Copilot@users.noreply.github.com>

## v1.9.0 (2025-03-12)


- chore(ci): update vendor hash for version 1.9.0
- feat: [PLA-23] local migrate up (#76)
- Co-authored-by: Copilot <175728472+Copilot@users.noreply.github.com>

## v1.8.2 (2025-03-11)


- chore(ci): update vendor hash for version 1.8.2
- chore: [PLA-22] regrup invoke command as local:invoke (#75)

## v1.8.1 (2025-03-11)


- chore(ci): update vendor hash for version 1.8.1
- fix: extract (#74)
- fix: install from tar (#73)
- fix: script for hash generation (#72)

## v1.8.0 (2025-03-07)


- chore(ci): update vendor hash for version 1.8.0
- fix: mod tidy (#70)
- feat: [PLA-1] add invoke command to call lambdas locally (#69)

## v1.7.0 (2025-01-30)


- chore(ci): update vendor hash for version 1.7.0
- fix: escaped character in vendor hash (#46)
- feat: added check module version to commands (#43)
- feat: fetch gh from ssm (#45)

## v1.6.2 (2025-01-09)


- chore(ci): update vendor hash for version 1.6.2
- fix: new service command (#40)

## v1.6.1 (2025-01-09)


- chore(ci): update vendor hash for version 1.6.1
- fix: change runners (#39)
- chore: add flake project with hash auto cretion (#38)

## v1.6.0 (2025-01-08)


- feat: new legacy lambda creation with new service structure (#37)
- ci: add name workflow (#36)
- ci: add file (#35)

## v1.5.1 (2025-01-06)


- deps: bump github.com/getsentry/sentry-go from 0.30.0 to 0.31.1 (#33)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>

## v1.5.0 (2025-01-06)


- feat: add command to delete projects (#32)

## v1.4.0 (2024-12-28)


- feat: service list (#31)
- ci: fix bump job condition (#30)

## v1.3.2 (2024-12-28)


- chore: fix set version on build binary (#29)

## v1.3.1 (2024-12-27)


- refactor: inputs, froms and templates (#28)
- ci: bump commitizen-tools/commitizen-action from 0.23.0 to 0.23.1 (#27)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>

## v1.3.0 (2024-12-21)


- feat: new domains command (#26)

## v1.2.3 (2024-12-17)


- deps: bump github.com/getsentry/sentry-go from 0.29.1 to 0.30.0 (#23)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>
- ci: bump commitizen-tools/commitizen-action from 0.22.0 to 0.23.0 (#24)
- Signed-off-by: dependabot[bot] <support@github.com>
Co-authored-by: dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>
Co-authored-by: Eduardo Aguilar Yépez <dante.aguilar41@gmail.com>

## v1.2.2 (2024-12-17)


- fix: wrong paths (#25)

## v1.2.1 (2024-12-02)


- fix: wrong build of new lambda file paths (#22)

## v1.2.0 (2024-11-29)


- feat: sentry support (#21)
- Co-authored-by: Eduardo Aguilar <dante.aguilar41@gmail.com>

## v1.1.0 (2024-11-27)


- feat: load package name from root go.mod file (#20)

## v1.0.4 (2024-11-26)


- chore: change iam roles reference (#19)

## v1.0.3 (2024-11-26)


- fix: template paths and conditions (#18)

## v1.0.2 (2024-11-26)


- chore: add form validations (#17)

## v1.0.1 (2024-11-26)


- fix: bad flags use and install entry point (#16)
- docs: fix install command (#15)
- docs: add images to doc examples (#14)
- ci: skip bump for ci changes (#13)
- ci: update release config (#12)

## v1.0.0 (2024-11-18)


- break: change structure to work with monorepo (#10)

## v0.4.1 (2022-02-16)


- bump: version 0.4.0 → 0.4.1
- fix: hardcoded name and version for mongo migrations

## v0.4.0 (2022-02-01)


- bump: version 0.3.0 → 0.4.0
- feat: add adapters cLI command
- fix: lambda imports and initialization
- feat: add repository inteface and fix imports
- fix: mongo migration package on templates
- fix: router error creation

## v0.3.0 (2022-01-13)


- bump: version 0.2.1 → 0.3.0
- chore: update precommit versions
- feat: add migration commands

## v0.2.1 (2022-01-04)


- bump: version 0.2.0 → 0.2.1
- fix: release webhook config

## v0.2.0 (2022-01-04)


- bump: version 0.1.0 → 0.2.0
- feat: add release webhook
- feat: add new lambda actions
- fix: release version format
- chore: update dependencies
- update readme install
- chore: add format command to make file
- bump: version 0.0.0 → 0.1.0
- fix: release action
- fix: test and lint stages
- feat: add documentation
- fix: git ignore list
- feat: initial commit
