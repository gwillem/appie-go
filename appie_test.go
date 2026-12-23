package appie

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	client := New()
	if client == nil {
		t.Fatal("expected client, got nil")
	}
	if client.baseURL != defaultBaseURL {
		t.Errorf("expected baseURL %s, got %s", defaultBaseURL, client.baseURL)
	}
}

func TestNewWithConfig(t *testing.T) {
	// Create a temp config file
	tmpFile, err := os.CreateTemp("", "appie-test-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	_, err = tmpFile.WriteString(`{"access_token": "test-token", "refresh_token": "test-refresh"}`)
	if err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	client, err := NewWithConfig(tmpFile.Name())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.accessToken != "test-token" {
		t.Errorf("expected access token 'test-token', got '%s'", client.accessToken)
	}
	if client.refreshToken != "test-refresh" {
		t.Errorf("expected refresh token 'test-refresh', got '%s'", client.refreshToken)
	}
}

func TestNewWithConfigMissing(t *testing.T) {
	client, err := NewWithConfig("/nonexistent/path.json")
	if err != nil {
		t.Fatalf("unexpected error for missing config: %v", err)
	}
	if client == nil {
		t.Fatal("expected client even with missing config")
	}
}

func TestSiteSavedInConfig(t *testing.T) {
	tests := []struct {
		name      string
		saveOpts  []Option // options of the client that writes the config
		loadOpts  []Option // options passed to NewWithConfig
		wantURL   string
		wantSaved string // site field in the written config
	}{
		{"saved be is used", []Option{WithSite("be")}, nil, "https://api.ah.be", "be"},
		{"explicit site wins", []Option{WithSite("be")}, []Option{WithSite("nl")}, defaultBaseURL, "be"},
		{"explicit base URL wins", []Option{WithSite("be")}, []Option{WithBaseURL("http://mock")}, "http://mock", "be"},
		{"no site saved stays nl", nil, nil, defaultBaseURL, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := New(append([]Option{WithConfigPath(path)}, tt.saveOpts...)...).saveConfig(); err != nil {
				t.Fatal(err)
			}

			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var cfg config
			if err := json.Unmarshal(data, &cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.Site != tt.wantSaved {
				t.Errorf("saved site = %q, want %q", cfg.Site, tt.wantSaved)
			}

			client, err := NewWithConfig(path, tt.loadOpts...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if client.baseURL != tt.wantURL {
				t.Errorf("baseURL = %q, want %q", client.baseURL, tt.wantURL)
			}
		})
	}
}

func TestLoginURL(t *testing.T) {
	client := New()
	url := client.loginURL()
	expected := "https://login.ah.nl/login?client_id=appie-ios&response_type=code&redirect_uri=appie://login-exit"
	if url != expected {
		t.Errorf("expected %s, got %s", expected, url)
	}
}

func TestWithSiteBE(t *testing.T) {
	client := New(WithSite("be"))
	if client.baseURL != "https://api.ah.be" {
		t.Errorf("expected BE baseURL, got %s", client.baseURL)
	}
	if client.loginBaseURL != "https://login.ah.be" {
		t.Errorf("expected BE loginBaseURL, got %s", client.loginBaseURL)
	}
	if client.application != "AHBEWEBSHOP" {
		t.Errorf("expected BE application, got %s", client.application)
	}
	if client.clientID != "appie-be-ios" {
		t.Errorf("expected BE clientID, got %s", client.clientID)
	}
	if client.loginURL() != "https://login.ah.be/login?client_id=appie-be-ios&response_type=code&redirect_uri=appie://login-exit" {
		t.Errorf("unexpected BE login URL: %s", client.loginURL())
	}
}

func TestConfigExpiresAtRoundTrip(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "appie-test-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	client := New(WithConfigPath(tmpFile.Name()), WithTokens("access", "refresh"))
	client.mu.Lock()
	client.expiresAt = time.Now().Add(24 * time.Hour).Truncate(time.Second)
	client.mu.Unlock()

	if err := client.saveConfig(); err != nil {
		t.Fatal(err)
	}

	client2 := New(WithConfigPath(tmpFile.Name()))
	if err := client2.loadConfig(); err != nil {
		t.Fatal(err)
	}

	client.mu.RLock()
	expected := client.expiresAt
	client.mu.RUnlock()

	client2.mu.RLock()
	got := client2.expiresAt
	client2.mu.RUnlock()

	if !expected.Equal(got) {
		t.Errorf("expiresAt mismatch: expected %v, got %v", expected, got)
	}
}

func TestAutoRefreshOnExpiredToken(t *testing.T) {
	refreshCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mobile-auth/v1/auth/token/refresh":
			refreshCalled = true
			json.NewEncoder(w).Encode(token{
				AccessToken:  "new-access",
				RefreshToken: "new-refresh",
				ExpiresIn:    86400,
			})
		case "/test-endpoint":
			json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("expired-access", "my-refresh"))
	client.mu.Lock()
	client.expiresAt = time.Now().Add(-1 * time.Hour) // expired
	client.mu.Unlock()

	ctx := context.Background()
	var result map[string]string
	if err := client.DoRequest(ctx, http.MethodGet, "/test-endpoint", nil, &result); err != nil {
		t.Fatal(err)
	}

	if !refreshCalled {
		t.Error("expected refresh to be called for expired token")
	}
	if client.accessToken != "new-access" {
		t.Errorf("expected access token 'new-access', got '%s'", client.accessToken)
	}
}

func TestNoAutoRefreshForAuthEndpoints(t *testing.T) {
	refreshCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mobile-auth/v1/auth/token/refresh" {
			refreshCount++
			json.NewEncoder(w).Encode(token{
				AccessToken:  "new-access",
				RefreshToken: "new-refresh",
				ExpiresIn:    86400,
			})
		}
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("expired-access", "my-refresh"))
	client.mu.Lock()
	client.expiresAt = time.Now().Add(-1 * time.Hour)
	client.mu.Unlock()

	ctx := context.Background()
	// Calling refreshAccessToken directly should not trigger auto-refresh recursion
	if err := client.refreshAccessToken(ctx); err != nil {
		t.Fatal(err)
	}

	if refreshCount != 1 {
		t.Errorf("expected refresh to be called exactly once, got %d", refreshCount)
	}
	if client.accessToken != "new-access" {
		t.Errorf("expected 'new-access', got '%s'", client.accessToken)
	}
}

