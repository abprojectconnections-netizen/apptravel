package db

import (
	"bufio"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"io/fs"
	"net"
	"strings"
	"testing"
	"testing/fstest"
)

// ---- fake database/sql driver (stdlib only) to exercise Migrate without MySQL ----

type fakeDB struct {
	applied  map[string]bool // schema_migrations content
	execs    []string        // every Exec in order
	failOn   string          // Exec whose SQL contains this substring fails
	queryErr error           // SELECT version ... fails with this (not ErrNoRows)
}

type fakeConnector struct{ db *fakeDB }

func (c fakeConnector) Connect(context.Context) (driver.Conn, error) { return &fakeConn{c.db}, nil }
func (c fakeConnector) Driver() driver.Driver                        { return nil }

type fakeConn struct{ db *fakeDB }

func (c *fakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare not supported")
}
func (c *fakeConn) Close() error              { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) { return nil, errors.New("tx not supported") }

func (c *fakeConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.db.execs = append(c.db.execs, q)
	if c.db.failOn != "" && strings.Contains(q, c.db.failOn) {
		return nil, errors.New("boom")
	}
	if strings.HasPrefix(q, "INSERT INTO schema_migrations") {
		c.db.applied[args[0].Value.(string)] = true
	}
	return driver.RowsAffected(1), nil
}

func (c *fakeConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if c.db.queryErr != nil {
		return nil, c.db.queryErr
	}
	v := args[0].Value.(string)
	return &fakeRows{has: c.db.applied[v], v: v}, nil
}

type fakeRows struct {
	has, done bool
	v         string
}

func (r *fakeRows) Columns() []string { return []string{"version"} }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if !r.has || r.done {
		return io.EOF
	}
	r.done, dest[0] = true, r.v
	return nil
}

func newFake(t *testing.T) (*sql.DB, *fakeDB) {
	t.Helper()
	f := &fakeDB{applied: map[string]bool{}}
	d := sql.OpenDB(fakeConnector{f})
	t.Cleanup(func() { d.Close() })
	return d, f
}

var migFS = fstest.MapFS{
	"0001_init.up.sql":     {Data: []byte("-- schema\nCREATE TABLE a (id INT);\nCREATE TABLE b (id INT);\n")},
	"0001_init.down.sql":   {Data: []byte("DROP TABLE b;\nDROP TABLE a;\n")},
	"0002_seed_dev.up.sql": {Data: []byte("INSERT INTO a VALUES (1);\n")},
	"0003_more.up.sql":     {Data: []byte("ALTER TABLE a ADD c INT;\n")},
	"README.md":            {Data: []byte("not a migration")},
}

