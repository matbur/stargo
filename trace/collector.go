package trace

import "sync"

// SpanRecord is a finished span as delivered to an in-process Collector.
//
// Records copy the attribute map and the event slice, so changing them does not
// change what the collector holds. Values stored inside an attribute map are
// shared, as they are in the NDJSON record.
type SpanRecord struct {
	SpanID     string
	TraceID    string
	ParentID   string
	Name       string
	Kind       string
	StartNS    int64
	EndNS      int64
	DurationNS int64
	Status     string
	Error      string
	Attributes map[string]any
	Events     []SpanEvent
}

// SpanEvent is one timestamped event on a SpanRecord.
type SpanEvent struct {
	TimeNS     int64          `json:"time_ns"`
	Name       string         `json:"name"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

// Collector is an in-process sink that keeps finished span records in memory.
//
// It records synchronously on Span.End, without a queue or writer goroutine, so
// a test can query a span immediately after the span ends. It keeps every record
// until Reset, so its memory is not bounded; it is intended for tests, while
// production destinations keep their bounded asynchronous pipelines.
//
// A Collector is safe for concurrent use.
type Collector struct {
	mu        sync.Mutex
	records   []SpanRecord
	closed    bool
	dropCount uint64
}

// NewCollector returns an empty collector.
func NewCollector() *Collector {
	return &Collector{}
}

func (c *Collector) enqueue(rec record) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		c.dropCount++
		return
	}
	c.records = append(c.records, rec.snapshot())
}

func (c *Collector) dropped() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dropCount
}

// Close stops the collector from accepting spans. It is safe to call more than
// once. The tracer owns the normal close path.
func (c *Collector) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func (c *Collector) close() error {
	return c.Close()
}

// Records returns a snapshot of the finished spans in completion order.
func (c *Collector) Records() []SpanRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.records) == 0 {
		return nil
	}
	snapshot := make([]SpanRecord, len(c.records))
	for i, record := range c.records {
		snapshot[i] = record.clone()
	}
	return snapshot
}

// Reset removes every recorded span. The collector keeps accepting new spans.
func (c *Collector) Reset() {
	c.mu.Lock()
	c.records = nil
	c.mu.Unlock()
}

func (r record) snapshot() SpanRecord {
	snapshot := SpanRecord{
		SpanID:     r.SpanID,
		TraceID:    r.TraceID,
		ParentID:   r.ParentID,
		Name:       r.Name,
		Kind:       r.Kind,
		StartNS:    r.StartNS,
		EndNS:      r.EndNS,
		DurationNS: r.DurationNS,
		Status:     r.Status,
		Error:      r.Error,
		Attributes: cloneAttributes(r.Attributes),
	}
	if len(r.Events) > 0 {
		snapshot.Events = make([]SpanEvent, len(r.Events))
		for i, event := range r.Events {
			snapshot.Events[i] = SpanEvent{
				TimeNS:     event.TimeNS,
				Name:       event.Name,
				Attributes: cloneAttributes(event.Attributes),
			}
		}
	}
	return snapshot
}

func (r SpanRecord) clone() SpanRecord {
	r.Attributes = cloneAttributes(r.Attributes)
	if len(r.Events) > 0 {
		events := make([]SpanEvent, len(r.Events))
		for i, event := range r.Events {
			event.Attributes = cloneAttributes(event.Attributes)
			events[i] = event
		}
		r.Events = events
	}
	return r
}

func cloneAttributes(attributes map[string]any) map[string]any {
	if len(attributes) == 0 {
		return nil
	}
	copied := make(map[string]any, len(attributes))
	for key, value := range attributes {
		copied[key] = value
	}
	return copied
}
