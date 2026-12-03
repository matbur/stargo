package trace

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	defaultTTYWidth  = 120
	maxPendingTraces = 256
	maxPendingSpans  = 1024
)

var defaultTTYAttributes = []string{
	"http.method",
	"http.route",
	"http.path",
	"http.status",
	"request.client_left",
	"span.dropped_events",
}

// ttyConfig describes a live TTY destination. A nil color means automatic
// detection from the writer and the environment.
type ttyConfig struct {
	writer     io.Writer
	color      *bool
	verbose    bool
	attributes []string
	width      int
}

// TTYOption configures a TTY destination.
type TTYOption func(*ttyConfig)

// TTY renders finished spans to w as a live, compact trace tree.
//
// The destination is bounded and asynchronous, so a slow writer never blocks
// Span.End. When w is an *os.File attached to a terminal, the renderer uses
// ANSI color and Unicode glyphs; otherwise it falls back to plain ASCII.
// Explicit options replace any TTY configuration read by FromEnv.
func TTY(w io.Writer, opts ...TTYOption) Option {
	return func(c *config) {
		if w == nil {
			w = os.Stdout
		}
		cfg := ttyConfig{writer: w, width: defaultTTYWidth}
		for _, opt := range opts {
			if opt != nil {
				opt(&cfg)
			}
		}
		c.tty = &cfg
	}
}

// TTYColor forces color on or off. Off also selects the plain ASCII glyphs.
func TTYColor(enabled bool) TTYOption {
	return func(c *ttyConfig) {
		value := enabled
		c.color = &value
	}
}

// TTYVerbose prints every attribute instead of the allowlist. Event attributes
// are shown as well.
func TTYVerbose(enabled bool) TTYOption {
	return func(c *ttyConfig) {
		c.verbose = enabled
	}
}

// TTYAttributes replaces the default attribute allowlist. Calling it with no
// keys selects no attributes; omit it to keep the default list.
func TTYAttributes(keys ...string) TTYOption {
	return func(c *ttyConfig) {
		copied := make([]string, 0, len(keys))
		for _, key := range keys {
			if trimmed := strings.TrimSpace(key); trimmed != "" {
				copied = append(copied, trimmed)
			}
		}
		c.attributes = copied
	}
}

// TTYMaxWidth truncates each rendered line to width cells. A width of zero or
// less keeps the default of 120.
func TTYMaxWidth(width int) TTYOption {
	return func(c *ttyConfig) {
		if width > 0 {
			c.width = width
		}
	}
}

// ttySink assembles finished spans into per-trace trees and renders them.
type ttySink struct {
	writer  io.Writer
	color   bool
	verbose bool
	attrs   []string
	width   int

	queue     chan record
	done      chan struct{}
	dropCount atomic.Uint64

	mu     sync.RWMutex
	closed bool
}

func newTTYSink(cfg config, tty ttyConfig) *ttySink {
	width := tty.width
	if width <= 0 {
		width = defaultTTYWidth
	}
	attrs := tty.attributes
	if attrs == nil {
		attrs = defaultTTYAttributes
	}
	sink := &ttySink{
		writer:  tty.writer,
		color:   ttyColorEnabled(tty),
		verbose: tty.verbose,
		attrs:   attrs,
		width:   width,
		queue:   make(chan record, cfg.queueSize),
		done:    make(chan struct{}),
	}
	go sink.run()
	return sink
}

func (s *ttySink) enqueue(rec record) {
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

func (s *ttySink) dropped() uint64 {
	return s.dropCount.Load()
}

func (s *ttySink) close() error {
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
		return errors.New("trace: timed out draining TTY spans")
	}
}

type ttyNode struct {
	record record
}

type ttyTree struct {
	rootID string
	spans  map[string]*ttyNode
	order  []string
}

func (s *ttySink) run() {
	defer close(s.done)

	pending := make(map[string]*ttyTree)
	traceOrder := make([]string, 0, 16)
	for rec := range s.queue {
		s.add(pending, &traceOrder, rec)
	}
	for _, traceID := range traceOrder {
		if tree := pending[traceID]; tree != nil {
			s.renderFallback(tree)
			delete(pending, traceID)
		}
	}
}

func (s *ttySink) add(pending map[string]*ttyTree, traceOrder *[]string, rec record) {
	tree := pending[rec.TraceID]
	if tree == nil {
		tree = &ttyTree{spans: make(map[string]*ttyNode)}
		pending[rec.TraceID] = tree
		*traceOrder = append(*traceOrder, rec.TraceID)
		if len(pending) > maxPendingTraces {
			s.evictOldest(pending, traceOrder)
		}
	}
	tree.spans[rec.SpanID] = &ttyNode{record: rec}
	tree.order = append(tree.order, rec.SpanID)

	if rec.ParentID == "" {
		tree.rootID = rec.SpanID
		s.renderTree(tree)
		s.remove(pending, traceOrder, rec.TraceID)
		return
	}
	if len(tree.spans) > maxPendingSpans {
		s.renderFallback(tree)
		s.remove(pending, traceOrder, rec.TraceID)
	}
}

