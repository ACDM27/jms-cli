package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// This file records user intent, never authentication. Always verify online.
func readModePath() string   { return filepath.Join(dir, "readonly.mode") }
func modeID(p Policy) string { b, e := json.Marshal(p); check(e); return digest(b) }
func enableRead(p Policy)    { write(readModePath(), []byte(modeID(p))) }
func disableRead() {
	if e := os.Remove(readModePath()); e != nil && !os.IsNotExist(e) {
		check(e)
	}
}
func enabled(p Policy) bool {
	b, e := os.ReadFile(readModePath())
	return e == nil && p.Expires.After(time.Now()) && string(b) == modeID(p)
}
func verifiedActions(ctx context.Context) ([]string, error) {
	p, e := loadPolicy()
	if e != nil {
		return nil, e
	}
	if _, e = p.verify(ctx, p.User); e != nil {
		return nil, e
	}
	return p.Read, nil
}

func readSigner(ctx context.Context, interactive bool) (ssh.Signer, func(), error) {
	data := read(key)
	defer clear(data)
	noop := func() {}
	if bytes.HasPrefix(data, envelope) {
		plain := protect(data[len(envelope):], false)
		defer clear(plain)
		k, e := ssh.ParsePrivateKey(plain)
		if e != nil || !bytes.Equal(k.PublicKey().Marshal(), public().Marshal()) {
			return nil, noop, errors.New("本机密钥校验失败")
		}
		return k, noop, nil
	}
	if socket := os.Getenv("SSH_AUTH_SOCK"); socket != "" {
		d := net.Dialer{Timeout: 3 * time.Second}
		if conn, e := d.DialContext(ctx, "unix", socket); e == nil {
			conn.SetDeadline(time.Now().Add(2 * time.Minute))
			keys, e := agent.NewClient(conn).Signers()
			if e == nil {
				pub := public()
				for _, k := range keys {
					if bytes.Equal(k.PublicKey().Marshal(), pub.Marshal()) {
						return k, func() { conn.Close() }, nil
					}
				}
			}
			conn.Close()
		}
	}
	if interactive {
		return unlockKey(), noop, nil
	}
	return nil, noop, errors.New("请本人将个人密钥加入本机 ssh-agent，或使用限时会话")
}

func readCall(ctx context.Context, op string, q Request) Result {
	if op == "lock" {
		disableRead()
		r := call(op, q)
		if r.Status == "locked" {
			return Result{Status: "locked"}
		}
		return r
	}
	action := strings.TrimPrefix(op, "mcp/")
	if action != "run" && action != "assets" && op != "status" {
		return denied("仅支持只读巡检")
	}
	if _, e := os.Lstat(readModePath()); os.IsNotExist(e) {
		return call(op, q)
	}
	p, e := loadPolicy()
	if e != nil || !enabled(p) {
		return denied("请重新核验企业配置并使用 jms auth login")
	}
	var c Config
	if json.Unmarshal(read(conf), &c) != nil || p.User != c.User {
		return denied("账号不匹配")
	}
	c.Targets = p.Targets
	if op == "status" {
		if _, e = p.verify(ctx, c.User); e != nil || !enabled(p) {
			return denied("请本人重新执行 jms auth login")
		}
		return Result{Status: "ready", Out: "飞书已核验，可查询授权资产"}
	}
	t := p.Targets[q.Target]
	return enterpriseOp(context.WithValue(ctx, readModeKey{}, modeID(p)), c, q.Target, t, nil, message{op, q, nil})
}

type readModeKey struct{}

func directTarget(inv Inventory, t Target) bool {
	n := 0
	for _, h := range inv.Hosts {
		if h.Address == t.Address {
			n++
		}
	}
	return n == 1
}
