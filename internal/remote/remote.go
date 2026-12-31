// Package remote speaks the sync server's protocol, described in .agents/docs/protocol.md of the selenote-server repository.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
)

const maxResponse = 64 << 20

// readStep is how much of an answer is read at once. Windows has to lock the memory for a read, and on a very busy computer a large one fails with WSAENOBUFS.
const readStep = 64 << 10

type steps struct{ io.ReadCloser }

func (s steps) Read(p []byte) (int, error) { return s.ReadCloser.Read(p[:min(len(p), readStep)]) }

// ErrInsecure refuses a server reached without TLS.
var ErrInsecure = errors.New("remote: the server address must start with https://")

// Error is an answer of the server that is not a success.
type Error struct {
	Status  int
	Code    string
	Message string
	History string // with the code restored
}

func (e *Error) Error() string { return fmt.Sprintf("remote: %s (%d %s)", e.Message, e.Status, e.Code) }

// IsUnauthorized reports whether err says that the credentials are wrong or the session is over.
func IsUnauthorized(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusUnauthorized
}

// Restored returns the history that err names, when it says that the server was put back to a backup which this client does not know of.
func Restored(err error) (history string, ok bool) {
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusConflict && e.Code == "restored" {
		return e.History, true
	}
	return "", false
}

// AccountDeleted reports whether err says that the account is no longer on the server.
func AccountDeleted(err error) bool { return hasCode(err, http.StatusUnauthorized, "account_deleted") }

// SignedOut reports whether err says that another device ended this one's session.
func SignedOut(err error) bool { return hasCode(err, http.StatusUnauthorized, "signed_out") }

// OtherAccount reports whether err says that the account is not the one this device knows, but a later one with the same email.
func OtherAccount(err error) bool { return hasCode(err, http.StatusConflict, "other_account") }

// WrongPassword reports whether err refuses the current password of someone who is signed in.
func WrongPassword(err error) bool { return hasCode(err, http.StatusForbidden, "wrong_password") }

// NoSession reports whether err says that the session to end is over already.
func NoSession(err error) bool { return hasCode(err, http.StatusNotFound, "no_session") }

// Unsupported reports whether err is from a server that does not know the request, as one that is older than this client. What a server says about anything else has a code.
func Unsupported(err error) bool {
	return hasCode(err, http.StatusNotFound, "") || hasCode(err, http.StatusMethodNotAllowed, "")
}

func hasCode(err error, status int, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status && e.Code == code
}

type Session struct {
	Token              string `json:"token"`
	WrappedKey         []byte `json:"wrapped_key"`
	RecoveryWrappedKey []byte `json:"recovery_wrapped_key"`
}

type Registration struct {
	Email              string    `json:"email"`
	KDF                crypt.KDF `json:"kdf"`
	AuthKey            []byte    `json:"auth_key"`
	WrappedKey         []byte    `json:"wrapped_key"`
	RecoveryAuth       []byte    `json:"recovery_auth"`
	RecoveryWrappedKey []byte    `json:"recovery_wrapped_key"`
}

// NewPassword replaces the password. AuthKey is the current login key for a change; Email and RecoveryAuth are for a recovery.
type NewPassword struct {
	AuthKey       []byte    `json:"auth_key,omitempty"`
	Email         string    `json:"email,omitempty"`
	RecoveryAuth  []byte    `json:"recovery_auth,omitempty"`
	KDF           crypt.KDF `json:"kdf"`
	NewAuthKey    []byte    `json:"new_auth_key"`
	NewWrappedKey []byte    `json:"new_wrapped_key"`
}

// NewRecovery replaces the recovery key. AuthKey is the current login key.
type NewRecovery struct {
	AuthKey    []byte `json:"auth_key"`
	Auth       []byte `json:"new_recovery_auth"`
	WrappedKey []byte `json:"new_recovery_wrapped_key"`
}

// Device is a session as the list of them has it. Name is sealed, and empty for a device that gave none. Created is 0 when the server does not know it.
type Device struct {
	ID       string `json:"id"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used"`
	Name     []byte `json:"name"`
	Current  bool   `json:"current"`
}

type Item struct {
	ID   string `json:"id"`
	Rev  int64  `json:"rev"`
	Seq  int64  `json:"seq"`
	Blob []byte `json:"blob"`
	// After is there for an item that was changed since the server was restored: the last revision that is the same on every device.
	After *int64 `json:"after"`
}

type Change struct {
	ID      string `json:"id"`
	BaseRev int64  `json:"base_rev"`
	Blob    []byte `json:"blob"`
	// Rev is the revision that Blob is sealed as when that is not the next one: it puts back what a restored server lost. After then becomes Item.After: nil when every device with a later revision made it from this one, and 0 when that is not known.
	Rev   int64  `json:"rev,omitempty"`
	After *int64 `json:"after,omitempty"`
}

type Result struct {
	Item
	Conflict bool `json:"conflict"`
}

// Page is a part of the items a client lacks. Seq is the number of the account's last change, nil from a server that does not say.
type Page struct {
	Items []Item
	More  bool
	Seq   *int64
}

type Client struct {
	// History names the last restore of the server that this device knows of, empty for none.
	History string

	base  string
	token string
	http  *http.Client
	files *http.Client // with the time a large file needs
}