func TestConcurrentRefreshUsesRotatedTokenOnce(t *testing.T) {
	var refreshCount int
	var refreshMu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mobile-auth/v1/auth/token/refresh":
			refreshMu.Lock()
			refreshCount++
			n := refreshCount
			refreshMu.Unlock()

			var body struct {
				RefreshToken string `json:"refreshToken"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}

			if n > 1 && body.RefreshToken != "refresh-v2" {
				http.Error(w, "refresh token already rotated", http.StatusUnauthorized)
				return
			}

			nextRefresh := "refresh-v2"
			if n > 1 {
				nextRefresh = "refresh-v3"
			}
			if err := json.NewEncoder(w).Encode(token{
				AccessToken:  fmt.Sprintf("access-v%d", n+1),
				RefreshToken: nextRefresh,
				ExpiresIn:    86400,
			}); err != nil {
				t.Error(err)
			}
		case "/test-endpoint":
			if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
				t.Error(err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("expired-access", "refresh-v1"))
	client.mu.Lock()
	client.expiresAt = time.Now().Add(-1 * time.Hour)
	client.mu.Unlock()

	ctx := context.Background()
	const workers = 8
	errCh := make(chan error, workers)
	for range workers {
		go func() {
			var result map[string]string
			errCh <- client.DoRequest(ctx, http.MethodGet, "/test-endpoint", nil, &result)
		}()
	}

	for range workers {
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	}

	refreshMu.Lock()
	got := refreshCount
	refreshMu.Unlock()

	if got != 1 {
		t.Errorf("expected exactly one refresh call, got %d", got)
	}
	if client.refreshToken != "refresh-v2" {
		t.Errorf("expected rotated refresh token refresh-v2, got %q", client.refreshToken)
	}
	if client.accessToken != "access-v2" {
		t.Errorf("expected access token access-v2, got %q", client.accessToken)
	}
}

// expiredClient returns a client with an expired token whose refresh requests are
// handled by refresh; every other request succeeds.
func expiredClient(t *testing.T, refresh http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mobile-auth/v1/auth/token/refresh" {
			refresh(w, r)
			return
		}
		if _, err := w.Write([]byte(`{}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	client := New(WithBaseURL(srv.URL), WithTokens("expired-access", "refresh-v1"))
	client.expiresAt = time.Now().Add(-time.Hour)
	return client
}

func TestRefreshWaitHonorsContext(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	client := expiredClient(t, func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})

	first := make(chan error, 1)
	go func() { first <- client.DoRequest(context.Background(), http.MethodGet, "/test", nil, nil) }()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	second := make(chan error, 1)
	go func() { second <- client.DoRequest(ctx, http.MethodGet, "/test", nil, nil) }()

	select {
	case err := <-second:
		if err == nil {
			t.Error("want deadline error while the refresh is stalled")
		}
	case <-time.After(2 * time.Second):
		t.Error("request ignored its deadline while waiting for the refresh")
	}
	close(release)
	if err := <-first; err != nil {
		t.Error(err)
	}
}

