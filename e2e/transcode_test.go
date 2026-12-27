package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/transcode/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// uploadOneSecondSegment uploads a segment of the fixture, whose segments
// are each one second long.
func uploadOneSecondSegment(t *testing.T, bearer string, v video, seq int, body []byte) {
	t.Helper()
	var up presignedUpload
	call(t, http.MethodPut, segmentPath(v, seq), map[string]any{
		"started_at_us": videoStartUS + int64(seq)*1_000_000, "duration_us": 1_000_000, "size_bytes": len(body),
	}, bearer).expect(t, http.StatusOK).decode(t, &up)
	if status := putObject(t, up, body); status != http.StatusOK {
		t.Fatalf("segment %d upload answered %d", seq, status)
	}
	call(t, http.MethodPost, segmentPath(v, seq)+"/complete", nil, bearer).expect(t, http.StatusOK)
}

func variantPlaylist(t *testing.T, o org, v video, token, name string) string {
	t.Helper()
	return string(do(t, http.MethodGet, videosPath(o)+"/"+v.ID+"/playlists/"+name+".m3u8", "", nil, token).
		expect(t, http.StatusOK).Body)
}

func download(t *testing.T, url string) []byte {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download %s answered %d", url, resp.StatusCode)
	}
	return body
}

var programDateTimes = regexp.MustCompile(`#EXT-X-PROGRAM-DATE-TIME:\S+`)

func TestVideoTranscoding(t *testing.T) {
	o, _, _, key, owner := connectedDevice(t)
	v := createVideo(t, key.APIKey)
	uploadInit(t, key.APIKey, v, fixture(t, "init.mp4"))

	if p := playlist(t, o, v, owner.Token); strings.Contains(p, "#EXT-X-STREAM-INF") {
		t.Fatalf("a video with no renditions offered variants:\n%s", p)
	}

	uploadOneSecondSegment(t, key.APIKey, v, 0, fixture(t, "0.m4s"))
	uploadOneSecondSegment(t, key.APIKey, v, 1, fixture(t, "1.m4s"))
	uploadOneSecondSegment(t, key.APIKey, v, 2, []byte("not a video segment"))
	call(t, http.MethodPost, "/api/media/videos/"+v.ID+"/finish", map[string]any{"ended_at_us": videoStartUS + 3_000_000}, key.APIKey).
		expect(t, http.StatusOK)

	var multivariant string
	waitFor(t, "both renditions of the readable segments", 3*time.Minute, func() (bool, error) {
		multivariant = playlist(t, o, v, owner.Token)
		if !strings.Contains(multivariant, "playlists/360p.m3u8") {
			return false, nil
		}
		for _, name := range []string{"480p", "360p"} {
			if strings.Count(variantPlaylist(t, o, v, owner.Token, name), "#EXT-X-GAP") != 1 {
				return false, nil
			}
		}
		return true, nil
	})

	// The source is 854x480 HEVC, which not every browser can decode, so it
	// gets an H.264 rendition at its own size as well as the smaller one.
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`#EXT-X-STREAM-INF:BANDWIDTH=\d+,CODECS="avc1\.[0-9a-f]{6},mp4a\.40\.2",RESOLUTION=854x480,FRAME-RATE=30\.000\nplaylists/480p\.m3u8`),
		regexp.MustCompile(`#EXT-X-STREAM-INF:BANDWIDTH=\d+,CODECS="avc1\.[0-9a-f]{6},mp4a\.40\.2",RESOLUTION=640x360,FRAME-RATE=30\.000\nplaylists/360p\.m3u8`),
		regexp.MustCompile(`#EXT-X-STREAM-INF:BANDWIDTH=\d+,CODECS="hvc1\.[^"]+,mp4a\.40\.2",RESOLUTION=854x480,FRAME-RATE=30\.000\nplaylists/original\.m3u8`),
	} {
		if !want.MatchString(multivariant) {
			t.Errorf("multivariant playlist does not match %s:\n%s", want, multivariant)
		}
	}
	if strings.Contains(multivariant, "1080p") || strings.Contains(multivariant, "720p") {
		t.Errorf("renditions larger than the source were made:\n%s", multivariant)
	}

	original := variantPlaylist(t, o, v, owner.Token, "original")
	rendition := variantPlaylist(t, o, v, owner.Token, "360p")
	if got, want := programDateTimes.FindAllString(rendition, -1), programDateTimes.FindAllString(original, -1); fmt.Sprint(got) != fmt.Sprint(want) || len(got) != 3 {
		t.Errorf("rendition segments start at %v, the original's at %v", got, want)
	}
	if !strings.Contains(rendition, "#EXT-X-GAP\nmissing/00000002.m4s") {
		t.Errorf("the unreadable segment is not a gap in the rendition:\n%s", rendition)
	}
	if !strings.HasSuffix(rendition, "#EXT-X-ENDLIST\n") {
		t.Error("a finished video's rendition has no ENDLIST")
	}

	mapURL := regexp.MustCompile(`#EXT-X-MAP:URI="([^"]+)"`).FindStringSubmatch(rendition)
	if mapURL == nil {
		t.Fatalf("rendition has no init segment:\n%s", rendition)
	}
	if init := download(t, mapURL[1]); !bytes.Equal(init[4:8], []byte("ftyp")) {
		t.Errorf("rendition init segment starts with %q", init[:8])
	}
	var first string
	for _, line := range strings.Split(rendition, "\n") {
		if strings.HasPrefix(line, "http") {
			first = line
			break
		}
	}
	if segment := download(t, first); !bytes.Equal(segment[4:8], []byte("moof")) {
		t.Errorf("rendition segment starts with %q", segment[:8])
	}

	var reason string
	if err := db.QueryRow(`SELECT transcode_error FROM media.video_segments WHERE video_id = $1 AND seq = 2`, v.ID).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "could not be read") {
		t.Errorf("unreadable segment recorded %q", reason)
	}

	var encoders string
	if err := db.QueryRow(`SELECT string_agg(DISTINCT encoder, ',') FROM media.video_renditions WHERE video_id = $1`, v.ID).Scan(&encoders); err != nil {
		t.Fatal(err)
	}
	if encoders != "x264" {
		t.Errorf("renditions encoded with %q, want x264 without a GPU", encoders)
	}

	do(t, http.MethodGet, videosPath(o)+"/"+v.ID+"/playlists/1080p.m3u8", "", nil, owner.Token).expect(t, http.StatusNotFound)
	do(t, http.MethodGet, videosPath(o)+"/"+v.ID+"/playlists/360p.m3u8", "", nil, newUser(t).Token).expect(t, http.StatusNotFound)
}
