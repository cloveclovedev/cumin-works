package github

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// DefaultBaseURL is the address of the GitHub REST API.
const DefaultBaseURL = "https://api.github.com"

const (
	// GitHub recommends an issue time 60 seconds in the past, against clock drift.
	jwtBackdate = 60 * time.Second
	// GitHub accepts an expiry time of 10 minutes or less in the future.
	jwtLifetime = 9 * time.Minute
	// An error body from GitHub is small. Do not read more than this.
	maxErrorBody = 64 << 10
	// defaultTimeout is how long one call may take, from the connection to
	// the end of the body. A stalled connection must not stop the poll of
	// every repository. An answer of GitHub takes a few seconds at most.
	defaultTimeout = 30 * time.Second
)

// AppCredentials identify one GitHub App.
type AppCredentials struct {
	ClientID   string
	PrivateKey *rsa.PrivateKey
}

// InstallationToken is an installation access token. GitHub fixes the expiry
// time at one hour after the token is created.
type InstallationToken struct {
	Token     string
	ExpiresAt time.Time
}

// String keeps the token out of formatted output.
func (t InstallationToken) String() string {
	return "InstallationToken{[redacted], expires " + t.ExpiresAt.Format(time.RFC3339) + "}"
}

// Format keeps the token out of every fmt verb. Without it, verbs such as %#v
// and %d print the fields and do not call String.
func (t InstallationToken) Format(f fmt.State, verb rune) {
	_, _ = io.WriteString(f, t.String())
}

// LogValue keeps the token out of structured logs.
func (t InstallationToken) LogValue() slog.Value {
	return slog.GroupValue(slog.String("token", "[redacted]"), slog.Time("expires_at", t.ExpiresAt))
}

// AppClient calls the GitHub REST API as a GitHub App.
type AppClient struct {
	baseURL string
	http    *http.Client
	now     func() time.Time
	// wait is the wait between two tries of a read. Tests replace it.
	wait func(ctx context.Context, d time.Duration) error
	// logger gets one line for each retry. Nil means the default logger.
	logger *slog.Logger
	// limits holds the full rate limits and the secondary rate limits. Until
	// the reset time of one, no call of its installation is sent.
	limits rateLimits
}

// NewAppClient returns a client for the API at baseURL. Tests pass the address
// of a fake GitHub. A nil httpClient means a client with defaultTimeout.
func NewAppClient(baseURL string, httpClient *http.Client) *AppClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	return &AppClient{baseURL: strings.TrimRight(baseURL, "/"), http: httpClient, now: time.Now, wait: sleep}
}

// ParsePrivateKey reads the PEM of a GitHub App private key. GitHub issues
// PKCS #1 keys. PKCS #8 is accepted too.
func ParsePrivateKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("github: the private key is not PEM")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("github: the private key is not PKCS #1 or PKCS #8")
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("github: the private key is not an RSA key")
	}
	return key, nil
}

// CreateInstallationToken creates an installation access token for one GitHub
// App. The token is limited to the one repository and to the permissions of
// the App in the permission table. app is config.AppCuminCore or an agent role.
func (c *AppClient) CreateInstallationToken(ctx context.Context, cred AppCredentials, app, owner, repo string) (InstallationToken, error) {
	permissions, ok := AppPermissions(app)
	if !ok {
		return InstallationToken{}, fmt.Errorf("github: unknown app %q", app)
	}
	return c.createToken(ctx, cred, app, owner, repo, permissions)
}

// CreateReadToken creates an installation access token that only reads the
// contents of the one repository: the token of a git clone and a git fetch
// of cumin (docs/ja/designs-old/agent-run.md, the topic on the work directory).
// A token can hold fewer permissions than its App (docs.github.com, REST,
// "Create an installation access token for an app": "permissions"). app is
// an agent role; each role App holds the read of Contents.
func (c *AppClient) CreateReadToken(ctx context.Context, cred AppCredentials, app, owner, repo string) (InstallationToken, error) {
	if _, ok := AppPermissions(app); !ok {
		return InstallationToken{}, fmt.Errorf("github: unknown app %q", app)
	}
	return c.createToken(ctx, cred, app, owner, repo, map[string]string{"contents": "read"})
}

