package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"
)

// Report is sent back on a key's errors topic when a broker message is
// refused in whole or in part. It mirrors the HTTP upload response.
type Report struct {
	Message      string     `json:"message,omitempty"`
	RetryAfterMs int64      `json:"retry_after_ms,omitempty"`
	UploadID     string     `json:"upload_id,omitempty"`
	Accepted     int        `json:"accepted"`
	Rejected     int        `json:"rejected"`
	Errors       []RowError `json:"errors"`
	Kind         string     `json:"kind,omitempty"`
	// Signals and Undecoded are only set for CAN frame messages.
	Signals   int `json:"signals,omitempty"`
	Undecoded int `json:"undecoded,omitempty"`
}

// MessageLimits names the registry limits one broker path charges.
type MessageLimits struct {
	Messages   string
	KeySignals string
	OrgSignals string
}

// Message turns one broker message from a key into the part to insert and,
// when anything was refused, the report to send back. A nil part stores nothing.
func (l *Limiter) Message(ctx context.Context, up *Uploader, payload []byte, maxSignals int, limits MessageLimits) (*Part, *Report) {
	batch, result, err := Decode(bytes.NewReader(payload), maxSignals, time.Now())
	if err != nil {
		message, kind := decodeMessage(err, maxSignals)
		return nil, &Report{Message: message, Errors: []RowError{}, Kind: kind}
	}
	if err := l.TakeMessage(ctx, up, batch.Len(), limits); err != nil {
		rep := &Report{Message: err.Error(), Rejected: batch.Len() + result.Rejected, Errors: []RowError{}, Kind: ProblemTooLarge}
		var limit *LimitError
		if errors.As(err, &limit) {
			rep.RetryAfterMs = limit.RetryAfter.Milliseconds()
			rep.Kind = ProblemRateLimited
		}
		return nil, rep
	}
	uploadID := NewUploadID()
	var part *Part
	if batch.Len() > 0 {
		part = &Part{Uploader: up, UploadID: uploadID, Batch: batch}
	}
	if result.Rejected > 0 {
		return part, &Report{UploadID: uploadID, Accepted: result.Accepted, Rejected: result.Rejected, Errors: result.Errors, Kind: ProblemInvalidSignals}
	}
	return part, nil
}

// FrameMessage turns one broker message of CAN frames into the part to insert
// and, when anything was refused, the report to send back. Decoded signals
// count against the same limits as signals published directly.
func (l *Limiter) FrameMessage(ctx context.Context, up *Uploader, payload []byte, maxFrames int, limits MessageLimits, timeline Timeline) (*Part, *Report) {
	frames, result, err := DecodeFrames(payload, DetectFrameFormat(payload), maxFrames, time.Now())
	if err != nil {
		message, kind := decodeFrameMessage(err, maxFrames)
		return nil, &Report{Message: message, Errors: []RowError{}, Kind: kind}
	}
	batch, undecoded := DecodeSignals(frames, timeline)
	if err := l.TakeMessage(ctx, up, batch.Len(), limits); err != nil {
		rep := &Report{Message: err.Error(), Rejected: frames.Len() + result.Rejected, Errors: []RowError{}, Kind: ProblemTooLarge}
		var limit *LimitError
		if errors.As(err, &limit) {
			rep.RetryAfterMs = limit.RetryAfter.Milliseconds()
			rep.Kind = ProblemRateLimited
		}
		return nil, rep
	}
	uploadID := NewUploadID()
	var part *Part
	if frames.Len() > 0 {
		part = &Part{Uploader: up, UploadID: uploadID, Batch: batch, Frames: frames}
	}
	if result.Rejected > 0 {
		return part, &Report{UploadID: uploadID, Accepted: result.Accepted, Rejected: result.Rejected, Errors: result.Errors,
			Kind: ProblemInvalidFrames, Signals: batch.Len(), Undecoded: undecoded}
	}
	return part, nil
}

func decodeFrameMessage(err error, maxFrames int) (message, kind string) {
	var bad *BadRequestError
	switch {
	case errors.As(err, &bad):
		return bad.Message, ProblemMalformed
	case errors.Is(err, ErrTooManyFrames):
		return "a message holds at most " + strconv.Itoa(maxFrames) + " frames; split it into smaller messages", ProblemTooLarge
	}
	return "could not read the message; it must be JSON frames or binary frames", ProblemMalformed
}

func decodeMessage(err error, maxSignals int) (message, kind string) {
	var bad *BadRequestError
	switch {
	case errors.As(err, &bad):
		return bad.Message, ProblemMalformed
	case errors.Is(err, ErrTooManySignals):
		return "a message holds at most " + strconv.Itoa(maxSignals) + " signals; split it into smaller messages", ProblemTooLarge
	}
	return "could not read the message; it must be a JSON object", ProblemMalformed
}

// MessageEvent describes one broker message for the recorder, from what
// Message or resolving its key returned.
func MessageEvent(up *Uploader, transport string, payload []byte, part *Part, rep *Report) Event {
	ev := Event{Uploader: up, Transport: transport, Bytes: len(payload)}
	if part != nil {
		ev.Accepted = part.Batch.Len()
	}
	if rep == nil {
		return ev
	}
	ev.Rejected = rep.Rejected
	ev.Refused = rep.Kind != ProblemInvalidSignals && rep.Kind != ProblemInvalidFrames
	ev.Problem = &Problem{Kind: rep.Kind, Message: rep.Message, UploadID: rep.UploadID, Errors: rep.Errors}
	return ev
}

// ResolveKeyIDWaiting waits out core or auth being unavailable rather than
// failing, so a broker consumer holds the message back instead of dropping it.
func ResolveKeyIDWaiting(ctx context.Context, r *Resolver, keyID string) (*Uploader, error) {
	for attempt := 0; ; attempt++ {
		up, err := r.ResolveKeyID(ctx, keyID)
		if !errors.Is(err, ErrUnavailable) {
			return up, err
		}
		slog.Error("resolve key, retrying", "key_id", keyID, "error", err)
		if err := Sleep(ctx, Backoff(attempt)); err != nil {
			return nil, err
		}
	}
}

func Backoff(attempt int) time.Duration {
	return min(time.Duration(1<<min(attempt, 4))*time.Second, 10*time.Second)
}

func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