func TestMigrateAppliesInOrderOnceAndSkipsSeed(t *testing.T) {
	ctx := context.Background()
	d, f := newFake(t)

	got, err := Migrate(ctx, d, migFS, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "0001_init,0003_more" {
		t.Fatalf("applied %v (seed must be skipped, down files ignored)", got)
	}
	want := []string{"CREATE TABLE IF NOT EXISTS schema_migrations", "CREATE TABLE a", "CREATE TABLE b", "INSERT INTO schema_migrations",
		"ALTER TABLE a ADD c", "INSERT INTO schema_migrations"}
	if len(f.execs) != len(want) {
		t.Fatalf("execs %q", f.execs)
	}
	for i, w := range want {
		if !strings.HasPrefix(strings.TrimSpace(f.execs[i]), w) {
			t.Fatalf("exec %d = %q, want prefix %q", i, f.execs[i], w)
		}
	}

	// Second run with seed: only the seed file is new.
	got, err = Migrate(ctx, d, migFS, true)
	if err != nil || strings.Join(got, ",") != "0002_seed_dev" {
		t.Fatalf("second run applied %v, err %v", got, err)
	}
	// Third run: nothing left.
	if got, err = Migrate(ctx, d, migFS, true); err != nil || len(got) != 0 {
		t.Fatalf("third run applied %v, err %v", got, err)
	}
}

func TestMigrateErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("schema table", func(t *testing.T) {
		d, f := newFake(t)
		f.failOn = "schema_migrations ("
		if _, err := Migrate(ctx, d, migFS, false); err == nil {
			t.Fatal("want error")
		}
	})

	t.Run("statement names version and statement number, keeps earlier versions", func(t *testing.T) {
		d, f := newFake(t)
		f.failOn = "ALTER TABLE a"
		got, err := Migrate(ctx, d, migFS, false)
		if err == nil || !strings.Contains(err.Error(), "migration 0003_more statement 1") {
			t.Fatalf("err = %v", err)
		}
		if strings.Join(got, ",") != "0001_init" || f.applied["0003_more"] {
			t.Fatalf("applied %v / %v", got, f.applied)
		}
	})

	t.Run("recording the version", func(t *testing.T) {
		d, f := newFake(t)
		f.failOn = "INSERT INTO schema_migrations"
		if got, err := Migrate(ctx, d, migFS, false); err == nil || len(got) != 0 {
			t.Fatalf("applied %v, err %v", got, err)
		}
	})

	t.Run("lookup error is not treated as 'not applied'", func(t *testing.T) {
		d, f := newFake(t)
		f.queryErr = errors.New("lost connection")
		_, err := Migrate(ctx, d, migFS, false)
		if err == nil || !strings.Contains(err.Error(), "lost connection") {
			t.Fatalf("err = %v", err)
		}
		if len(f.execs) != 1 {
			t.Fatalf("nothing but the schema table may run: %q", f.execs)
		}
	})

	t.Run("unreadable file", func(t *testing.T) {
		d, _ := newFake(t)
		_, err := Migrate(ctx, d, brokenFS{migFS}, false)
		if err == nil || !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("err = %v", err)
		}
	})
}

// brokenFS lists the files of its MapFS but refuses to open the .up.sql ones.
type brokenFS struct{ fstest.MapFS }

func (b brokenFS) Open(name string) (fs.File, error) {
	if strings.HasSuffix(name, ".up.sql") {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return b.MapFS.Open(name)
}

func (b brokenFS) ReadFile(name string) ([]byte, error) {
	f, err := b.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func TestSplitStatementsTrailingWithoutSemicolon(t *testing.T) {
	got := splitStatements("SELECT 1;\n  \n-- only a comment\nSELECT 2")
	if len(got) != 2 || got[1] != "SELECT 2" {
		t.Fatalf("got %#v", got)
	}
	if len(splitStatements("-- nothing\n\n")) != 0 {
		t.Fatal("comments only must give no statement")
	}
}

func TestOpenRejectsBadOrUnreachableDSN(t *testing.T) {
	if _, err := Open("not a dsn"); err == nil {
		t.Fatal("invalid DSN must fail")
	}
	// Port 1 on loopback refuses quickly; Open must report the failed ping instead of returning a dead pool.
	if _, err := Open("u:p@tcp(127.0.0.1:1)/x"); err == nil {
		t.Fatal("unreachable server must fail")
	}
}

// ---- PingRedis against a tiny fake server ----

func fakeRedis(t *testing.T, reply string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadString('\n')
				if line == "PING\r\n" && reply != "" {
					_, _ = io.WriteString(c, reply)
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func TestPingRedis(t *testing.T) {
	ctx := context.Background()
	if err := PingRedis(ctx, fakeRedis(t, "+PONG\r\n")); err != nil {
		t.Fatalf("PONG: %v", err)
	}
	err := PingRedis(ctx, fakeRedis(t, "-NOAUTH Authentication required.\r\n"))
	if err == nil || !strings.Contains(err.Error(), "NOAUTH") {
		t.Fatalf("error reply: %v", err)
	}
	if err := PingRedis(ctx, fakeRedis(t, "")); err == nil {
		t.Fatal("connection closed without a reply must fail")
	}
	// A listener that was closed: nothing accepts on that port any more.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	if err := PingRedis(ctx, addr); err == nil {
		t.Fatal("dial to a closed port must fail")
	}
}
