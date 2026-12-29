package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Host struct {
	Name     string   `json:"name"`
	Address  string   `json:"address"`
	Platform string   `json:"platform"`
	Aliases  []string `json:"local_aliases,omitempty"`
}
type Inventory struct {
	User   string `json:"user"`
	Synced string `json:"synced_at"`
	Hosts  []Host `json:"hosts"`
}

var ansi = regexp.MustCompile("\\x1b\\[[0-9;?]*[ -/]*[@-~]")
var pageLine = regexp.MustCompile(`(?m)^(?:页码：|Page: *)[ ]*([0-9]+)[，,] *(?:每页行数：|Count: *)[0-9]+[，,] *(?:总页数：|Total Page: *)([0-9]+)[，,] *(?:总数量：|Total Count: *)([0-9]+) *$`)
var errFormat = errors.New("堡垒机主机列表格式不受支持或结果不完整，未采用该清单")

// Only issue the fixed Koko host-list and next-page keystrokes. Never select a row.
func readPrompt(r io.Reader, prompt string) (string, error) {
	b := make([]byte, 8192)
	var buf strings.Builder
	for buf.Len() < 1<<20 {
		n, e := r.Read(b)
		buf.Write(b[:n])
		if strings.HasSuffix(strings.TrimSpace(buf.String()), prompt) {
			return strings.ReplaceAll(ansi.ReplaceAllString(buf.String(), ""), "\r", ""), nil
		}
		if e != nil {
			return "", fmt.Errorf("未收到完整菜单: %w", e)
		}
	}
	return "", errFormat
}
func parsePage(s string, page int) ([]Host, int, int, error) {
	rows := []Host{}
	fail := func() ([]Host, int, int, error) { return nil, 0, 0, errFormat }
	match := pageLine.FindAllStringSubmatch(s, -1)
	if len(match) == 0 && page == 1 && !strings.Contains(s, "|") && (strings.Contains(s, "没有资产") || strings.Contains(s, "No Assets") || strings.Contains(s, "没有主机") || strings.Contains(s, "No Hosts")) {
		return rows, 1, 0, nil
	}
	if len(match) != 1 {
		return fail()
	}
	m := match[0]
	n, _ := strconv.Atoi(m[1])
	pages, _ := strconv.Atoi(m[2])
	total, _ := strconv.Atoi(m[3])
	if n != page || pages < page || pages > 128 || total < 1 || total > 10000 {
		return fail()
	}
	header := false
	for _, line := range strings.Split(s, "\n") {
		fields := strings.Split(line, "|")
		if len(fields) < 3 {
			continue
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		if fields[0] == "ID" {
			if header || !(fields[1] == "名称" && fields[2] == "地址" || fields[1] == "Name" && fields[2] == "Address") {
				return fail()
			}
			header = true
			continue
		}
		if !header {
			continue
		}
		id, e := strconv.Atoi(fields[0])
		if e != nil || id != len(rows)+1 || fields[1] == "" || fields[2] == "" || strings.Contains(fields[2], "...") {
			return fail()
		}
		h := Host{Name: fields[1], Address: fields[2]}
		if len(fields) >= 4 {
			h.Platform = fields[3]
		}
		rows = append(rows, h)
	}
	if !header || len(rows) == 0 || len(rows) > total {
		return fail()
	}
	return rows, pages, total, nil
}
func discover(parent context.Context, c Config, k ssh.Signer) (Inventory, error) {
	ctx, cancel := context.WithTimeout(parent, 65*time.Second)
	defer cancel()
	v := Inventory{User: c.User, Hosts: []Host{}}
	conn, e := connect(ctx, c.User, Target{}, k)
	if e != nil {
		return v, e
	}
	defer conn.Close()
	s, e := conn.NewSession()
	if e != nil {
		return v, e
	}
	defer s.Close()
	out, e := s.StdoutPipe()
	if e != nil {
		return v, e
	}
	in, e := s.StdinPipe()
	if e != nil {
		return v, e
	}
	s.Stderr = io.Discard
	if e = s.RequestPty("xterm", 100, 400, nil); e != nil {
		return v, e
	}
	if e = s.Shell(); e != nil {
		return v, e
	}
	if _, e = readPrompt(out, "Opt>"); e != nil {
		return v, e
	}
	pages, total := 1, 0
	for page := 1; page <= pages; page++ {
		cmd := "h\r"
		if page > 1 {
			cmd = "n\r"
		}
		if _, e = io.WriteString(in, cmd); e != nil {
			return v, e
		}
		text, e := readPrompt(out, "[Host]>")
		if e != nil {
			return v, e
		}
		rows, p, count, e := parsePage(text, page)
		if e != nil {
			return v, e
		}
		if page > 1 && (pages != p || total != count) {
			return v, errFormat
		}
		pages, total = p, count
		v.Hosts = append(v.Hosts, rows...)
	}
	if len(v.Hosts) != total {
		return v, errFormat
	}
	for i, h := range v.Hosts {
		for a, t := range c.Targets {
			if t.Address == h.Address && ident.MatchString(a) {
				v.Hosts[i].Aliases = append(v.Hosts[i].Aliases, a)
			}
		}
		sort.Strings(v.Hosts[i].Aliases)
	}
	v.Synced = time.Now().UTC().Format(time.RFC3339)
	return v, nil
}
func resolve(c Config, v Inventory, name, account string) (Target, error) {
	t, local := c.Targets[name]
	if local && uuid.MatchString(t.Address) && valid(t) && account == "" {
		return t, nil
	}
	var hits []Host
	for _, h := range v.Hosts {
		if (local && t.Address == h.Address) || (!local && (name == h.Name || name == h.Address)) {
			hits = append(hits, h)
		}
	}
	if len(hits) != 1 {
		return Target{}, errors.New("授权主机不存在或匹配不唯一，请运行 jms asset list")
	}
	ip, e := netip.ParseAddr(hits[0].Address)
	if e != nil || !ip.Is4() {
		return Target{}, errors.New("仅支持 IPv4 或已登记的 UUID")
	}
	if local && account != "" && account != t.Account {
		return Target{}, errors.New("本地别名已绑定其他账号")
	}
	if !local {
		if account == "" && len(hits[0].Aliases) == 1 {
			account = c.Targets[hits[0].Aliases[0]].Account
		}
		t = Target{hits[0].Address, account}
	}
	if !valid(t) || !ident.MatchString(name) {
		return Target{}, errors.New("请用 IPv4 或英文主机名，并指定 --account 授权账号")
	}
	return t, nil
}
func assetsResult(ctx context.Context, c Config, k ssh.Signer) Result {
	inv, e := discover(ctx, c, k)
	if e != nil {
		return Result{Status: "sync_error", Exit: 8, Err: e.Error()}
	}
	b, e := json.Marshal(inv)
	if e != nil || len(b) > 1<<20 {
		return Result{Status: "sync_error", Exit: 8, Err: "资产清单过大"}
	}
	return Result{Status: "ok", Out: string(b)}
}
