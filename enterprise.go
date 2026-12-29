package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Identity struct {
	Tenant string `json:"tenant_key"`
	Union  string `json:"union_id"`
	Open   string `json:"open_id"`
}
type Policy struct {
	Gateway, HostKey, API string
	Version               string
	User                  string
	Subject               string
	Lark                  string
	LarkHash              string
	Expires               time.Time
	Targets               map[string]Target
	Read                  []string
	Approval              ApprovalPolicy
}

func digest(b []byte) string       { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func (i Identity) subject() string { return digest([]byte(i.Tenant + "|" + i.Union + "|" + i.Open)) }
func verifiedPolicy(data, sig []byte) (Policy, error) {
	var p Policy
	pub, e := base64.StdEncoding.DecodeString(strings.TrimSpace(verificationKey))
	if e != nil || len(pub) != 32 || !ed25519.Verify(pub, data, sig) {
		return p, errors.New("策略签名无效")
	}
	if json.Unmarshal(data, &p) != nil || p.Version != "jms-3.1" || !ident.MatchString(p.User) || len(p.Subject) != 64 || len(p.LarkHash) != 64 || !filepath.IsAbs(p.Lark) || !p.Expires.After(time.Now()) {
		return p, errors.New("企业策略过期或字段不完整")
	}
	for alias, t := range p.Targets {
		if !ident.MatchString(alias) || !valid(t) || !strings.HasPrefix(t.Account, "jmsai_") {
			return p, errors.New("策略目标无效")
		}
	}
	for _, x := range p.Read {
		if !allowed(x) {
			return p, errors.New("策略命令不在内置目录")
		}
	}
	return p, nil
}
func loadPolicy() (Policy, error) {
	if b, e := os.ReadFile(filepath.Join(dir, "enrolled.json")); e == nil {
		return decodeEnrollment(b)
	} else if !os.IsNotExist(e) {
		return Policy{}, e
	}
	path := filepath.Join(dir, "enterprise.json")
	b, e := os.ReadFile(path)
	if e != nil {
		return Policy{}, errors.New("请先安装管理员签发的 enterprise.json 和 .sig")
	}
	sig, e := os.ReadFile(path + ".sig")
	if e != nil {
		return Policy{}, e
	}
	return verifiedPolicy(b, sig)
}
func (p Policy) lark(ctx context.Context, in []byte, args ...string) ([]byte, error) {
	b, e := os.ReadFile(p.Lark)
	if e != nil || digest(b) != p.LarkHash {
		return nil, errors.New("飞书 CLI 与策略固定版本不匹配")
	}
	cmd := exec.CommandContext(ctx, p.Lark, args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(in)
	var output capped
	cmd.Stdout = &output
	if e = cmd.Run(); e != nil || output.cut {
		return nil, errors.New("飞书请求未完成，请检查登录、权限和网络")
	}
	return output.b.Bytes(), nil
}
func (p Policy) api(ctx context.Context, as, method, path string, body any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := []string{"api", method, path, "--as", as}
	var buf []byte
	if body != nil {
		buf, _ = json.Marshal(body)
		args = append(args, "--data", "-")
	}
	data, e := p.lark(ctx, buf, args...)
	if e != nil {
		return e
	}
	var res struct {
		OK   bool
		Data json.RawMessage
	}
	if json.Unmarshal(data, &res) != nil || !res.OK || len(res.Data) == 0 {
		return errors.New("飞书返回未授权或无结果")
	}
	return json.Unmarshal(res.Data, out)
}
func (p Policy) verify(ctx context.Context, user string) (Identity, error) {
	var i Identity
	if e := p.api(ctx, "user", "GET", "/open-apis/authen/v1/user_info", nil, &i); e != nil {
		return i, e
	}
	if user != p.User || i.Union == "" || i.Tenant == "" || i.Open == "" || i.subject() != p.Subject {
		return Identity{}, errors.New("飞书租户、人员或堡垒机账号与已签策略不符")
	}
	return i, nil
}
func (p Policy) login(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	b, e := p.lark(ctx, nil, "auth", "login", "--no-wait", "--scope", "contact:user.basic_profile:readonly", "--json")
	if e != nil {
		return e
	}
	var challenge struct {
		URL  string `json:"verification_url"`
		Code string `json:"device_code"`
	}
	if json.Unmarshal(b, &challenge) != nil || challenge.Code == "" {
		return errors.New("未取得飞书设备码")
	}
	u, e := url.Parse(challenge.URL)
	if e != nil || u.Scheme != "https" || u.Host != "accounts.feishu.cn" || u.User != nil || u.Path != "/oauth/v1/device/verify" {
		return errors.New("飞书授权地址不匹配")
	}
	temp, e := os.MkdirTemp(dir, "qr-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(temp)
	file := filepath.Join(temp, "login.png")
	_, e = p.lark(ctx, nil, "auth", "qrcode", challenge.URL, "--output", file, "--size", "384")
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "请用本人飞书扫描本机二维码，核对应用后授权。有效期最多 10 分钟。文件路径", file)
	displayQR(file)
	_, e = p.lark(ctx, nil, "auth", "login", "--device-code", challenge.Code, "--json")
	return e
}
func (p Policy) allows(alias string, t Target, cmd string) bool {
	if x, ok := p.Targets[alias]; !ok || x != t || !p.Expires.After(time.Now()) || !allowed(cmd) {
		return false
	}
	for _, a := range p.Read {
		if a == cmd {
			return true
		}
	}
	return false
}
