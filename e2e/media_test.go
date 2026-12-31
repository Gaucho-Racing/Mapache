package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type presignedUpload struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

type video struct {
	ID               string     `json:"id"`
	OrgID            string     `json:"org_id"`
	VehicleID        string     `json:"vehicle_id"`
	DeviceID         string     `json:"device_id"`
	Codec            string     `json:"codec"`
	StartedAt        time.Time  `json:"started_at"`
	EndedAt          *time.Time `json:"ended_at"`
	TimedOutAt       *time.Time `json:"timed_out_at"`
	InitUploadedAt   *time.Time `json:"init_uploaded_at"`
	Recording        bool       `json:"recording"`
	SegmentsUploaded int        `json:"segments_uploaded"`
	DurationUS       int64      `json:"duration_us"`
}

const videoStartUS = int64(1_766_000_000_000_000)

func videosPath(o org) string { return "/api/media/orgs/" + o.ID + "/videos" }

func createVideo(t *testing.T, bearer string) video {
	t.Helper()
	var v video
	call(t, http.MethodPost, "/api/media/videos", map[string]any{
		"started_at_us": videoStartUS, "codec": "hevc", "width": 1280, "height": 720,
	}, bearer).expect(t, http.StatusCreated).decode(t, &v)
	if !strings.HasPrefix(v.ID, "vid_") {
		t.Fatalf("video id = %q", v.ID)
	}
	return v
}

