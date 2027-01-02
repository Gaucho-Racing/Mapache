package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/signal"
)

const maxReportedErrors = 100

var ErrTooManySignals = errors.New("too many signals in one upload")

// BadRequestError means the request itself is unusable, as opposed to single
// readings in it, which are rejected one by one.
type BadRequestError struct{ Message string }

func (e *BadRequestError) Error() string { return e.Message }

func badRequest(format string, args ...any) error {
	return &BadRequestError{Message: fmt.Sprintf(format, args...)}
}

type RowError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type Result struct {
	UploadID string     `json:"upload_id"`
	Accepted int        `json:"accepted"`
	Rejected int        `json:"rejected"`
	Errors   []RowError `json:"errors"`
}

// Batch holds an upload's valid readings column by column, with names
// interned, so a full-size upload stays around 20 bytes a reading. Readings
// decoded from CAN frames also carry the version that decoded them.
type Batch struct {
	names    []string
	nameOf   map[string]uint32
	name     []uint32
	ts       []int64
	value    []float64
	schemas  []string
	schemaOf map[string]uint32
	schema   []uint32
}

func newBatch() *Batch {
	return &Batch{nameOf: map[string]uint32{}}
}

func (b *Batch) Len() int { return len(b.ts) }

func (b *Batch) add(name string, ts int64, value float64) {
	i, ok := b.nameOf[name]
	if !ok {
		i = uint32(len(b.names))
		b.names = append(b.names, name)
		b.nameOf[name] = i
	}
	b.name = append(b.name, i)
	b.ts = append(b.ts, ts)
	b.value = append(b.value, value)
}

func (b *Batch) addFrom(name string, ts int64, value float64, schemaID string) {
	if b.schemaOf == nil {
		b.schemaOf = map[string]uint32{}
	}
	j, ok := b.schemaOf[schemaID]
	if !ok {
		j = uint32(len(b.schemas))
		b.schemas = append(b.schemas, schemaID)
		b.schemaOf[schemaID] = j
	}
	for len(b.schema) < len(b.ts) {
		b.schema = append(b.schema, 0)
	}
	b.add(name, ts, value)
	b.schema = append(b.schema, j)
}

func (b *Batch) schemaAt(i int) string {
	if i >= len(b.schema) {
		return ""
	}
	return b.schemas[b.schema[i]]
}

type reading struct {
	Name  *string  `json:"name"`
	TS    *int64   `json:"ts"`
	Value *float64 `json:"value"`
}

// Decode reads {"signals": [...]} one element at a time. Malformed JSON fails
// the whole upload; a well-formed reading that breaks the signal contract is
// only counted and reported.
func Decode(r io.Reader, maxSignals int, now time.Time) (*Batch, *Result, error) {
	dec := json.NewDecoder(r)
	if err := expectDelim(dec, '{'); err != nil {
		return nil, nil, err
	}
	batch := newBatch()
	result := &Result{Errors: []RowError{}}
	seen := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, syntaxError(err)
		}
		if key, _ := tok.(string); key != "signals" {
			return nil, nil, badRequest("unknown field %q; the body is {\"signals\": [...]}", tok)
		}
		if seen {
			return nil, nil, badRequest("signals appears twice")
		}
		seen = true
		if err := expectDelim(dec, '['); err != nil {
			return nil, nil, err
		}
		for i := 0; dec.More(); i++ {
			if i >= maxSignals {
				return nil, nil, ErrTooManySignals
			}
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, nil, syntaxError(err)
			}
			if err := decodeReading(raw, batch, now); err != nil {
				result.Rejected++
				if len(result.Errors) < maxReportedErrors {
					result.Errors = append(result.Errors, RowError{Index: i, Error: err.Error()})
				}
			}
		}
		if err := expectDelim(dec, ']'); err != nil {
			return nil, nil, err
		}
	}
	if err := expectDelim(dec, '}'); err != nil {
		return nil, nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, nil, badRequest("unexpected data after the JSON body")
	}
	if !seen {
		return nil, nil, badRequest("signals is required")
	}
	if batch.Len() == 0 && result.Rejected == 0 {
		return nil, nil, badRequest("signals is empty")
	}
	result.Accepted = batch.Len()
	return batch, result, nil
}

