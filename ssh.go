package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"

	"net"
	"os"
	"strings"
	"time"
)

const gateway = "192.0.2.10:2222"

//go:embed known_hosts
var pin []byte

func pinned() ssh.PublicKey {
	_, _, p, _, rest, e := ssh.ParseKnownHosts(pin)
	check(e)
	need(len(bytes.TrimSpace(rest)) == 0, "无效主机公钥")
	return p
}
func doctor() {
	gateway, expected, e := sshEndpoint(context.Background())
	check(e)
	var verified bool
	config := &ssh.ClientConfig{User: "key-check", HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		verified = bytes.Equal(expected.Marshal(), k.Marshal())
		return errors.New("key check only")
	}}
	conn, e := net.DialTimeout("tcp", gateway, 10*time.Second)
	check(e)
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	_, _, _, _ = ssh.NewClientConn(conn, gateway, config)
	need(verified, "未能验证堡垒机公钥")
	fmt.Println("SSH 主机公钥匹配", ssh.FingerprintSHA256(expected))
}
func connect(ctx context.Context, user string, t Target, k ssh.Signer) (*ssh.Client, error) {
	if !ident.MatchString(user) || strings.HasPrefix(user, "JMS-") {
		return nil, errors.New("个人用户名无效")
	}
	if t != (Target{}) {
		if !valid(t) {
			return nil, errors.New("资产无效")
		}
		user += "@" + t.Account + "@" + t.Address
	}
	gateway, hostKey, e := sshEndpoint(ctx)
	if e != nil {
		return nil, e
	}
	cfg := &ssh.ClientConfig{User: user, HostKeyCallback: ssh.FixedHostKey(hostKey), Auth: []ssh.AuthMethod{ssh.PublicKeys(k)}}
	d := net.Dialer{Timeout: 12 * time.Second}
	raw, e := d.DialContext(ctx, "tcp", gateway)
	if e != nil {
		return nil, e
	}
	context.AfterFunc(ctx, func() { raw.Close() })
	if deadline, ok := ctx.Deadline(); ok {
		raw.SetDeadline(deadline)
	}
	c, ch, r, e := ssh.NewClientConn(raw, gateway, cfg)
	if e != nil {
		raw.Close()
		return nil, e
	}
	return ssh.NewClient(c, ch, r), nil
}
func execute(parent context.Context, user string, t Target, k ssh.Signer, q Request, readonly bool) Result {
	ctx, cancel := context.WithTimeout(parent, time.Duration(q.Timeout)*time.Second)
	defer cancel()
	r := Result{Target: q.Target, Exit: 255, Status: "ssh_error"}
	fail := func(e error) Result {
		r.Err = e.Error()
		if ctx.Err() != nil || errors.Is(e, os.ErrDeadlineExceeded) {
			r.Exit = 124
			r.Status = "timeout"
		}
		return r
	}
	if readonly && !allowed(q.Command) {
		return Result{Status: "denied", Exit: 4, Target: q.Target}
	}
	c, e := connect(ctx, user, t, k)
	if e != nil {
		return fail(e)
	}
	defer c.Close()
	s, e := c.NewSession()
	if e != nil {
		return fail(e)
	}
	defer s.Close()
	trace, _ := ctx.Value(traceKey{}).(string)
	if trace == "" {
		trace = rand.Text()
	}
	marker := "JMS_OK_" + trace
	var out, errout capped
	s.Stdout = &out
	s.Stderr = &errout
	cmd := q.Command
	if readonly {
		cmd += " && printf '\\n" + marker + "\\n'"
	}
	e = s.Run(cmd)
	if ctx.Err() != nil || errors.Is(e, os.ErrDeadlineExceeded) {
		if ctx.Err() == nil {
			return fail(e)
		}
		return fail(ctx.Err())
	}
	return classify(q.Target, out.b.String(), errout.b.String(), out.cut || errout.cut, e, marker, readonly)
}
func classify(name, out, errout string, cut bool, e error, marker string, readonly bool) Result {
	r := Result{"unconfirmed", 3, name, out, errout, cut}
	if cut {
		r.Status = "truncated"
		r.Exit = 5
		return r
	}
	if e != nil {
		r.Status = "failed"
		r.Exit = 1
		var ex *ssh.ExitError
		if errors.As(e, &ex) && ex.ExitStatus() > 0 {
			r.Exit = ex.ExitStatus()
		}
		if r.Err == "" {
			r.Err = e.Error()
		}
		return r
	}
	if !readonly {
		return r
	}
	suffix := "\n" + marker + "\n"
	if !strings.HasSuffix(out, suffix) || errout != "" {
		return r
	}
	r.Out = strings.TrimSuffix(out, suffix)
	if strings.TrimSpace(r.Out) == "" {
		return r
	}
	r.Status = "ok"
	r.Exit = 0
	return r
}
