package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadModeRequiresLiveFeishu(t *testing.T) {
	prevDir, prevConf, prevPub := dir, conf, verificationKey
	defer func() { dir, conf, verificationKey = prevDir, prevConf, prevPub }()
	dir = t.TempDir()
	conf = filepath.Join(dir, "config.json")
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	verificationKey = base64.StdEncoding.EncodeToString(pub)
	p := Policy{User: "demo", Version: "jms-3.1", Lark: filepath.Join(dir, "missing"), LarkHash: digest(nil), Subject: digest(nil), Expires: time.Now().Add(time.Hour), Targets: map[string]Target{"lab": {"192.0.2.4", "jmsai_demo"}}, Read: []string{"hostname"}}
	save(conf, Config{p.User, p.Targets})
	b, _ := json.Marshal(p)
	file := filepath.Join(dir, "enterprise.json")
	write(file, b)
	write(file+".sig", ed25519.Sign(priv, b))
	ctx := context.Background()
	q := Request{"lab", "hostname", 60}
	if readCall(ctx, "run", q).Status != "locked" {
		t.Fatal("implicit activation")
	}
	enableRead(p)
	if !enabled(p) {
		t.Fatal("activation")
	}
	for _, op := range []string{"status", "run", "mcp/run", "assets", "mcp/assets", "execute", "request"} {
		r := readCall(ctx, op, q)
		if r.Status != "denied" {
			t.Fatalf("%s offline allowed: %#v", op, r)
		}
	}
	for _, invalid := range []Request{{"wrong", "hostname", 60}, {"lab", "hostname;id", 60}, {"lab", "uptime", 60}} {
		if readCall(ctx, "run", invalid).Status != "denied" {
			t.Fatal("unapproved operation")
		}
	}
	changed := p
	changed.Read = []string{"uptime"}
	if enabled(changed) {
		t.Fatal("policy drift")
	}
	changed = p
	changed.Expires = time.Now().Add(-time.Minute)
	if enabled(changed) {
		t.Fatal("expired")
	}
	if readCall(ctx, "lock", Request{}).Exit != 0 || enabled(p) {
		t.Fatal("lock")
	}
	if _, e := os.Stat(readModePath()); !os.IsNotExist(e) {
		t.Fatal("marker retained")
	}
}
func TestReadModeLiveTarget(t *testing.T) {
	target := Target{"192.0.2.4", "jmsai_demo"}
	h := Host{Address: target.Address}
	if directTarget(Inventory{}, target) || directTarget(Inventory{Hosts: []Host{h, h}}, target) || !directTarget(Inventory{Hosts: []Host{h}}, target) {
		t.Fatal("live scope")
	}
}
