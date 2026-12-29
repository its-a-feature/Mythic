# Testing Mythic

Use Go 1.27 for the backend and CLI, and Node.js 24 with npm for the React UI. Keep the full repository checkout available because the backend tests read migrations and Hasura metadata from it. Start the commands below at the repository root unless a section gives a different working directory.

## Backend, CLI, and React tests

Run the three suites separately. The default runs need their language dependencies and run without a Mythic stack. Leave the integration environment variables in the sections below unset for these runs.

```sh
(cd mythic-docker/src && GOEXPERIMENT=jsonv2 go test -tags=nomsgpack -count=1 ./...)
(cd Mythic_CLI/src && go test -count=1 ./...)
```

The backend command uses the server build's `jsonv2` experiment and `nomsgpack` tag. `-count=1` forces Go to run the tests again. The CLI command includes Go's default vet checks. To check just the CLI packages with test files, run `go test -count=1 ./cmd/internal ./cmd/utils` from `Mythic_CLI/src`.

For connectivity to an already configured and running instance, run `./mythic-cli test` from the repository root. It uses that instance's RabbitMQ, web UI, and GraphQL settings.

```sh
cd MythicReactUI
npm ci --legacy-peer-deps
CI=true npm run react-test -- --watchAll=false --runInBand
```

The install flags match the React Dockerfile. `CI=true` and `--watchAll=false` give a one-shot Jest run. To rerun one file, append `--runTestsByPath` and its path relative to `MythicReactUI`, for example `--runTestsByPath src/components/pages/Callbacks/taskingReferencesLink.test.js`.

To rerun a backend test or subtest, select the package and use `-run` with `-v` to show the assertion and skip reasons. For example, from `mythic-docker/src`:

```sh
GOEXPERIMENT=jsonv2 go test -tags=nomsgpack -count=1 -v \
  -run '^TestNewCallbackMessageTemplate$/^values_are_substituted_once$' ./database
```

### Generated authorization artifacts

From the repository root, `make check_authorization` verifies that the generated authorization artifacts match the current models, routes, and metadata. `make test_authorization` runs the same check followed by tests in the authorization, authentication, database, webserver, and RabbitMQ packages. After intentional changes to the authorization inputs, run `make build_authorization` to regenerate the artifacts and rerun the check.

## PostgreSQL integration tests

Use a disposable PostgreSQL database with a direct connection. These fixtures create temporary tables, a private schema, or a fresh database. They run without RabbitMQ, Hasura, or a running Mythic server. The repository's PostgreSQL image uses PostgreSQL 15.

The fixture tests report `SKIP` when their environment variable is unset. Keep `-v` enabled to verify that each selected test ran.

You can use your own disposable server or create a local fixture with Docker. Use a shell that supports POSIX variable assignments and keep the same shell open for the remaining commands.

```sh
fixture=$(docker run --detach --rm \
  --publish 127.0.0.1::5432 \
  --env POSTGRES_PASSWORD=fixture-password \
  --env POSTGRES_DB=mythic_test \
  postgres:15-alpine)

docker exec "$fixture" pg_isready -h 127.0.0.1 -U postgres -d mythic_test
```

Repeat `pg_isready` until it reports that it is accepting connections. If startup fails, check `docker logs "$fixture"`. Docker assigns a free host port. The values below use the credentials from the disposable container.

```sh
pg_address=$(docker port "$fixture" 5432/tcp)
pg_port=${pg_address##*:}
pg_uri="postgres://postgres:fixture-password@$pg_address/mythic_test?sslmode=disable"
pg_keywords="host=127.0.0.1 port=$pg_port user=postgres password=fixture-password dbname=mythic_test sslmode=disable"
cd mythic-docker/src
```

### Binary parameters, global settings, warnings, and invite redemption

These tests share `MYTHIC_TEST_POSTGRES_DSN` but use different connection string formats. Run them in separate commands so each fixture receives the right format.

- `TestPostgresParameterCompatibility` requires a lib/pq keyword/value DSN because the test appends `binary_parameters=yes` or `binary_parameters=no`. It creates a temporary table.
- `TestGlobalNotificationSettingsPostgres` and `TestMutedOperationWarningsPostgres` accept the URI below and create temporary tables.
- `TestInviteRedemptionPostgres` requires a `postgres://` or `postgresql://` URI and a role with `CREATEDB`. It creates a fresh database, initializes the Mythic schema, applies the checkout's migrations, and drops the database during cleanup.

```sh
MYTHIC_TEST_POSTGRES_DSN="$pg_keywords" GOEXPERIMENT=jsonv2 \
  go test -tags=nomsgpack -count=1 -v \
  -run '^TestPostgresParameterCompatibility$' ./database/structs

MYTHIC_TEST_POSTGRES_DSN="$pg_uri" GOEXPERIMENT=jsonv2 \
  go test -tags=nomsgpack -count=1 -v \
  -run '^(TestGlobalNotificationSettingsPostgres|TestMutedOperationWarningsPostgres|TestInviteRedemptionPostgres)$' \
  ./database ./rabbitmq ./webserver/controllers
```

### Task completion and link references

`TestTaskCompletionIntegration` uses `MYTHIC_COMPLETION_TEST_DATABASE_URL`, a PostgreSQL URI for a role that can create schemas. The test creates and drops its own schema. `TestTaskReferenceLinkPostgres` uses `MYTHIC_TASK_REFERENCE_TEST_DATABASE_URL` and creates temporary tables. An empty database suffices for both.

```sh
MYTHIC_COMPLETION_TEST_DATABASE_URL="$pg_uri" \
MYTHIC_TASK_REFERENCE_TEST_DATABASE_URL="$pg_uri" \
GOEXPERIMENT=jsonv2 go test -tags=nomsgpack -count=1 -v \
  -run '^(TestTaskCompletionIntegration|TestTaskReferenceLinkPostgres)$' ./rabbitmq
```

When you are done with the Docker fixture, remove it by stopping it with `docker stop "$fixture"`. The container was started with `--rm`.

## Docker authorization integration

Use a local Docker daemon that can publish loopback ports and resolve `host.docker.internal` from inside containers. Hasura uses that hostname to reach the webhook started by the Go test. Check that the two fixture images are available locally:

```sh
docker image inspect mythic_postgres:latest mythic_graphql:latest --format '{{index .RepoTags 0}}'
```

If either image is missing, build it from the repository root using its Dockerfile and build context:

```sh
docker build -t mythic_postgres:latest ./postgres-docker
docker build -t mythic_graphql:latest ./hasura-docker
```

Run the fixture from the repository root:

```sh
GOEXPERIMENT=jsonv2 make test_authorization_integration
```

The Make target checks generated artifacts and sets `MYTHIC_AUTH_TEST_DOCKER=1`. The test creates a temporary network and PostgreSQL and Hasura containers, supplies their connection settings, applies the fixture's migrations and metadata, and cleans up its Docker resources. Valid-session cases skipped by the authentication unit tests are exercised here.
