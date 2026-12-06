package rabbitmq

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/eventing"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

const syncBenchmarkLatency = 75 * time.Millisecond

type syncBenchmarkDialer struct {
	net.Dialer
	writes atomic.Uint64
}

func (d *syncBenchmarkDialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}

func (d *syncBenchmarkDialer) DialTimeout(network, address string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.DialContext(ctx, network, address)
}

func (d *syncBenchmarkDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return &syncBenchmarkConn{Conn: conn, writes: &d.writes}, nil
}

type syncBenchmarkConn struct {
	net.Conn
	writes *atomic.Uint64
}

func (c *syncBenchmarkConn) Write(data []byte) (int, error) {
	// With binary_parameters enabled, pq sends a parameterized query in one
	// write. Delaying frontend writes lets independent connections overlap.
	c.writes.Add(1)
	time.Sleep(syncBenchmarkLatency)
	return c.Conn.Write(data)
}

// Point MYTHIC_SYNC_TEST_DATABASE_URL at a PostgreSQL database migrated through 3.3.29.
// Run with: go test ./rabbitmq -run '^$' -bench '^BenchmarkContainerSyncLatency$' -benchtime=1x
func BenchmarkContainerSyncLatency(b *testing.B) {
	dsn := os.Getenv("MYTHIC_SYNC_TEST_DATABASE_URL")
	if dsn == "" {
		b.Skip("set MYTHIC_SYNC_TEST_DATABASE_URL to run against migrated PostgreSQL")
	}
	direct, slow, dialer := openSyncBenchmarkDatabase(b, dsn)
	previousDB := database.DB
	b.Cleanup(func() { database.DB = previousDB })

	const (
		commands             = 48
		parametersPerCommand = 4
		scripts              = 8
		operators            = 3
		buildParameters      = 16
		buildSteps           = 8
		c2Parameters         = 32
		eventGroups          = 24
	)
	direct.MustExec(`INSERT INTO payloadtype (id, name, mythic_encrypts) VALUES (1, 'benchmark', false);
		INSERT INTO c2profile (id, name) VALUES (1, 'benchmark-a'), (2, 'benchmark-b');
		INSERT INTO attack (t_num, name, os, tactic) VALUES ('T0000', 'Fixture', '', '')`)
	direct.MustExec(`INSERT INTO operator (username, password, salt)
			SELECT 'fixture-' || n, ''::bytea, '' FROM generate_series(1, $1) n`, operators)

	for _, phase := range []string{"initial", "unchanged", "changed"} {
		want := "original"
		if phase == "changed" {
			want = "updated"
		}
		b.Run("payload/"+phase, func(b *testing.B) {
			makeInput := func(description string) PayloadTypeSyncMessage {
				in := PayloadTypeSyncMessage{
					PayloadType: PayloadType{SupportedC2Profiles: []string{"benchmark-a", "benchmark-b"}},
				}
				for i := range commands {
					command := Command{
						Name: fmt.Sprintf("command-%d", i), Description: description, Version: 1,
						MitreAttackMappings: []string{"T0000"},
					}
					for j := range parametersPerCommand {
						command.CommandParameters = append(command.CommandParameters, CommandParameter{
							Name: fmt.Sprintf("param-%d", j), ParameterType: COMMAND_PARAMETER_TYPE_STRING,
							Description: description, DefaultValue: "fixture",
							ParameterGroupInformation: []ParameterGroupInfo{{GroupName: "default"}},
						})
					}
					if i < scripts {
						command.AssociatedBrowserScript = &BrowserScript{Script: "// " + description, Author: "fixture"}
					}
					in.CommandList = append(in.CommandList, command)
				}
				for i := range buildParameters {
					in.PayloadType.BuildParameters = append(in.PayloadType.BuildParameters, BuildParameter{
						Name: fmt.Sprintf("build-%d", i), ParameterType: BUILD_PARAMETER_TYPE_STRING,
						Description: description, DefaultValue: "fixture",
					})
				}
				for i := range buildSteps {
					in.PayloadType.BuildSteps = append(in.PayloadType.BuildSteps, BuildStep{
						StepName: fmt.Sprintf("step-%d", i), StepDescription: description,
					})
				}
				return in
			}
			payload := databaseStructs.Payloadtype{ID: 1, Name: "benchmark"}
			runSyncLatencyBenchmark(b, direct, slow, dialer, func() func() error {
				direct.MustExec(`TRUNCATE command, commandparameters, attackcommand, browserscript,
					buildparameter, payload_build_step, payloadtypec2profile RESTART IDENTITY`)
				if phase != "initial" {
					if err := syncPayloadTypeChildren(makeInput("original"), payload); err != nil {
						b.Fatal(err)
					}
				}
				in := makeInput(want)
				return func() error { return syncPayloadTypeChildren(in, payload) }
			}, func() {
				assertSyncBenchmarkCount(b, direct, `command WHERE description = $1 AND NOT deleted`, commands, want)
				assertSyncBenchmarkCount(b, direct, `commandparameters WHERE description = $1`, commands*parametersPerCommand, want)
				assertSyncBenchmarkCount(b, direct, `buildparameter WHERE description = $1 AND NOT deleted`, buildParameters, want)
				assertSyncBenchmarkCount(b, direct, `payload_build_step WHERE step_description = $1
					AND step_name = 'step-' || step_number AND payload_id IS NULL`, buildSteps, want)
				assertSyncBenchmarkCount(b, direct, `browserscript WHERE container_version = $1`, scripts*(operators+1), "// "+want)
				assertSyncBenchmarkCount(b, direct, `attackcommand`, commands)
				assertSyncBenchmarkCount(b, direct, `payloadtypec2profile`, 2)
			})
		})

		b.Run("c2/"+phase, func(b *testing.B) {
			makeInput := func(description string) C2SyncMessage {
				in := C2SyncMessage{Parameters: make([]C2Parameter, c2Parameters)}
				for i := range in.Parameters {
					in.Parameters[i] = C2Parameter{
						Name: fmt.Sprintf("param-%d", i), Description: description,
						ParameterType: C2_PARAMETER_TYPE_STRING, DefaultValue: "fixture",
					}
				}
				return in
			}
			profile := databaseStructs.C2profile{ID: 1, Name: "benchmark-a"}
			runSyncLatencyBenchmark(b, direct, slow, dialer, func() func() error {
				direct.MustExec(`TRUNCATE c2profileparameters RESTART IDENTITY`)
				if phase != "initial" {
					if err := updateC2Parameters(makeInput("original"), profile); err != nil {
						b.Fatal(err)
					}
				}
				in := makeInput(want)
				return func() error { return updateC2Parameters(in, profile) }
			}, func() {
				assertSyncBenchmarkCount(b, direct, `c2profileparameters WHERE description = $1 AND NOT deleted`, c2Parameters, want)
			})
		})
	}

	b.Run("consuming/event-groups", func(b *testing.B) {
		container := databaseStructs.ConsumingContainer{
			ID: 1, Name: "benchmark",
			Subscriptions: GetMythicJSONArrayFromStruct([]string{`{"name":"fixture"}`}),
		}
		runSyncLatencyBenchmark(b, direct, slow, dialer, func() func() error {
			direct.MustExec(`TRUNCATE eventgroup, eventgroupconsumingcontainer RESTART IDENTITY`)
			direct.MustExec(`INSERT INTO eventgroup (id, operator_id, operation_id, filemeta_id, name)
				SELECT n, 1, 1, 1, 'fixture-' || n FROM generate_series(1, $1) n`, eventGroups)
			direct.MustExec(`INSERT INTO eventgroupconsumingcontainer (eventgroup_id, consuming_container_name, function_names)
				SELECT id, $1, '["fixture"]' FROM eventgroup`, container.Name)
			return func() error {
				return eventing.UpdateEventGroupConsumingContainersMappingByConsumingContainer(container)
			}
		}, func() {
			assertSyncBenchmarkCount(b, direct, `eventgroupconsumingcontainer
				WHERE consuming_container_id = $1 AND all_functions_available`, eventGroups, container.ID)
		})
	})
}

