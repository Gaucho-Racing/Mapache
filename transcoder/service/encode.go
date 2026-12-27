package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/model"
)

const (
	keyframeSeconds = 2
	audioBitrate    = "128k"

	// Tone maps HDR to SDR BT.709, since the renditions are 8-bit H.264.
	tonemap = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0," +
		"zscale=t=bt709:m=bt709:r=tv"
)

// encodeArgs builds one ffmpeg run that decodes the segment once and writes
// every rendition. The source is scaled once to the largest rendition, which
// the smaller ones are scaled down from.
//
// Timestamps are what keep renditions interchangeable with the original:
// -copyts and the demuxer's time base keep every frame where the source had
// it, frag_discont stops the muxer from rebasing the segment to zero, and B
// frames stay off because the muxer would otherwise push presentation times
// later. Dropped frames are chosen by count rather than by an fps filter,
// which would snap them to its own grid.
func encodeArgs(input, dir string, src Source, renditions []model.VideoRendition, threads int) []string {
	fps := src.frameRate()
	var graph strings.Builder
	prev := "0:v"
	for i, r := range renditions {
		fmt.Fprintf(&graph, "[%s]scale=%d:%d:flags=bicubic,setsar=1", prev, r.Width, r.Height)
		if i == 0 {
			if src.hdr() {
				graph.WriteString("," + tonemap)
			}
			graph.WriteString(",format=yuv420p")
		}
		if i == len(renditions)-1 {
			fmt.Fprintf(&graph, "%s[r%d];", selectFrames(fps, r.FrameRate), i)
			break
		}
		fmt.Fprintf(&graph, ",split=2[s%d][n%d];[s%d]null%s[r%d];", i, i, i, selectFrames(fps, r.FrameRate), i)
		prev = fmt.Sprintf("n%d", i)
	}

	args := []string{"-hide_banner", "-nostdin", "-v", "error", "-y", "-copyts", "-threads", strconv.Itoa(threads),
		"-i", input, "-filter_complex", strings.TrimSuffix(graph.String(), ";")}
	for i, r := range renditions {
		args = append(args, "-map", fmt.Sprintf("[r%d]", i))
		if src.AudioCodec != "" {
			args = append(args, "-map", "0:a:0")
			switch {
			case src.AudioCodec == "aac" && src.AudioChannels <= 2:
				args = append(args, "-c:a", "copy")
			case src.AudioChannels > 2:
				args = append(args, "-c:a", "aac", "-b:a", audioBitrate, "-ac", "2")
			default:
				args = append(args, "-c:a", "aac", "-b:a", audioBitrate)
			}
		}
		gop := max(int(math.Round(r.FrameRate*keyframeSeconds)), 1)
		args = append(args,
			"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-pix_fmt", "yuv420p", "-bf", "0",
			"-crf", "23", "-maxrate", strconv.Itoa(r.Bitrate), "-bufsize", strconv.Itoa(2*r.Bitrate),
			"-g", strconv.Itoa(gop), "-threads", strconv.Itoa(threads),
			"-enc_time_base", "demux", "-video_track_timescale", "90000",
			"-movflags", "+frag_keyframe+empty_moov+default_base_moof+frag_discont", "-avoid_negative_ts", "disabled",
			"-f", "mp4", outputPath(dir, r.Name))
	}
	return args
}

// selectFrames keeps one source frame in every n, the n the rendition's
// frame rate was planned with.
func selectFrames(source, target float64) string {
	if source <= 0 || target <= 0 {
		return ""
	}
	every := int(math.Round(source / target))
	if every <= 1 {
		return ""
	}
	return fmt.Sprintf(",select='not(mod(n\\,%d))'", every)
}

func outputPath(dir, name string) string {
	return filepath.Join(dir, name+".mp4")
}

func encode(ctx context.Context, args []string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// ffmpeg exiting on its own means it rejected the footage; being killed,
	// say for memory, is worth another try.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.Exited() {
		return &permanentError{"the footage could not be encoded: " + tail(stderr.String())}
	}
	return fmt.Errorf("ffmpeg: %w: %s", err, tail(stderr.String()))
}
