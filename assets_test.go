package main

import (
	"context"
	"strings"
	"testing"
)

func TestHostPages(t *testing.T) {
	zh := "ID | 名称 | 地址 | 平台 | 组织 | 备注\n---+---\n1 | node | 192.0.2.1 | Linux | Default | a|b\n页码：1，每页行数：92，总页数：1，总数量：1\n[Host]> "
	v, e := readPrompt(strings.NewReader("\x1b[32m"+zh), "[Host]>")
	if e != nil {
		t.Fatal(e)
	}
	h, p, n, e := parsePage(v, 1)
	if e != nil || p != 1 || n != 1 || h[0].Name != "node" {
		t.Fatal(h, p, n, e)
	}
	en := "ID | Name | Address | Platform\n1 | node | 192.0.2.2 | Linux\nPage: 2, Count: 1, Total Page: 2, Total Count: 2"
	if _, p, n, e = parsePage(en, 2); e != nil || p != 2 || n != 2 {
		t.Fatal(p, n, e)
	}
	for _, bad := range []string{en, "", strings.Replace(zh, "地址", "组织", 1), strings.Replace(zh, "总数量：1", "总数量：0", 1)} {
		if _, _, _, e = parsePage(bad, 1); e == nil {
			t.Fatal(bad)
		}
	}
	if h, _, _, e = parsePage("没有资产\n[Host]> ", 1); e != nil || len(h) != 0 {
		t.Fatal(e)
	}
}
func TestResolve(t *testing.T) {
	c := Config{"alice", map[string]Target{"lab": {"192.0.2.3", "ops"}}}
	h := Host{"host", "192.0.2.3", "Linux", []string{"lab"}}
	v := Inventory{Hosts: []Host{h}}
	for _, name := range []string{"lab", "host", "192.0.2.3"} {
		x, e := resolve(c, v, name, "")
		if e != nil || x != c.Targets["lab"] {
			t.Fatal(x, e)
		}
	}
	if _, e := resolve(c, Inventory{}, "lab", ""); e == nil {
		t.Fatal("stale alias")
	}
	if _, e := resolve(c, v, "lab", "admin"); e == nil {
		t.Fatal("rebound account")
	}
	v.Hosts = append(v.Hosts, h)
	if _, e := resolve(c, v, "lab", ""); e == nil {
		t.Fatal("ambiguous")
	}
	v.Hosts = []Host{{Name: "new", Address: "192.0.2.4"}}
	if _, e := resolve(c, v, "new", ""); e == nil {
		t.Fatal("implicit account")
	}
	if x, e := resolve(c, v, "new", "ops"); e != nil || x.Account != "ops" {
		t.Fatal(e)
	}
}
func TestMCPPolicy(t *testing.T) {
	testDir(t)
	if _, e := runMCP(context.Background(), Request{"lab", "hostname; uptime", 5}); e == nil {
		t.Fatal("unexpected command")
	}
}
