package provider

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const (
	maxAttempts = 4
	httpTimeout = 30 * time.Second
)

var client = &http.Client{Timeout: httpTimeout}

// fetchBytes performs a GET with retries. fn receives the attempt number so it
// can vary the URL/host/user-agent. validate rejects a 200 response whose
// payload is unusable (for example an HTML anti-bot page).
func fetchBytes(ctx context.Context, log *slog.Logger, name string, fn func(attempt int) (*http.Request, error), validate func([]byte) error) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<(attempt-1)) * time.Second
			log.Warn("retrying source request", "series", name, "attempt", attempt+1, "backoff", backoff.String(), "error", lastErr)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		req, err := fn(attempt)
		if err != nil {
			lastErr = err
			continue
		}
		req = req.WithContext(ctx)

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("request failed: %w", err)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("reading response: %w", readErr)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("unexpected status %d: %s", resp.StatusCode, snippet(body))
			continue
		}
		if validate != nil {
			if err := validate(body); err != nil {
				lastErr = fmt.Errorf("invalid response payload: %w", err)
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return body, nil
	}
	return nil, fmt.Errorf("%s: giving up after %d attempts: %w", name, maxAttempts, lastErr)
}

func snippet(b []byte) string {
	if len(b) > 200 {
		b = b[:200]
	}
	return string(b)
}