// NormalizeURL is the address of a server as typed, made whole. Plain HTTP is for this machine only: the notes are encrypted anyway, but the login key and the session are not.
func NormalizeURL(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s != "" && !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("remote: the server address is not valid")
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", ErrInsecure
		}
	} else if u.Scheme != "https" {
		return "", ErrInsecure
	}
	return u.String(), nil
}

// New returns a client of the server at base, which NormalizeURL returned. token is empty before a login.
func New(base, token string) *Client {
	client := func(timeout time.Duration) *http.Client {
		// The API never redirects, and following one would send the credentials elsewhere.
		return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return &Client{base: base, token: token, http: client(2 * time.Minute), files: client(15 * time.Minute)}
}

// Has reports whether token is the one of the client.
func (c *Client) Has(token string) bool { return c.token == token }

func (c *Client) Prelogin(ctx context.Context, email string) (crypt.KDF, error) {
	var out struct{ KDF crypt.KDF }
	err := c.do(ctx, "POST", "/v1/prelogin", map[string]string{"email": email}, &out)
	return out.KDF, err
}

func (c *Client) Register(ctx context.Context, r Registration) (Session, error) {
	var out Session
	err := c.do(ctx, "POST", "/v1/accounts", r, &out)
	return out, err
}

func (c *Client) Login(ctx context.Context, email string, authKey []byte) (Session, error) {
	var out Session
	err := c.do(ctx, "POST", "/v1/sessions", map[string]any{"email": email, "auth_key": authKey}, &out)
	return out, err
}

func (c *Client) Logout(ctx context.Context) error {
	return c.do(ctx, "DELETE", "/v1/sessions/current", nil, nil)
}

func (c *Client) ChangePassword(ctx context.Context, p NewPassword) (Session, error) {
	var out Session
	err := c.do(ctx, "PUT", "/v1/password", p, &out)
	return out, err
}

func (c *Client) Recover(ctx context.Context, p NewPassword) (Session, error) {
	var out Session
	err := c.do(ctx, "POST", "/v1/recovery", p, &out)
	return out, err
}

func (c *Client) ReplaceRecovery(ctx context.Context, r NewRecovery) error {
	return c.do(ctx, "PUT", "/v1/recovery-key", r, nil)
}

func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var out struct{ Sessions []Device }
	err := c.do(ctx, "GET", "/v1/sessions", nil, &out)
	return out.Sessions, err
}

// NameDevice gives the session of this client a sealed name.
func (c *Client) NameDevice(ctx context.Context, name []byte) error {
	return c.do(ctx, "PUT", "/v1/sessions/current/name", map[string]any{"name": name}, nil)
}

// EndSession signs out another device.
func (c *Client) EndSession(ctx context.Context, authKey []byte, id string) error {
	return c.do(ctx, "POST", "/v1/sessions/end", map[string]any{"auth_key": authKey, "id": id}, nil)
}

func (c *Client) DeleteAccount(ctx context.Context, authKey []byte) error {
	return c.do(ctx, "POST", "/v1/accounts/delete", map[string]any{"auth_key": authKey}, nil)
}

func (c *Client) Pull(ctx context.Context, since int64) (Page, error) {
	var out Page
	err := c.do(ctx, "GET", "/v1/items?since="+strconv.FormatInt(since, 10), nil, &out)
	return out, err
}

func (c *Client) Push(ctx context.Context, changes []Change) ([]Result, error) {
	var out struct{ Results []Result }
	err := c.do(ctx, "POST", "/v1/items", map[string]any{"items": changes}, &out)
	if err == nil && len(out.Results) != len(changes) {
		err = errors.New("remote: the server answered for other changes than were sent")
	}
	return out.Results, err
}

// Files returns the IDs of the attachments the server has, with when it got each.
func (c *Client) Files(ctx context.Context) (map[string]time.Time, error) {
	var out struct {
		Files []struct {
			ID      string
			Created int64
		}
	}
	if err := c.do(ctx, "GET", "/v1/files", nil, &out); err != nil {
		return nil, err
	}
	files := make(map[string]time.Time, len(out.Files))
	for _, f := range out.Files {
		files[f.ID] = time.Unix(f.Created, 0)
	}
	return files, nil
}

func (c *Client) PutFile(ctx context.Context, id string, blob []byte) error {
	res, err := c.send(ctx, c.files, "PUT", "/v1/files/"+id, "application/octet-stream", bytes.NewReader(blob))
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (c *Client) File(ctx context.Context, id string) ([]byte, error) {
	res, err := c.send(ctx, c.files, "GET", "/v1/files/"+id, "", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, maxResponse))
}

func (c *Client) DeleteFile(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/v1/files/"+id, nil, nil)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	mime := ""
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, mime = bytes.NewReader(b), "application/json"
	}
	res, err := c.send(ctx, c.http, method, path, mime, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponse)).Decode(out); err != nil {
		return fmt.Errorf("remote: read answer: %w", err)
	}
	return nil
}

// send makes a request and returns its answer when that is a success, with a body to close.
func (c *Client) send(ctx context.Context, client *http.Client, method, path, mime string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.History != "" {
		req.Header.Set("Selenote-History", c.History)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	res.Body = steps{res.Body}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		defer res.Body.Close()
		e := &Error{Status: res.StatusCode}
		if json.NewDecoder(io.LimitReader(res.Body, maxResponse)).Decode(e) != nil || e.Message == "" {
			e.Message = "The server gave an unexpected answer."
		}
		e.Status = res.StatusCode
		return nil, e
	}
	return res, nil
}
