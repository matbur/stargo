package trace

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const fakeSQLDriverName = "stargo-trace-fake"

var (
	fakeSQLDriverOnce sync.Once
	fakeSQLRegistry   = struct {
		sync.Mutex
		databases map[string]*fakeDB
	}{databases: make(map[string]*fakeDB)}
	fakeSQLCounter atomic.Uint64
)

type fakeSQLDriver struct{}

func (fakeSQLDriver) Open(name string) (driver.Conn, error) {
	fakeSQLRegistry.Lock()
	defer fakeSQLRegistry.Unlock()
	database, ok := fakeSQLRegistry.databases[name]
	if !ok {
		return nil, errors.New("fake SQL database is closed")
	}
	return &fakeSQLConn{database: database}, nil
}

type fakeDB struct {
	mu        sync.Mutex
	execs     []fakeExec
	execErr   error
	execHook  func(string, []driver.NamedValue) (driver.Result, error)
	queryHook func(string, []driver.NamedValue) (driver.Rows, error)
}

type fakeExec struct {
	query string
	args  []driver.NamedValue
}

type fakeSQLConn struct {
	database *fakeDB
}

func (c *fakeSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fake SQL driver does not support prepared statements")
}

func (c *fakeSQLConn) Close() error { return nil }

func (c *fakeSQLConn) Begin() (driver.Tx, error) {
	return nil, errors.New("fake SQL driver does not support transactions")
}

func (c *fakeSQLConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.database.mu.Lock()
	copied := append([]driver.NamedValue(nil), args...)
	c.database.execs = append(c.database.execs, fakeExec{query: query, args: copied})
	execErr := c.database.execErr
	hook := c.database.execHook
	c.database.mu.Unlock()

	if hook != nil {
		return hook(query, copied)
	}
	if execErr != nil {
		return nil, execErr
	}
	return driver.RowsAffected(1), nil
}

func (c *fakeSQLConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.database.mu.Lock()
	copied := append([]driver.NamedValue(nil), args...)
	hook := c.database.queryHook
	c.database.mu.Unlock()

	if hook == nil {
		return &fakeRows{columns: []string{"value"}}, nil
	}
	return hook(query, copied)
}

func newFakeSQLDB(t *testing.T) (*fakeDB, *sql.DB) {
	t.Helper()
	fakeSQLDriverOnce.Do(func() {
		sql.Register(fakeSQLDriverName, fakeSQLDriver{})
	})

	name := fmt.Sprintf("trace-fake-%d", fakeSQLCounter.Add(1))
	database := &fakeDB{}
	fakeSQLRegistry.Lock()
	fakeSQLRegistry.databases[name] = database
	fakeSQLRegistry.Unlock()

	sqlDB, err := sql.Open(fakeSQLDriverName, name)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
		fakeSQLRegistry.Lock()
		delete(fakeSQLRegistry.databases, name)
		fakeSQLRegistry.Unlock()
	})
	return database, sqlDB
}

func (d *fakeDB) execCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.execs)
}

func (d *fakeDB) statements() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	statements := make([]string, len(d.execs))
	for index, exec := range d.execs {
		statements[index] = exec.query
	}
	return statements
}

func (d *fakeDB) insertedRows() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	total := 0
	for _, exec := range d.execs {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(exec.query)), "INSERT") {
			total += len(exec.args) / 12
		}
	}
	return total
}

func (d *fakeDB) setExecError(err error) {
	d.mu.Lock()
	d.execErr = err
	d.mu.Unlock()
}

func (d *fakeDB) lastInsertArgs() []driver.NamedValue {
	d.mu.Lock()
	defer d.mu.Unlock()
	for index := len(d.execs) - 1; index >= 0; index-- {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(d.execs[index].query)), "INSERT") {
			return d.execs[index].args
		}
	}
	return nil
}

type fakeRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r *fakeRows) Columns() []string { return r.columns }
func (r *fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.index])
	r.index++
	return nil
}