func (s *ttySink) evictOldest(pending map[string]*ttyTree, traceOrder *[]string) {
	for len(*traceOrder) > 0 {
		traceID := (*traceOrder)[0]
		tree := pending[traceID]
		s.remove(pending, traceOrder, traceID)
		if tree != nil {
			s.renderFallback(tree)
			return
		}
	}
}

func (s *ttySink) remove(pending map[string]*ttyTree, traceOrder *[]string, traceID string) {
	delete(pending, traceID)
	for index, candidate := range *traceOrder {
		if candidate != traceID {
			continue
		}
		*traceOrder = append((*traceOrder)[:index], (*traceOrder)[index+1:]...)
		return
	}
}

func (s *ttySink) renderTree(tree *ttyTree) {
	root := tree.spans[tree.rootID]
	if root == nil {
		s.renderFallback(tree)
		return
	}

	children := make(map[string][]*ttyNode, len(tree.spans))
	for _, id := range tree.order {
		node := tree.spans[id]
		if node == nil || id == tree.rootID {
			continue
		}
		children[node.record.ParentID] = append(children[node.record.ParentID], node)
	}

	visited := make(map[string]bool, len(tree.spans))
	var render func(node *ttyNode, prefix, continuation, note string)
	render = func(node *ttyNode, prefix, continuation, note string) {
		id := node.record.SpanID
		if visited[id] {
			return
		}
		visited[id] = true
		s.writeNode(node, prefix, continuation, note)

		nodes := append([]*ttyNode(nil), children[id]...)
		sort.SliceStable(nodes, func(i, j int) bool {
			return nodes[i].record.StartNS < nodes[j].record.StartNS
		})
		for index, child := range nodes {
			last := index == len(nodes)-1
			render(child, continuation+branch(last, s.color), continuation+vertical(last, s.color), "")
		}
	}

	render(root, "", "", "")
	for _, id := range tree.order {
		node := tree.spans[id]
		if node == nil || visited[id] {
			continue
		}
		render(node, "", "", fallbackNote(node.record))
	}
}

func (s *ttySink) renderFallback(tree *ttyTree) {
	order := append([]string(nil), tree.order...)
	sort.SliceStable(order, func(i, j int) bool {
		left, right := tree.spans[order[i]], tree.spans[order[j]]
		if left == nil || right == nil {
			return false
		}
		return left.record.StartNS < right.record.StartNS
	})
	for _, id := range order {
		node := tree.spans[id]
		if node == nil {
			continue
		}
		s.writeNode(node, "", "", fallbackNote(node.record))
	}
}

func fallbackNote(rec record) string {
	if rec.ParentID == "" {
		return ""
	}
	return shortID("parent=" + rec.ParentID)
}

func shortID(value string) string {
	prefix, id, found := strings.Cut(value, "=")
	if !found {
		id = value
	}
	if len(id) > 8 {
		id = id[:8]
	}
	if found {
		return prefix + "=" + id
	}
	return id
}

func (s *ttySink) writeNode(node *ttyNode, prefix, continuation, note string) {
	rec := node.record
	line := s.format(rec, prefix, continuation, note)
	if s.color {
		line = s.colorize(rec, line)
	}
	fmt.Fprintln(s.writer, line)
}

func (s *ttySink) format(rec record, prefix, continuation, note string) string {
	var built strings.Builder
	built.WriteString(prefix)
	built.WriteString(statusMarker(rec.Status, s.color))
	built.WriteString(" ")
	built.WriteString(sanitizeText(rec.Name))
	built.WriteString(" ")
	built.WriteString(formatDuration(rec.DurationNS, s.color))

	if note != "" {
		built.WriteString(" (")
		built.WriteString(sanitizeText(note))
		built.WriteString(")")
	}
	if rec.Error != "" {
		built.WriteString(" error=")
		built.WriteString(strconv.Quote(rec.Error))
	}

	attrs := selectedAttributes(rec.Attributes, s.attrs, s.verbose)
	if len(attrs) > 0 {
		built.WriteString(" [")
		for index, key := range attrs {
			if index > 0 {
				built.WriteString(" ")
			}
			built.WriteString(sanitizeText(key))
			built.WriteString("=")
			built.WriteString(formatAttribute(rec.Attributes[key]))
		}
		built.WriteString("]")
	}

	var events strings.Builder
	for _, event := range rec.Events {
		offset := time.Duration(event.TimeNS - rec.StartNS)
		events.WriteString("\n")
		events.WriteString(continuation)
		events.WriteString("  ")
		events.WriteString(eventBullet(s.color))
		events.WriteString(" ")
		events.WriteString(sanitizeText(event.Name))
		events.WriteString(" ")
		events.WriteString(formatDuration(int64(offset), s.color))
		if s.verbose && len(event.Attributes) > 0 {
			keys := sortedKeys(event.Attributes)
			events.WriteString(" [")
			for index, key := range keys {
				if index > 0 {
					events.WriteString(" ")
				}
				events.WriteString(sanitizeText(key))
				events.WriteString("=")
				events.WriteString(formatAttribute(event.Attributes[key]))
			}
			events.WriteString("]")
		}
	}
	built.WriteString(events.String())

	return truncateLines(built.String(), s.width)
}

