package datastar

import "time"

type timingKind uint8

const (
	timingDebounce timingKind = iota + 1
	timingThrottle
)

// Timing is a debounce or throttle duration with leading and trailing edge
// control. Build it with Debounce or Throttle; the zero value is invalid.
type Timing struct {
	wait     time.Duration
	leading  bool
	trailing bool
	kind     timingKind
}

// TimingOption configures the edges of one Timing.
type TimingOption func(*timingConfig)

type timingConfig struct {
	leading     bool
	hasLeading  bool
	trailing    bool
	hasTrailing bool
}

// WithLeading enables the leading edge.
func WithLeading() TimingOption {
	return func(c *timingConfig) {
		c.leading = true
		c.hasLeading = true
	}
}

// WithTrailing enables the trailing edge.
func WithTrailing() TimingOption {
	return func(c *timingConfig) {
		c.trailing = true
		c.hasTrailing = true
	}
}

// WithoutLeading disables the leading edge.
func WithoutLeading() TimingOption {
	return func(c *timingConfig) {
		c.leading = false
		c.hasLeading = true
	}
}

// WithoutTrailing disables the trailing edge.
func WithoutTrailing() TimingOption {
	return func(c *timingConfig) {
		c.trailing = false
		c.hasTrailing = true
	}
}

// Debounce builds a debounce duration. The default is trailing-only, matching
// Datastar. At least one edge must remain enabled.
func Debounce(wait time.Duration, opts ...TimingOption) Timing {
	return newTiming(timingDebounce, "debounce", wait, false, true, opts)
}

// Throttle builds a throttle duration. The default is leading-only, matching
// Datastar. At least one edge must remain enabled.
func Throttle(wait time.Duration, opts ...TimingOption) Timing {
	return newTiming(timingThrottle, "throttle", wait, true, false, opts)
}

func newTiming(kind timingKind, option string, wait time.Duration, leading, trailing bool, opts []TimingOption) Timing {
	if wait < time.Millisecond {
		panic("datastar: " + option + " must be at least 1ms")
	}
	var cfg timingConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.hasLeading {
		leading = cfg.leading
	}
	if cfg.hasTrailing {
		trailing = cfg.trailing
	}
	if !leading && !trailing {
		panic("datastar: " + option + " cannot disable both the leading and trailing edges")
	}
	return Timing{wait: wait, leading: leading, trailing: trailing, kind: kind}
}

func (t Timing) expect(kind timingKind, option string) Timing {
	if t.kind != kind {
		panic("datastar: " + option + " needs a " + timingName(kind) + " timing")
	}
	return t
}

func timingName(kind timingKind) string {
	switch kind {
	case timingDebounce:
		return "debounce"
	case timingThrottle:
		return "throttle"
	default:
		return "timing"
	}
}

// modifier renders the Datastar attribute modifier for this timing.
func (t Timing) modifier() string {
	switch t.kind {
	case timingDebounce:
		text := "debounce." + milliseconds("debounce", t.wait)
		if t.leading {
			text += ".leading"
		}
		if !t.trailing {
			text += ".notrailing"
		}
		return text
	case timingThrottle:
		text := "throttle." + milliseconds("throttle", t.wait)
		if !t.leading {
			text += ".noleading"
		}
		if t.trailing {
			text += ".trailing"
		}
		return text
	default:
		panic("datastar: Timing must be built with Debounce or Throttle")
	}
}
