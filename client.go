package appie

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

const (
	defaultSite          = "nl"
	defaultBaseURL       = "https://api.ah.nl"
	defaultLoginBaseURL  = "https://login.ah.nl"
	defaultApplication   = "AHWEBSHOP"
	defaultUserAgent     = "Appie/9.28 (iPhone17,3; iPhone; CPU OS 26_1 like Mac OS X)"
	defaultClientID      = "appie-ios"
	defaultClientVersion = "9.28"
)

func clientIDForSite(site string) string {
	if site == "be" {
		return "appie-be-ios"
	}
	return defaultClientID
}

// Client is the AH API client. It handles authentication, token management,
// and provides methods to interact with products, orders, shopping lists, and more.
//
// Client is safe for concurrent use. Token state is protected by a mutex.
type Client struct {
	httpClient    *http.Client
	baseURL       string
	loginBaseURL  string
	application   string
	userAgent     string
	clientID      string
	clientVersion string
	site          string // set by WithSite and saved in the config file; empty means no site was chosen (nl)

	mu           sync.RWMutex
	accessToken  string
	refreshToken string
	memberID     string
	expiresAt    time.Time
	orderID      string // sent as appie-current-order-id header, mirroring the iOS app; the API may use this (not server-side state) to determine the active order
	orderHash    string

	configPath  string
	openBrowser func(string) // overridable for testing; nil uses default
	logger      *log.Logger

	refreshMu   sync.Mutex    // guards refreshDone
	refreshDone chan struct{} // closed when the running token refresh ends; nil if none is running
}

// Option configures the client. Use With* functions to create options.
type Option func(*Client)

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		c.httpClient = hc
	}
}

// WithBaseURL sets a custom base URL.
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

// WithTokens sets the access and refresh tokens.
func WithTokens(accessToken, refreshToken string) Option {
	return func(c *Client) {
		c.accessToken = accessToken
		c.refreshToken = refreshToken
	}
}

// WithSite configures site-specific hosts and application headers.
// Supported values: "nl" and "be". Any other value falls back to "nl".
// The site is saved in the config file; NewWithConfig uses the saved site
// when neither WithSite nor WithBaseURL is given.
func WithSite(site string) Option {
	return func(c *Client) {
		switch strings.ToLower(strings.TrimSpace(site)) {
		case "be":
			c.site = "be"
			c.baseURL = "https://api.ah.be"
			c.loginBaseURL = "https://login.ah.be"
			c.application = "AHBEWEBSHOP"
			c.clientID = clientIDForSite("be")
		default:
			c.site = defaultSite
			c.baseURL = defaultBaseURL
			c.loginBaseURL = defaultLoginBaseURL
			c.application = defaultApplication
			c.clientID = clientIDForSite(defaultSite)
		}
	}
}

// WithLogger sets a logger for verbose request logging.
func WithLogger(l *log.Logger) Option {
	return func(c *Client) {
		c.logger = l
	}
}

// WithConfigPath sets the path to the config file.
func WithConfigPath(path string) Option {
	return func(c *Client) {
		c.configPath = path
	}
}

// New creates a new AH API client.
func New(opts ...Option) *Client {
	c := &Client{
		httpClient:    http.DefaultClient,
		baseURL:       defaultBaseURL,
		loginBaseURL:  defaultLoginBaseURL,
		application:   defaultApplication,
		userAgent:     defaultUserAgent,
		clientID:      defaultClientID,
		clientVersion: defaultClientVersion,
		logger:        log.New(io.Discard, "", 0),
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

// DefaultConfigPath returns the standard XDG config path for the appie config
// file ($XDG_CONFIG_HOME/appie/config.json, falling back to ~/.config/appie/config.json).
// If the user's home directory cannot be determined it returns ".appie.json" in cwd.
func DefaultConfigPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ".appie.json"
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "appie", "config.json")
}

// NewWithConfig creates a new client and loads config from the given path.
func NewWithConfig(configPath string, opts ...Option) (*Client, error) {
	c := New(append([]Option{WithConfigPath(configPath)}, opts...)...)

	if err := c.loadConfig(); err != nil {
		if os.IsNotExist(err) {
			return c, nil // Config doesn't exist yet, that's OK
		}
		return nil, err
	}

	return c, nil
}

