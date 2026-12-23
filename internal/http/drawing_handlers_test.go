package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/drawing"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/user"
)

func sampleJPEGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for y := range 240 {
		for x := range 320 {
			img.Set(x, y, color.RGBA{R: 200, G: 120, B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func makeMultipartUploadRequest(t *testing.T, url, filename string, data []byte, caption string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	if caption != "" {
		if err := mw.WriteField("caption", caption); err != nil {
			t.Fatalf("write caption: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestDrawingUploadGalleryServeAndDelete(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	authSvc, _ := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), nil, auth.ServiceConfig{
		SessionSecret: "drawing-test-secret",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
		DevMode:       true,
	})
	userStore := user.NewSQLiteStore(sqlDB)
	archiveStore := archive.NewSQLiteStore(sqlDB)
	drawingStore := drawing.NewSQLiteStore(sqlDB)
	blobStore, err := storage.NewLocalDiskStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}
	lobbyStore := lobby.NewMemoryStore()

	r := newRouterWithDeps(routerDeps{
		store:          lobbyStore,
		archiveStore:   archiveStore,
		drawingStore:   drawingStore,
		blobStore:      blobStore,
		maxUploadBytes: 5 << 20,
		drawDuration:   5 * time.Minute,
		authService:    authSvc,
		userStore:      userStore,
	})

	devLogin := func(nick, role string) *http.Cookie {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/auth/dev-login", bytes.NewBufferString(`{"nickname":"`+nick+`","role":"`+role+`"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == auth.SessionCookieName {
				return ck
			}
		}
		t.Fatalf("login %s failed: %d", nick, rec.Code)
		return nil
	}

	hostCookie := devLogin("Host", "member")
	artistCookie := devLogin("Artist", "member")

	// Create lobby, select 2 photos, mark ready, start round 1.
	createReq := httptest.NewRequest(http.MethodPost, "/api/lobbies", nil)
	createReq.AddCookie(hostCookie)
	createRec := httptest.NewRecorder()
	r.ServeHTTP(createRec, createReq)
	var created createLobbyResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	photosBody := `{"photos":[
		{"pixabay_id":10,"preview_url":"https://p/10","large_image_url":"https://l/10","page_url":"https://u/10","width":800,"height":600,"user":"P1"},
		{"pixabay_id":20,"preview_url":"https://p/20","large_image_url":"https://l/20","page_url":"https://u/20","width":800,"height":600,"user":"P2"}
	]}`
	pReq := httptest.NewRequest(http.MethodPut, "/api/lobbies/"+created.ID+"/photos", bytes.NewBufferString(photosBody))
	pReq.Header.Set("Content-Type", "application/json")
	pReq.AddCookie(hostCookie)
	r.ServeHTTP(httptest.NewRecorder(), pReq)

	readyReq := httptest.NewRequest(http.MethodPost, "/api/lobbies/"+created.ID+"/ready", nil)
	readyReq.AddCookie(hostCookie)
	r.ServeHTTP(httptest.NewRecorder(), readyReq)

	startReq := httptest.NewRequest(http.MethodPost, "/api/lobbies/"+created.ID+"/start", nil)
	startReq.AddCookie(hostCookie)
	r.ServeHTTP(httptest.NewRecorder(), startReq)

	// Upload during DRAWING must fail with 409.
	jpegBytes := sampleJPEGBytes(t)
	duringReq := makeMultipartUploadRequest(t, "/api/lobbies/"+created.ID+"/rounds/1/drawings", "sketch.jpg", jpegBytes, "too early")
	duringReq.AddCookie(artistCookie)
	duringRec := httptest.NewRecorder()
	r.ServeHTTP(duringRec, duringReq)
	if duringRec.Code != http.StatusConflict {
		t.Fatalf("upload during DRAWING = %d, want 409", duringRec.Code)
	}

	// Transition to BETWEEN_ROUNDS (round 1 finished).
	if err := lobbyStore.AdvanceToBetweenRounds(ctx, created.ID); err != nil {
		t.Fatalf("AdvanceToBetweenRounds: %v", err)
	}

	// Upload round 1 sketch succeeds.
	upReq := makeMultipartUploadRequest(t, "/api/lobbies/"+created.ID+"/rounds/1/drawings", "sketch.jpg", jpegBytes, "Round 1 sketch")
	upReq.AddCookie(artistCookie)
	upRec := httptest.NewRecorder()
	r.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload BETWEEN_ROUNDS = %d, want 201; body=%s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		Drawing drawing.Drawing `json:"drawing"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &upResp)
	if upResp.Drawing.ID == "" || upResp.Drawing.Caption != "Round 1 sketch" {
		t.Fatalf("unexpected uploaded drawing: %+v", upResp.Drawing)
	}

	// Guest can fetch gallery (only round 1 revealed, round 2 hidden).
	galRec := httptest.NewRecorder()
	r.ServeHTTP(galRec, httptest.NewRequest(http.MethodGet, "/api/lobbies/"+created.ID+"/gallery", nil))
	if galRec.Code != http.StatusOK {
		t.Fatalf("GET gallery = %d, want 200", galRec.Code)
	}
	var gal galleryResponse
	_ = json.Unmarshal(galRec.Body.Bytes(), &gal)
	if len(gal.Rounds) != 1 || len(gal.Rounds[0].Drawings) != 1 || gal.Rounds[0].Reference == nil {
		t.Fatalf("unexpected gallery: %+v", gal)
	}

	// Serve image and thumbnail.
	imgRec := httptest.NewRecorder()
	r.ServeHTTP(imgRec, httptest.NewRequest(http.MethodGet, upResp.Drawing.ImageURL, nil))
	if imgRec.Code != http.StatusOK || imgRec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET image = %d (%s), want 200 image/jpeg", imgRec.Code, imgRec.Header().Get("Content-Type"))
	}
	thumbRec := httptest.NewRecorder()
	r.ServeHTTP(thumbRec, httptest.NewRequest(http.MethodGet, upResp.Drawing.ThumbURL, nil))
	if thumbRec.Code != http.StatusOK {
		t.Fatalf("GET thumb = %d, want 200", thumbRec.Code)
	}

	// Artist sees it in /api/me/drawings.
	meDrawReq := httptest.NewRequest(http.MethodGet, "/api/me/drawings", nil)
	meDrawReq.AddCookie(artistCookie)
	meDrawRec := httptest.NewRecorder()
	r.ServeHTTP(meDrawRec, meDrawReq)
	if meDrawRec.Code != http.StatusOK {
		t.Fatalf("GET /api/me/drawings = %d, want 200", meDrawRec.Code)
	}
	var myPage drawing.UserDrawingsPage
	_ = json.Unmarshal(meDrawRec.Body.Bytes(), &myPage)
	if myPage.Total != 1 {
		t.Fatalf("my drawings total = %d, want 1", myPage.Total)
	}

	// Toggle emoji reaction (requireAuth: guest gets 401, member toggles on/off).
	guestReact := httptest.NewRequest(http.MethodPost, "/api/drawings/"+upResp.Drawing.ID+"/reactions", bytes.NewBufferString(`{"emoji":"heart"}`))
	guestReact.Header.Set("Content-Type", "application/json")
	guestReactRec := httptest.NewRecorder()
	r.ServeHTTP(guestReactRec, guestReact)
	if guestReactRec.Code != http.StatusUnauthorized {
		t.Fatalf("guest reaction = %d, want 401", guestReactRec.Code)
	}

	reactReq := httptest.NewRequest(http.MethodPost, "/api/drawings/"+upResp.Drawing.ID+"/reactions", bytes.NewBufferString(`{"emoji":"heart"}`))
	reactReq.Header.Set("Content-Type", "application/json")
	reactReq.AddCookie(hostCookie)
	reactRec := httptest.NewRecorder()
	r.ServeHTTP(reactRec, reactReq)
	if reactRec.Code != http.StatusOK {
		t.Fatalf("host reaction = %d, want 200; body=%s", reactRec.Code, reactRec.Body.String())
	}
	var reactResp drawing.ToggleReactionResult
	_ = json.Unmarshal(reactRec.Body.Bytes(), &reactResp)
	if !reactResp.Added || reactResp.Counts["heart"] != 1 {
		t.Fatalf("unexpected reaction toggle response: %+v", reactResp)
	}

	// Another member (host, not site admin) cannot delete artist's drawing.
	forbiddenDel := httptest.NewRequest(http.MethodDelete, "/api/drawings/"+upResp.Drawing.ID, nil)
	forbiddenDel.AddCookie(hostCookie)
	forbiddenRec := httptest.NewRecorder()
	r.ServeHTTP(forbiddenRec, forbiddenDel)
	if forbiddenRec.Code != http.StatusForbidden {
		t.Fatalf("other user DELETE drawing = %d, want 403", forbiddenRec.Code)
	}

	// Author deletes drawing.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/drawings/"+upResp.Drawing.ID, nil)
	delReq.AddCookie(artistCookie)
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("author DELETE drawing = %d, want 200", delRec.Code)
	}
}
