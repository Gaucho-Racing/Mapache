package e2e

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
)

func pngImage(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func putImage(t *testing.T, path string, body []byte, token string) response {
	t.Helper()
	return do(t, http.MethodPut, path, "image/png", bytes.NewReader(body), token)
}

// The e2e stack has no Depot token, so a valid image ends in 503; everything
// checked before the upload is still exercised.
func TestImageUploadsValidateBeforeStoring(t *testing.T) {
	u := newUser(t)

	var uploads struct {
		Images bool `json:"images"`
	}
	call(t, http.MethodGet, "/api/core/uploads", nil, u.Token).expect(t, http.StatusOK).decode(t, &uploads)
	if uploads.Images {
		t.Fatal("uploads report images enabled without a Depot token")
	}

	const avatar = "/api/core/users/@me/avatar"
	putImage(t, avatar, pngImage(t, 128, 128), u.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": "Alex", "last_name": "Rivera"}, u.Token).
		expect(t, http.StatusOK)
	putImage(t, avatar, nil, u.Token).expect(t, http.StatusBadRequest)
	putImage(t, avatar, []byte("definitely not an image"), u.Token).expect(t, http.StatusBadRequest)
	putImage(t, avatar, pngImage(t, 128, 96), u.Token).expect(t, http.StatusBadRequest)
	putImage(t, avatar, pngImage(t, 32, 32), u.Token).expect(t, http.StatusBadRequest)
	putImage(t, avatar, pngImage(t, 1100, 1100), u.Token).expect(t, http.StatusBadRequest)
	putImage(t, avatar, append(pngImage(t, 128, 128), make([]byte, 3<<20)...), u.Token).expect(t, http.StatusRequestEntityTooLarge)
	truncated := pngImage(t, 128, 128)
	putImage(t, avatar, truncated[:len(truncated)/2], u.Token).expect(t, http.StatusBadRequest)
	putImage(t, avatar, pngImage(t, 128, 128), u.Token).expect(t, http.StatusServiceUnavailable)
	putImage(t, avatar, pngImage(t, 128, 128), "").expect(t, http.StatusUnauthorized)

	o := createOrg(t, u)
	member := join(t, o, u)
	putImage(t, "/api/core/orgs/"+o.ID+"/logo", pngImage(t, 128, 128), member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/logo", nil, member.Token).expect(t, http.StatusForbidden)
	putImage(t, "/api/core/orgs/"+o.ID+"/logo", pngImage(t, 128, 100), u.Token).expect(t, http.StatusBadRequest)
	putImage(t, "/api/core/orgs/"+o.ID+"/logo", pngImage(t, 128, 128), u.Token).expect(t, http.StatusServiceUnavailable)
}

func TestRemovingImagesAndSavingProfileKeepsAvatar(t *testing.T) {
	u := newUser(t)
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": "Alex", "last_name": "Rivera"}, u.Token).
		expect(t, http.StatusOK)
	const url = "https://depot.example.com/download/fil_avatar"
	if _, err := db.Exec(`UPDATE core.users SET avatar_url = $1 WHERE entity_id = $2`, url, u.ID); err != nil {
		t.Fatal(err)
	}

	var profile struct {
		FirstName string  `json:"first_name"`
		AvatarURL *string `json:"avatar_url"`
	}
	call(t, http.MethodPut, "/api/core/users/@me", map[string]any{"first_name": "Sam", "last_name": "Rivera", "avatar_url": nil}, u.Token).
		expect(t, http.StatusOK).decode(t, &profile)
	if profile.FirstName != "Sam" || profile.AvatarURL == nil || *profile.AvatarURL != url {
		t.Fatalf("profile after saving names = %+v, want the uploaded avatar kept", profile)
	}
	call(t, http.MethodDelete, "/api/core/users/@me/avatar", nil, u.Token).expect(t, http.StatusOK).decode(t, &profile)
	if profile.AvatarURL != nil {
		t.Fatalf("avatar after removing = %v, want null", *profile.AvatarURL)
	}

	o := createOrg(t, u)
	if _, err := db.Exec(`UPDATE core.organizations SET logo_url = $1 WHERE id = $2`, url, o.ID); err != nil {
		t.Fatal(err)
	}
	var updated struct {
		Name    string  `json:"name"`
		LogoURL *string `json:"logo_url"`
	}
	call(t, http.MethodPatch, "/api/core/orgs/"+o.ID, map[string]any{"name": "Renamed", "logo_url": nil}, u.Token).
		expect(t, http.StatusOK).decode(t, &updated)
	if updated.Name != "Renamed" || updated.LogoURL == nil || *updated.LogoURL != url {
		t.Fatalf("org after rename = %+v, want the uploaded logo kept", updated)
	}
	call(t, http.MethodDelete, "/api/core/orgs/"+o.ID+"/logo", nil, u.Token).expect(t, http.StatusOK).decode(t, &updated)
	if updated.LogoURL != nil {
		t.Fatalf("logo after removing = %v, want null", *updated.LogoURL)
	}
}
