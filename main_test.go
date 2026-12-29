package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestExactPolicy(t *testing.T) {
	for _, s := range []string{"hostname;uptime", "hostname && uptime", "id", "hostname ", "df -h /\n", "docker ps -a", ""} {
		if allowed(s) {
			t.Fatal(s)
		}
	}
	q := Request{"a", "id -un", 10}
	if !authorize("a", q) || authorize("b", q) {
		t.Fatal("target")
	}
	q.Timeout = 601
	if authorize("a", q) {
		t.Fatal("timeout")
	}
	if valid(Target{"192.0.2.4", "ops@dev"}) || valid(Target{"-oProxyCommand", "ops"}) {
		t.Fatal("target accepted")
	}
}
func TestClassify(t *testing.T) {
	cases := []struct {
		out, err string
		cut      bool
		e        error
		want     string
	}{
		{"data\n\nOK\n", "", false, nil, "ok"}, {"data", "", false, nil, "unconfirmed"}, {"\nOK\n", "", false, nil, "unconfirmed"}, {"data\nOK\n", "warn", false, nil, "unconfirmed"}, {"data\nOK\n", "", true, nil, "truncated"}, {"data\nOK\n", "", false, errors.New("bad"), "failed"}}
	for _, c := range cases {
		r := classify("a", c.out, c.err, c.cut, c.e, "OK", true)
		if r.Status != c.want || (r.Exit == 0) != (c.want == "ok") {
			t.Fatal(r)
		}
	}
	if classify("a", "success", "", false, nil, "OK", false).Exit == 0 {
		t.Fatal("unverified write")
	}
}
func TestBounds(t *testing.T) {
	var c capped
	c.Write(make([]byte, 1<<20))
	c.Write([]byte("too much"))
	if !c.cut || c.b.Len() != 1<<20 {
		t.Fatal("bad cap")
	}
}
func TestParse(t *testing.T) {
	for _, v := range []string{`{"target":"a","command":"id -un","force":true}`, `{}{}`, `{"target":"a","command":"id\nun"}`, strings.Repeat("x", 65537)} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid input")
				}
			}()
			parse([]string{"run"}, strings.NewReader(v))
		}()
	}
}
func TestAuth(t *testing.T) {
	m := message{Op: "run", Query: Request{"lab", "hostname", 30}}
	m.MAC = auth("a", "1", m)
	if bytes.Equal(m.MAC, auth("a", "2", m)) {
		t.Fatal("challenge")
	}
	m.Query.Target = "b"
	if bytes.Equal(m.MAC, auth("a", "1", m)) {
		t.Fatal("target")
	}
	if bytes.Equal(responseMAC("a", m, Result{}), responseMAC("a", m, Result{Exit: 1})) {
		t.Fatal("reply")
	}
}
func testDir(t *testing.T) {
	dir = t.TempDir()
	key = filepath.Join(dir, "id_ed25519")
	conf = filepath.Join(dir, "config.json")
	secure(dir)
}
func TestEncrypted(t *testing.T) {
	testDir(t)
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	check(e)
	pass := []byte(rand.Text())
	bind(priv, pass, "demo")
	buf := read(key)
	if _, e = ssh.ParsePrivateKey(buf); e == nil {
		t.Fatal("plaintext")
	}
	if _, e = ssh.ParsePrivateKeyWithPassphrase(buf, pass); e != nil {
		t.Fatal(e)
	}
	if runtime.GOOS == "windows" {
		storeKey(priv, "demo", true)
		buf = read(key)
		if !bytes.HasPrefix(buf, envelope) {
			t.Fatal("format")
		}
		if _, e = ssh.ParsePrivateKey(protect(buf[len(envelope):], false)); e != nil {
			t.Fatal(e)
		}
	}
}
func TestSession(t *testing.T) {
	for _, explicit := range []bool{true, false} {
		testDir(t)
		done := make(chan struct{})
		go func() { defer close(done); serve("demo", "a", Target{"192.0.2.4", "user"}, nil, 1100*time.Millisecond) }()
		for i := 0; i < 50; i++ {
			if b, e := os.ReadFile(path()); e == nil && json.Valid(b) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if call("status", Request{}).Status != "unlocked" {
			t.Fatal("not open")
		}
		if call("run", Request{"wrong", "hostname", 1}).Status != "denied" || call("run", Request{"a", "uname", 1}).Status != "denied" {
			t.Fatal("policy")
		}
		if explicit && call("lock", Request{}).Exit != 0 {
			t.Fatal("lock")
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("expiry")
		}
		if call("run", Request{"a", "hostname", 1}).Status != "locked" {
			t.Fatal("still open")
		}
	}
}