// putObject sends body to a presigned upload exactly as a phone would.
func putObject(t *testing.T, up presignedUpload, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(up.Method, up.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range up.Headers {
		if name != "Content-Length" {
			req.Header.Set(name, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("put %s: %v", up.URL, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func uploadInit(t *testing.T, bearer string, v video, body []byte) {
	t.Helper()
	var up presignedUpload
	call(t, http.MethodPut, "/api/media/videos/"+v.ID+"/init", map[string]any{"size_bytes": len(body)}, bearer).
		expect(t, http.StatusOK).decode(t, &up)
	if status := putObject(t, up, body); status != http.StatusOK {
		t.Fatalf("init upload answered %d", status)
	}
	call(t, http.MethodPost, "/api/media/videos/"+v.ID+"/init/complete", nil, bearer).expect(t, http.StatusOK)
}

func segmentPath(v video, seq int) string {
	return fmt.Sprintf("/api/media/videos/%s/segments/%d", v.ID, seq)
}

func requestSegment(t *testing.T, bearer string, v video, seq int, size int) response {
	t.Helper()
	return call(t, http.MethodPut, segmentPath(v, seq), map[string]any{
		"started_at_us": videoStartUS + int64(seq)*10_000_000, "duration_us": 10_000_000, "size_bytes": size,
	}, bearer)
}

func uploadSegment(t *testing.T, bearer string, v video, seq int, body []byte) {
	t.Helper()
	var up presignedUpload
	requestSegment(t, bearer, v, seq, len(body)).expect(t, http.StatusOK).decode(t, &up)
	if status := putObject(t, up, body); status != http.StatusOK {
		t.Fatalf("segment %d upload answered %d", seq, status)
	}
	call(t, http.MethodPost, segmentPath(v, seq)+"/complete", nil, bearer).expect(t, http.StatusOK)
}

func playlist(t *testing.T, o org, v video, token string) string {
	t.Helper()
	r := do(t, http.MethodGet, videosPath(o)+"/"+v.ID+"/playlist.m3u8", "", nil, token).expect(t, http.StatusOK)
	if ct := r.Header.Get("Content-Type"); ct != "application/vnd.apple.mpegurl" {
		t.Errorf("playlist Content-Type = %q", ct)
	}
	return string(r.Body)
}

func TestVideoUploadAndPlayback(t *testing.T) {
	o, veh, d, key, owner := connectedDevice(t)
	v := createVideo(t, key.APIKey)
	if v.OrgID != o.ID || v.VehicleID != veh.ID || v.DeviceID != d.ID {
		t.Fatalf("video attributed to org %s vehicle %s device %s", v.OrgID, v.VehicleID, v.DeviceID)
	}
	if !v.StartedAt.Equal(time.UnixMicro(videoStartUS)) {
		t.Errorf("started_at = %s", v.StartedAt)
	}

	r := do(t, http.MethodGet, videosPath(o)+"/"+v.ID+"/playlist.m3u8", "", nil, owner.Token).expect(t, http.StatusConflict)
	if msg := r.message(t); msg != "this video has no footage yet" {
		t.Errorf("playlist before init: %q", msg)
	}

	uploadInit(t, key.APIKey, v, []byte("ftyp-init"))
	segments := map[int][]byte{0: []byte("segment-zero"), 1: []byte("segment-one"), 3: []byte("segment-three")}
	for _, seq := range []int{0, 1, 3} {
		uploadSegment(t, key.APIKey, v, seq, segments[seq])
	}
	requestSegment(t, key.APIKey, v, 4, 10).expect(t, http.StatusOK)

	live := playlist(t, o, v, owner.Token)
	for _, want := range []string{"#EXT-X-PLAYLIST-TYPE:EVENT", "#EXT-X-TARGETDURATION:10", "#EXT-X-MAP:URI=",
		"#EXT-X-PROGRAM-DATE-TIME:2025-12-17T19:33:20.000Z", "#EXT-X-PROGRAM-DATE-TIME:2025-12-17T19:33:50.000Z"} {
		if !strings.Contains(live, want) {
			t.Errorf("playlist is missing %q:\n%s", want, live)
		}
	}
	if n := strings.Count(live, "#EXTINF:10.000000,"); n != 3 {
		t.Errorf("playlist lists %d segments, want 3 (segment 4 is not uploaded):\n%s", n, live)
	}
	if n := strings.Count(live, "#EXT-X-DISCONTINUITY"); n != 1 {
		t.Errorf("playlist has %d discontinuities, want 1 for the missing segment 2", n)
	}
	if strings.Contains(live, "#EXT-X-ENDLIST") {
		t.Error("playlist ended while still recording")
	}

	lines := strings.Split(strings.TrimSpace(live), "\n")
	resp, err := http.Get(lines[len(lines)-1])
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, segments[3]) {
		t.Errorf("presigned segment download: %d %q", resp.StatusCode, got)
	}

	var finished video
	call(t, http.MethodPost, "/api/media/videos/"+v.ID+"/finish", map[string]any{"ended_at_us": videoStartUS + 50_000_000}, key.APIKey).
		expect(t, http.StatusOK).decode(t, &finished)
	if finished.EndedAt == nil {
		t.Fatal("finish did not set ended_at")
	}
	if !strings.HasSuffix(playlist(t, o, v, owner.Token), "#EXT-X-ENDLIST\n") {
		t.Error("finished video's playlist has no ENDLIST")
	}

	uploadSegment(t, key.APIKey, v, 2, []byte("segment-two"))
	if strings.Contains(playlist(t, o, v, owner.Token), "#EXT-X-DISCONTINUITY") {
		t.Error("a segment backfilled after finishing did not close the gap")
	}

	var list []video
	call(t, http.MethodGet, "/api/media/orgs/"+o.ID+"/vehicles/"+veh.ID+"/videos", nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].ID != v.ID || list[0].Recording || list[0].SegmentsUploaded != 4 || list[0].DurationUS != 40_000_000 {
		t.Errorf("videos = %+v", list)
	}
	at := func(seconds int64) string {
		return time.UnixMicro(videoStartUS + seconds*1_000_000).UTC().Format(time.RFC3339)
	}
	vehicleVideos := "/api/media/orgs/" + o.ID + "/vehicles/" + veh.ID + "/videos"
	for _, c := range []struct {
		query string
		want  int
	}{
		{"?from=" + at(40) + "&to=" + at(60), 1},
		{"?from=" + at(-60) + "&to=" + at(1), 1},
		{"?from=" + at(60), 0},
		{"?to=" + at(-1), 0},
	} {
		call(t, http.MethodGet, vehicleVideos+c.query, nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
		if len(list) != c.want {
			t.Errorf("videos%s = %d, want %d", c.query, len(list), c.want)
		}
	}
	call(t, http.MethodGet, vehicleVideos+"?from=yesterday", nil, owner.Token).expect(t, http.StatusBadRequest)

	var one video
	call(t, http.MethodGet, videosPath(o)+"/"+v.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &one)
	if one.InitUploadedAt == nil || one.SegmentsUploaded != 4 {
		t.Errorf("video = %+v", one)
	}
}

func TestVideoUploadChecks(t *testing.T) {
	_, _, _, key, _ := connectedDevice(t)

	call(t, http.MethodPost, "/api/media/videos", map[string]any{"started_at_us": videoStartUS, "codec": "vp9", "width": 1280, "height": 720}, key.APIKey).
		expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, "/api/media/videos", map[string]any{"started_at_us": 1_000, "codec": "h264", "width": 1280, "height": 720}, key.APIKey).
		expect(t, http.StatusBadRequest)

	v := createVideo(t, key.APIKey)
	call(t, http.MethodPost, "/api/media/videos/"+v.ID+"/init/complete", nil, key.APIKey).expect(t, http.StatusConflict)
	requestSegment(t, key.APIKey, v, 0, 64<<20+1).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, segmentPath(v, 0)+"/complete", nil, key.APIKey).expect(t, http.StatusNotFound)

	var up presignedUpload
	requestSegment(t, key.APIKey, v, 0, 5).expect(t, http.StatusOK).decode(t, &up)
	if !up.ExpiresAt.After(time.Now()) || up.Headers["Content-Type"] != "video/iso.segment" {
		t.Errorf("upload = %+v", up)
	}
	call(t, http.MethodPost, segmentPath(v, 0)+"/complete", nil, key.APIKey).expect(t, http.StatusConflict)

	// Storage may refuse a body of the wrong size outright; if it does not,
	// completing must.
	if status := putObject(t, up, []byte("too long for five")); status == http.StatusOK {
		msg := call(t, http.MethodPost, segmentPath(v, 0)+"/complete", nil, key.APIKey).expect(t, http.StatusConflict).message(t)
		if !strings.Contains(msg, "were declared") {
			t.Errorf("size mismatch: %q", msg)
		}
	}

	requestSegment(t, key.APIKey, v, 1, 5).expect(t, http.StatusOK)
	uploadSegment(t, key.APIKey, v, 0, []byte("12345"))
	call(t, http.MethodPost, segmentPath(v, 0)+"/complete", nil, key.APIKey).expect(t, http.StatusOK)
	if msg := call(t, http.MethodPost, segmentPath(v, 1)+"/complete", nil, key.APIKey).expect(t, http.StatusConflict).message(t); msg != "segment 1 has not been uploaded" {
		t.Errorf("completing segment 0 touched segment 1: %q", msg)
	}
	if msg := requestSegment(t, key.APIKey, v, 0, 5).expect(t, http.StatusConflict).message(t); msg != "segment 0 is already uploaded" {
		t.Errorf("re-requesting an uploaded segment: %q", msg)
	}

	call(t, http.MethodPost, "/api/media/videos/"+v.ID+"/finish", map[string]any{"ended_at_us": videoStartUS - 1}, key.APIKey).
		expect(t, http.StatusBadRequest)
}

func TestVideoAccess(t *testing.T) {
	o, veh, _, key, owner := connectedDevice(t)
	v := createVideo(t, deviceToken(t, key.APIKey))
	uploadInit(t, key.APIKey, v, []byte("init"))

	if msg := call(t, http.MethodPost, "/api/media/videos", map[string]any{"started_at_us": videoStartUS, "codec": "h264", "width": 1, "height": 1}, owner.Token).
		expect(t, http.StatusForbidden).message(t); msg != "only devices can upload video" {
		t.Errorf("user creating a video: %q", msg)
	}
	call(t, http.MethodPost, "/api/media/videos", nil, "").expect(t, http.StatusUnauthorized)

	other := connect(t, o, veh, createDevice(t, o, owner, "Second phone"), owner)
	call(t, http.MethodPut, "/api/media/videos/"+v.ID+"/init", map[string]any{"size_bytes": 4}, other.APIKey).expect(t, http.StatusNotFound)
	requestSegment(t, other.APIKey, v, 0, 4).expect(t, http.StatusNotFound)
	call(t, http.MethodPost, "/api/media/videos/"+v.ID+"/finish", map[string]any{"ended_at_us": videoStartUS}, other.APIKey).expect(t, http.StatusNotFound)

	member := join(t, o, owner)
	playlist(t, o, v, member.Token)
	call(t, http.MethodGet, videosPath(o)+"/"+v.ID, nil, member.Token).expect(t, http.StatusOK)

	outsider := newUser(t)
	call(t, http.MethodGet, videosPath(o)+"/"+v.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
	do(t, http.MethodGet, videosPath(o)+"/"+v.ID+"/playlist.m3u8", "", nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, videosPath(o)+"/"+v.ID, nil, key.APIKey).expect(t, http.StatusForbidden)

	elsewhere := createOrg(t, outsider)
	call(t, http.MethodGet, videosPath(elsewhere)+"/"+v.ID, nil, outsider.Token).expect(t, http.StatusNotFound)
}

// idle makes a video look untouched for longer than media waits, which the
// API cannot do.
func idle(t *testing.T, v video) {
	t.Helper()
	if _, err := db.Exec(`UPDATE media.videos SET updated_at = now() - interval '2 hours' WHERE id = $1`, v.ID); err != nil {
		t.Fatal(err)
	}
}

func TestIdleVideosEnd(t *testing.T) {
	o, _, _, key, owner := connectedDevice(t)
	getVideo := func(v video) (video, int) {
		var got video
		r := call(t, http.MethodGet, videosPath(o)+"/"+v.ID, nil, owner.Token)
		if r.Status == http.StatusOK {
			r.decode(t, &got)
		}
		return got, r.Status
	}

	empty := createVideo(t, key.APIKey)
	requestSegment(t, key.APIKey, empty, 0, 5).expect(t, http.StatusOK)
	idle(t, empty)

	stalled := createVideo(t, key.APIKey)
	uploadInit(t, key.APIKey, stalled, []byte("ftyp-init"))
	uploadSegment(t, key.APIKey, stalled, 0, []byte("segment-zero"))
	uploadSegment(t, key.APIKey, stalled, 1, []byte("segment-one"))
	requestSegment(t, key.APIKey, stalled, 2, 10).expect(t, http.StatusOK)
	idle(t, stalled)

	active := createVideo(t, key.APIKey)
	uploadInit(t, key.APIKey, active, []byte("ftyp-init"))

	waitFor(t, "idle videos to end", 30*time.Second, func() (bool, error) {
		_, emptyStatus := getVideo(empty)
		got, _ := getVideo(stalled)
		return emptyStatus == http.StatusNotFound && got.EndedAt != nil, nil
	})

	got, _ := getVideo(stalled)
	wantEnd := time.UnixMicro(videoStartUS + 20_000_000)
	if got.Recording || got.TimedOutAt == nil || !got.EndedAt.Equal(wantEnd) {
		t.Errorf("timed out video = %+v, want ended at %s", got, wantEnd)
	}
	if !strings.Contains(playlist(t, o, stalled, owner.Token), "#EXT-X-ENDLIST") {
		t.Error("a timed out video's playlist never ends")
	}
	if a, _ := getVideo(active); !a.Recording || a.EndedAt != nil {
		t.Errorf("an active video ended: %+v", a)
	}

	// A segment backfilled after the timeout extends the video.
	uploadSegment(t, key.APIKey, stalled, 2, []byte("segment-two"))
	if got, _ = getVideo(stalled); !got.EndedAt.Equal(time.UnixMicro(videoStartUS + 30_000_000)) {
		t.Errorf("backfilled segment left ended_at at %s", got.EndedAt)
	}

	// The device's own finish replaces the end media chose.
	var finished video
	call(t, http.MethodPost, "/api/media/videos/"+stalled.ID+"/finish", map[string]any{"ended_at_us": videoStartUS + 35_000_000}, key.APIKey).
		expect(t, http.StatusOK).decode(t, &finished)
	if finished.TimedOutAt != nil || !finished.EndedAt.Equal(time.UnixMicro(videoStartUS+35_000_000)) {
		t.Errorf("finish after timeout = %+v", finished)
	}
	call(t, http.MethodPost, "/api/media/videos/"+stalled.ID+"/finish", map[string]any{"ended_at_us": videoStartUS + 40_000_000}, key.APIKey).
		expect(t, http.StatusOK).decode(t, &finished)
	if !finished.EndedAt.Equal(time.UnixMicro(videoStartUS + 35_000_000)) {
		t.Errorf("a second finish moved the end to %s", finished.EndedAt)
	}
}
