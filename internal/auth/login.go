package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	issuer   = "https://auth.openai.com"
	resource = "https://api.openai.com/v1"
	dynamic  = "dynamic_agent_client"
	scopes   = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
)

var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s Store) Token(ctx context.Context, provider string) (string, error) {
	if provider == Router {
		return s.RouterKey()
	}
	if provider != Chat {
		return "", ErrLogin
	}
	var key string
	err := s.locked(func() error {
		t, e := s.load()
		if e != nil {
			return e
		}
		if t.Refresh == "" {
			return ErrLogin
		}
		if time.Until(t.Expires) < 2*time.Minute {
			if e = s.exchange(ctx, &t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}}, ""); e != nil {
				return e
			}
		}
		key = t.Access
		return nil
	})
	return key, err
}

func (s Store) exchange(ctx context.Context, t *session, form url.Values, nonce string) error {
	form.Set("resource", resource)
	form.Set("client_id", t.Client)
	req, err := http.NewRequestWithContext(ctx, "POST", issuer+"/api/accounts/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("sign-in failed (%d). Reconnect with /provider", resp.StatusCode)
	}
	var data struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		ID      string `json:"id_token"`
		TTL     int    `json:"expires_in"`
		Scope   string
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return err
	}
	if data.Access == "" || data.Refresh == "" || data.TTL <= 0 {
		return ErrLogin
	}
	if nonce != "" || data.Scope != "" {
		for _, p := range []string{"resource.invoke", "chatgpt.tokens.use.direct"} {
			if !slices.Contains(strings.Fields(data.Scope), p) {
				return errors.New("ChatGPT plan usage is not enabled. Check access in ChatGPT settings")
			}
		}
	}
	if nonce != "" {
		ctx = oidc.ClientContext(ctx, client)
		keys := oidc.NewRemoteKeySet(ctx, issuer+"/.well-known/jwks.json")
		id, err := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: t.Client}).Verify(ctx, data.ID)
		if err != nil || id.Nonce != nonce || id.Subject == "" || t.Subject != "" && id.Subject != t.Subject {
			return errors.New("could not verify ChatGPT identity")
		}
		t.Subject = id.Subject
	}
	t.Access, t.Refresh, t.Expires = data.Access, data.Refresh, time.Now().Add(time.Second*time.Duration(data.TTL))
	return s.save(*t)
}

func callback(q url.Values, state, registered string) (string, error) {
	if q.Get("state") != state || q.Get("error") != "" || q.Get("code") == "" {
		return "", errors.New("ChatGPT authorization declined or invalid")
	}
	id := q.Get("client_id")
	if id == "" {
		id = registered
	}
	if id == "" || id == dynamic || registered != "" && id != registered {
		return "", errors.New("invalid client registration")
	}
	return id, nil
}

func (s Store) Login(ctx context.Context) error {
	return s.login(ctx, func(uri string) error {
		browser := "xdg-open"
		if runtime.GOOS == "darwin" {
			browser = "/usr/bin/open"
		}
		return exec.CommandContext(ctx, browser, uri).Run()
	})
}

func (s Store) login(ctx context.Context, launch func(string) error) error {
	return s.locked(func() error {
		t, err := s.load()
		if err != nil && !errors.Is(err, ErrLogin) {
			return err
		}
		path := filepath.Join(s.Dir, "host")
		host, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			var b [16]byte
			rand.Read(b[:])
			b[6] = b[6]&15 | 64
			b[8] = b[8]&63 | 128
			host = fmt.Appendf(nil, "urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
			err = Atomic(s.Dir, "host", host)
		}
		if err != nil {
			return err
		}
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return err
		}
		redirect := "http://" + ln.Addr().String() + "/auth/callback"
		state, nonce, verifier := rand.Text(), rand.Text(), rand.Text()+rand.Text()
		digest := sha256.Sum256([]byte(verifier))
		params := url.Values{"client_id": {t.Client}, "ext_agent_host_id": {string(host)}, "scope": {scopes}, "redirect_uri": {redirect}, "resource": {resource}, "response_type": {"code"}, "state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}}
		if t.Client == "" {
			params.Set("client_id", dynamic)
			params.Set("agent_name_hint", "Mouse")
		}
		result := make(chan url.Values, 1)
		server := http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/auth/callback" || r.URL.Query().Get("state") != state {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			fmt.Fprintln(w, "Return to Mouse to check your sign-in.")
			select {
			case result <- r.URL.Query():
			default:
			}
		})}
		serveErr := make(chan error, 1)
		go func() { serveErr <- server.Serve(ln) }()
		defer server.Close()
		if err = launch(issuer + "/api/accounts/authorize?" + params.Encode()); err != nil {
			return errors.New("could not open the browser")
		}
		select {
		case err := <-serveErr:
			return err
		case <-ctx.Done():
			return ctx.Err()
		case q := <-result:
			first := t.Client == ""
			t.Client, err = callback(q, state, t.Client)
			if err != nil {
				return err
			}
			if first {
				if err = s.save(t); err != nil {
					return err
				}
			}
			return s.exchange(ctx, &t, url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "code_verifier": {verifier}, "redirect_uri": {redirect}}, nonce)
		}
	})
}
