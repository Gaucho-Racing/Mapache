package service

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/dbc"
	"github.com/gaucho-racing/mapache/pkg/signal"
)

// BinaryFramesMagic starts every binary frame payload, so brokers can tell it
// from JSON without a content type.
const BinaryFramesMagic = "MCF\x01"

const (
	binaryHeaderLen = len(BinaryFramesMagic) + 8
	binaryRecordLen = 10
	maxStandardID   = 0x7FF
	maxExtendedID   = 0x1FFFFFFF
	extendedFlag    = 1 << 31
	reservedIDBits  = 0x60000000
	maxISOTPLen     = 4095
)

var ErrTooManyFrames = errors.New("too many frames in one upload")

type FrameFormat int

const (
	FramesJSON FrameFormat = iota
	FramesBinary
)

// DetectFrameFormat tells the binary format by its magic; anything else is
// read as JSON.
func DetectFrameFormat(payload []byte) FrameFormat {
	if bytes.HasPrefix(payload, []byte(BinaryFramesMagic)) {
		return FramesBinary
	}
	return FramesJSON
}

// FrameBatch holds an upload's valid frames column by column. Payloads point
// into the request body rather than being copied.
type FrameBatch struct {
	ts       []int64
	bus      []uint8
	id       []uint32
	extended []bool
	data     [][]byte
	isotp    []bool
}

func (f *FrameBatch) Len() int { return len(f.ts) }

func (f *FrameBatch) add(ts int64, bus uint8, id uint32, extended bool, data []byte, isotp bool) {
	f.ts = append(f.ts, ts)
	f.bus = append(f.bus, bus)
	f.id = append(f.id, id)
	f.extended = append(f.extended, extended)
	f.data = append(f.data, data)
	f.isotp = append(f.isotp, isotp)
}

// FrameResult answers a frames upload: frames stored and rejected, and the
// signals decoded from them.
type FrameResult struct {
	UploadID  string     `json:"upload_id"`
	Accepted  int        `json:"accepted"`
	Rejected  int        `json:"rejected"`
	Signals   int        `json:"signals"`
	Undecoded int        `json:"undecoded"`
	Errors    []RowError `json:"errors"`
}

func (r *FrameResult) reject(index int, err error) {
	r.Rejected++
	if len(r.Errors) < maxReportedErrors {
		r.Errors = append(r.Errors, RowError{Index: index, Error: err.Error()})
	}
}

// DecodeFrames reads frames in either format. A malformed payload fails
// whole; a well-formed frame that breaks the contract is only reported.
func DecodeFrames(payload []byte, format FrameFormat, maxFrames int, now time.Time) (*FrameBatch, *FrameResult, error) {
	frames := &FrameBatch{}
	result := &FrameResult{Errors: []RowError{}}
	var err error
	if format == FramesBinary {
		err = decodeBinaryFrames(payload, frames, result, maxFrames, now)
	} else {
		err = decodeJSONFrames(payload, frames, result, maxFrames, now)
	}
	if err != nil {
		return nil, nil, err
	}
	if frames.Len() == 0 && result.Rejected == 0 {
		return nil, nil, badRequest("frames is empty")
	}
	result.Accepted = frames.Len()
	return frames, result, nil
}

type jsonFrame struct {
	TS       *int64  `json:"ts"`
	ID       *int64  `json:"id"`
	Extended *bool   `json:"extended"`
	Bus      *int64  `json:"bus"`
	Data     *string `json:"data"`
	// ISOTP marks data as a reassembled ISO-TP payload, as a diagnostic
	// gateway hands it over, instead of one CAN frame.
	ISOTP bool `json:"isotp"`
}

func decodeJSONFrames(payload []byte, frames *FrameBatch, result *FrameResult, maxFrames int, now time.Time) error {
	dec := json.NewDecoder(bytes.NewReader(payload))
	if err := expectFramesDelim(dec, '{'); err != nil {
		return err
	}
	seen := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return syntaxError(err)
		}
		if key, _ := tok.(string); key != "frames" {
			return badRequest("unknown field %q; the body is {\"frames\": [...]}", tok)
		}
		if seen {
			return badRequest("frames appears twice")
		}
		seen = true
		if err := expectFramesDelim(dec, '['); err != nil {
			return err
		}
		for i := 0; dec.More(); i++ {
			if i >= maxFrames {
				return ErrTooManyFrames
			}
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return syntaxError(err)
			}
			if err := decodeJSONFrame(raw, frames, now); err != nil {
				result.reject(i, err)
			}
		}
		if err := expectFramesDelim(dec, ']'); err != nil {
			return err
		}
	}
	if err := expectFramesDelim(dec, '}'); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return badRequest("unexpected data after the JSON body")
	}
	if !seen {
		return badRequest("frames is required")
	}
	return nil
}

func expectFramesDelim(dec *json.Decoder, want json.Delim) error {
	err := expectDelim(dec, want)
	var bad *BadRequestError
	if want == '[' && errors.As(err, &bad) && bad.Message == "signals must be an array" {
		return badRequest("frames must be an array")
	}
	return err
}

