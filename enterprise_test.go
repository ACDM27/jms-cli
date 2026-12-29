package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestSignedPolicy(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := verificationKey
	defer func() { verificationKey = old }()
	verificationKey = base64.StdEncoding.EncodeToString(pub)
	exe, _ := os.Executable()
	p := Policy{Version: "jms-3.1", User: "demo", Subject: digest([]byte("id")), Lark: exe, LarkHash: digest(nil), Read: []string{"hostname"}, Expires: time.Now().Add(time.Hour), Targets: map[string]Target{"a": {"192.0.2.1", "jmsai_demo"}}}
	test := func(accept bool) {
		t.Helper()
		b, _ := json.Marshal(p)
		sig := ed25519.Sign(priv, b)
		if _, e := verifiedPolicy(b, sig); (e == nil) != accept {
			t.Fatal(e)
		}
		if _, e := verifiedPolicy(append(b, 32), sig); e == nil {
			t.Fatal("unsigned modification")
		}
	}
	test(true)
	if p.allows("a", p.Targets["a"], "docker ps") || p.allows("b", p.Targets["a"], "hostname") {
		t.Fatal("out of policy")
	}
	p.Targets["a"] = Target{"192.0.2.1", "root"}
	test(false)
	p.Targets["a"] = Target{"192.0.2.1", "jmsai_demo"}
	p.Expires = time.Now().Add(-time.Minute)
	test(false)
}
func TestApproval(t *testing.T) {
	now := time.Now()
	who := Identity{"tenant", "union", "requester"}
	p := Policy{User: "demo", Subject: who.subject(), Targets: map[string]Target{"lab": {"192.0.2.5", "jmsai_demo"}}, Expires: now.Add(time.Hour)}
	ticket := Ticket{"instance-demo", "lab", "example.service", who.Open, "challenge", now.Add(-time.Minute)}
	if p.managed(ticket.Alias, ticket.Service) {
		t.Fatal("no workflow")
	}
	p.Approval = ApprovalPolicy{"definition-demo", "description", []string{"approver"}, map[string]string{"lab": "example.service"}}
	form, _ := json.Marshal([]Field{{p.Approval.Widget, "input", p.text(ticket)}})
	i := Instance{Definition: p.Approval.Definition, ID: ticket.Code, Owner: who.Open, Status: "APPROVED", Form: string(form), Started: strconv.FormatInt(ticket.At.UnixMilli(), 10)}
	check(json.Unmarshal([]byte(`[{"open_id":"approver","status":"APPROVED","end_time":"`+strconv.FormatInt(now.UnixMilli(), 10)+`"}]`), &i.Tasks))
	if !p.authorized(ticket, i, who, now) {
		t.Fatal("fixture")
	}
	for _, s := range []string{"PENDING", "CANCELED", "REJECTED", "DELETED"} {
		bad := i
		bad.Status = s
		if p.authorized(ticket, bad, who, now) {
			t.Fatal(s)
		}
	}
	bad := i
	bad.Form = "[]"
	if p.authorized(ticket, bad, who, now) || p.authorized(ticket, i, who, now.Add(16*time.Minute)) {
		t.Fatal("tamper/expiry")
	}
	bad = i
	bad.ID = "different-id"
	if p.authorized(ticket, bad, who, now) {
		t.Fatal("wrong instance")
	}
	i.Tasks[0].Open = who.Open
	p.Approval.Approvers = []string{who.Open}
	if p.authorized(ticket, i, who, now) {
		t.Fatal("self approval")
	}
	testDir(t)
	if consume(ticket.Code) != nil || consume(ticket.Code) == nil {
		t.Fatal("replay")
	}
}
func TestAuditFailsClosed(t *testing.T) {
	testDir(t)
	check(os.Mkdir(auditFile(), 0700))
	called := false
	r := logged(Event{}, func() Result { called = true; return Result{} })
	if called || r.Exit == 0 {
		t.Fatal("audit bypass")
	}
}
