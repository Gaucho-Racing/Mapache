package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// Source is what the transcoder found in a video's footage. It is stored with
// the video when its renditions are planned, and every later segment must
// match it to be encoded the same way.
type Source struct {
	Codec     string `json:"codec"`
	PixFmt    string `json:"pix_fmt"`
	Transfer  string `json:"color_transfer,omitempty"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Rotation  int    `json:"rotation,omitempty"`
	FrameRate string `json:"frame_rate"`

	AudioCodec    string `json:"audio_codec,omitempty"`
	AudioChannels int    `json:"audio_channels,omitempty"`
}

type probeOutput struct {
	Streams []struct {
		CodecType     string `json:"codec_type"`
		CodecName     string `json:"codec_name"`
		PixFmt        string `json:"pix_fmt"`
		ColorTransfer string `json:"color_transfer"`
		Width         int    `json:"width"`
		Height        int    `json:"height"`
		RFrameRate    string `json:"r_frame_rate"`
		Channels      int    `json:"channels"`
		Packets       string `json:"nb_read_packets"`
		SideDataList  []struct {
			Rotation *float64 `json:"rotation"`
		} `json:"side_data_list"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
}

func probe(ctx context.Context, path string) (Source, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-count_packets", "-print_format", "json", "-show_streams", path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Source{}, fmt.Errorf("ffprobe: %w: %s", err, tail(stderr.String()))
	}
	var out probeOutput
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return Source{}, fmt.Errorf("read ffprobe output: %w", err)
	}
	var src Source
	video, audio, packets := false, false, false
	for _, s := range out.Streams {
		switch {
		case s.CodecType == "video" && !video && s.Disposition.AttachedPic == 0:
			video = true
			src.Codec, src.PixFmt, src.Transfer = s.CodecName, s.PixFmt, s.ColorTransfer
			src.Width, src.Height, src.FrameRate = s.Width, s.Height, s.RFrameRate
			n, err := strconv.Atoi(s.Packets)
			packets = err == nil && n > 0
			for _, sd := range s.SideDataList {
				if sd.Rotation != nil {
					src.Rotation = int(math.Round(*sd.Rotation))
				}
			}
		case s.CodecType == "audio" && !audio:
			audio = true
			src.AudioCodec, src.AudioChannels = s.CodecName, s.Channels
		}
	}
	if !video || src.Width < 1 || src.Height < 1 {
		return Source{}, errors.New("the footage has no video stream")
	}
	if !packets {
		return Source{}, errors.New("the segment holds no video frames")
	}
	return src, nil
}

// displaySize is the picture as players show it, after rotation.
func (s Source) displaySize() (width, height int) {
	if r := ((s.Rotation % 360) + 360) % 360; r == 90 || r == 270 {
		return s.Height, s.Width
	}
	return s.Width, s.Height
}

func (s Source) frameRate() float64 {
	num, den, ok := strings.Cut(s.FrameRate, "/")
	if !ok {
		den = "1"
	}
	n, err1 := strconv.ParseFloat(num, 64)
	d, err2 := strconv.ParseFloat(den, 64)
	if err1 != nil || err2 != nil || n <= 0 || d <= 0 || n/d > 1000 {
		return 0
	}
	return n / d
}

func (s Source) hdr() bool {
	return s.Transfer == "smpte2084" || s.Transfer == "arib-std-b67"
}

// browserSafe means every browser can already decode the original, so a
// rendition the same size would only cost storage.
func (s Source) browserSafe() bool {
	return s.Codec == "h264" && (s.PixFmt == "yuv420p" || s.PixFmt == "yuvj420p") && !s.hdr()
}

// sameFormat reports whether a segment can be encoded with the renditions
// planned from another segment of the same video.
func (s Source) sameFormat(o Source) bool {
	return s.Codec == o.Codec && s.PixFmt == o.PixFmt && s.Transfer == o.Transfer &&
		s.Width == o.Width && s.Height == o.Height && s.Rotation == o.Rotation &&
		(s.AudioCodec == "") == (o.AudioCodec == "")
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 500 {
		s = "…" + s[len(s)-500:]
	}
	return s
}
