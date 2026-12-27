package service

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"strings"
)

type box struct {
	kind string
	data []byte // the whole box, header included
	body []byte
}

func readBoxes(b []byte) ([]box, error) {
	var out []box
	for len(b) > 0 {
		if len(b) < 8 {
			return nil, errors.New("truncated box header")
		}
		size, header := uint64(binary.BigEndian.Uint32(b)), 8
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return nil, errors.New("truncated box header")
			}
			size, header = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < uint64(header) || size > uint64(len(b)) {
			return nil, fmt.Errorf("box %q has a bad size", b[4:8])
		}
		out = append(out, box{kind: string(b[4:8]), data: b[:size], body: b[header:size]})
		b = b[size:]
	}
	return out, nil
}

func child(b []byte, path ...string) ([]byte, bool) {
	for _, kind := range path {
		boxes, err := readBoxes(b)
		if err != nil {
			return nil, false
		}
		found := false
		for _, bx := range boxes {
			if bx.kind == kind {
				b, found = bx.body, true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	return b, true
}

// splitFragmented separates a fragmented MP4 into its init segment (ftyp and
// moov) and its media (every moof and mdat), dropping the random access index
// ffmpeg appends.
func splitFragmented(file []byte) (init, media []byte, err error) {
	boxes, err := readBoxes(file)
	if err != nil {
		return nil, nil, err
	}
	for _, bx := range boxes {
		switch bx.kind {
		case "ftyp", "moov":
			init = append(init, bx.data...)
		case "moof", "mdat":
			media = append(media, bx.data...)
		}
	}
	if len(init) == 0 || len(media) == 0 {
		return nil, nil, errors.New("the encoder produced no fragments")
	}
	return init, media, nil
}

// codecsOf reads the RFC 6381 codecs string of every track an init segment
// describes, as an HLS CODECS attribute lists them. It fails on a codec it
// cannot name, since a wrong string makes players refuse the stream.
func codecsOf(init []byte) (string, error) {
	moov, ok := child(init, "moov")
	if !ok {
		return "", errors.New("no moov box")
	}
	boxes, err := readBoxes(moov)
	if err != nil {
		return "", err
	}
	var codecs []string
	for _, trak := range boxes {
		if trak.kind != "trak" {
			continue
		}
		stsd, ok := child(trak.body, "mdia", "minf", "stbl", "stsd")
		if !ok || len(stsd) < 8 {
			return "", errors.New("a track has no sample description")
		}
		entries, err := readBoxes(stsd[8:])
		if err != nil || len(entries) == 0 {
			return "", errors.New("a track has no sample entry")
		}
		codec, err := sampleEntryCodec(entries[0])
		if err != nil {
			return "", err
		}
		codecs = append(codecs, codec)
	}
	if len(codecs) == 0 {
		return "", errors.New("no tracks")
	}
	return strings.Join(codecs, ","), nil
}

const (
	visualEntryHeader = 78
	audioEntryHeader  = 28
)

func sampleEntryCodec(entry box) (string, error) {
	switch entry.kind {
	case "avc1", "avc3":
		if len(entry.body) < visualEntryHeader {
			return "", errors.New("short avc sample entry")
		}
		cfg, ok := child(entry.body[visualEntryHeader:], "avcC")
		if !ok || len(cfg) < 4 {
			return "", errors.New("avc sample entry has no avcC")
		}
		return fmt.Sprintf("%s.%02x%02x%02x", entry.kind, cfg[1], cfg[2], cfg[3]), nil
	case "hvc1", "hev1":
		if len(entry.body) < visualEntryHeader {
			return "", errors.New("short hevc sample entry")
		}
		cfg, ok := child(entry.body[visualEntryHeader:], "hvcC")
		if !ok || len(cfg) < 13 {
			return "", errors.New("hevc sample entry has no hvcC")
		}
		return hevcCodec(entry.kind, cfg), nil
	case "mp4a":
		if len(entry.body) < audioEntryHeader {
			return "", errors.New("short mp4a sample entry")
		}
		esds, ok := child(entry.body[audioEntryHeader:], "esds")
		if !ok || len(esds) < 4 {
			return "", errors.New("mp4a sample entry has no esds")
		}
		objectType, audioType, err := audioObjectType(esds[4:])
		if err != nil {
			return "", err
		}
		if audioType == 0 {
			return fmt.Sprintf("mp4a.%02x", objectType), nil
		}
		return fmt.Sprintf("mp4a.%02x.%d", objectType, audioType), nil
	}
	return "", fmt.Errorf("unsupported sample entry %q", entry.kind)
}

// hevcCodec follows ISO/IEC 14496-15 annex E: profile space and IDC, the
// compatibility flags bit-reversed, tier and level, then the constraint bytes
// with trailing zeros dropped.
func hevcCodec(kind string, cfg []byte) string {
	space := []string{"", "A", "B", "C"}[cfg[1]>>6]
	tier := "L"
	if cfg[1]&0x20 != 0 {
		tier = "H"
	}
	compat := bits.Reverse32(binary.BigEndian.Uint32(cfg[2:6]))
	constraints := cfg[6:12]
	end := len(constraints)
	for end > 0 && constraints[end-1] == 0 {
		end--
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s.%s%d.%X.%s%d", kind, space, cfg[1]&0x1f, compat, tier, cfg[12])
	for _, c := range constraints[:end] {
		fmt.Fprintf(&b, ".%X", c)
	}
	return b.String()
}

// audioObjectType walks an MPEG-4 ES descriptor to its decoder config: the
// object type indication, and for MPEG-4 audio (0x40) the audio object type
// from the start of the AudioSpecificConfig.
func audioObjectType(es []byte) (objectType byte, audioType int, err error) {
	tag, body, _, err := descriptor(es)
	if err != nil || tag != 0x03 || len(body) < 3 {
		return 0, 0, errors.New("esds has no ES descriptor")
	}
	flags := body[2]
	body = body[3:]
	if flags&0x80 != 0 {
		body = skip(body, 2)
	}
	if flags&0x40 != 0 && len(body) > 0 {
		body = skip(body, 1+int(body[0]))
	}
	if flags&0x20 != 0 {
		body = skip(body, 2)
	}
	tag, config, _, err := descriptor(body)
	if err != nil || tag != 0x04 || len(config) < 13 {
		return 0, 0, errors.New("esds has no decoder config")
	}
	objectType = config[0]
	if objectType != 0x40 {
		return objectType, 0, nil
	}
	tag, specific, _, err := descriptor(config[13:])
	if err != nil || tag != 0x05 || len(specific) < 1 {
		return 0, 0, errors.New("esds has no audio specific config")
	}
	audioType = int(specific[0] >> 3)
	if audioType == 31 && len(specific) >= 2 {
		audioType = 32 + (int(specific[0]&0x07)<<3 | int(specific[1]>>5))
	}
	return objectType, audioType, nil
}

func descriptor(b []byte) (tag byte, body, rest []byte, err error) {
	if len(b) < 2 {
		return 0, nil, nil, errors.New("truncated descriptor")
	}
	tag = b[0]
	size, i := 0, 1
	for ; i < len(b) && i <= 4; i++ {
		size = size<<7 | int(b[i]&0x7f)
		if b[i]&0x80 == 0 {
			i++
			break
		}
	}
	if i+size > len(b) {
		return 0, nil, nil, errors.New("truncated descriptor")
	}
	return tag, b[i : i+size], b[i+size:], nil
}

func skip(b []byte, n int) []byte {
	if n > len(b) {
		return nil
	}
	return b[n:]
}
