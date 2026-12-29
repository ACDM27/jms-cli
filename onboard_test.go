package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"golang.org/x/crypto/ssh"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnrollmentTrust(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	old, oldDir := verificationKey, dir
	defer func() { verificationKey, dir = old, oldDir }()
	verificationKey = base64.StdEncoding.EncodeToString(pub)
	dir = t.TempDir()
	exe, _ := os.Executable()
	p := Policy{Version: "jms-3.1", User: "demo", Subject: digest([]byte("test")), Lark: exe, LarkHash: digest(nil), Expires: time.Now().Add(time.Hour), Gateway: "example.org:2222", HostKey: string(ssh.MarshalAuthorizedKey(signer.PublicKey()))}
	pack := func() []byte {
		data, _ := json.Marshal(p)
		raw, _ := json.Marshal(bundle{data, ed25519.Sign(priv, data)})
		return raw
	}
	good := pack()
	if _, e := decodeEnrollment(good); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "enrolled.json")
	if e := os.WriteFile(path, good, 0600); e != nil {
		t.Fatal(e)
	}
	addr, key, e := sshEndpoint(context.Background())
	if e != nil || addr != p.Gateway || ssh.FingerprintSHA256(key) != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatal("pin mismatch")
	}
	var changed bundle
	json.Unmarshal(good, &changed)
	changed.Signature[0] ^= 1
	bad, _ := json.Marshal(changed)
	if e = os.WriteFile(path, bad, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = sshEndpoint(context.Background()); e == nil {
		t.Fatal("fallback after invalid signature")
	}
	p.API = "http://example.org"
	if _, e = decodeEnrollment(pack()); e == nil {
		t.Fatal("plaintext")
	}
	p.API = ""
	p.HostKey = "broken"
	if _, e = decodeEnrollment(pack()); e == nil {
		t.Fatal("invalid pin")
	}
}

func TestPersonalImport(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	posts := 0
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/profiles/test.bundle":
			if r.Header.Get("Authorization") != "" {
				t.Error("credential leak")
			}
			w.Write([]byte("profile"))
		case "/api/v1/users/profile/":
			if r.Header.Get("Authorization") != "Bearer example" {
				t.Error("authorization missing")
			}
			w.Write([]byte(`{"username":"demo"}`))
		case "/api/v1/authentication/ssh-key/":
			posts++
			var v map[string]any
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&v) != nil || v["generate_key_type"] != "load" || v["public_key"].(string)+"\n" != string(ssh.MarshalAuthorizedKey(signer.PublicKey())) || len(v) != 4 {
				t.Error("invalid key import")
			}
			w.WriteHeader(201)
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	old := web
	defer func() { web = old }()
	web = s.Client()
	web.CheckRedirect = old.CheckRedirect
	ctx := context.Background()
	got, e := fetch(ctx, bootstrap{Source: s.URL}, "test")
	if e != nil || string(got) != "profile" {
		t.Fatal(e)
	}
	for _, u := range []string{"wrong", "demo"} {
		err := importKey(ctx, Policy{User: u, API: s.URL}, signer.PublicKey(), []byte("example"))
		if (err == nil) != (u == "demo") {
			t.Fatal("identity mismatch", err)
		}
	}
	if posts != 1 {
		t.Fatal("unexpected writes")
	}
}

func TestOrigin(t *testing.T) {
	for _, s := range []string{"http://example.org", "https://x@y", "https://example.org/path", "https://example.org?q", "https://example.org#x", "https://"} {
		if origin(s) {
			t.Fatal(s)
		}
	}
}

func TestSignedBootstrapSite(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old, oldWeb := verificationKey, web
	defer func() { verificationKey = old; web = oldWeb }()
	verificationKey = base64.StdEncoding.EncodeToString(pub)
	exe, _ := os.Executable()
	var site string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(bootstrap{Lark: exe, LarkHash: digest(nil), Source: site, Expires: time.Unix(4102444800, 0)})
		switch r.URL.Path {
		case "/v1/bootstrap.json":
			w.Write(b)
		case "/v1/bootstrap.json.sig":
			w.Write(ed25519.Sign(priv, b))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	web = server.Client()
	site = server.URL
	if _, e := readBootstrap(context.Background(), site); e != nil {
		t.Fatal(e)
	}
	site = "https://different.example.org"
	if _, e := readBootstrap(context.Background(), server.URL); e == nil {
		t.Fatal("cross-site bootstrap accepted")
	}
}
