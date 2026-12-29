package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"
)

type endpoint struct {
	Port   int
	Secret string
}
type message struct {
	Op    string
	Query Request
	MAC   []byte
}

func auth(secret, challenge string, m message) []byte {
	m.MAC = nil
	b, _ := json.Marshal(m)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(challenge))
	h.Write(b)
	return h.Sum(nil)
}

type response struct {
	Payload   Result
	Signature []byte
}

func responseMAC(secret string, m message, r Result) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte("response"))
	h.Write(m.MAC)
	data, _ := json.Marshal(r)
	h.Write(data)
	return h.Sum(nil)
}
func path() string { return filepath.Join(dir, "session-v31.json") }
func locked() Result {
	return Result{Status: "locked", Exit: 6, Err: "已锁定，请本人执行 jms auth login 完成飞书授权"}
}
func call(op string, q Request) Result {
	if _, e := os.Lstat(path()); os.IsNotExist(e) {
		return locked()
	}
	var ep endpoint
	check(json.Unmarshal(read(path()), &ep))
	need(ep.Port > 0 && ep.Port <= 65535 && len(ep.Secret) >= 26, "会话文件异常")
	c, e := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(ep.Port), 2*time.Second)
	if e != nil {
		return locked()
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	dec := json.NewDecoder(io.LimitReader(c, 14<<20))
	var challenge string
	if dec.Decode(&challenge) != nil || len(challenge) != 26 {
		return locked()
	}
	m := message{op, q, nil}
	m.MAC = auth(ep.Secret, challenge, m)
	check(json.NewEncoder(c).Encode(m))
	c.SetDeadline(time.Now().Add(time.Duration(q.Timeout+32) * time.Second))
	var reply response
	if dec.Decode(&reply) != nil || !hmac.Equal(reply.Signature, responseMAC(ep.Secret, m, reply.Payload)) {
		return Result{Status: "unconfirmed", Exit: 3, Err: "会话已断开，请核实结果"}
	}
	return reply.Payload
}
func authorize(alias string, q Request) bool {
	return q.Target == alias && q.Timeout >= 1 && q.Timeout <= 600 && allowed(q.Command)
}
func serve(user, alias string, t Target, k ssh.Signer, ttl time.Duration, configs ...Config) {
	if _, e := os.Lstat(path()); e == nil {
		need(call("status", Request{}).Status == "locked", "已有活动会话，请先 lock")
		check(os.Remove(path()))
	} else {
		need(os.IsNotExist(e), "会话文件无法访问")
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	check(e)
	defer ln.Close()
	ep := endpoint{ln.Addr().(*net.TCPAddr).Port, rand.Text()}
	f, e := os.OpenFile(path(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(e)
	defer os.Remove(path())
	check(json.NewEncoder(f).Encode(ep))
	check(f.Close())
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(parent, ttl)
	defer cancel()
	deadline, _ := ctx.Deadline()
	context.AfterFunc(ctx, func() { ln.Close() })
	fmt.Fprintf(os.Stderr, "已解锁 %s（仅只读），%s 到期。关窗或另开终端执行 jms lock 即可结束。\n", alias, deadline.Local().Format("15:04:05"))
	busy := make(chan struct{}, 1)
	for {
		c, e := ln.Accept()
		if e != nil {
			if ctx.Err() != nil || errors.Is(e, net.ErrClosed) {
				return
			}
			check(e)
		}
		go func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(3 * time.Second))
			enc := json.NewEncoder(c)
			challenge := rand.Text()
			if enc.Encode(challenge) != nil {
				return
			}
			var m message
			if json.NewDecoder(io.LimitReader(c, 16384)).Decode(&m) != nil || !hmac.Equal(m.MAC, auth(ep.Secret, challenge, m)) {
				return
			}
			if ctx.Err() != nil {
				return
			}
			send := func(r Result) { enc.Encode(response{r, responseMAC(ep.Secret, m, r)}) }
			switch m.Op {
			case "lock":
				_ = emit(Event{Trace: rand.Text(), User: user, Source: "session", Action: "lock", Target: alias, Status: "locked"})
				send(Result{Status: "locked", Target: alias})
				cancel()
			case "status":
				send(Result{Status: "unlocked", Target: alias, Out: deadline.Format(time.RFC3339)})
			default:
				if len(configs) != 1 || k == nil {
					send(denied("没有绑定策略"))
					return
				}
				select {
				case busy <- struct{}{}:
					defer func() { <-busy }()
				default:
					send(Result{Status: "busy", Exit: 7})
					return
				}
				c.SetDeadline(time.Now().Add(12 * time.Minute))
				send(enterpriseOp(ctx, configs[0], alias, t, k, m))

			}
		}()
	}
}