func (c *Client) readConfig() (config, error) {
	if c.configPath == "" {
		return config{}, fmt.Errorf("no config path set")
	}

	for attempt := 1; ; attempt++ {
		data, err := os.ReadFile(c.configPath)
		if err != nil {
			return config{}, err
		}
		var cfg config
		err = json.Unmarshal(data, &cfg)
		if err == nil {
			return cfg, nil
		}
		// Another process may be halfway through saving the file, so try again.
		if attempt == 25 { // about half a second
			return config{}, fmt.Errorf("failed to parse config: %w", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// loadConfig loads the configuration from the config file.
func (c *Client) loadConfig() error {
	cfg, err := c.readConfig()
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.accessToken = cfg.AccessToken
	c.refreshToken = cfg.RefreshToken
	c.memberID = cfg.MemberID
	c.expiresAt = cfg.ExpiresAt
	c.mu.Unlock()

	// Explicit options win over the saved site.
	if c.site == "" && c.baseURL == defaultBaseURL && cfg.Site != "" {
		WithSite(cfg.Site)(c)
	}

	return nil
}

// saveConfig saves the current configuration to the config file.
func (c *Client) saveConfig() error {
	if c.configPath == "" {
		return fmt.Errorf("no config path set")
	}

	c.mu.RLock()
	cfg := config{
		AccessToken:  c.accessToken,
		RefreshToken: c.refreshToken,
		MemberID:     c.memberID,
		ExpiresAt:    c.expiresAt,
		Site:         c.site,
	}
	c.mu.RUnlock()

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(c.configPath, data, 0o600)
}

// IsAuthenticated returns true if the client has an access token.
func (c *Client) IsAuthenticated() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.accessToken != ""
}

// setHeaders sets the common headers for API requests.
func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("x-client-name", c.clientID)
	req.Header.Set("x-client-version", c.clientVersion)
	req.Header.Set("x-application", c.application)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	c.mu.RLock()
	if c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}
	if c.orderID != "" {
		req.Header.Set("appie-current-order-id", c.orderID)
		if c.orderHash != "" {
			req.Header.Set("appie-current-order-hash", c.orderHash)
		}
	}
	c.mu.RUnlock()
}

// refreshTimeout bounds a token refresh, which outlives the request that started
// it. It separately bounds the wait for a refresh by another process.
const refreshTimeout = 30 * time.Second

// ensureFreshToken refreshes the access token if it has expired and a refresh token is available.
// Auth endpoints are excluded to avoid infinite loops.
func (c *Client) ensureFreshToken(ctx context.Context, path string) {
	// Don't auto-refresh for auth endpoints
	if strings.HasPrefix(path, "/mobile-auth/") {
		return
	}

	c.refreshMu.Lock()
	if c.refreshDone == nil {
		if !c.needsRefresh() {
			c.refreshMu.Unlock()
			return
		}
		c.refreshDone = make(chan struct{})
		// Concurrent requests share this refresh, so it must not end with the
		// context of the request that happened to start it.
		go c.runRefresh(context.WithoutCancel(ctx), c.refreshDone)
	}
	done := c.refreshDone
	c.refreshMu.Unlock()

	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (c *Client) needsRefresh() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.refreshToken != "" && !c.expiresAt.IsZero() && time.Now().After(c.expiresAt)
}

// runRefresh refreshes the token and closes done. The refresh is best-effort: if
// it fails, requests proceed with the expired token and the API returns an
// appropriate error.
func (c *Client) runRefresh(ctx context.Context, done chan struct{}) {
	defer func() {
		c.refreshMu.Lock()
		c.refreshDone = nil
		c.refreshMu.Unlock()
		close(done)
	}()

	if c.configPath != "" {
		// Other processes may share the config file and its refresh token. If the
		// lock file cannot be created, refresh without it.
		lock := flock.New(lockPath(c.configPath))
		lockCtx, cancel := context.WithTimeout(ctx, refreshTimeout)
		defer cancel()
		if locked, _ := lock.TryLockContext(lockCtx, 50*time.Millisecond); locked {
			defer lock.Unlock() //nolint:errcheck
		}
		c.adoptSavedTokens()
		if !c.needsRefresh() {
			return
		}
	}

	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	if err := c.refreshAccessToken(ctx); err == nil {
		_ = c.saveConfig()
	}
}

// lockPath returns the lock file for a config file. Symlinks are resolved, so
// processes that reach the file through different paths share one lock.
func lockPath(configPath string) string {
	if target, err := filepath.EvalSymlinks(configPath); err == nil {
		configPath = target
	}
	return configPath + ".lock"
}

// adoptSavedTokens takes over the tokens from the config file if another process
// has saved newer ones for the same member.
func (c *Client) adoptSavedTokens() {
	cfg, err := c.readConfig()
	if err != nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	loggedIn := c.refreshToken != "" // false after Logout
	if loggedIn && cfg.MemberID == c.memberID && cfg.AccessToken != "" && cfg.ExpiresAt.After(c.expiresAt) {
		c.accessToken = cfg.AccessToken
		c.refreshToken = cfg.RefreshToken
		c.expiresAt = cfg.ExpiresAt
	}
}

// DoRequest performs an HTTP request and decodes the response.
func (c *Client) DoRequest(ctx context.Context, method, path string, body, result any) error {
	c.ensureFreshToken(ctx, path)

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	c.setHeaders(req)

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	c.logger.Printf("%s %s %d %s", method, req.URL.Redacted(), resp.StatusCode, time.Since(start).Truncate(time.Millisecond))

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && (apiErr.Code != "" || apiErr.Message != "") {
			return &statusError{&apiErr, resp.StatusCode}
		}
		return &statusError{fmt.Errorf("API error: %d %s", resp.StatusCode, string(respBody)), resp.StatusCode}
	}

	if result != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}

	return nil
}

// DoGraphQL performs a GraphQL request.
func (c *Client) DoGraphQL(ctx context.Context, query string, variables map[string]any, result any) error {
	req := graphQLRequest{
		Query:     query,
		Variables: variables,
	}

	var resp graphQLResponse[json.RawMessage]
	if err := c.DoRequest(ctx, http.MethodPost, "/graphql", req, &resp); err != nil {
		return err
	}

	if len(resp.Errors) > 0 {
		return fmt.Errorf("graphql error: %s", resp.Errors[0].Message)
	}

	if result != nil {
		if err := json.Unmarshal(resp.Data, result); err != nil {
			return fmt.Errorf("failed to decode graphql response: %w", err)
		}
	}

	return nil
}
