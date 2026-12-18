package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSignInAndRefresh(t *testing.T) {
	keyring.MockInit()
	store := Store{Dir: t.TempDir()}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var authz url.Values
	browser := func(raw string) error {
		uri, err := url.Parse(raw)
		if err != nil {
			return err
		}
		authz = uri.Query()
		if authz.Get("client_id") != dynamic || authz.Get("nonce") == "" || authz.Get("state") == "" || !strings.HasPrefix(authz.Get("ext_agent_host_id"), "urn:uuid:") {
			t.Fatal("invalid authorization parameters")
		}
		callback := authz.Get("redirect_uri") + "?code=test&client_id=issued&state=" + authz.Get("state")
		resp, err := http.Get(callback)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		var data string
		switch r.URL.Path {
		case "/.well-known/jwks.json":
			data = fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"test","alg":"RS256","use":"sig","e":"AQAB","n":"%s"}]}`, encode(key.N.Bytes()))
		case "/api/accounts/oauth/token":
			if r.FormValue("client_id") != "issued" || r.FormValue("resource") != resource {
				return nil, fmt.Errorf("bad registration")
			}
			if r.FormValue("grant_type") == "refresh_token" {
				if r.FormValue("refresh_token") != "first" {
					return nil, fmt.Errorf("wrong refresh token")
				}
				data = `{"access_token":"renewed","refresh_token":"second","expires_in":3600}`
			} else {
				digest := sha256.Sum256([]byte(r.FormValue("code_verifier")))
				if encode(digest[:]) != authz.Get("code_challenge") || r.FormValue("redirect_uri") != authz.Get("redirect_uri") {
					return nil, fmt.Errorf("wrong PKCE or callback")
				}
				claims := fmt.Sprintf(`{"iss":"%s","sub":"person","aud":"issued","exp":%d,"nonce":"%s"}`, issuer, time.Now().Unix()+300, authz.Get("nonce"))
				token := encode([]byte(`{"alg":"RS256","kid":"test"}`)) + "." + encode([]byte(claims))
				hash := sha256.Sum256([]byte(token))
				sig, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
				if e != nil {
					return nil, e
				}
				data = fmt.Sprintf(`{"access_token":"short","refresh_token":"first","id_token":"%s","expires_in":1,"scope":"%s"}`, token+"."+encode(sig), scopes)
			}
		default:
			return nil, fmt.Errorf("unexpected request")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	if err = store.login(ctx, browser); err != nil {
		if errors.Is(err, syscall.EPERM) && strings.Contains(err.Error(), "listen tcp4") {
			t.Skip("loopback listener unavailable")
		}
		t.Fatal(err)
	}
	if access, e := store.Token(ctx, Chat); e != nil || access != "renewed" {
		t.Fatal(e)
	}
	if saved, e := store.load(); e != nil || saved.Refresh != "second" || saved.Subject != "person" {
		t.Fatal("failed to persist rotated credentials", e)
	}
}
