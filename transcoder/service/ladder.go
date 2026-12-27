package service

import (
	"math"
	"strconv"
)

// rung is one step of the ladder. Bitrate is the video's peak at 30 frames
// a second; rungs above that rate get highFrameRateFactor more.
type rung struct {
	short        int
	maxFrameRate float64
	bitrate      int
}

var ladder = []rung{
	{short: 1080, maxFrameRate: 60, bitrate: 5_000_000},
	{short: 720, maxFrameRate: 30, bitrate: 2_500_000},
	{short: 480, maxFrameRate: 30, bitrate: 1_000_000},
	{short: 360, maxFrameRate: 30, bitrate: 600_000},
}

const (
	highFrameRateFactor = 1.5

	// audioBandwidth is what HLS is told the audio adds to each rendition.
	audioBandwidth = 192_000
)

// plannedRendition is a rendition before it is stored: its picture, and the
// whole number of source frames it keeps one of.
type plannedRendition struct {
	Name      string
	Width     int
	Height    int
	Every     int
	FrameRate float64
	Bitrate   int
	Bandwidth int
}

// planRenditions picks the rungs a source gets: only ones smaller than it,
// or the same size when browsers cannot play the original. Bitrates are
// peaks, so footage simpler than the rung allows stays smaller.
func planRenditions(src Source) []plannedRendition {
	width, height := src.displaySize()
	short, long := min(width, height), max(width, height)
	fps := src.frameRate()
	if fps == 0 {
		fps = 30
	}
	var out []plannedRendition
	for _, r := range ladder {
		if r.short > short || (r.short == short && src.browserSafe()) {
			continue
		}
		every := max(int(math.Ceil(fps/r.maxFrameRate-1e-3)), 1)
		rate := fps / float64(every)
		bitrate := r.bitrate
		if rate > 31 {
			bitrate = int(float64(bitrate) * highFrameRateFactor)
		}
		scaledLong := even(float64(long) * float64(r.short) / float64(short))
		w, h := scaledLong, r.short
		if width < height {
			w, h = r.short, scaledLong
		}
		bandwidth := bitrate + bitrate/10
		if src.AudioCodec != "" {
			bandwidth += audioBandwidth
		}
		out = append(out, plannedRendition{
			Name: strconv.Itoa(r.short) + "p", Width: w, Height: h, Every: every, FrameRate: rate,
			Bitrate: bitrate, Bandwidth: bandwidth,
		})
	}
	return out
}

func even(v float64) int {
	return max(int(math.Round(v/2))*2, 2)
}
