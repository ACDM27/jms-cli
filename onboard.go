package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type bootstrap struct {
	Lark, LarkHash, Source string
	Expires                time.Time
}
type bundle struct{ Data, Signature []byte }
type enrollmentKey struct{}

var invalidEnrollment = errors.New("接入配置校验失败，请联系管理员")
var web = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func origin(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && s == "https://"+u.Host
}
func download(ctx context.Context, endpoint string) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return nil, invalidEnrollment
	}
	r, e := web.Do(req)
	if e != nil {
		return nil, errors.New("无法连接企业配置服务")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New("未获企业接入授权")
	}
	return io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
}
func readBootstrap(ctx context.Context, site string) (bootstrap, error) {
	var b bootstrap
	var data, sig []byte
	var e error
	if site != "" {
		if !origin(site) {
			return b, invalidEnrollment
		}
		data, e = download(ctx, site+"/v1/bootstrap.json")
		if e == nil {
			sig, e = download(ctx, site+"/v1/bootstrap.json.sig")
		}
	} else {
		path := filepath.Join(dir, "bootstrap.json")
		data, e = os.ReadFile(path)
		if e == nil {
			sig, e = os.ReadFile(path + ".sig")
		}
	}
	if e != nil {
		return b, errors.New("无法读取企业引导文件及其签名")
	}
	pub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(verificationKey))
	if e != nil || len(pub) != 32 || !ed25519.Verify(pub, data, sig) || json.Unmarshal(data, &b) != nil || !b.Expires.After(time.Now()) || !filepath.IsAbs(b.Lark) || len(b.LarkHash) != 64 || (site != "" && b.Source != site) || (b.Source != "local" && !origin(b.Source)) {
		return b, invalidEnrollment
	}
	return b, nil
}
func host(p Policy) (ssh.PublicKey, error) {
	h, s, e := net.SplitHostPort(p.Gateway)
	port, err := strconv.Atoi(s)
	k, _, opts, rest, parse := ssh.ParseAuthorizedKey([]byte(p.HostKey))
	if e != nil || err != nil || port < 1 || port > 65535 || h == "" || parse != nil || len(opts) != 0 || len(rest) != 0 {
		return nil, invalidEnrollment
	}
	return k, nil
}
func decodeEnrollment(raw []byte) (Policy, error) {
	var b bundle
	if len(raw) > 1<<20 || json.Unmarshal(raw, &b) != nil {
		return Policy{}, invalidEnrollment
	}
	p, e := verifiedPolicy(b.Data, b.Signature)
	if e != nil {
		return Policy{}, e
	}
	if p.API != "" && !origin(p.API) {
		return Policy{}, invalidEnrollment
	}
	_, e = host(p)
	return p, e
}
func sshEndpoint(ctx context.Context) (string, ssh.PublicKey, error) {
	p, ok := ctx.Value(enrollmentKey{}).(Policy)
	if !ok {
		if _, e := os.Lstat(filepath.Join(dir, "enrolled.json")); os.IsNotExist(e) {
			if strings.HasPrefix(strings.TrimSpace(string(pin)), "#") {
				return "", nil, errors.New("尚未接入企业，请运行 jms onboard")
			}
			return gateway, pinned(), nil
		}
		var e error
		p, e = loadPolicy()
		if e != nil {
			return "", nil, e
		}
	}
	k, e := host(p)
	return p.Gateway, k, e
}
func fetch(ctx context.Context, b bootstrap, subject string) ([]byte, error) {
	if b.Source == "local" {
		return os.ReadFile(filepath.Join(dir, subject+".bundle"))
	}
	return download(ctx, b.Source+"/v1/profiles/"+subject+".bundle")
}

