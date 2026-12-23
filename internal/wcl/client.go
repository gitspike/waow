// Package wcl is the Warcraft Logs v2 GraphQL client, with an on-disk response cache.
//
// Reports never change once a pull has ended, so report queries are cached with no expiry.
// Rankings and character lookups change and get a TTL. The API budget is per hour, so the
// cache is what keeps repeated analyses cheap.
//
// The cache layout and key are the same as in the Python tool, so both read the same files:
// <cache>/q/<host>/<sha256(query + python_json(variables))[:32]>.json
package wcl

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const TokenURL = "https://www.warcraftlogs.com/oauth/token"

type Error struct{ Msg string }

// ErrRateLimit means the points of this hour are used up.
var ErrRateLimit = &Error{"Rate limit reached (points per hour used up). Wait and re-run; cached data is kept."}

func (e *Error) Error() string { return e.Msg }

func Errorf(format string, a ...any) error { return &Error{fmt.Sprintf(format, a...)} }

// TTL values. Forever means no expiry; Skip means no cache read and no cache write.
const (
	Forever time.Duration = -1
	Skip    time.Duration = 0
	Hour                  = time.Hour
	Day                   = 24 * time.Hour
)

type Client struct {
	APIURL       string
	Host         string
	CacheDir     string
	id, secret   string
	http         *http.Client
	NetworkCalls int
}

func New(apiURL, cacheDir string, env map[string]string, envFile string) (*Client, error) {
	id, secret := env["WCL_CLIENT_ID"], env["WCL_CLIENT_SECRET"]
	if id == "" || secret == "" {
		return nil, Errorf("Missing WCL_CLIENT_ID / WCL_CLIENT_SECRET in %s. Make a tool home with: waow init <dir>", envFile)
	}
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	return &Client{APIURL: apiURL, Host: u.Host, CacheDir: cacheDir, id: id, secret: secret,
		http: &http.Client{Timeout: 120 * time.Second}}, nil
}

// ---------------------------------------------------------------- auth

type token struct {
	AccessToken string  `json:"access_token"`
	ExpiresIn   float64 `json:"expires_in"`
	TokenType   string  `json:"token_type"`
	ExpiresAt   float64 `json:"expires_at"`
}

func (c *Client) token() (string, error) {
	path := filepath.Join(c.CacheDir, "token.json")
	if b, err := os.ReadFile(path); err == nil {
		var t token
		if json.Unmarshal(b, &t) == nil && t.ExpiresAt > float64(time.Now().Unix())+300 {
			return t.AccessToken, nil
		}
	}
	req, _ := http.NewRequest("POST", TokenURL, bytes.NewBufferString("grant_type=client_credentials"))
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.id+":"+c.secret)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", Errorf("token request failed: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", Errorf("token request: HTTP %d (check WCL_CLIENT_ID and WCL_CLIENT_SECRET)", resp.StatusCode)
	}
	var t token
	if err := json.Unmarshal(body, &t); err != nil {
		return "", err
	}
	if t.ExpiresIn == 0 {
		t.ExpiresIn = 3600
	}
	t.ExpiresAt = float64(time.Now().Unix()) + t.ExpiresIn
	b, _ := json.Marshal(t)
	_ = os.WriteFile(path, b, 0o600)
	return t.AccessToken, nil
}

// ---------------------------------------------------------------- queries

// CachePath gives the cache file for a query on this client's host.
func (c *Client) CachePath(q string, vars map[string]any) string {
	if vars == nil {
		vars = map[string]any{}
	}
	sum := sha256.Sum256([]byte(q + PyJSON(vars)))
	return filepath.Join(c.CacheDir, "q", c.Host, hex.EncodeToString(sum[:])[:32]+".json")
}

// Cached tells if an answer with no expiry is on disk, so the query costs no points.
func (c *Client) Cached(q string, vars map[string]any) bool {
	_, err := os.Stat(c.CachePath(q, vars))
	return err == nil
}

type Opts struct {
	TTL     time.Duration // Forever (default), Skip, or a duration
	Refresh bool          // skip the cache read, still write the answer
	NoStore bool          // use a cached answer, but do not write a new one (the caller keeps the data)
}

// Query runs a GraphQL query and returns the raw JSON of the "data" field.
func (c *Client) Query(q string, vars map[string]any, o *Opts) (json.RawMessage, error) {
	ttl, refresh := Forever, false
	if o != nil {
		ttl, refresh = o.TTL, o.Refresh
	}
	if vars == nil {
		vars = map[string]any{}
	}
	path := c.CachePath(q, vars)
	if ttl != Skip && !refresh {
		if st, err := os.Stat(path); err == nil && (ttl == Forever || time.Since(st.ModTime()) < ttl) {
			if b, err := os.ReadFile(path); err == nil {
				return b, nil
			}
		}
	}
	tok, err := c.token()
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{"query": q, "variables": vars})
	var raw []byte
	for attempt := 0; attempt < 3; attempt++ {
		req, _ := http.NewRequest("POST", c.APIURL, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < 2 {
				time.Sleep(time.Duration(2*(attempt+1)) * time.Second)
				continue
			}
			return nil, Errorf("request failed: %v", err)
		}
		raw, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == 429 {
			return nil, ErrRateLimit
		}
		if resp.StatusCode >= 500 && attempt < 2 {
			time.Sleep(time.Duration(2*(attempt+1)) * time.Second)
			continue
		}
		if resp.StatusCode != 200 {
			msg := raw
			if len(msg) > 300 {
				msg = msg[:300]
			}
			return nil, Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		break
	}
	c.NetworkCalls++
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if len(env.Errors) > 0 && string(env.Errors) != "null" {
		e := string(env.Errors)
		if len(e) > 500 {
			e = e[:500]
		}
		return nil, Errorf("%s", e)
	}
	if ttl != Skip && (o == nil || !o.NoStore) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			_ = os.WriteFile(path, env.Data, 0o644)
		}
	}
	return env.Data, nil
}

// Into runs Query and decodes the result into out.
func (c *Client) Into(q string, vars map[string]any, o *Opts, out any) error {
	raw, err := c.Query(q, vars, o)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}

func IsAPIError(err error) bool {
	var e *Error
	return errors.As(err, &e)
}