func assertSyncBenchmarkCount(b *testing.B, db *sqlx.DB, from string, want int, args ...any) {
	b.Helper()
	var got int
	if err := db.Get(&got, "SELECT count(*) FROM "+from, args...); err != nil {
		b.Fatal(err)
	}
	if got != want {
		b.Fatalf("row count for %s = %d, want %d", from, got, want)
	}
}

func runSyncLatencyBenchmark(b *testing.B, direct, slow *sqlx.DB, dialer *syncBenchmarkDialer, prepare func() func() error, verify func()) {
	b.Helper()
	b.StopTimer()
	b.ResetTimer()
	var writes uint64
	for range b.N {
		database.DB = direct
		run := prepare()

		database.DB = slow
		before := dialer.writes.Load()
		b.StartTimer()
		err := run()
		b.StopTimer()
		writes += dialer.writes.Load() - before
		if err != nil {
			b.Fatal(err)
		}
		verify()
	}
	b.ReportMetric(float64(writes)/float64(b.N), "frontend-writes/op")
}

func openSyncBenchmarkDatabase(b *testing.B, dsn string) (*sqlx.DB, *sqlx.DB, *syncBenchmarkDialer) {
	b.Helper()
	admin, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { admin.Close() })
	schema := pq.QuoteIdentifier("sync_benchmark_" + uuid.NewString())
	admin.MustExec("CREATE SCHEMA " + schema)
	b.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			b.Error(err)
		}
	})
	// Copy the migrated columns and indexes without touching existing data or
	// sharing the public tables' ID sequences.
	for _, name := range []string{
		"payloadtype", "c2profile", "operator", "attack", "command", "commandparameters",
		"attackcommand", "browserscript", "buildparameter", "payload_build_step",
		"payloadtypec2profile", "c2profileparameters", "eventgroup", "eventgroupconsumingcontainer",
	} {
		table := schema + "." + pq.QuoteIdentifier(name)
		admin.MustExec("CREATE TABLE " + table + " (LIKE public." + pq.QuoteIdentifier(name) +
			" INCLUDING DEFAULTS INCLUDING CONSTRAINTS INCLUDING INDEXES)")
		admin.MustExec("ALTER TABLE " + table + " ALTER COLUMN id DROP DEFAULT, ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY")
	}

	cfg, err := pq.NewConfig(dsn)
	if err != nil {
		b.Fatal(err)
	}
	if cfg.Runtime == nil {
		cfg.Runtime = make(map[string]string)
	}
	cfg.Runtime["search_path"] = schema
	cfg.BinaryParameters = true
	connector, err := pq.NewConnectorConfig(cfg)
	if err != nil {
		b.Fatal(err)
	}
	direct := sqlx.NewDb(sql.OpenDB(connector), "postgres")
	b.Cleanup(func() { direct.Close() })

	connector, err = pq.NewConnectorConfig(cfg)
	if err != nil {
		b.Fatal(err)
	}
	dialer := &syncBenchmarkDialer{}
	connector.Dialer(dialer)
	slow := sqlx.NewDb(sql.OpenDB(connector), "postgres")
	b.Cleanup(func() { slow.Close() })
	// Warm enough connections for all concurrent sync queries before timing.
	const poolSize = 8
	slow.SetMaxOpenConns(poolSize)
	slow.SetMaxIdleConns(poolSize)
	for range poolSize {
		conn, err := slow.Conn(b.Context())
		if err != nil {
			b.Fatal(err)
		}
		defer conn.Close()
	}
	return direct, slow, dialer
}