func decodeReading(raw json.RawMessage, batch *Batch, now time.Time) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var r reading
	if err := dec.Decode(&r); err != nil {
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &typeErr) && typeErr.Field == "name":
			return errors.New("name must be a string")
		case errors.As(err, &typeErr) && typeErr.Field == "ts":
			return errors.New("ts must be an integer number of Unix microseconds")
		case errors.As(err, &typeErr) && typeErr.Field == "value":
			return signal.ErrValueFinite
		case errors.As(err, &typeErr):
			return errors.New("each signal must be an object with name, ts and value")
		}
		return errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	switch {
	case r.Name == nil:
		return signal.ErrNameMissing
	case r.TS == nil:
		return signal.ErrTSMissing
	case r.Value == nil:
		return signal.ErrValueMissing
	}
	if err := signal.ValidateName(*r.Name); err != nil {
		return err
	}
	if err := signal.ValidateTS(*r.TS, now); err != nil {
		return err
	}
	if err := signal.ValidateValue(*r.Value); err != nil {
		return err
	}
	batch.add(*r.Name, *r.TS, *r.Value)
	return nil
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return syntaxError(err)
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		if want == '{' {
			return badRequest("the body must be a JSON object")
		}
		if want == '[' {
			return badRequest("signals must be an array")
		}
		return badRequest("malformed JSON body")
	}
	return nil
}

// syntaxError passes read failures (size limits, broken compression) through
// untouched so the handler can tell them apart from bad JSON.
func syntaxError(err error) error {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return badRequest("malformed JSON body")
	}
	return err
}

// Part is one upload's readings and who they are attributed to. Frames is
// set for CAN frame uploads, whose readings were decoded from them.
type Part struct {
	Uploader *Uploader
	UploadID string
	Batch    *Batch
	Frames   *FrameBatch
}

// Insert writes the batch in blocks. A failure partway leaves earlier blocks
// written; that is safe because retrying the upload rewrites the same
// (org, vehicle, name, ts) keys, which the table replaces rather than duplicates.
func Insert(ctx context.Context, conn driver.Conn, up *Uploader, uploadID string, b *Batch, blockSize int) error {
	return InsertParts(ctx, conn, []Part{{Uploader: up, UploadID: uploadID, Batch: b}}, blockSize)
}

// InsertParts writes several uploads together, so many small MQTT messages
// become one ClickHouse insert. Frames go in before the readings decoded from
// them; both tables replace equal rows, so retrying after a failure is safe.
func InsertParts(ctx context.Context, conn driver.Conn, parts []Part, blockSize int) error {
	if err := insertFrames(ctx, conn, parts, blockSize); err != nil {
		return err
	}
	var block driver.Batch
	rows := 0
	send := func() error {
		if block == nil {
			return nil
		}
		err := block.Send()
		block, rows = nil, 0
		if err != nil {
			return fmt.Errorf("insert signals: %w", err)
		}
		return nil
	}
	for _, p := range parts {
		up, b := p.Uploader, p.Batch
		for i := 0; i < b.Len(); i++ {
			if block == nil {
				var err error
				block, err = conn.PrepareBatch(ctx,
					"INSERT INTO signal (org_id, vehicle_id, name, ts, value, device_id, uploader_id, can_schema_id, upload_id)")
				if err != nil {
					return fmt.Errorf("prepare insert: %w", err)
				}
			}
			err := block.Append(up.OrgID, up.VehicleID, b.names[b.name[i]], time.UnixMicro(b.ts[i]).UTC(), b.value[i],
				up.DeviceID, up.EntityID, b.schemaAt(i), p.UploadID)
			if err != nil {
				_ = block.Abort()
				return fmt.Errorf("append signal %d of %s: %w", i, p.UploadID, err)
			}
			if rows++; rows == blockSize {
				if err := send(); err != nil {
					return err
				}
			}
		}
	}
	if err := send(); err != nil {
		return err
	}
	if touches != nil {
		touches.record(parts)
	}
	return nil
}

func insertFrames(ctx context.Context, conn driver.Conn, parts []Part, blockSize int) error {
	var block driver.Batch
	rows := 0
	send := func() error {
		if block == nil {
			return nil
		}
		err := block.Send()
		block, rows = nil, 0
		if err != nil {
			return fmt.Errorf("insert can frames: %w", err)
		}
		return nil
	}
	for _, p := range parts {
		f, up := p.Frames, p.Uploader
		if f == nil {
			continue
		}
		for i := 0; i < f.Len(); i++ {
			if block == nil {
				var err error
				block, err = conn.PrepareBatch(ctx,
					"INSERT INTO can_frame (org_id, vehicle_id, ts, bus, can_id, extended, data, isotp, device_id, uploader_id, upload_id)")
				if err != nil {
					return fmt.Errorf("prepare frame insert: %w", err)
				}
			}
			err := block.Append(up.OrgID, up.VehicleID, time.UnixMicro(f.ts[i]).UTC(), f.bus[i], f.id[i], f.extended[i],
				string(f.data[i]), f.isotp[i], up.DeviceID, up.EntityID, p.UploadID)
			if err != nil {
				_ = block.Abort()
				return fmt.Errorf("append frame %d of %s: %w", i, p.UploadID, err)
			}
			if rows++; rows == blockSize {
				if err := send(); err != nil {
					return err
				}
			}
		}
	}
	return send()
}

func NewUploadID() string {
	return id.New(id.Upload)
}
