package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const help = `JMS 3.2 企业自助接入版
  onboard [--site HTTPS_ORIGIN] [--reuse] [--windows] [--bind]  获取签名策略、绑定公钥并同步资产
  auth login | auth whoami      飞书扫码 / 在线核验已登录身份
  init USER [--windows] | pubkey | migrate [--windows]
  unlock NAME [分钟]            签名策略与 JumpServer 授权取交集
  status | lock                 查看目标或关闭会话
  asset list | asset sync       仅列出策略内的授权主机
  run NAME "hostname"           只读执行，支持 JSON stdin
  actions | audit               策略命令或最近 40 条本机审计
  risk request NAME UNIT        人工申请指定服务重启
  risk execute NAME CODE        核验飞书审批后执行一次
  mcp serve | doctor | verify DIR`

var actions = []string{"hostname", "id -un", "uptime", "df -h /", "free -h", "uname -sr", "tailscale ip -4", "docker ps", "systemctl --failed --no-pager", "whoami", "date -u"}

func allowed(s string) bool {
	for _, x := range actions {
		if s == x {
			return true
		}
	}
	return false
}

type Target struct {
	Address string `json:"address"`
	Account string `json:"account"`
}
type Config struct {
	User    string            `json:"user"`
	Targets map[string]Target `json:"targets"`
}
type Request struct {
	Target  string `json:"target"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}
type Result struct {
	Status    string `json:"status"`
	Exit      int    `json:"exit_code"`
	Target    string `json:"target"`
	Out       string `json:"stdout"`
	Err       string `json:"stderr"`
	Truncated bool   `json:"truncated"`
}

var ident = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,95}$")
var uuid = regexp.MustCompile("(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func valid(t Target) bool {
	ip, e := netip.ParseAddr(t.Address)
	return ident.MatchString(t.Account) && ((e == nil && ip.Is4()) || uuid.MatchString(t.Address))
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func need(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func show(v any) { check(json.NewEncoder(os.Stdout).Encode(v)) }

func parse(a []string, in io.Reader) Request {
	var q Request
	if len(a) == 3 {
		q.Target = a[1]
		q.Command = a[2]
	} else {
		need(len(a) == 1, "run 需要一个别名和一条带引号的命令，或从 stdin 读取 JSON")
		b, e := io.ReadAll(io.LimitReader(in, 65537))
		check(e)
		need(len(b) <= 65536, "请求过大")
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		check(d.Decode(&q))
		need(d.Decode(new(any)) == io.EOF, "仅接受一条 JSON 请求")
	}
	if q.Timeout == 0 {
		q.Timeout = 60
	}
	need(q.Timeout > 0 && q.Timeout <= 600 && ident.MatchString(q.Target), "别名或超时不合法")
	need(len(q.Command) <= 12000 && strings.TrimSpace(q.Command) != "" && !strings.ContainsAny(q.Command, "\x00\r\n"), "请输入单行命令（最多 12000 字节）")
	return q
}

type capped struct {
	b   bytes.Buffer
	cut bool
}

func (w *capped) Write(p []byte) (int, error) {
	n := len(p)
	left := (1 << 20) - w.b.Len()
	if n > left {
		p = p[:left]
		w.cut = true
	}
	w.b.Write(p)
	return n, nil
}

var dir, conf, key string

func paths() {
	h, e := os.UserHomeDir()
	check(e)
	dir = filepath.Join(h, ".jms-cli")
	check(os.MkdirAll(dir, 0700))
	info, e := os.Lstat(dir)
	check(e)
	need(info.IsDir() && info.Mode()&os.ModeSymlink == 0, "用户目录异常")
	secure(dir)
	conf = filepath.Join(dir, "config.json")
	key = filepath.Join(dir, "id_ed25519")
}
func read(p string) []byte {
	st, e := os.Lstat(p)
	check(e)
	need(st.Mode().IsRegular() && st.Size() <= 1<<20, "仅允许普通配置文件")
	secure(p)
	b, e := os.ReadFile(p)
	check(e)
	return b
}
func write(p string, b []byte) {
	f, e := os.CreateTemp(dir, ".tmp-")
	check(e)
	defer os.Remove(f.Name())
	defer f.Close()
	check(f.Chmod(0600))
	_, e = f.Write(b)
	check(e)
	check(f.Sync())
	check(f.Close())
	secure(f.Name())
	check(os.Rename(f.Name(), p))
}
func save(p string, v any) { b, e := json.MarshalIndent(v, "", "  "); check(e); write(p, b) }
func terminal() {
	need(term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd())), "需要本人在本地交互终端操作，不能从管道确认")
}
func password(label string) []byte {
	terminal()
	fmt.Fprint(os.Stderr, label)
	b, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	check(e)
	return b
}
func newPass() []byte {
	b := password("新私钥口令（至少 12 字节）: ")
	need(len(bytes.TrimSpace(b)) >= 12, "口令过短")
	repeat := password("再次输入: ")
	defer clear(repeat)
	need(bytes.Equal(b, repeat), "口令不一致")
	return b
}
func bind(priv any, pass []byte, user string) {
	block, e := ssh.MarshalPrivateKeyWithPassphrase(priv, "jms-"+user, pass)
	check(e)
	enc := pem.EncodeToMemory(block)
	parsed, e := ssh.ParsePrivateKeyWithPassphrase(enc, pass)
	check(e)
	expected, e := ssh.NewSignerFromKey(priv)
	check(e)
	need(bytes.Equal(expected.PublicKey().Marshal(), parsed.PublicKey().Marshal()), "密钥验证失败")
	write(key, enc)
}
func public() ssh.PublicKey {
	p, _, _, rest, e := ssh.ParseAuthorizedKey(read(key + ".pub"))
	check(e)
	need(len(bytes.TrimSpace(rest)) == 0, "公钥文件无效")
	return p
}
func initUser(user string, platform bool) {
	validUser(user)
	for _, f := range []string{key, key + ".pub", conf} {
		_, e := os.Lstat(f)
		need(os.IsNotExist(e), "已有配置，请勿覆盖；旧版使用 migrate")
	}
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	check(e)
	defer clear(priv)
	signer, e := ssh.NewSignerFromKey(priv)
	check(e)
	storeKey(priv, user, platform)
	write(key+".pub", ssh.MarshalAuthorizedKey(signer.PublicKey()))
	save(conf, Config{user, map[string]Target{}})
	fmt.Print(string(ssh.MarshalAuthorizedKey(public())))
}
func migrate(user string, platform bool) {
	b := read(key)
	defer clear(b)
	if bytes.HasPrefix(b, envelope) {
		need(!platform, "当前已经使用 Windows 账号加密")
		b = protect(b[len(envelope):], false)
		defer clear(b)
	}
	priv, e := ssh.ParseRawPrivateKey(b)
	check(e)
	signer, e := ssh.NewSignerFromKey(priv)
	check(e)
	need(bytes.Equal(signer.PublicKey().Marshal(), public().Marshal()), "原公私钥不匹配")
	storeKey(priv, user, platform)
	fmt.Println("加密完成，公钥保持不变。", ssh.FingerprintSHA256(public()))
}

var envelope = []byte("JMS-DPAPI-1\n")

func storeKey(priv any, user string, platform bool) {
	if !platform {
		p := newPass()
		defer clear(p)
		bind(priv, p, user)
		return
	}
	block, e := ssh.MarshalPrivateKey(priv, "jms-"+user)
	check(e)
	raw := pem.EncodeToMemory(block)
	defer clear(raw)
	defer clear(block.Bytes)
	sealed := protect(raw, true)
	probe := protect(sealed, false)
	defer clear(probe)
	need(bytes.Equal(raw, probe), "Windows 加密验证失败")
	_, e = ssh.ParsePrivateKey(probe)
	check(e)
	write(key, append(envelope, sealed...))
}
func unlockKey() ssh.Signer {
	enc := read(key)
	defer clear(enc)
	if bytes.HasPrefix(enc, envelope) {
		terminal()
		plain := protect(enc[len(envelope):], false)
		defer clear(plain)
		signer, e := ssh.ParsePrivateKey(plain)
		check(e)
		need(bytes.Equal(signer.PublicKey().Marshal(), public().Marshal()), "公私钥不匹配")
		return signer
	}
	_, e := ssh.ParsePrivateKey(enc)
	var needPass *ssh.PassphraseMissingError
	need(errors.As(e, &needPass), "拒绝明文或损坏的私钥，请先执行 migrate")
	p := password("个人私钥口令: ")
	defer clear(p)
	signer, e := ssh.ParsePrivateKeyWithPassphrase(enc, p)
	check(e)
	need(bytes.Equal(signer.PublicKey().Marshal(), public().Marshal()), "公私钥不匹配")
	return signer
}
func validUser(user string) {
	need(ident.MatchString(user) && !strings.HasPrefix(user, "JMS-"), "无效个人用户名")
}
func target(c Config, name string) Target {
	x, ok := c.Targets[name]
	need(ident.MatchString(name) && ok && valid(x), "未登记的资产或别名无效")
	return x
}
func approval(user string, t Target, command string) {
	terminal()
	need(len(command) <= 1024 && strings.TrimSpace(command) != "", "命令为空或过长")
	for _, r := range command {
		need(unicode.IsPrint(r), "不允许控制字符或换行")
	}
	fmt.Fprintf(os.Stderr, "人工操作 %s → %s@%s\n操作内容 %q\n", user, t.Account, t.Address, command)
	code := rand.Text()[:8]
	fmt.Fprint(os.Stderr, "确认执行请输入 "+code+"  ")
	var entered string
	_, e := fmt.Fscanln(os.Stdin, &entered)
	check(e)
	need(code == entered, "未确认")
	nativeApproval(fmt.Sprintf("堡垒机账号 %s\n目标 %s@%s\n操作 %q\n\n确认授权本次操作？", user, t.Account, t.Address, command))
}
func main() {
	a := os.Args[1:]
	if len(a) == 0 || a[0] == "help" || a[0] == "--help" {
		fmt.Println(help)
		return
	}
	defer func() {
		if v := recover(); v != nil {
			if a[0] == "run" || a[0] == "apply" {
				show(Result{Status: "client_error", Exit: 2, Err: fmt.Sprint(v)})
			} else {
				fmt.Fprintln(os.Stderr, v)
			}
			os.Exit(2)
		}
	}()
	switch a[0] {
	case "version", "--version":
		fmt.Println("3.2.0-rc2")
		return

	case "doctor":
		paths()
		doctor()
		return
	case "verify":
		need(len(a) == 2, "verify DIR")
		verifyRelease(a[1])
		return
	}
	paths()
	if a[0] == "onboard" {
		onboard(a[1:])
		return
	}
	if a[0] == "audit" {
		auditTail()
		return
	}
	if a[0] == "actions" {
		p, e := loadPolicy()
		check(e)
		show(p.Read)
		return
	}
	if a[0] == "mcp" {
		need(len(a) == 2 && a[1] == "serve", "mcp serve")
		check(serveMCP())
		return
	}
	if a[0] == "init" {
		need(len(a) == 2 || len(a) == 3 && a[2] == "--windows", "init USER [--windows]")
		initUser(a[1], len(a) == 3)
		return
	}
	if a[0] == "pubkey" {
		fmt.Print(string(ssh.MarshalAuthorizedKey(public())))
		return
	}
	if a[0] == "lock" || a[0] == "status" {
		need(len(a) == 1, "参数错误")
		finish(call(a[0], Request{}))
		return
	}
	if a[0] == "run" {
		q := parse(a, os.Stdin)
		finish(call("run", q))
		return
	}
	var c Config
	check(json.Unmarshal(read(conf), &c))
	validUser(c.User)
	need(c.Targets != nil, "配置损坏")
	switch a[0] {
	case "auth":
		authCLI(a, c)
	case "migrate":
		need(len(a) == 1 || len(a) == 2 && a[1] == "--windows", "migrate [--windows]")
		migrate(c.User, len(a) == 2)
	case "asset", "list":
		need(len(a) == 1 && a[0] == "list" || len(a) == 2 && a[0] == "asset" && (a[1] == "list" || a[1] == "sync"), "asset list | asset sync")
		if call("status", Request{}).Status == "unlocked" {
			r := call("assets", Request{Timeout: 90})
			if r.Exit != 0 {
				finish(r)
				return
			}
			fmt.Println(r.Out)
			return
		}
		p, e := loadPolicy()
		check(e)
		_, e = p.verify(context.Background(), c.User)
		check(e)
		inv, e := discover(context.Background(), c, unlockKey())
		check(e)
		show(filter(inv, p))
	case "unlock":
		terminal()
		need(len(a) == 2 || len(a) == 3, "unlock NAME [分钟]")
		mins := 10
		if len(a) == 3 {
			var e error
			mins, e = strconv.Atoi(a[2])
			check(e)
		}
		need(mins >= 1 && mins <= 30, "仅允许 1–30 分钟")
		p, e := loadPolicy()
		check(e)
		t, ok := p.Targets[a[1]]
		need(ok, "目标未授权")
		_, e = p.verify(context.Background(), c.User)
		check(e)
		k := unlockKey()
		c.Targets = p.Targets
		inv, e := discover(context.Background(), c, k)
		check(e)
		live, e := resolve(c, inv, a[1], "")
		check(e)
		need(t == live, "目标不匹配")
		ttl := min(time.Duration(mins)*time.Minute, time.Until(p.Expires))
		need(ttl > 0, "策略过期")
		check(emit(Event{Trace: rand.Text(), User: c.User, Source: "cli", Action: "unlock", Target: a[1], Address: t.Address, Account: t.Account, Status: "verified"}))
		fmt.Fprintf(os.Stderr, "飞书身份与资产已核验 %s → %s@%s\n", c.User, t.Account, t.Address)
		serve(c.User, a[1], t, k, ttl, c)
	case "risk":
		need(len(a) == 4 && (a[1] == "request" || a[1] == "execute") && ident.MatchString(a[2]), "risk request NAME UNIT | risk execute NAME CODE")
		terminal()
		p, e := loadPolicy()
		check(e)
		t, ok := p.Targets[a[2]]
		need(ok, "未授权资产")
		if a[1] == "execute" && p.Approval.Services[a[2]] != "" {
			approval(c.User, t, "restart "+p.Approval.Services[a[2]]+" "+a[3])
		}
		finish(call(a[1], Request{a[2], a[3], 120}))
	default:
		panic("企业版不开放自由命令和交互终端，运行 jms help")
	}
}
func finish(r Result) {
	show(r)
	if r.Exit != 0 {
		os.Exit(r.Exit)
	}
}
