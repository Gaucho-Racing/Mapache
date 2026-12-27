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

const (
	encoderX264  = "x264"
	encoderVAAPI = "vaapi"
)

// encodeArgs builds one ffmpeg run that decodes the segment once and writes
// every rendition. The source is scaled once to the largest rendition, which
// the smaller ones are scaled down from. With VAAPI, decoding, scaling and
// encoding all stay on the GPU.
//
// Timestamps are what keep renditions interchangeable with the original:
// -copyts and the demuxer's time base keep every frame where the source had
// it, frag_discont stops the muxer from rebasing the segment to zero, and B
// frames stay off because the muxer would otherwise push presentation times
// later. Dropped frames are chosen by count rather than by an fps filter,
// which would snap them to its own grid.
func encodeArgs(input, dir string, src Source, renditions []model.VideoRendition, threads int, encoder, device string) []string {
	fps := src.frameRate()
	vaapi := encoder == encoderVAAPI
	var graph strings.Builder
	prev := "0:v"
	for i, r := range renditions {
		if vaapi {
			fmt.Fprintf(&graph, "[%s]scale_vaapi=w=%d:h=%d:format=nv12,setsar=1", prev, r.Width, r.Height)
		} else {
			fmt.Fprintf(&graph, "[%s]scale=%d:%d:flags=bicubic,setsar=1", prev, r.Width, r.Height)
			if i == 0 {
				if src.hdr() {
					graph.WriteString("," + tonemap)
				}
				graph.WriteString(",format=yuv420p")
			}
		}
		if i == len(renditions)-1 {
			fmt.Fprintf(&graph, "%s[r%d];", selectFrames(fps, r.FrameRate), i)
			break
		}
		fmt.Fprintf(&graph, ",split=2[s%d][n%d];[s%d]null%s[r%d];", i, i, i, selectFrames(fps, r.FrameRate), i)
		prev = fmt.Sprintf("n%d", i)
	}

	args := []string{"-hide_banner", "-nostdin", "-v", "error", "-y", "-copyts", "-threads", strconv.Itoa(threads)}
	if vaapi {
		args = append(args, "-hwaccel", "vaapi", "-hwaccel_device", device, "-hwaccel_output_format", "vaapi")
	}
	args = append(args, "-i", input, "-filter_complex", strings.TrimSuffix(graph.String(), ";"))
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
		if vaapi {
			args = append(args,
				"-c:v", "h264_vaapi", "-profile:v", "high", "-bf", "0",
				"-rc_mode", "QVBR", "-global_quality", "18", "-b:v", strconv.Itoa(r.Bitrate),
				"-maxrate", strconv.Itoa(r.Bitrate), "-bufsize", strconv.Itoa(2*r.Bitrate))
		} else {
			args = append(args,
				"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-pix_fmt", "yuv420p", "-bf", "0",
				"-crf", "23", "-maxrate", strconv.Itoa(r.Bitrate), "-bufsize", strconv.Itoa(2*r.Bitrate),
				"-threads", strconv.Itoa(threads))
		}
		args = append(args, "-g", strconv.Itoa(gop),
			"-enc_time_base", "demux", "-video_track_timescale", "90000",
			"-movflags", "+frag_keyframe+empty_moov+default_base_moof+frag_discont", "-avoid_negative_ts", "disabled",
			"-f", "mp4", outputPath(dir, r.Name))
	}
	return args
}

// vaapiReady is whether the GPU can take the source from decoding to
// encoding. HDR needs a tone mapper this generation of GPU lacks, and
// rotation and full range would need software filters between the two.
func (s Source) vaapiReady() bool {
	if s.hdr() || s.Rotation%360 != 0 {
		return false
	}
	switch s.Codec {
	case "h264", "hevc":
	default:
		return false
	}
	return s.PixFmt == "yuv420p" || s.PixFmt == "yuv420p10le"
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

func encode(ctx context.Context, args []string, encoder string) error {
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
	// ffmpeg exiting on its own in software means it rejected the footage;
	// being killed, say for memory, or the GPU failing is worth another try.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.Exited() && encoder == encoderX264 {
		return &permanentError{"the footage could not be encoded: " + tail(stderr.String())}
	}
	return fmt.Errorf("ffmpeg: %w: %s", err, tail(stderr.String()))
}