// Only use the authenticated user's own key endpoint. No admin token or key replacement.
func importKey(ctx context.Context, p Policy, key ssh.PublicKey, token []byte) error {
	if !origin(p.API) || len(token) == 0 {
		return invalidEnrollment
	}
	call := func(method, path string, body []byte, status int) ([]byte, error) {
		req, e := http.NewRequestWithContext(ctx, method, p.API+"/api/v1/"+path, bytes.NewReader(body))
		if e != nil {
			return nil, invalidEnrollment
		}
		req.Header.Set("Authorization", "Bearer "+string(token))
		req.Header.Set("Content-Type", "application/json")
		r, e := web.Do(req)
		if e != nil {
			return nil, errors.New("堡垒机接口连接失败")
		}
		defer r.Body.Close()
		if r.StatusCode != status {
			return nil, fmt.Errorf("个人密钥接口返回 %d，请核查绑定状态", r.StatusCode)
		}
		return io.ReadAll(io.LimitReader(r.Body, 65536))
	}
	data, e := call("GET", "users/profile/", nil, 200)
	var me struct{ Username string }
	if e != nil {
		return e
	}
	if json.Unmarshal(data, &me) != nil || me.Username != p.User {
		return errors.New("堡垒机本人身份不匹配")
	}
	body, _ := json.Marshal(map[string]any{"name": "jms-" + digest(key.Marshal())[:16], "public_key": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), "is_active": true, "generate_key_type": "load"})
	_, e = call("POST", "authentication/ssh-key/", body, 201)
	return e
}
func onboard(args []string) {
	fs := flag.NewFlagSet("onboard", flag.ContinueOnError)
	site := fs.String("site", "", "企业接入 HTTPS 地址")
	reuse := fs.Bool("reuse", false, "使用当前飞书登录")
	win := fs.Bool("windows", false, "新密钥使用 DPAPI")
	bind := fs.Bool("bind", false, "导入未绑定的本机公钥")
	check(fs.Parse(args))
	need(fs.NArg() == 0, "接入参数无效")
	terminal()
	need(call("status", Request{}).Status == "locked", "请先锁定旧会话")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	disableRead()
	result := logged(Event{Source: "cli", Action: "onboard"}, func() Result {
		b, e := readBootstrap(ctx, *site)
		if e != nil {
			return denied(e.Error())
		}
		l := Policy{Lark: b.Lark, LarkHash: b.LarkHash}
		if !*reuse {
			if e = l.login(ctx); e != nil {
				return denied(e.Error())
			}
		}
		var id Identity
		if l.api(ctx, "user", "GET", "/open-apis/authen/v1/user_info", nil, &id) != nil || id.Open == "" || id.Tenant == "" || id.Union == "" {
			return denied("飞书身份核验失败")
		}
		raw, e := fetch(ctx, b, id.subject())
		if e != nil {
			return denied("无法取得个人签名配置")
		}
		p, e := decodeEnrollment(raw)
		if e != nil || p.Subject != id.subject() || p.Lark != b.Lark || p.LarkHash != b.LarkHash || !b.Expires.After(time.Now()) {
			return denied(invalidEnrollment.Error())
		}
		validUser(p.User)
		var c Config
		_, err := os.Lstat(conf)
		fresh := os.IsNotExist(err)
		if fresh {
			initUser(p.User, *win)
		}
		if json.Unmarshal(read(conf), &c) != nil || c.User != p.User {
			return denied("现有账号不匹配，未覆盖")
		}
		c.Targets = p.Targets
		k := unlockKey()
		ctx = context.WithValue(ctx, enrollmentKey{}, p)
		return logged(Event{Source: "cli", Action: "onboard.sync", User: p.User}, func() Result {
			var inv Inventory
			var syncErr error
			if !fresh {
				inv, syncErr = discover(ctx, c, k)
			}
			if fresh || (*bind && syncErr != nil && strings.Contains(syncErr.Error(), "unable to authenticate")) {
				if !origin(p.API) {
					return denied("缺少个人绑定接口，请联系管理员或使用 jms pubkey 绑定后重试")
				}
				fmt.Fprintln(os.Stderr, "授权目标", p.API, "个人用户", p.User, "公钥", ssh.FingerprintSHA256(k.PublicKey()))
				token := password("输入本人 JumpServer 短期 Bearer 令牌授权导入公钥（不保存）: ")
				defer clear(token)
				if e := importKey(ctx, p, k.PublicKey(), token); e != nil {
					return denied(e.Error())
				}
				inv, syncErr = discover(ctx, c, k)
			}
			if syncErr != nil {
				return denied("堡垒机公钥登录或资产同步失败，请核对绑定与主机公钥")
			}
			if _, e = p.verify(ctx, c.User); e != nil || !p.Expires.After(time.Now()) {
				return denied("身份或策略已失效")
			}
			inv = filter(inv, p)
			write(filepath.Join(dir, "enrolled.json"), raw)
			return Result{Status: "enrolled", Out: fmt.Sprintf("%s 已验证个人公钥，已同步 %d 台授权主机，已启用只读巡检", p.User, len(inv.Hosts))}
		})
	})
	if result.Status == "enrolled" {
		p, e := loadPolicy()
		check(e)
		enableRead(p)
	}
	finish(result)
}