func TestFailedRefreshIsShared(t *testing.T) {
	var refreshes atomic.Int32
	client := expiredClient(t, func(w http.ResponseWriter, _ *http.Request) {
		refreshes.Add(1)
		time.Sleep(200 * time.Millisecond) // let the other requests start waiting
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := client.DoRequest(context.Background(), http.MethodGet, "/test", nil, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := refreshes.Load(); got != 1 {
		t.Errorf("got %d refresh attempts, want 1 shared attempt", got)
	}
}

// TestRefreshHelperProcess is run as a separate process by TestRefreshAcrossProcesses.
func TestRefreshHelperProcess(t *testing.T) {
	baseURL := os.Getenv("APPIE_TEST_REFRESH_URL")
	if baseURL == "" {
		t.Skip("only runs as a helper process")
	}
	client, err := NewWithConfig(os.Getenv("APPIE_TEST_REFRESH_CONFIG"), WithBaseURL(baseURL))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.DoRequest(context.Background(), http.MethodGet, "/loaded", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshAcrossProcesses(t *testing.T) {
	const workers = 4
	var refreshes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mobile-auth/v1/auth/token/refresh" {
			refreshes.Add(1)
			time.Sleep(500 * time.Millisecond) // let the other processes load the expired token
			if err := json.NewEncoder(w).Encode(token{AccessToken: "access-v2", RefreshToken: "refresh-v2", ExpiresIn: 3600}); err != nil {
				t.Error(err)
			}
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer access-v2" {
			t.Errorf("request sent with %q, want the refreshed token", got)
		}
		if _, err := w.Write([]byte(`{}`)); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "config.json")
	seed := New(WithConfigPath(path), WithTokens("access-v1", "refresh-v1"))
	seed.expiresAt = time.Now().Add(-time.Hour)
	if err := seed.saveConfig(); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRefreshHelperProcess$")
			cmd.Env = append(os.Environ(), "APPIE_TEST_REFRESH_URL="+srv.URL, "APPIE_TEST_REFRESH_CONFIG="+path)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("helper process: %v\n%s", err, out)
			}
		})
	}
	wg.Wait()

	if got := refreshes.Load(); got != 1 {
		t.Errorf("got %d refreshes from %d processes, want 1", got, workers)
	}
	saved, err := NewWithConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.refreshToken != "refresh-v2" {
		t.Errorf("saved refresh token %q, want refresh-v2", saved.refreshToken)
	}
}

func TestSaveConfigKeepsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := New(WithConfigPath(path), WithTokens("access", "refresh")).saveConfig(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// A new file would change the owner when appie runs as another user, e.g. with sudo.
	if !os.SameFile(before, after) {
		t.Error("saveConfig replaced the config file instead of updating it")
	}
}

func TestLoadConfigDuringSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil { // truncated, as during a save
		t.Fatal(err)
	}
	go func() {
		time.Sleep(10 * time.Millisecond)
		if err := New(WithConfigPath(path), WithTokens("access", "refresh")).saveConfig(); err != nil {
			t.Error(err)
		}
	}()
	client, err := NewWithConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if client.accessToken != "access" {
		t.Errorf("got access token %q, want access", client.accessToken)
	}
}

