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
	userAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"
)

// client is shared by all providers. Calls are sequential, so one client is plenty.
var client = &http.Client{Timeout: httpTimeout}

// fetchBytes performs a GET with retries and a per-attempt user agent.
// fn receives the attempt number (0-based) so it can vary the URL/host/headers.
// validate, when non-nil, rejects a 200 response whose payload is unusable
// (for example an HTML anti-bot page), which also triggers a retry.
func fetchBytes(ctx context.Context, log *slog.Logger, name string, fn func(attempt int) (*http.Request, error), validate func([]byte) error) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<(attempt-1)) * time.Second // 1s, 2s, 4s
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
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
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
	if len(b) > 160 {
		b = b[:160]
	}
	return string(b)
}