func decodeJSONFrame(raw json.RawMessage, frames *FrameBatch, now time.Time) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f jsonFrame
	if err := dec.Decode(&f); err != nil {
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &typeErr) && typeErr.Field == "ts":
			return errors.New("ts must be an integer number of Unix microseconds")
		case errors.As(err, &typeErr) && typeErr.Field == "id":
			return errors.New("id must be an integer")
		case errors.As(err, &typeErr) && typeErr.Field == "extended":
			return errors.New("extended must be a boolean")
		case errors.As(err, &typeErr) && typeErr.Field == "bus":
			return errors.New("bus must be an integer")
		case errors.As(err, &typeErr) && typeErr.Field == "isotp":
			return errors.New("isotp must be a boolean")
		case errors.As(err, &typeErr) && typeErr.Field == "data":
			return errors.New("data must be a hex string")
		case errors.As(err, &typeErr):
			return errors.New("each frame must be an object with ts, id and data")
		}
		return errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	switch {
	case f.TS == nil:
		return signal.ErrTSMissing
	case f.ID == nil:
		return errors.New("id is required")
	case f.Data == nil:
		return errors.New("data is required")
	}
	if err := signal.ValidateTS(*f.TS, now); err != nil {
		return err
	}
	if *f.ID < 0 || *f.ID > maxExtendedID {
		return fmt.Errorf("id must be between 0 and %#x", maxExtendedID)
	}
	id := uint32(*f.ID)
	extended := id > maxStandardID
	if f.Extended != nil {
		extended = *f.Extended
	}
	if !extended && id > maxStandardID {
		return fmt.Errorf("standard IDs are at most %#x; set extended for a 29-bit ID", maxStandardID)
	}
	bus := int64(0)
	if f.Bus != nil {
		bus = *f.Bus
	}
	if bus < 0 || bus > 255 {
		return errors.New("bus must be between 0 and 255")
	}
	data, err := hex.DecodeString(*f.Data)
	if err != nil {
		return errors.New("data must be a hex string of whole bytes")
	}
	if f.ISOTP {
		if len(data) == 0 || len(data) > maxISOTPLen {
			return fmt.Errorf("data is %d bytes; ISO-TP payloads are 1 to %d bytes", len(data), maxISOTPLen)
		}
	} else if err := validateFrameLength(len(data)); err != nil {
		return err
	}
	frames.add(*f.TS, uint8(bus), id, extended, data, f.ISOTP)
	return nil
}

// decodeBinaryFrames reads the compact format: the magic, a base timestamp
// (int64 Unix microseconds), then per frame a uint32 offset from the base in
// microseconds, a uint32 ID with bit 31 marking an extended frame, a bus byte,
// a length byte and the data. Integers are little-endian.
func decodeBinaryFrames(payload []byte, frames *FrameBatch, result *FrameResult, maxFrames int, now time.Time) error {
	if !bytes.HasPrefix(payload, []byte(BinaryFramesMagic)) {
		return badRequest("binary frames must start with %q", BinaryFramesMagic)
	}
	if len(payload) < binaryHeaderLen {
		return badRequest("binary frames end inside the header")
	}
	base := int64(binary.LittleEndian.Uint64(payload[len(BinaryFramesMagic):]))
	rest := payload[binaryHeaderLen:]
	for i := 0; len(rest) > 0; i++ {
		if i >= maxFrames {
			return ErrTooManyFrames
		}
		if len(rest) < binaryRecordLen {
			return badRequest("frame %d ends inside its header", i)
		}
		offset := binary.LittleEndian.Uint32(rest[0:])
		raw := binary.LittleEndian.Uint32(rest[4:])
		bus := rest[8]
		n := int(rest[9])
		if len(rest) < binaryRecordLen+n {
			return badRequest("frame %d ends inside its data", i)
		}
		data := rest[binaryRecordLen : binaryRecordLen+n]
		rest = rest[binaryRecordLen+n:]

		ts := base + int64(offset)
		extended := raw&extendedFlag != 0
		id := raw &^ extendedFlag
		var err error
		switch {
		case raw&reservedIDBits != 0:
			err = errors.New("bits 29 and 30 of the id are reserved and must be 0")
		case !extended && id > maxStandardID:
			err = fmt.Errorf("standard IDs are at most %#x; set bit 31 for a 29-bit ID", maxStandardID)
		default:
			if err = signal.ValidateTS(ts, now); err == nil {
				err = validateFrameLength(n)
			}
		}
		if err != nil {
			result.reject(i, err)
			continue
		}
		frames.add(ts, bus, id, extended, data, false)
	}
	return nil
}

func validateFrameLength(n int) error {
	switch {
	case n <= 8:
		return nil
	case n == 12, n == 16, n == 20, n == 24, n == 32, n == 48, n == 64:
		return nil
	}
	return fmt.Errorf("data is %d bytes; CAN frames are 0 to 8 bytes, or 12, 16, 20, 24, 32, 48 or 64 for CAN FD", n)
}

// DecodeSignals decodes every frame with the version in effect at its time.
// Frames before any version, or with an ID the version doesn't define, are
// kept as frames but counted as undecoded.
func DecodeSignals(frames *FrameBatch, timeline Timeline) (batch *Batch, undecoded int) {
	batch = newBatch()
	var values []dbc.Value
	for i := 0; i < frames.Len(); i++ {
		schema := timeline.At(frames.bus[i], frames.ts[i])
		if schema == nil || schema.Decoder == nil {
			undecoded++
			continue
		}
		var matched bool
		decode := schema.Decoder.Decode
		if frames.isotp[i] {
			decode = schema.Decoder.DecodeISOTP
		}
		values, matched = decode(frames.id[i], frames.extended[i], frames.data[i], values[:0])
		if !matched {
			undecoded++
			continue
		}
		for _, v := range values {
			batch.addFrom(v.Name, frames.ts[i], v.Value, schema.VersionID)
		}
	}
	return batch, undecoded
}