func TestRefreshLockResolvesSymlinks(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target.json"), filepath.Join(dir, "config.json")
	if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if a, b := lockPath(link), lockPath(target); a != b {
		t.Errorf("symlink locks %q, target locks %q", a, b)
	}
}

func TestLogoutDuringRefresh(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	client := expiredClient(t, func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		if err := json.NewEncoder(w).Encode(token{AccessToken: "access-v2", RefreshToken: "refresh-v2", ExpiresIn: 3600}); err != nil {
			t.Error(err)
		}
	})
	done := make(chan error, 1)
	go func() { done <- client.DoRequest(context.Background(), http.MethodGet, "/test", nil, nil) }()
	<-started
	client.Logout()
	close(release)
	if err := <-done; err != nil {
		t.Error(err)
	}
	if client.IsAuthenticated() {
		t.Error("refresh logged the client in again after Logout")
	}
}

func TestWithLoggerLogsRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer srv.Close()

	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	client := New(WithBaseURL(srv.URL), WithLogger(logger))

	ctx := context.Background()
	var result map[string]string
	if err := client.DoRequest(ctx, http.MethodGet, "/test-endpoint", nil, &result); err != nil {
		t.Fatal(err)
	}

	output := buf.String()
	if !strings.Contains(output, "GET") {
		t.Errorf("expected verbose output to contain method, got %q", output)
	}
	if !strings.Contains(output, srv.URL+"/test-endpoint") {
		t.Errorf("expected verbose output to contain host and path, got %q", output)
	}
	if !strings.Contains(output, "200") {
		t.Errorf("expected verbose output to contain status code, got %q", output)
	}
}

func TestNoAutoRefreshWhenNotExpired(t *testing.T) {
	refreshCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mobile-auth/v1/auth/token/refresh" {
			refreshCalled = true
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("valid-access", "my-refresh"))
	client.mu.Lock()
	client.expiresAt = time.Now().Add(24 * time.Hour) // not expired
	client.mu.Unlock()

	ctx := context.Background()
	var result map[string]string
	if err := client.DoRequest(ctx, http.MethodGet, "/test-endpoint", nil, &result); err != nil {
		t.Fatal(err)
	}

	if refreshCalled {
		t.Error("refresh should not be called when token is not expired")
	}
}

