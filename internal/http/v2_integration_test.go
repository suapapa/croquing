package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/auth"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/drawing"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/storage"
	"github.com/suapapa/croquing/internal/timer"
	"github.com/suapapa/croquing/internal/user"
	"github.com/suapapa/croquing/internal/ws"
)

func TestV2FullAuthDrawingGalleryAndRestartPersistence(t *testing.T) {
	origCountdown := lobby.RoundCountdown
	lobby.RoundCountdown = 0
	t.Cleanup(func() {
		lobby.RoundCountdown = origCountdown
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "croquing.db")
	sqlDB, err := db.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	blobStore, err := storage.NewLocalDiskStore(filepath.Join(tempDir, "uploads"))
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}

	provider := &stubOIDCProvider{}
	authSvc, err := auth.NewService(auth.NewSQLiteSessionStore(sqlDB), provider, auth.ServiceConfig{
		SessionSecret: "e2e-v2-secret-key",
		SessionTTL:    time.Hour,
		CookieSecure:  false,
		DevMode:       false,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}

	userStore := user.NewSQLiteStore(sqlDB)
	archiveStore := archive.NewSQLiteStore(sqlDB)
	drawingStore := drawing.NewSQLiteStore(sqlDB)
	lobbyStore := lobby.NewMemoryStore()
	lobbySync := ws.NewSnapshotSync(lobbyStore)
	scheduler := timer.NewScheduler(lobbyStore, lobbySync, 20*time.Millisecond)
	go scheduler.Run(ctx)

	router := newRouterWithDeps(routerDeps{
		store:          lobbyStore,
		archiveStore:   archiveStore,
		drawingStore:   drawingStore,
		blobStore:      blobStore,
		maxUploadBytes: 5 << 20,
		drawDuration:   80 * time.Millisecond,
		wsHandler:      ws.NewHandler(lobbySync, nil),
		lobbySync:      lobbySync,
		authService:    authSvc,
		userStore:      userStore,
	})

	srv := httptest.NewServer(router)
	defer srv.Close()

	oidcLoginClient := func(id auth.Identity) *http.Client {
		t.Helper()
		provider.identity = id
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatalf("cookiejar: %v", err)
		}
		client := &http.Client{
			Jar: jar,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}

		resp, err := client.Get(srv.URL + "/auth/login?next=/")
		if err != nil {
			t.Fatalf("GET /auth/login: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("/auth/login status = %d, want 302", resp.StatusCode)
		}

		cbURL := srv.URL + "/auth/callback?code=code1&state=" + url.QueryEscape(provider.lastState)
		cbResp, err := client.Get(cbURL)
		if err != nil {
			t.Fatalf("GET /auth/callback: %v", err)
		}
		_ = cbResp.Body.Close()
		if cbResp.StatusCode != http.StatusFound {
			t.Fatalf("/auth/callback status = %d, want 302", cbResp.StatusCode)
		}
		return client
	}

	hostClient := oidcLoginClient(auth.Identity{
		Sub:      "kc-host",
		Email:    "host@example.com",
		Nickname: "Host",
		IsAdmin:  true,
		IDToken:  "id-host",
	})
	artistClient := oidcLoginClient(auth.Identity{
		Sub:      "kc-artist",
		Email:    "artist@example.com",
		Nickname: "Artist",
		IsAdmin:  false,
		IDToken:  "id-artist",
	})

	// 1. Host creates a lobby.
	createResp, err := hostClient.Post(srv.URL+"/api/lobbies", "application/json", nil)
	if err != nil {
		t.Fatalf("create lobby: %v", err)
	}
	defer func() { _ = createResp.Body.Close() }()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create lobby status = %d, want 201", createResp.StatusCode)
	}
	var created createLobbyResponse
	if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create lobby: %v", err)
	}

	// 2. Guest subscribes to WS without logging in.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/lobby/" + created.ID
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer func() { _ = conn.Close() }()

	readEnvelope := func() ws.Envelope {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ws ReadMessage: %v", err)
		}
		var env ws.Envelope
		if err := json.Unmarshal(msg, &env); err != nil {
			t.Fatalf("unmarshal envelope: %v", err)
		}
		return env
	}

	waitForType := func(wantType string) ws.Envelope {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			env := readEnvelope()
			if env.Type == wantType {
				return env
			}
		}
		t.Fatalf("timed out waiting for ws event %q", wantType)
		return ws.Envelope{}
	}

	// Consume initial WAITING snapshot.
	waitForType(ws.MessageTypeSnapshot)

	// 3. Host selects 1 photo, marks ready, and starts round 1.
	putReq, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/lobbies/"+created.ID+"/photos", bytes.NewBufferString(`{"photos":[{"pixabay_id":777,"preview_url":"https://p/777","large_image_url":"https://l/777","page_url":"https://u/777","width":800,"height":600,"user":"Photo777"}]}`))
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := hostClient.Do(putReq)
	if err != nil || putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT photos failed: err=%v status=%v", err, putResp)
	}
	_ = putResp.Body.Close()

	readyResp, err := hostClient.Post(srv.URL+"/api/lobbies/"+created.ID+"/ready", "application/json", nil)
	if err != nil || readyResp.StatusCode != http.StatusOK {
		t.Fatalf("POST ready failed: err=%v status=%v", err, readyResp)
	}
	_ = readyResp.Body.Close()

	startResp, err := hostClient.Post(srv.URL+"/api/lobbies/"+created.ID+"/start", "application/json", nil)
	if err != nil || startResp.StatusCode != http.StatusOK {
		t.Fatalf("POST start failed: err=%v status=%v", err, startResp)
	}
	_ = startResp.Body.Close()

	// Wait for scheduler to expire the 80ms timer -> BETWEEN_ROUNDS snapshot.
	for {
		env := waitForType(ws.MessageTypeSnapshot)
		var snap lobby.LobbySnapshot
		_ = json.Unmarshal(env.Payload, &snap)
		if snap.Phase == lobby.PhaseBetweenRounds {
			break
		}
	}

	// 4. Artist uploads a drawing for round 1; guest WS must receive drawing_added.
	upReq := makeMultipartUploadRequest(t, srv.URL+"/api/lobbies/"+created.ID+"/rounds/1/drawings", "round1.jpg", sampleJPEGBytes(t), "Quick 5m gesture")
	upReq.RequestURI = ""
	upResp, err := artistClient.Do(upReq)
	if err != nil {
		t.Fatalf("upload drawing: %v", err)
	}
	defer func() { _ = upResp.Body.Close() }()
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload drawing status = %d, want 201", upResp.StatusCode)
	}
	var uploaded struct {
		Drawing drawing.Drawing `json:"drawing"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&uploaded)

	addedEnv := waitForType(ws.MessageTypeDrawingAdded)
	var addedPayload struct {
		RoundNumber int             `json:"round_number"`
		Drawing     drawing.Drawing `json:"drawing"`
	}
	_ = json.Unmarshal(addedEnv.Payload, &addedPayload)
	if addedPayload.Drawing.ID != uploaded.Drawing.ID {
		t.Fatalf("WS drawing_added ID = %q, want %q", addedPayload.Drawing.ID, uploaded.Drawing.ID)
	}

	// 5. Host toggles emoji reaction; guest WS must receive reaction_updated.
	reactResp, err := hostClient.Post(srv.URL+"/api/drawings/"+uploaded.Drawing.ID+"/reactions", "application/json", bytes.NewBufferString(`{"emoji":"sparkles"}`))
	if err != nil || reactResp.StatusCode != http.StatusOK {
		t.Fatalf("toggle reaction failed: err=%v", err)
	}
	_ = reactResp.Body.Close()

	reactEnv := waitForType(ws.MessageTypeReactionUpdated)
	var reactPayload ws.ReactionUpdatedPayload
	_ = json.Unmarshal(reactEnv.Payload, &reactPayload)
	if reactPayload.Counts["sparkles"] != 1 {
		t.Fatalf("WS reaction counts = %+v, want sparkles=1", reactPayload.Counts)
	}

	// 6. Host finishes session.
	finResp, err := hostClient.Post(srv.URL+"/api/lobbies/"+created.ID+"/finish", "application/json", nil)
	if err != nil || finResp.StatusCode != http.StatusOK {
		t.Fatalf("finish failed: err=%v", err)
	}
	_ = finResp.Body.Close()

	// 7. Simulate server restart with a fresh empty in-memory lobby store against the SAME SQLite + disk store.
	restartedRouter := newRouterWithDeps(routerDeps{
		store:          lobby.NewMemoryStore(),
		archiveStore:   archiveStore,
		drawingStore:   drawingStore,
		blobStore:      blobStore,
		maxUploadBytes: 5 << 20,
		drawDuration:   5 * time.Minute,
		authService:    authSvc,
		userStore:      userStore,
	})
	restartedSrv := httptest.NewServer(restartedRouter)
	defer restartedSrv.Close()

	galResp, err := http.Get(restartedSrv.URL + "/api/lobbies/" + created.ID + "/gallery")
	if err != nil {
		t.Fatalf("GET gallery after restart: %v", err)
	}
	defer func() { _ = galResp.Body.Close() }()
	if galResp.StatusCode != http.StatusOK {
		t.Fatalf("gallery after restart status = %d, want 200", galResp.StatusCode)
	}
	var gal galleryResponse
	_ = json.NewDecoder(galResp.Body).Decode(&gal)
	if gal.Phase != lobby.PhaseFinished || len(gal.Rounds) != 1 || len(gal.Rounds[0].Drawings) != 1 || gal.Rounds[0].Drawings[0].Reactions["sparkles"] != 1 {
		t.Fatalf("unexpected gallery after restart: %+v", gal)
	}
}
