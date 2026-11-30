package stargo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"strings"

	requestbody "github.com/matbur/stargo/internal/request"
)

// Body reads the whole request body.
//
// The effective limit is the smaller of limit and the application request
// policy body cap; zero uses the policy cap alone. A body can be read once per
// request: a second call returns ErrBodyConsumed.
//
// Errors wrap ErrBodyTooLarge, ErrBodyTimeout, or ErrBodyMalformed, so a
// handler can return them directly and receive 413, 408, or 400.
func (c *Ctx) Body(limit int64) ([]byte, error) {
	c.bodyMu.Lock()
	if c.bodyRead {
		c.bodyMu.Unlock()
		return nil, ErrBodyConsumed
	}
	c.bodyRead = true
	c.bodyMu.Unlock()

	if c.R == nil || c.R.Body == nil {
		return nil, nil
	}
	effective := c.bodyLimit(limit)
	if c.R.ContentLength > effective {
		return nil, fmt.Errorf("%w: content length %d exceeds %d bytes", ErrBodyTooLarge, c.R.ContentLength, effective)
	}

	raw, err := io.ReadAll(io.LimitReader(c.R.Body, effective+1))
	if err != nil {
		return nil, classifyBodyReadError(err)
	}
	if int64(len(raw)) > effective {
		return nil, fmt.Errorf("%w: body exceeds %d bytes", ErrBodyTooLarge, effective)
	}
	return raw, nil
}

// BodyJSON decodes a JSON request body into target.
//
// It accepts application/json and any media type with a +json suffix. The
// effective limit follows Body. Errors wrap ErrUnsupportedMediaType for a
// different media type or ErrBodyMalformed for invalid JSON.
func (c *Ctx) BodyJSON(target any, limit int64) error {
	var contentType string
	if c.R != nil {
		contentType = c.R.Header.Get("Content-Type")
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !isJSONMediaType(mediaType) {
		return fmt.Errorf("%w: %q", ErrUnsupportedMediaType, contentType)
	}

	raw, err := c.Body(limit)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return fmt.Errorf("%w: empty body", ErrBodyMalformed)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("%w: %v", ErrBodyMalformed, err)
	}
	return nil
}

func (c *Ctx) bodyLimit(explicit int64) int64 {
	limit := DefaultRequestPolicy().MaxBodyBytes
	if c.app != nil && c.app.policy.MaxBodyBytes > 0 {
		limit = c.app.policy.MaxBodyBytes
	}
	if c.R != nil {
		if cap, ok := requestbody.MaxBody(c.R.Context()); ok && cap < limit {
			limit = cap
		}
	}
	if explicit > 0 && explicit < limit {
		limit = explicit
	}
	if limit <= 0 {
		limit = DefaultRequestPolicy().MaxBodyBytes
	}
	return limit
}

func isJSONMediaType(mediaType string) bool {
	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}

func classifyBodyReadError(err error) error {
	switch {
	case errors.Is(err, requestbody.ErrTooLarge):
		return fmt.Errorf("%w: %v", ErrBodyTooLarge, err)
	case errors.Is(err, requestbody.ErrTimeout):
		return fmt.Errorf("%w: %v", ErrBodyTimeout, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", ErrBodyTimeout, err)
	}
	return fmt.Errorf("%w: %v", ErrBodyMalformed, err)
}
