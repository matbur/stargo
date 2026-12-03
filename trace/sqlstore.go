package trace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultSQLTable is the table SQLStore uses when no table name is
	// configured.
	DefaultSQLTable = "stargo_spans"

	defaultSQLBatchSize     = 128
	defaultSQLFlushInterval = time.Second
	defaultSQLQueueSize     = 4096

	sqlSpanColumns = "span_id, trace_id, parent_id, name, kind, status, error, " +
		"start_ns, end_ns, duration_ns, attributes, events"
	sqlSpanValues = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
)

// SQLStore keeps finished spans in a SQL table.
//
// The caller owns the database and the driver, so the framework module does not
// depend on a SQLite driver.
// Call EnsureSchema once before the first span is exported.
// Writes are bounded and asynchronous: a full queue drops and counts spans
// instead of delaying Span.End, and insert failures go to the error counter and
// the optional hook.
// The tracer closes the store normally; call Close only when a store was built
// without being added to a tracer.
type SQLStore struct {
	db            *sql.DB
	table         string
	batchSize     int
	flushInterval time.Duration
	queueSize     int
	errorHook     func(error)

	queue     chan record
	done      chan struct{}
	dropCount atomic.Uint64
	errCount  atomic.Uint64

	mu      sync.RWMutex
	closed  bool
	errMu   sync.Mutex
	lastErr error
}

// SQLStoreOption configures a SQLStore.
type SQLStoreOption func(*SQLStore)

// WithSQLTable sets the table name. The name must be a plain SQL identifier:
// letters, digits, and underscores, not starting with a digit.
func WithSQLTable(name string) SQLStoreOption {
	return func(s *SQLStore) { s.table = name }
}

// WithSQLTablePrefix sets the table name to prefix followed by DefaultSQLTable.
// The resulting name goes through the same identifier validation.
func WithSQLTablePrefix(prefix string) SQLStoreOption {
	return func(s *SQLStore) { s.table = prefix + DefaultSQLTable }
}

// WithSQLBatchSize sets the number of spans inserted in one statement.
func WithSQLBatchSize(size int) SQLStoreOption {
	return func(s *SQLStore) {
		if size > 0 {
			s.batchSize = size
		}
	}
}

// WithSQLFlushInterval sets the maximum time a span waits before insertion.
func WithSQLFlushInterval(interval time.Duration) SQLStoreOption {
	return func(s *SQLStore) {
		if interval > 0 {
			s.flushInterval = interval
		}
	}
}

// WithSQLQueueSize bounds the number of spans waiting for insertion.
func WithSQLQueueSize(size int) SQLStoreOption {
	return func(s *SQLStore) {
		if size > 0 {
			s.queueSize = size
		}
	}
}

// WithSQLErrorHook sets a function called after every serialization or insert
// failure. The hook runs on the insert goroutine, so it must be quick, safe for
// concurrent use, and must not panic.
func WithSQLErrorHook(hook func(error)) SQLStoreOption {
	return func(s *SQLStore) { s.errorHook = hook }
}

// NewSQLStore returns a store backed by db.
//
// The database is not opened or migrated here.
// Call EnsureSchema before constructing the tracer, and close the tracer before
// closing the database.
func NewSQLStore(db *sql.DB, opts ...SQLStoreOption) (*SQLStore, error) {
	if db == nil {
		return nil, errors.New("trace: SQL store database is nil")
	}
	store := &SQLStore{
		db:            db,
		table:         DefaultSQLTable,
		batchSize:     defaultSQLBatchSize,
		flushInterval: defaultSQLFlushInterval,
		queueSize:     defaultSQLQueueSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(store)
		}
	}
	if !validSQLIdentifier(store.table) {
		return nil, fmt.Errorf("trace: invalid SQL table name %q", store.table)
	}
	store.queue = make(chan record, store.queueSize)
	store.done = make(chan struct{})
	go store.run()
	return store, nil
}

// SQL adds a SQL trace destination. A nil store is ignored.
func SQL(store *SQLStore) Option {
	return func(c *config) {
		if store != nil {
			c.sqlStores = append(c.sqlStores, store)
		}
	}
}

