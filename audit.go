package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Time     string `json:"time"`
	Trace    string `json:"trace"`
	User     string `json:"user"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	Address  string `json:"address"`
	Account  string `json:"account"`
	Action   string `json:"action"`
	Status   string `json:"status"`
	Exit     int    `json:"exit"`
	Duration int64  `json:"duration_ms"`
}

var auditMu sync.Mutex

func auditFile() string { return filepath.Join(dir, "audit-31.jsonl") }
func emit(event Event) error {
	auditMu.Lock()
	defer auditMu.Unlock()
	event.Time = time.Now().UTC().Format(time.RFC3339Nano)
	b, e := json.Marshal(event)
	if e != nil {
		return e
	}
	if info, e := os.Lstat(auditFile()); e == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("invalid audit log")
	}
	f, e := os.OpenFile(auditFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if _, e = f.Write(append(b, '\n')); e != nil {
		return e
	}
	return f.Sync()
}
func auditTail() {
	f, e := os.Open(auditFile())
	check(e)
	defer f.Close()
	info, e := f.Stat()
	check(e)
	if info.Size() > 131072 {
		_, e = f.Seek(-131072, 2)
		check(e)
	}
	rows := []Event{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		var x Event
		if json.Unmarshal(s.Bytes(), &x) == nil {
			rows = append(rows, x)
		}
	}
	check(s.Err())
	if len(rows) > 40 {
		rows = rows[len(rows)-40:]
	}
	show(rows)
}
func logged(ev Event, fn func() Result) (res Result) {
	if ev.Trace == "" {
		ev.Trace = rand.Text()
	}
	ev.Status = "start"
	start := time.Now()
	if emit(ev) != nil {
		return Result{Status: "audit_unavailable", Exit: 10}
	}
	defer func() {
		if recover() != nil {
			res = Result{Status: "internal_error", Exit: 10}
		}
		ev.Status = res.Status
		ev.Exit = res.Exit
		ev.Duration = time.Since(start).Milliseconds()
		if emit(ev) != nil {
			res = Result{Status: "audit_incomplete", Exit: 10, Err: "审计写入失败，操作结果须人工核实"}
		}
	}()
	return fn()
}
func denied(reason string) Result { return Result{Status: "denied", Exit: 4, Err: reason} }

type traceKey struct{}

func enterpriseOp(ctx context.Context, c Config, alias string, t Target, k ssh.Signer, m message) Result {
	op := m.Op
	src := "cli"
	if strings.HasPrefix(op, "mcp/") {
		src = "mcp"
		op = strings.TrimPrefix(op, "mcp/")
	}
	q := m.Query
	action := "invalid"
	switch op {
	case "run":
		if allowed(q.Command) {
			action = q.Command
		} else {
			action = "blocked:" + digest([]byte(q.Command))[:16]
		}
	case "assets":
		action = "assets"
	case "request":
		if unitName.MatchString(q.Command) {
			action = "request:" + q.Command
		}
	case "execute":
		if instanceName.MatchString(q.Command) {
			action = "execute:" + q.Command
		}
	}
	ev := Event{Trace: rand.Text(), User: c.User, Target: alias, Source: src, Address: t.Address, Account: t.Account, Action: action}
	if q.Target != alias && op != "assets" && ident.MatchString(q.Target) {
		ev.Target = q.Target
		ev.Address = ""
		ev.Account = ""
	}
	ctx = context.WithValue(ctx, traceKey{}, ev.Trace)
	return logged(ev, func() Result {
		p, e := loadPolicy()
		if e != nil || p.User != c.User || p.Targets[alias] != t {
			return denied("服务策略缺失、已变更或已过期")
		}
		if op != "assets" && q.Target != alias {
			return denied("仅限当前解锁资产")
		}
		if op == "run" && (!authorize(alias, q) || !p.allows(alias, t, q.Command)) {
			return denied("命令不在服务策略内")
		}
		if src == "mcp" && op != "assets" && op != "run" {
			return denied("MCP 无审批或执行写操作权限")
		}
		if op == "request" && !p.managed(alias, q.Command) {
			return denied("未配置专用审批或未授权该服务")
		}
		if op == "execute" && len(p.Approval.Services) == 0 {
			return denied("无高风险授权")
		}
		if op != "run" && op != "assets" && op != "request" && op != "execute" {
			return denied("未知操作")
		}
		who, e := p.verify(ctx, c.User)
		if e != nil {
			return denied("飞书身份校验失败，请本人执行 jms auth login")
		}
		if !p.Expires.After(time.Now()) {
			return denied("策略过期")
		}
		if mode, direct := ctx.Value(readModeKey{}).(string); direct {
			if mode != modeID(p) || !enabled(p) || (op != "run" && op != "assets") {
				return denied("只读授权已关闭")
			}
			var closeKey func()
			k, closeKey, e = readSigner(ctx, src == "cli")
			if e != nil {
				return denied(e.Error())
			}
			defer closeKey()
			ctx = context.WithValue(ctx, enrollmentKey{}, p)
			inv, err := discover(ctx, c, k)
			if err != nil {
				return Result{Status: "sync_error", Exit: 8, Err: "堡垒机授权同步失败"}
			}
			latest, err := loadPolicy()
			if err != nil || modeID(latest) != mode || !enabled(latest) || ctx.Err() != nil {
				return denied("授权已变更")
			}
			if op == "assets" {
				b, _ := json.Marshal(filter(inv, p))
				return Result{Status: "ok", Out: string(b)}
			}
			if !directTarget(inv, t) {
				return denied("目标不在实时授权列表或匹配不唯一")
			}
			if _, err = p.verify(ctx, c.User); err != nil || !enabled(p) {
				return denied("请重新进行飞书授权")
			}
		}
		switch op {
		case "run":
			return execute(ctx, c.User, t, k, q, true)
		case "assets":
			inv, e := discover(ctx, c, k)
			if e != nil {
				return Result{Status: "sync_error", Exit: 8}
			}
			inv = filter(inv, p)
			b, _ := json.Marshal(inv)
			return Result{Status: "ok", Out: string(b)}
		case "request":
			ticket, e := p.request(ctx, who, alias, q.Command)
			if e != nil {
				return denied(e.Error())
			}
			return Result{Status: "pending", Out: ticket.Code, Target: alias}
		case "execute":
			ticket, e := checkTicket(ctx, p, who, q.Command, alias)
			if e != nil {
				return denied(e.Error())
			}
			if ctx.Err() != nil || consume(ticket.Code) != nil {
				return denied("会话失效或工单已使用")
			}
			return execute(ctx, c.User, t, k, Request{alias, "sudo -n /usr/bin/systemctl restart " + ticket.Service, 60}, false)
		}
		return denied("未知请求")
	})
}
func filter(inv Inventory, p Policy) Inventory {
	hosts := []Host{}
	for _, h := range inv.Hosts {
		h.Aliases = nil
		for name, t := range p.Targets {
			if h.Address == t.Address {
				h.Aliases = append(h.Aliases, name)
			}
		}
		if len(h.Aliases) > 0 {
			hosts = append(hosts, h)
		}
	}
	inv.Hosts = hosts
	return inv
}
func authCLI(a []string, c Config) {
	need(len(a) == 2 && (a[1] == "login" || a[1] == "whoami"), "auth login | auth whoami")
	p, e := loadPolicy()
	check(e)
	ctx := context.Background()
	ev := Event{Source: "cli", Action: "auth." + a[1], User: c.User}
	r := logged(ev, func() Result {
		if a[1] == "login" {
			terminal()
			if call("status", Request{}).Status != "locked" {
				return denied("请先关闭限时会话")
			}
			disableRead()
			if e := p.login(ctx); e != nil {
				return denied(e.Error())
			}
		}
		if _, e := p.verify(ctx, c.User); e != nil {
			return denied(e.Error())
		}
		return Result{Status: "verified", Out: c.User}
	})
	if r.Status == "verified" && a[1] == "login" {
		enableRead(p)
	}
	finish(r)
}