func (s *ttySink) colorize(rec record, line string) string {
	if rec.Status == "error" {
		line = strings.Replace(line, statusMarker(rec.Status, true), "✗", 1)
		return "\x1b[31m" + line + "\x1b[0m"
	}
	return line
}

func statusMarker(status string, color bool) string {
	if status == "error" {
		if color {
			return "\x1b[31m✗\x1b[0m"
		}
		return "ERR"
	}
	if color {
		return "\x1b[32m✓\x1b[0m"
	}
	return "ok "
}

func branch(last, color bool) string {
	if color {
		if last {
			return "└─ "
		}
		return "├─ "
	}
	if last {
		return "`-- "
	}
	return "|-- "
}

func vertical(last, color bool) string {
	if last {
		return "   "
	}
	if color {
		return "│  "
	}
	return "|  "
}

func eventBullet(color bool) string {
	if color {
		return "·"
	}
	return "*"
}

func formatDuration(ns int64, color bool) string {
	value := time.Duration(ns).String()
	if !color {
		value = strings.ReplaceAll(value, "µ", "u")
	}
	return value
}

func formatAttribute(value any) string {
	switch typed := value.(type) {
	case string:
		return strconv.Quote(typed)
	case nil:
		return "null"
	default:
		return sanitizeText(fmt.Sprint(typed))
	}
}

// sanitizeText escapes terminal control characters so span data cannot inject
// cursor movement, color changes, or extra lines into the TTY view.
func sanitizeText(value string) string {
	needsEscaping := false
	for _, char := range value {
		if unicode.IsControl(char) {
			needsEscaping = true
			break
		}
	}
	if !needsEscaping {
		return value
	}

	var built strings.Builder
	for _, char := range value {
		switch {
		case char == '\n':
			built.WriteString(`\n`)
		case char == '\r':
			built.WriteString(`\r`)
		case char == '\t':
			built.WriteString(`\t`)
		case char < 0x20 || char == 0x7f:
			fmt.Fprintf(&built, `\x%02x`, char)
		case unicode.IsControl(char):
			if char <= 0xffff {
				fmt.Fprintf(&built, `\u%04x`, char)
			} else {
				fmt.Fprintf(&built, `\U%08x`, char)
			}
		default:
			built.WriteRune(char)
		}
	}
	return built.String()
}

func selectedAttributes(attributes map[string]any, allowlist []string, verbose bool) []string {
	if verbose {
		return sortedKeys(attributes)
	}
	selected := make([]string, 0, len(allowlist))
	for _, key := range allowlist {
		if _, ok := attributes[key]; ok {
			selected = append(selected, key)
		}
	}
	return selected
}

func sortedKeys(attributes map[string]any) []string {
	keys := make([]string, 0, len(attributes))
	for key := range attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func truncateLines(value string, width int) string {
	if width <= 0 {
		return value
	}
	lines := strings.Split(value, "\n")
	for index, line := range lines {
		lines[index] = truncateLine(line, width)
	}
	return strings.Join(lines, "\n")
}

func truncateLine(value string, width int) string {
	if width <= 0 || visibleWidth(value) <= width {
		return value
	}
	limit := width
	suffix := ""
	if width > 3 {
		limit = width - 3
		suffix = "..."
	}

	var built strings.Builder
	visible := 0
	for index := 0; index < len(value); {
		if value[index] == 0x1b {
			end := escapeSequenceEnd(value, index)
			built.WriteString(value[index:end])
			index = end
			continue
		}
		_, size := utf8.DecodeRuneInString(value[index:])
		if visible >= limit {
			break
		}
		built.WriteString(value[index : index+size])
		visible++
		index += size
	}
	built.WriteString(suffix)
	return built.String()
}

// visibleWidth counts printable runes while ignoring ANSI escape sequences.
func visibleWidth(value string) int {
	width := 0
	for index := 0; index < len(value); {
		if value[index] == 0x1b {
			index = escapeSequenceEnd(value, index)
			continue
		}
		_, size := utf8.DecodeRuneInString(value[index:])
		index += size
		width++
	}
	return width
}

// escapeSequenceEnd returns the index just past an ANSI escape sequence that
// starts at start. Malformed or truncated sequences are consumed defensively.
func escapeSequenceEnd(value string, start int) int {
	if start+1 >= len(value) {
		return start + 1
	}
	switch value[start+1] {
	case '[':
		index := start + 2
		for index < len(value) {
			char := value[index]
			index++
			if char >= 0x40 && char <= 0x7e {
				return index
			}
		}
		return index
	case ']':
		index := start + 2
		for index < len(value) {
			if value[index] == 0x07 {
				return index + 1
			}
			if value[index] == 0x1b && index+1 < len(value) && value[index+1] == '\\' {
				return index + 2
			}
			index++
		}
		return index
	default:
		return start + 2
	}
}

func ttyColorEnabled(cfg ttyConfig) bool {
	if cfg.color != nil {
		return *cfg.color
	}
	file, ok := cfg.writer.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}
	return strings.TrimSpace(os.Getenv("TERM")) != "dumb"
}