// EnsureSchema creates the span table and its trace index when they do not
// exist. The statements are idempotent, so calling it on every startup is safe.
func (s *SQLStore) EnsureSchema(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (
			span_id VARCHAR(64) PRIMARY KEY,
			trace_id VARCHAR(64) NOT NULL,
			parent_id VARCHAR(64) NOT NULL,
			name TEXT NOT NULL,
			kind VARCHAR(32) NOT NULL,
			status VARCHAR(16) NOT NULL,
			error TEXT NOT NULL,
			start_ns BIGINT NOT NULL,
			end_ns BIGINT NOT NULL,
			duration_ns BIGINT NOT NULL,
			attributes TEXT,
			events TEXT
		)`, s.table,
	))
	if err != nil {
		return fmt.Errorf("trace: create SQL span table: %w", err)
	}
	_, err = s.db.ExecContext(ctx, fmt.Sprintf(
		`CREATE INDEX IF NOT EXISTS %s_trace_id_idx ON %s (trace_id, start_ns)`,
		s.table, s.table,
	))
	if err != nil {
		return fmt.Errorf("trace: create SQL span index: %w", err)
	}
	return nil
}

// Errors returns the number of serialization and insert failures.
func (s *SQLStore) Errors() uint64 {
	if s == nil {
		return 0
	}
	return s.errCount.Load()
}

// LastError returns the most recent serialization or insert failure.
func (s *SQLStore) LastError() error {
	if s == nil {
		return nil
	}
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.lastErr
}

// TraceSummary describes one trace in RecentTraces results.
type TraceSummary struct {
	TraceID   string
	StartNS   int64
	EndNS     int64
	SpanCount int64
	Status    string
}

// RecentTraces returns up to limit trace summaries ordered by most recent start
// time. A limit of zero or less uses 50.
func (s *SQLStore) RecentTraces(ctx context.Context, limit int) ([]TraceSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(
		`SELECT trace_id, MIN(start_ns), MAX(end_ns), COUNT(*),
			CASE WHEN SUM(CASE WHEN status = 'error' THEN 1 ELSE 0 END) > 0
				THEN 'error' ELSE 'ok' END
		FROM %s
		GROUP BY trace_id
		ORDER BY MIN(start_ns) DESC
		LIMIT ?`, s.table,
	), limit)
	if err != nil {
		return nil, fmt.Errorf("trace: query recent traces: %w", err)
	}
	defer func() { _ = rows.Close() }()

	summaries := make([]TraceSummary, 0, 16)
	for rows.Next() {
		var summary TraceSummary
		if err := rows.Scan(&summary.TraceID, &summary.StartNS, &summary.EndNS, &summary.SpanCount, &summary.Status); err != nil {
			return nil, fmt.Errorf("trace: scan recent trace: %w", err)
		}
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("trace: read recent traces: %w", err)
	}
	return summaries, nil
}

// SpansForTrace returns the spans of one trace ordered by start time and id.
func (s *SQLStore) SpansForTrace(ctx context.Context, traceID string) ([]SpanRecord, error) {
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(
		`SELECT %s FROM %s WHERE trace_id = ? ORDER BY start_ns, span_id`,
		sqlSpanColumns, s.table,
	), traceID)
	if err != nil {
		return nil, fmt.Errorf("trace: query trace spans: %w", err)
	}
	defer func() { _ = rows.Close() }()

	spans := make([]SpanRecord, 0, 16)
	for rows.Next() {
		var (
			span       SpanRecord
			attributes sql.NullString
			events     sql.NullString
		)
		if err := rows.Scan(
			&span.SpanID, &span.TraceID, &span.ParentID, &span.Name, &span.Kind,
			&span.Status, &span.Error, &span.StartNS, &span.EndNS, &span.DurationNS,
			&attributes, &events,
		); err != nil {
			return nil, fmt.Errorf("trace: scan trace span: %w", err)
		}
		if attributes.Valid && attributes.String != "" {
			if err := json.Unmarshal([]byte(attributes.String), &span.Attributes); err != nil {
				return nil, fmt.Errorf("trace: decode span attributes: %w", err)
			}
		}
		if events.Valid && events.String != "" {
			if err := json.Unmarshal([]byte(events.String), &span.Events); err != nil {
				return nil, fmt.Errorf("trace: decode span events: %w", err)
			}
		}
		spans = append(spans, span)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("trace: read trace spans: %w", err)
	}
	return spans, nil
}

func (s *SQLStore) enqueue(rec record) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		s.dropCount.Add(1)
		return
	}
	select {
	case s.queue <- rec:
	default:
		s.dropCount.Add(1)
	}
}

func (s *SQLStore) dropped() uint64 {
	return s.dropCount.Load()
}

// Close stops accepting spans and flushes every queued batch within the drain
// timeout. The tracer calls it automatically after adding the store with SQL;
// call it directly only when the store is not owned by a tracer. It is safe to
// call more than once.
func (s *SQLStore) Close() error {
	if s == nil {
		return nil
	}
	return s.close()
}

func (s *SQLStore) close() error {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.queue)
	}
	s.mu.Unlock()

	select {
	case <-s.done:
		return nil
	case <-time.After(drainTimeout):
		return errors.New("trace: timed out draining spans to SQL")
	}
}

func (s *SQLStore) run() {
	defer close(s.done)

	ticker := time.NewTicker(s.flushInterval)
	defer ticker.Stop()

	batch := make([]record, 0, s.batchSize)
	for {
		select {
		case rec, ok := <-s.queue:
			if !ok {
				s.flush(batch)
				return
			}
			batch = append(batch, rec)
			if len(batch) >= s.batchSize {
				s.flush(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				s.flush(batch)
				batch = batch[:0]
			}
		}
	}
}

func (s *SQLStore) flush(batch []record) {
	if len(batch) == 0 {
		return
	}

	args := make([]any, 0, len(batch)*12)
	placeholders := make([]string, 0, len(batch))
	for _, rec := range batch {
		attributes, err := marshalOptional(rec.Attributes)
		if err != nil {
			s.recordError(fmt.Errorf("trace: encode span attributes: %w", err))
			s.dropCount.Add(1)
			continue
		}
		events, err := marshalOptional(rec.Events)
		if err != nil {
			s.recordError(fmt.Errorf("trace: encode span events: %w", err))
			s.dropCount.Add(1)
			continue
		}
		args = append(args,
			rec.SpanID, rec.TraceID, rec.ParentID, rec.Name, rec.Kind,
			rec.Status, rec.Error, rec.StartNS, rec.EndNS, rec.DurationNS,
			attributes, events,
		)
		placeholders = append(placeholders, sqlSpanValues)
	}
	if len(placeholders) == 0 {
		return
	}

	query := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES %s",
		s.table, sqlSpanColumns, strings.Join(placeholders, ", "),
	)
	ctx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		s.recordError(fmt.Errorf("trace: insert spans: %w", err))
		s.dropCount.Add(uint64(len(placeholders)))
	}
}

func (s *SQLStore) recordError(err error) {
	s.errCount.Add(1)
	s.errMu.Lock()
	s.lastErr = err
	s.errMu.Unlock()
	if s.errorHook != nil {
		s.errorHook(err)
	}
}

func marshalOptional(value any) (any, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case map[string]any:
		if len(typed) == 0 {
			return nil, nil
		}
		data, err := json.Marshal(typed)
		if err != nil {
			return nil, err
		}
		return string(data), nil
	case []event:
		if len(typed) == 0 {
			return nil, nil
		}
		data, err := json.Marshal(typed)
		if err != nil {
			return nil, err
		}
		return string(data), nil
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return nil, err
		}
		return string(data), nil
	}
}

func validSQLIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for index, char := range name {
		letter := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char == '_'
		digit := char >= '0' && char <= '9'
		if !letter && !(digit && index > 0) {
			return false
		}
	}
	return true
}