// createToken creates an installation access token of one App, limited to
// the one repository and to the permissions.
func (c *AppClient) createToken(ctx context.Context, cred AppCredentials, app, owner, repo string, permissions map[string]string) (InstallationToken, error) {
	if cred.ClientID == "" || cred.PrivateKey == nil {
		return InstallationToken{}, fmt.Errorf("github: app %q has no client ID or no private key", app)
	}
	jwt, err := signJWT(cred, c.now())
	if err != nil {
		return InstallationToken{}, err
	}

	var installation struct {
		ID int64 `json:"id"`
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/installation"
	if err := c.do(ctx, jwt, http.MethodGet, path, path, nil, http.StatusOK, &installation); err != nil {
		return InstallationToken{}, fmt.Errorf("github: find the installation of app %q on %s/%s: %w", app, owner, repo, err)
	}

	request := struct {
		Repositories []string          `json:"repositories"`
		Permissions  map[string]string `json:"permissions"`
	}{[]string{repo}, permissions}
	var created struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	path = fmt.Sprintf("/app/installations/%d/access_tokens", installation.ID)
	if err := c.do(ctx, jwt, http.MethodPost, path, path, request, http.StatusCreated, &created); err != nil {
		return InstallationToken{}, fmt.Errorf("github: create a token for app %q on %s/%s: %w", app, owner, repo, err)
	}
	if created.Token == "" {
		return InstallationToken{}, fmt.Errorf("github: create a token for app %q on %s/%s: the response has no token", app, owner, repo)
	}
	c.rememberInstallation(created.Token, installation.ID, created.ExpiresAt)
	return InstallationToken{Token: created.Token, ExpiresAt: created.ExpiresAt}, nil
}

// signJWT signs the JSON Web Token that authenticates a GitHub App.
func signJWT(cred AppCredentials, now time.Time) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		IssuedAt:  jwt.NewNumericDate(now.Add(-jwtBackdate)),
		ExpiresAt: jwt.NewNumericDate(now.Add(jwtLifetime)),
		Issuer:    cred.ClientID,
	})
	signed, err := token.SignedString(cred.PrivateKey)
	if err != nil {
		return "", errors.New("github: sign the JWT: " + err.Error())
	}
	return signed, nil
}

// StatusError is the answer of GitHub with a status code other than the one
// that a request wanted. It holds the "message" field of the error body
// only, so it never holds a token. A caller tells the answers apart with
// errors.As, for example the merge of a pull request (405 or 409).
type StatusError struct {
	Method, Label string
	Status        int
	Message       string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s: status %d: %s", e.Method, e.Label, e.Status, e.Message)
}

// do sends one request. An empty jwt sends no Authorization header. An error
// never holds the JWT, the address of the request, or a response body that
// could hold a token: it holds only the label, the status code, and the
// "message" field of the error body from GitHub. The label names the request
// in errors. It is the path, or a text without the secret part of the path.
// A read that fails with a network error or a 5xx answer is sent again, as
// retry says. Such a failure of the last try, or of a write, is a
// TemporaryError. A full rate limit and a secondary rate limit are a
// RateLimitError: until its reset time, a call of the same installation
// returns that error and sends nothing.
func (c *AppClient) do(ctx context.Context, jwt, method, path, label string, body any, wantStatus int, out any) error {
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return err
		}
	}
	return c.retry(ctx, method, label, isRead(method, path, body), func() error {
		return c.send(ctx, jwt, method, path, label, encoded, wantStatus, out)
	})
}

// send sends one try of a request. A nil body sends no body.
func (c *AppClient) send(ctx context.Context, jwt, method, path, label string, body []byte, wantStatus int, out any) error {
	if err := c.fullRateLimit(jwt, method, label); err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		// The error of net/http can hold the address. Do not pass it on.
		return fmt.Errorf("%s %s: cannot build the request", method, label)
	}
	if jwt != "" {
		req.Header.Set("Authorization", "Bearer "+jwt)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "cumin-works")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		// The error of net/http holds the whole address. Keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return networkError(ctx, fmt.Errorf("%s %s: %w", method, label, err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != wantStatus {
		var apiError struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&apiError)
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			if err := c.rateLimited(jwt, method, label, resp.Header, apiError.Message); err != nil {
				return err
			}
		}
		statusErr := &StatusError{Method: method, Label: label, Status: resp.StatusCode, Message: apiError.Message}
		if resp.StatusCode >= 500 {
			return &TemporaryError{Err: statusErr}
		}
		return statusErr
	}
	answer := &bodyReader{r: resp.Body}
	var decoded io.Reader = answer
	if path == "/graphql" {
		// GraphQL answers a rate limit with the status 200 and an error.
		// The last call that the primary limit allows has the header with
		// 0 and no error, so the body decides.
		data, err := io.ReadAll(answer)
		if err != nil {
			return networkError(ctx, fmt.Errorf("%s %s: %w", method, label, err))
		}
		if resp.Header.Get("x-ratelimit-remaining") == "0" || bytes.Contains(data, []byte(secondarySignal)) {
			if message, ok := graphQLErrorMessages(data); ok {
				if err := c.rateLimited(jwt, method, label, resp.Header, message); err != nil {
					return err
				}
			}
		}
		decoded = bytes.NewReader(data)
	}
	if err := json.NewDecoder(decoded).Decode(out); err != nil {
		if answer.err != nil {
			// The connection broke in the middle of the body.
			return networkError(ctx, fmt.Errorf("%s %s: %w", method, label, answer.err))
		}
		return err
	}
	return nil
}