func TestGetBonusGroupProductsMock(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		switch {
		case r.URL.Path == "/mobile-services/bonuspage/v3/metadata":
			json.NewEncoder(w).Encode(bonusMetadataResponse{
				Periods: []struct {
					BonusStartDate string `json:"bonusStartDate"`
					BonusEndDate   string `json:"bonusEndDate"`
					Tabs           []struct {
						Description     string `json:"description"`
						URLMetadataList []struct {
							URL         string `json:"url"`
							Count       int    `json:"count"`
							BonusType   string `json:"bonusType"`
							Description string `json:"description"`
						} `json:"urlMetadataList"`
					} `json:"tabs"`
				}{
					{BonusStartDate: "2026-02-09", BonusEndDate: "2026-02-15"},
				},
			})
		case r.URL.Path == "/graphql":
			json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"bonusPromotions": []map[string]any{
						{
							"id":           "764081",
							"title":        "Alle Hak*",
							"productCount": 2,
							"products": []map[string]any{
								{
									"id":            189671,
									"title":         "Hak Appelmoes extra kwaliteit",
									"brand":         "Hak",
									"category":      "Soepen, sauzen/Appelmoes",
									"salesUnitSize": "355 g",
									"icons":         []string{"NUTRISCORE_A"},
									"availability":  map[string]any{"isOrderable": true},
									"priceV2": map[string]any{
										"now": map[string]any{"amount": 2.19},
										"was": map[string]any{"amount": 2.19},
										"promotionLabel": map[string]any{
											"tiers": []map[string]any{
												{"mechanism": "X_PLUS_Y_FREE", "description": "1+1 gratis"},
											},
										},
									},
									"imagePack": []map[string]any{
										{"large": map[string]any{"url": "https://example.com/hak.jpg", "width": 800, "height": 800}},
									},
								},
								{
									"id":            456789,
									"title":         "Hak Bonensalade",
									"brand":         "Hak",
									"category":      "Groente/Bonen",
									"salesUnitSize": "370 ml",
									"icons":         []string{"NUTRISCORE_B", "VEGETARIAN"},
									"availability":  map[string]any{"isOrderable": true},
									"priceV2": map[string]any{
										"now": map[string]any{"amount": 1.99},
										"was": map[string]any{"amount": 2.49},
									},
									"imagePack": []map[string]any{},
								},
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("test", "test"))
	ctx := context.Background()

	products, err := client.GetBonusGroupProducts(ctx, "764081")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(products) != 2 {
		t.Fatalf("expected 2 products, got %d", len(products))
	}

	// Verify first product
	p := products[0]
	if p.ID != 189671 {
		t.Errorf("expected ID 189671, got %d", p.ID)
	}
	if p.Title != "Hak Appelmoes extra kwaliteit" {
		t.Errorf("expected title 'Hak Appelmoes extra kwaliteit', got %q", p.Title)
	}
	if p.Brand != "Hak" {
		t.Errorf("expected brand 'Hak', got %q", p.Brand)
	}
	if p.NutriScore != "A" {
		t.Errorf("expected NutriScore 'A', got %q", p.NutriScore)
	}
	if p.BonusMechanism != "1+1 gratis" {
		t.Errorf("expected BonusMechanism '1+1 gratis', got %q", p.BonusMechanism)
	}
	if !p.IsBonus {
		t.Error("expected IsBonus true")
	}
	if !p.IsOrderable {
		t.Error("expected IsOrderable true")
	}
	if p.Price.Now != 2.19 {
		t.Errorf("expected price 2.19, got %.2f", p.Price.Now)
	}
	if len(p.Images) != 1 {
		t.Errorf("expected 1 image, got %d", len(p.Images))
	}

	// Verify second product (no promotion label, no images)
	p2 := products[1]
	if p2.ID != 456789 {
		t.Errorf("expected ID 456789, got %d", p2.ID)
	}
	if p2.BonusMechanism != "" {
		t.Errorf("expected empty BonusMechanism, got %q", p2.BonusMechanism)
	}
	if p2.Price.Was != 2.49 {
		t.Errorf("expected was price 2.49, got %.2f", p2.Price.Was)
	}

	// Should have made 2 calls: metadata + graphql
	if callCount != 2 {
		t.Errorf("expected 2 API calls, got %d", callCount)
	}
}

func TestBonusGroupToProductHasSegmentID(t *testing.T) {
	bg := &bonusGroupResponse{
		ID:                  "764081",
		SegmentDescription:  "Alle Hak*",
		DiscountDescription: "1+1 GRATIS",
		Category:            "Groente, aardappelen",
	}
	p := bg.toProduct()
	if p.BonusSegmentID != "764081" {
		t.Errorf("expected BonusSegmentID '764081', got %q", p.BonusSegmentID)
	}
	if p.ID != 0 {
		t.Errorf("expected ID 0 for bonus group, got %d", p.ID)
	}
}

func TestFetchNutritionalInfoMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"product": map[string]any{
					"id": 123,
					"tradeItem": map[string]any{
						"nutritions": []map[string]any{
							{
								"nutrients": []map[string]any{
									{"type": "FAT", "name": "Fat", "value": "15.5 g"},
									{"type": "PROTEIN", "name": "Protein", "value": "8.2 g"},
								},
							},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("test", "test"))
	ctx := context.Background()

	info, err := client.fetchNutritionalInfo(ctx, 123)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(info) != 2 {
		t.Fatalf("expected 2 nutrients, got %d", len(info))
	}

	if info[0].Name != "Fat" || info[0].Type != "FAT" || info[0].Value != "15.5 g" {
		t.Errorf("unexpected first nutrient: %+v", info[0])
	}
	if info[1].Name != "Protein" || info[1].Type != "PROTEIN" || info[1].Value != "8.2 g" {
		t.Errorf("unexpected second nutrient: %+v", info[1])
	}
}
