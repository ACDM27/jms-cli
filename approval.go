package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

type ApprovalPolicy struct {
	Definition string
	Widget     string
	Approvers  []string
	Services   map[string]string
}
type Instance struct {
	Definition string `json:"approval_code"`
	ID         string `json:"instance_code"`
	Owner      string `json:"open_id"`
	Status     string `json:"status"`
	Form       string `json:"form"`
	Started    string `json:"start_time"`
	Tasks      []struct {
		Open   string `json:"open_id"`
		Status string `json:"status"`
		Ended  string `json:"end_time"`
	} `json:"task_list"`
}
type Field struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

var unitName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,60}\.service$`)
var instanceName = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,100}$`)

type Ticket struct {
	Code, Alias, Service, Owner, Nonce string
	At                                 time.Time
}

func (p Policy) managed(alias, service string) bool {
	a := p.Approval
	t, ok := p.Targets[alias]
	return ok && valid(t) && t.Account != "root" && unitName.MatchString(service) && a.Services[alias] == service && instanceName.MatchString(a.Definition) && a.Widget != "" && len(a.Approvers) > 0
}
func (p Policy) text(t Ticket) string {
	x := p.Targets[t.Alias]
	return fmt.Sprintf("JMS3.1 | %s | %s | %s@%s | restart %s | %s | %s", p.User, t.Alias, x.Account, x.Address, t.Service, t.At.UTC().Format(time.RFC3339), t.Nonce)
}
func (p Policy) authorized(t Ticket, i Instance, who Identity, now time.Time) bool {
	if !p.managed(t.Alias, t.Service) || !p.Expires.After(now) || !instanceName.MatchString(t.Code) || i.ID != t.Code || i.Definition != p.Approval.Definition || i.Status != "APPROVED" || i.Owner != who.Open || t.Owner != who.Open || who.Open == "" || who.subject() != p.Subject || t.At.After(now) || now.Sub(t.At) > 15*time.Minute {
		return false
	}
	var fields []Field
	if json.Unmarshal([]byte(i.Form), &fields) != nil || len(fields) != 1 || fields[0] != (Field{p.Approval.Widget, "input", p.text(t)}) {
		return false
	}
	start, e := strconv.ParseInt(i.Started, 10, 64)
	if e != nil || start < t.At.Add(-30*time.Second).UnixMilli() || start > now.UnixMilli() {
		return false
	}
	yes := false
	for _, task := range i.Tasks {
		if task.Status != "APPROVED" {
			continue
		}
		end, e := strconv.ParseInt(task.Ended, 10, 64)
		if e != nil || end < start || end > now.UnixMilli() || task.Open == "" || task.Open == who.Open {
			return false
		}
		for _, person := range p.Approval.Approvers {
			if person == task.Open {
				yes = true
			}
		}
	}
	return yes
}
func (p Policy) request(ctx context.Context, who Identity, alias, service string) (Ticket, error) {
	if !p.managed(alias, service) {
		return Ticket{}, errors.New("未配置该目标的专用飞书审批与服务权限，已拒绝")
	}
	t := Ticket{Alias: alias, Service: service, Owner: who.Open, Nonce: rand.Text(), At: time.Now().UTC()}
	form, _ := json.Marshal([]Field{{p.Approval.Widget, "input", p.text(t)}})
	body := map[string]any{"approval_code": p.Approval.Definition, "open_id": who.Open, "form": string(form), "uuid": t.Nonce}
	var out Instance
	e := p.api(ctx, "bot", "POST", "/open-apis/approval/v4/instances", body, &out)
	if e != nil || !instanceName.MatchString(out.ID) {
		return Ticket{}, errors.New("未获得有效审批实例；请在飞书核实，不要自动重试")
	}
	t.Code = out.ID
	save(filepath.Join(dir, "ticket-"+t.Code+".json"), t)
	return t, nil
}
func checkTicket(ctx context.Context, p Policy, who Identity, id, alias string) (Ticket, error) {
	var t Ticket
	denied := errors.New("审批不存在、未通过、过期或不匹配")
	if !instanceName.MatchString(id) {
		return t, denied
	}
	b, e := os.ReadFile(filepath.Join(dir, "ticket-"+id+".json"))
	if e != nil || json.Unmarshal(b, &t) != nil || t.Code != id || alias != t.Alias || !p.managed(alias, t.Service) {
		return t, denied
	}
	var i Instance
	e = p.api(ctx, "bot", "GET", "/open-apis/approval/v4/instances/"+id, nil, &i)
	if e != nil || !p.authorized(t, i, who, time.Now()) {
		return t, denied
	}
	return t, nil
}
func consume(id string) error {
	if !instanceName.MatchString(id) {
		return errors.New("无效审批")
	}
	f, e := os.OpenFile(filepath.Join(dir, "used-"+id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return errors.New("审批已使用或无法写入执行记录")
	}
	defer f.Close()
	if _, e = f.WriteString(time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		return e
	}
	return f.Sync()
}
