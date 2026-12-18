package main

import (
	"context"
	"errors"
	"iter"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// model.LLM is just a two method interface so the gemini model
// can we wrapped around with a custom type to implement rate
// limiting and retries.
type throttledModel struct {
	inner       model.LLM
	minInterval time.Duration
	maxRetries  int
	baseBackoff time.Duration

	mu          sync.Mutex
	nextAllowed time.Time
}

func newThrottledModel(inner model.LLM, rpm, maxRetries int) model.LLM {
	var interval time.Duration

	if rpm > 0 {
		interval = time.Minute / time.Duration(rpm)
	}

	return &throttledModel{
		inner:       inner,
		minInterval: interval,
		maxRetries:  maxRetries,
		baseBackoff: 2 * time.Second,
	}
}

func (m *throttledModel) Name() string {
	return m.inner.Name()
}

func (m *throttledModel) waitSlot(ctx context.Context) error {
	// Safety check.
	if m.minInterval <= 0 {
		return nil
	}

	m.mu.Lock()
	now := time.Now()
	slot := now
	if m.nextAllowed.After(now) {
		slot = m.nextAllowed
	}
	// Push the nextAllowed forward so the next caller
	// can't grab the slot.
	m.nextAllowed = slot.Add(m.minInterval)
	m.mu.Unlock()

	wait := time.Until(slot)
	if wait <= 0 {
		return nil
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (m *throttledModel) GenerateContent(
	ctx context.Context,
	req *model.LLMRequest,
	stream bool,
) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		for attempt := 0; attempt <= m.maxRetries; attempt++ {
			if err := m.waitSlot(ctx); err != nil {
				yield(nil, err)
				return
			}

			yielded := false
			retry := false

			for resp, err := range m.inner.GenerateContent(ctx, req, stream) {
				if err != nil {
					if !yielded && attempt < m.maxRetries && isRetryableAPIError(err) {
						retry = true
						break
					}
					yield(nil, err)
					return
				}
				yielded = true
				if !yield(resp, nil) {
					return
				}
			}

			if !retry {
				return
			}

			// Backoff with jitter, testing with 30s cap.
			delay := min(m.baseBackoff<<attempt, 30*time.Second)
			jitter := time.Duration(rand.Int64N(int64(delay/2 + 1)))
			timer := time.NewTimer(delay + jitter)

			select {
			case <-ctx.Done():
				timer.Stop()
				yield(nil, ctx.Err())
				return
			case <-timer.C:
			}
		}
	}
}

func isRetryableAPIError(err error) bool {
	code := 0
	var ptrErr *genai.APIError
	var valErr genai.APIError

	switch {
	case errors.As(err, &ptrErr):
		code = ptrErr.Code
	case errors.As(err, &valErr):
		code = valErr.Code
	default:
		return false
	}

	return code == http.StatusTooManyRequests ||
		code == http.StatusInternalServerError ||
		code == http.StatusServiceUnavailable
}
