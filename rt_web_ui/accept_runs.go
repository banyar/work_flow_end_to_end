package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Runners for the cases that can be driven from outside. Each one creates
// its own RT ticket (or synthetic rows it deletes afterwards), so cases do
// not depend on each other or on the 24-hour rule.

// start creates a ticket and submits a criteria sample to the API.
func start(t *T, criteria string, sets ...string) (uint64, string, time.Time) {
	tk := t.NewTicket(criteria)
	t0 := time.Now()
	return tk, t.Admitted(t.Submit(criteria, tk, sets...)), t0
}

// checkCompletedOnce asserts the RT side of a finished run: the run reached
// ticket-completed, RT holds the run's target queue, and exactly one
// automation comment with this run's marker exists.
func checkCompletedOnce(t *T, tk uint64, r runRow) {
	t.Check(r.TicketCompleted(), "run ended %s (TICKET_COMPLETED expected) %s", r.State, r.Reason)
	proveChain(t, r)
	rt := t.Ticket(tk)
	t.Check(r.TargetQueue != "" && rt.Queue == r.TargetQueue, "RT queue %q = run target_queue %q", rt.Queue, r.TargetQueue)
	n := t.CommentCount(tk, runMarker(r.RunID))
	t.Check(n == 1, "RT has %d automation comment(s) with this run's marker (1 expected)", n)
}

// proveChain checks each system's own record of a run that went all the
// way: the API fetched the CPE, evaluated and published; rtutil consumed the
// Kafka message (so Kafka carried it) and updated RT; for a remote-resolved
// run rtutil also started BCS. Only events the owning component wrote count.
func proveChain(t *T, r runRow) {
	evs := t.Events(r.RunID)
	t.Proved(evs, compAPI, "api_received", "node_red_fetch_started", "workflow_evaluated", "kafka_published")
	t.Proved(evs, compRtutil, "kafka_consumed", "rt_status_updated", "rt_comment_added", "rt_updated")
	if r.RemoteResolved.Valid && r.RemoteResolved.Bool {
		t.Proved(evs, compRtutil, "bcs_update_started")
		n := countBy(evs, compRtutil, "bcs_job_queued") + countBy(evs, compRtutil, "bcs_update_failed")
		t.Check(n >= 1, "rtutil recorded the BCS answer itself (bcs_job_queued / bcs_update_failed · %d event(s))", n)
	}
}

// ---------------------------------------------------------------------------
// 1. Admission

func caseADM01(t *T) {
	tk, run, t0 := start(t, "11_bcs_success")
	t.Run(run) // Fatal if missing
	t.Pass("durable run row exists when the 202 arrives")
	r := t.WaitDone(run)
	checkCompletedOnce(t, tk, r)
	t.Check(r.RemoteResolved.Valid && r.RemoteResolved.Bool, "is_remote_resolved = 1")
	t.Check(r.BCSJob != "", "BCS job reference stored (%q)", r.BCSJob)
	n := t.BCSStarts(r.CPEID, t0)
	t.Check(n == 1, "Peppermint mock received %d BCS start request(s) for %s (1 expected)", n, r.CPEID)
	evs := t.Events(run)
	t.Check(countBy(evs, compRtutil, "kafka_consumed") == 1, "rtutil consumed %d Kafka message(s) for the run (one logical Kafka result)", countBy(evs, compRtutil, "kafka_consumed"))
	t.Check(r.State == "TICKET_COMPLETED" && !r.BCSSuccess.Valid,
		"before the BCS result: RT done, BCS still open (%s, is_bcs_success %v)", r.State, nullBool(r.BCSSuccess))

	t.Log("— CPEMS reports the BCS job succeeded (webhook)")
	code, _ := t.SendBCSWebhook(r, bcsResult{Status: "succeeded_new_channel", Before: 11, After: 6})
	t.Check(code == http.StatusOK, "webhook accepted (HTTP %d)", code)
	r = t.Run(run)
	t.Check(r.BCSSuccess.Valid && r.BCSSuccess.Bool, "BCS confirmation recorded separately: is_bcs_success = %s · %q", nullBool(r.BCSSuccess), r.BCSMessage)
	t.Check(r.BeforeChannel.Int64 == 11 && r.TargetChannel.Int64 == 6, "channel change stored: %d → %d", r.BeforeChannel.Int64, r.TargetChannel.Int64)
	t.Check(r.State == "FULLY_COMPLETED", "run moved to FULLY_COMPLETED (%s)", r.State)

	t.Log("— the same webhook again (CPEMS retry)")
	code, _ = t.SendBCSWebhook(r, bcsResult{Status: "succeeded_new_channel", Before: 11, After: 6})
	evs = t.Events(run)
	t.Check(code == http.StatusOK && countBy(evs, compWebhook, "bcs_update_succeeded") == 1,
		"duplicate answered 200 and the API webhook recorded it once (HTTP %d, %d bcs_update_succeeded by %s)", code, countBy(evs, compWebhook, "bcs_update_succeeded"), compWebhook)
	t.Check(t.CommentCount(tk, runMarker(run)) == 1, "still one automation comment")
	t.Warn("service verification has no record — NOC verifies by hand this release (OUT-03)")
}

// nullBool prints a nullable flag as 1 / 0 / NULL.
func nullBool(b sql.NullBool) string {
	switch {
	case !b.Valid:
		return "NULL"
	case b.Bool:
		return "1"
	}
	return "0"
}

func caseADM02(t *T) {
	tk, run, t0 := start(t, "30_transferred_ca1_broken")
	r := t.WaitDone(run)
	checkCompletedOnce(t, tk, r)
	t.Check(r.RemoteResolved.Valid && !r.RemoteResolved.Bool, "is_remote_resolved = 0")
	t.Check(r.BCSJob == "" && !r.BCSSuccess.Valid, "no BCS job and no BCS result (BCS not required)")
	n := t.BCSStarts(r.CPEID, t0)
	t.Check(n == 0, "Peppermint mock received %d BCS request(s) (0 expected)", n)

	t.Log("— RT got the status rtutil decides and the workflow's message")
	d := t.Decision(run)
	rt := t.Ticket(tk)
	// AC36: the workflow sends no status; rtutil decides it. A routing
	// decision moves a New ticket to In_Progress and leaves any other status.
	t.Check(d.Status == "", "the workflow's decision carries no status (%q): rtutil decides it", d.Status)
	t.Check(sameStatus(rt.Status, "In_Progress"), "RT status %q = In_Progress (the ticket was New; a routing decision keeps it in progress)", rt.Status)
	got, want := plainText(t.CommentText(tk, runMarker(run))), plainText(d.Comment)
	t.Check(want != "" && got == want, "RT comment = the workflow's message\n   RT:       %q\n   workflow: %q", got, want)

	t.Log("— the report shows the RT result and BCS as not required")
	base := "http://" + reportAddr(defaultReportDir)
	it, err := reportFind(t.ctx, base, "no_bcs_needed", run)
	if err != nil {
		t.Skip("pipeline_report at %s: %v", base, err)
	}
	t.Check(it != nil, "the run is in the report's \"No channel change needed\" list")
	if it != nil {
		t.Check(it.CurrentState == r.State && it.TargetQueue == r.TargetQueue,
			"report shows the RT result: %s · queue %q (run: %s · %q)", it.CurrentState, it.TargetQueue, r.State, r.TargetQueue)
		t.Check(it.IsRemoteResolved != nil && !*it.IsRemoteResolved && it.IsBCSSuccess == nil && it.BCSJobID == "",
			"report shows BCS as not required: is_remote_resolved %s, is_bcs_success %s, bcs_job_id %q",
			boolPtr(it.IsRemoteResolved), boolPtr(it.IsBCSSuccess), it.BCSJobID)
	}
	in, _ := reportHas(t.ctx, base, "transferred", run)
	t.Check(in, "the run is in the report's \"Transferred\" list (left the NOC queue)")
}

// sameStatus compares RT statuses the way people write them: "In Progress",
// "In_Progress" and "in_progress" are one status.
func sameStatus(a, b string) bool {
	norm := strings.NewReplacer(" ", "_", "-", "_")
	return strings.EqualFold(norm.Replace(strings.TrimSpace(a)), norm.Replace(strings.TrimSpace(b)))
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// plainText is a comment's text without the run marker or HTML tags, with
// entities decoded and spaces collapsed.
func plainText(s string) string {
	s = html.UnescapeString(htmlTag.ReplaceAllString(s, " "))
	return strings.Join(strings.Fields(s), " ")
}

func boolPtr(b *bool) string {
	if b == nil {
		return "NULL"
	}
	if *b {
		return "1"
	}
	return "0"
}

// gateCase is one invalid eligibility gate: the criteria sample (plus field
// overrides) that fails only that gate, and the RT-side gate event expected.
type gateCase struct {
	sub, title string // sub-case suffix (ADM-03a …) and Burmese title
	criteria   string
	sets       []string
	event      string
}

// specGates are the five invalid gates ADM-03 names, one sub-case each.
var specGates = []gateCase{
	{"a", "CPE ID မပါ", "02_not_eligible_cpe_missing", nil, EventCPEOrLocalServiceMissing},
	{"b", "Local Service ID မပါ", "30_transferred_ca1_broken", []string{"custom_fields.local_service_id="}, EventCPEOrLocalServiceMissing},
	{"c", "OPI site code ပါနေ", "03_not_eligible_opi", nil, EventOPICustomerExcluded},
	{"d", "ခွင့်မပြုတဲ့ service type", "04_not_eligible_service_type", nil, EventServiceTypeNotEligible},
	{"e", "ခွင့်မပြုတဲ့ ticket status", "05_not_eligible_ticket_status", nil, EventTicketStatusNotAllowed},
}

// queueGate is not in ADM-03's list (the RT side checks the queue before it
// calls the API), but V2-01 asks the API to apply the same rule set.
var queueGate = gateCase{"", "NOC queue မဟုတ်", "01_not_eligible_queue", nil, EventNotInNOCQueue}

// label names a gate sample in step messages.
func (g gateCase) label() string {
	if len(g.sets) == 0 {
		return g.criteria
	}
	return g.criteria + " + " + strings.Join(g.sets, " ")
}

// checkGate runs one invalid gate. Pass / fail comes from the API's own
// record only; rt_web_ui's gate verdict (what the RT side would do before
// calling the API) is logged for comparison and never decides the result.
func checkGate(t *T, g gateCase) {
	p, err := readPayload(filepath.Join(t.env.dir, g.criteria+".json"))
	if err != nil {
		t.Fatal("%v", err)
	}
	for _, set := range g.sets {
		if err := p.Set(set); err != nil {
			t.Fatal("%s: %v", set, err)
		}
	}
	got := CheckEligibility(t.env.cfg, p)
	t.Log("info only — rt_web_ui's own gate would say %s for %s (not part of the result)", gateEvent(got), g.label())
	apiRejects(t, g.criteria, g.sets...)
}

// gateRunner is the runner of one ADM-03 sub-case.
func gateRunner(g gateCase) func(*T) {
	return func(t *T) { checkGate(t, g) }
}

// apiRejects submits a gate sample straight to the API on a fresh ticket
// (a shared ticket would be locked by any sample the API admits, and the
// later samples would only get "202, no run_id" without being evaluated)
// and checks it is refused with a reason and no automation effect.
func apiRejects(t *T, sample string, sets ...string) {
	tk := t.NewTicket(sample)
	a := t.Submit(sample, tk, sets...)
	criteria := gateCase{criteria: sample, sets: sets}.label() // for messages
	switch {
	case a.Status >= 500:
		t.Fail("%s: API answered %d — a failed rule must not look like an API outage", criteria, a.Status)
		return
	case a.Status >= 400:
		t.Pass("%s: API rejected it up front (HTTP %d %s)", criteria, a.Status, a.Message)
	case a.RunID == "":
		t.Fail("%s: HTTP %d without run_id — suppressed (active run / cooldown), the rule was not evaluated", criteria, a.Status)
		return
	default:
		// Stop waiting once the run is past the rules: a gate the API does
		// not apply shows up as WORKFLOW_EVALUATED / PUBLISHED, not a timeout.
		r := t.WaitRun(a.RunID, time.Minute, "finished or past the rules", func(r runRow) bool {
			return r.Done() || (r.State != "" && r.State != "RECEIVED" && r.State != "FETCHING_CPE_STATUS")
		})
		if !r.Done() {
			t.Fail("%s: the API does not apply this rule — the run passed it and went on to %s (target_queue %q); rtutil may now change RT ticket #%d",
				criteria, r.State, r.TargetQueue, tk)
			return
		}
		t.Check(r.State == "NOT_ELIGIBLE" && r.Reason != "", "%s: %s · reason %q", criteria, r.State, r.Reason)
		evs := t.Events(a.RunID)
		ne := 0
		for _, e := range evs {
			if e.Component == compAPI && e.To == "NOT_ELIGIBLE" {
				ne++
			}
		}
		t.Check(ne == 1, "%s: the API itself recorded NOT_ELIGIBLE (%d event(s) by %s)", criteria, ne, compAPI)
		t.Check(countBy(evs, compAPI, "node_red_fetch_started") == 0, "%s: no Node-RED call (API recorded no node_red_fetch_started)", criteria)
		t.Check(countBy(evs, compAPI, "kafka_published") == 0, "%s: nothing published to Kafka (API recorded no kafka_published)", criteria)
		t.Check(countComponent(evs, compRtutil) == 0, "%s: rtutil never touched the run (%d rtutil event(s))", criteria, countComponent(evs, compRtutil))
	}
	rt := t.Ticket(tk)
	t.Check(rt.Queue == t.env.cfg.NOCQueue && rt.Status == "new", "%s: RT ticket #%d untouched (%s / %s)", criteria, tk, rt.Queue, rt.Status)
}

func caseADM03(t *T) {
	for _, g := range specGates {
		t.Log("— %s", g.title)
		checkGate(t, g)
	}

	t.Log("positive controls: service type G2 Net + status In_Progress")
	_, run, _ := start(t, "30_transferred_ca1_broken", "custom_fields.service_type=G2 Net", "status=In_Progress")
	r := t.WaitRun(run, 2*time.Minute, "past the rules", func(r runRow) bool {
		return r.State != "" && r.State != "RECEIVED" && r.State != "FETCHING_CPE_STATUS"
	})
	t.Check(r.State != "NOT_ELIGIBLE", "accepted service type / status alias passes the rules (%s)", r.State)
}

func gateEvent(g *GateFailure) string {
	if g == nil {
		return "none"
	}
	return g.Event
}

func caseADM04(t *T) {
	sets := []string{"queue=Customer Support"} // + cpe missing in the sample
	p, _ := readPayload(t.env.dir + "/02_not_eligible_cpe_missing.json")
	for _, s := range sets {
		p.Set(s)
	}
	g := CheckEligibility(t.env.cfg, p)
	t.Log("info only — rt_web_ui's own gate order would pick %s (not part of the result; the API decides below)", gateEvent(g))

	tk := t.NewTicket("two rules")
	var reasons []string
	for i := 0; i < 2; i++ {
		a := t.Submit("02_not_eligible_cpe_missing", tk, sets...)
		if a.RunID == "" {
			reasons = append(reasons, fmt.Sprintf("HTTP %d %s", a.Status, a.Message))
			continue
		}
		reasons = append(reasons, t.WaitRun(a.RunID, time.Minute, "finished", runRow.Done).Reason)
	}
	t.Check(reasons[0] == reasons[1], "API is deterministic: same reason twice (%q)", reasons[0])

	t.Log("malformed field: cpe_id with '-'")
	tk2 := t.NewTicket("malformed cpe")
	a := t.Submit("30_transferred_ca1_broken", tk2, "custom_fields.cpe_id=CRIT-30")
	if a.RunID == "" {
		t.Check(a.Status == http.StatusBadRequest, "malformed cpe_id rejected up front (HTTP %d)", a.Status)
		return
	}
	r := t.WaitRun(a.RunID, time.Minute, "finished", runRow.Done)
	t.Check(!r.TicketCompleted() && r.Reason != "", "malformed cpe_id → %s · reason %q", r.State, r.Reason)
	evs := t.Events(a.RunID)
	t.Check(countBy(evs, compAPI, "kafka_published") == 0 && countComponent(evs, compRtutil) == 0,
		"malformed cpe_id never reached Kafka / rtutil (API kafka_published %d, rtutil events %d)", countBy(evs, compAPI, "kafka_published"), countComponent(evs, compRtutil))
}

func caseADM07(t *T) {
	tk := t.NewTicket("concurrent")
	t0 := time.Now()
	var wg sync.WaitGroup
	res := make([]admission, 2)
	for i := range res {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = t.Submit("30_transferred_ca1_broken", tk)
		}()
	}
	wg.Wait()
	admitted := 0
	for _, a := range res {
		if a.RunID != "" {
			admitted++
		}
	}
	t.Check(admitted == 1, "%d of 2 concurrent requests got a run_id (1 expected)", admitted)
	active := 0
	for _, r := range t.RunsForTicket(tk, t0) {
		if !r.Done() {
			active++
		}
	}
	t.Check(active <= 1, "%d active run(s) for the ticket (at most 1)", active)
	t.Warn("the losing request gets 202 without run_id — the same answer as cooldown (see V2-02)")
}

// seedRun inserts a finished run for the case's own ticket, with times moved
// back by ago, and deletes it when the case ends.
func seedRun(t *T, tk uint64, state string, ago time.Duration) string {
	id := newRunID()
	at := time.Now().Add(-ago)
	t.Exec(`INSERT INTO pipeline_runs (run_id, ticket_id, current_state, last_state_reason, created_at, updated_at, completed_at)
		VALUES (?, ?, ?, 'seeded by rt_web_ui acceptance', ?, ?, ?)`, id, tk, state, at, at, at)
	t.Defer(func() { t.env.db.Exec(`DELETE FROM pipeline_runs WHERE run_id = ?`, id) })
	t.Log("seeded %s run %s… for #%d, finished %s ago", state, id[:8], tk, ago)
	return id
}

func caseADM09(t *T) {
	const window = 24 * time.Hour
	tk := t.NewTicket("cooldown")
	seedRun(t, tk, "TICKET_COMPLETED", window-2*time.Minute)

	a := t.Submit("30_transferred_ca1_broken", tk)
	t.Suppressed(a, "just before 24 h")
	var processed []string
	for _, r := range t.RunsForTicket(tk, time.Now().Add(-time.Minute)) {
		if r.State == "ALREADY_PROCESSED" {
			processed = append(processed, r.RunID)
		}
	}
	t.Check(len(processed) == 1, "one ALREADY_PROCESSED record for the suppressed request (%d)", len(processed))

	t.Log("move the real run past 24 h; the ALREADY_PROCESSED record stays recent")
	t.Exec(`UPDATE pipeline_runs SET created_at = created_at - INTERVAL 4 MINUTE, completed_at = completed_at - INTERVAL 4 MINUTE,
		updated_at = updated_at - INTERVAL 4 MINUTE WHERE ticket_id = ? AND current_state = 'TICKET_COMPLETED'`, tk)
	a = t.Submit("30_transferred_ca1_broken", tk)
	if !t.Check(a.RunID != "", "just after 24 h: admitted — an ALREADY_PROCESSED record must not extend the window (run_id %q)", a.RunID) {
		blockedBy(t, tk)

		t.Log("move the ALREADY_PROCESSED records past 24 h too")
		// Go's clock, not the DB's NOW(): pipeline_runs holds the API's local
		// time (loc=Local) and the DB session runs in UTC.
		past := time.Now().Add(-25 * time.Hour)
		t.Exec(`UPDATE pipeline_runs SET created_at = ?, updated_at = ?, completed_at = ?
		WHERE ticket_id = ? AND current_state = 'ALREADY_PROCESSED'`, past, past, past, tk)
		a = t.Submit("30_transferred_ca1_broken", tk)
		t.Check(a.RunID != "", "with every record past 24 h the ticket is admitted (run_id %q)", a.RunID)
	}

	tk2 := t.NewTicket("cooldown not eligible")
	seedRun(t, tk2, "NOT_ELIGIBLE", time.Hour)
	a = t.Submit("30_transferred_ca1_broken", tk2)
	t.Check(a.RunID != "", "a NOT_ELIGIBLE attempt 1 h ago does not start the cooldown (run_id %q)", a.RunID)
	t.Warn("the cutoff second itself is not tested here (needs a controllable clock); rtdatacore's unit test checks the query's >= and the states it leaves out")
}

// blockedBy logs which run turned the ticket away: the newest
// ALREADY_PROCESSED record names it in "… by run <id>;".
func blockedBy(t *T, tk uint64) {
	var reason string
	t.env.db.QueryRowContext(t.ctx, `SELECT COALESCE(last_state_reason, '') FROM pipeline_runs
		WHERE ticket_id = ? AND current_state = 'ALREADY_PROCESSED' ORDER BY id DESC LIMIT 1`, tk).Scan(&reason)
	_, after, ok := strings.Cut(reason, "by run ")
	if !ok {
		return
	}
	id := strings.TrimSuffix(strings.TrimSpace(after), ";")
	r := t.Run(id)
	why := "the real run"
	if r.State == "ALREADY_PROCESSED" {
		why = "an ALREADY_PROCESSED record restarted the 24 h window (rtdatacore FindProcessedRunSince leaves out only NOT_ELIGIBLE)"
	}
	t.Log("turned away by run %s… in state %s — %s", id[:min(8, len(id))], r.State, why)
}

func caseADM11(t *T) {
	t.Log("— (a) CRIT30: the fetch works → the evaluated result and its evidence are stored")
	mock := mockCPE(t, "CRIT30")
	_, run, _ := start(t, "30_transferred_ca1_broken")
	r := t.WaitRun(run, 2*time.Minute, "past the workflow", func(r runRow) bool {
		return r.Done() || (r.State != "" && r.State != "RECEIVED" && r.State != "FETCHING_CPE_STATUS")
	})
	t.Check(r.State != "CPE_NOT_FOUND" && r.State != "FAILED_PERMANENT", "fetch succeeded → run moved on (%s)", r.State)
	var nodeRedCA1, decisionQueue, ca1, olt string
	t.env.db.QueryRowContext(t.ctx, `
		SELECT COALESCE(JSON_UNQUOTE(JSON_EXTRACT(e.detail, '$.node_red_response.data.ca1.name')), ''),
		       COALESCE(JSON_UNQUOTE(JSON_EXTRACT(e.detail, '$.workflow_decision.target_queue')), ''),
		       COALESCE(p.ca1, ''), COALESCE(p.olt_hostname, '')
		FROM pipeline_run_events e JOIN pipeline_runs p ON p.run_id = e.run_id
		WHERE e.run_id = ? AND e.event = 'workflow_evaluated' AND e.component = ?
		ORDER BY e.id LIMIT 1`, run, compAPI).Scan(&nodeRedCA1, &decisionQueue, &ca1, &olt)
	t.Check(nodeRedCA1 != "" && nodeRedCA1 == mock.CA1,
		"evidence: workflow_evaluated detail keeps the Node-RED response (ca1 %q, mock %q)", nodeRedCA1, mock.CA1)
	t.Check(decisionQueue != "", "evaluated result: workflow_evaluated detail keeps the decision (target_queue %q)", decisionQueue)
	t.Check(ca1 == mock.CA1 && olt == mock.OLT,
		"evidence columns: pipeline_runs ca1 %q / olt_hostname %q = mock %q / %q", ca1, olt, mock.CA1, mock.OLT)

	t.Log("— (b) CRIT40: Node-RED confirms the CPE does not exist")
	_, run, t0 := start(t, "40_cpe_not_found")
	r = t.WaitRun(run, 2*time.Minute, "finished", runRow.Done)
	t.Check(r.State == "CPE_NOT_FOUND", "confirmed missing CPE → %s", r.State)
	evs := t.Events(run)
	t.Proved(evs, compAPI, "api_received", "node_red_fetch_started")
	noResult(t, evs)
	t.Check(t.BCSStarts(r.CPEID, t0) == 0, "no BCS request")

	t.Log("— (c) CRIT42: Node-RED answers after 35 s, past NODE_RED_TIMEOUT")
	timeout := t.nocInt("NODE_RED_TIMEOUT", 30)
	tries := t.nocInt("NODE_RED_MAX_RETRIES", 3)
	if timeout >= 35 {
		t.Skip("NODE_RED_TIMEOUT=%d s in %s — the CRIT42 mock answers after 35 s, so it would not time out", timeout, t.env.nocEnv)
	}
	_, run, t0 = start(t, "42_node_red_timeout")
	wait := time.Duration(tries*timeout)*time.Second + time.Duration(tries)*time.Duration(t.nocInt("NODE_RED_RETRY_DELAY_MS", 1000))*time.Millisecond + 30*time.Second
	t.Log("%d tries × %d s timeout — waiting up to %s", tries, timeout, wait.Round(time.Second))
	var retries int
	if t.nocBool("RETRY_WORKER_ENABLED") {
		r = t.WaitRun(run, wait, "retry scheduled", func(r runRow) bool { return r.Done() || r.State == "CPE_FETCH_RETRY_SCHEDULED" })
		t.Check(r.State == "CPE_FETCH_RETRY_SCHEDULED", "timeout → retry path: %s", r.State)
		t.env.db.QueryRowContext(t.ctx, `SELECT COUNT(*) FROM retry_jobs WHERE run_id = ?`, run).Scan(&retries)
		t.Check(retries == 1, "%d retry job(s) queued (1 with retries on)", retries)
	} else {
		r = t.WaitRun(run, wait, "finished", runRow.Done)
		t.Check(r.State == "FAILED_PERMANENT", "timeout with retries off → manual-check state %s", r.State)
		t.env.db.QueryRowContext(t.ctx, `SELECT COUNT(*) FROM retry_jobs WHERE run_id = ?`, run).Scan(&retries)
		t.Check(retries == 0, "%d retry job(s) queued (0 with RETRY_WORKER_ENABLED=false)", retries)
	}
	lower := strings.ToLower(r.Reason)
	t.Check(strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline"),
		"reason says the Node-RED call timed out: %q", r.Reason)
	evs = t.Events(run)
	t.Proved(evs, compAPI, "api_received", "node_red_fetch_started")
	noResult(t, evs)
	t.Check(t.BCSStarts(r.CPEID, t0) == 0, "no BCS request")
	t.Warn("a transient timeout that recovers on a later try is not exercised (the mock answers the same way every time)")
}

// noResult checks that a failed lookup published no evaluated result: no
// workflow_evaluated or kafka_published by the API and nothing from rtutil.
func noResult(t *T, evs []eventRow) {
	t.Check(countBy(evs, compAPI, "workflow_evaluated") == 0 && countBy(evs, compAPI, "kafka_published") == 0 && countComponent(evs, compRtutil) == 0,
		"no evaluated result published (API workflow_evaluated %d, kafka_published %d, rtutil events %d)",
		countBy(evs, compAPI, "workflow_evaluated"), countBy(evs, compAPI, "kafka_published"), countComponent(evs, compRtutil))
}

// mockCPE reads what the Node-RED mock answers for cpe, to compare with what
// the API stored.
func mockCPE(t *T, cpe string) (out struct{ CA1, OLT string }) {
	ctx, cancel := context.WithTimeout(t.ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+t.env.mockPort+"/api/v1/cpe/"+cpe, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skip("Node-RED mock not answering for %s: %v — make criteria-mock-up", cpe, err)
	}
	defer resp.Body.Close()
	var body struct {
		Data struct {
			CA1 struct{ Name string } `json:"ca1"`
			OLT struct{ Name string } `json:"olt"`
		} `json:"data"`
	}
	json.NewDecoder(resp.Body).Decode(&body)
	out.CA1, out.OLT = body.Data.CA1.Name, body.Data.OLT.Name
	return out
}

// ---------------------------------------------------------------------------
// 2. Restart recovery

// waitState polls fast for one state, so a short-lived state is not missed.
func waitState(t *T, runID, state string, timeout time.Duration) (runRow, bool) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		r := t.Run(runID)
		if r.State == state {
			return r, true
		}
		if r.Done() {
			return r, false
		}
		t.Sleep(300 * time.Millisecond)
	}
	return t.Run(runID), false
}

func caseRCV02(t *T) {
	for _, state := range []string{"CONSUMED", "BCS_UPDATING", "RT_UPDATING"} {
		t.Log("— kill rtutil in %s", state)
		tk, run, t0 := start(t, "11_bcs_success")
		if r, ok := waitState(t, run, state, 5*time.Minute); !ok {
			t.Warn("run passed %s before it was seen (now %s) — state not exercised", state, r.State)
			continue
		}
		t.KillService("rtutil")
		t.Up()
		r := t.WaitDone(run)
		checkCompletedOnce(t, tk, r)
		n := t.BCSStarts(r.CPEID, t0)
		t.Check(n == 1, "after the restart: %d BCS start request(s) (1 expected)", n)
	}
}

func caseRCV05(t *T) {
	want := map[string]int{"API_STUCK_TIMEOUT_MINUTES": 5, "PUBLISHED_TIMEOUT_MINUTES": 5, "CPE_FETCH_TIMEOUT_MINUTES": 5,
		"RTUTIL_STUCK_TIMEOUT_MINUTES": 10, "BCS_RESULT_TIMEOUT_MINUTES": 5, "BCS_RESULT_GIVE_UP_MINUTES": 10}
	for _, k := range []string{"API_STUCK_TIMEOUT_MINUTES", "PUBLISHED_TIMEOUT_MINUTES", "CPE_FETCH_TIMEOUT_MINUTES",
		"RTUTIL_STUCK_TIMEOUT_MINUTES", "BCS_RESULT_TIMEOUT_MINUTES", "BCS_RESULT_GIVE_UP_MINUTES"} {
		got := t.nocInt(k, -1)
		t.Check(got == want[k], "%s = %d (release value %d)", k, got, want[k])
	}
	t.Check(t.nocBool("PUBLISHED_TIMEOUT_ENABLED"), "PUBLISHED_TIMEOUT_ENABLED = true")

	t.RequireAPI()
	limit := time.Duration(t.nocInt("RTUTIL_STUCK_TIMEOUT_MINUTES", 10)) * time.Minute
	// Below stays below while two sweeps pass (~2 min); above is over at once.
	below := seedOverdue(t, "RT_UPDATING", 1, limit-4*time.Minute)[0]
	above := seedOverdue(t, "RT_UPDATING", 1, limit+time.Minute)[0]
	waitSweeps(t, 2)
	rb, ra := t.Run(below), t.Run(above)
	t.Check(!rb.Done(), "below the cutoff (seeded %s idle): left alone (%s)", limit-4*time.Minute, rb.State)
	t.Check(ra.Done() && ra.State == "FAILED_PERMANENT", "above the cutoff (%s): closed for NOC (%s %q)", limit+time.Minute, ra.State, ra.Reason)
}

func caseRCV06(t *T) {
	var legacy int
	if err := t.env.db.QueryRowContext(t.ctx,
		`SELECT COUNT(*) FROM pipeline_runs WHERE current_state = 'COMPLETED'`).Scan(&legacy); err != nil {
		t.Fatal("%v", err)
	}
	t.Check(legacy == 0, "%d run(s) still in the pre-upgrade state COMPLETED (rtdatacore ≥ v1.1.21 writes TICKET_COMPLETED and no longer treats COMPLETED as terminal) — needs the data migration", legacy)
}

// ---------------------------------------------------------------------------
// 3. BCS / RT boundaries

func caseACT02(t *T) {
	tk, run, t0 := start(t, "11_bcs_success")
	r := t.WaitRun(run, 5*time.Minute, "holding a BCS job", func(r runRow) bool { return r.BCSJob != "" || r.Done() })
	if r.Done() {
		t.Warn("run finished before the job reference was seen (%s)", r.State)
	} else {
		job := r.BCSJob
		t.Log("BCS job %s stored in %s", job, r.State)
		t.KillService("rtutil")
		t.Up()
		r = t.WaitDone(run)
		t.Check(r.BCSJob == job, "restart kept the original job reference (%q)", r.BCSJob)
	}
	checkCompletedOnce(t, tk, r)
	n := t.BCSStarts(r.CPEID, t0)
	t.Check(n == 1, "Peppermint mock accepted %d BCS job(s) (1 expected)", n)
}

func caseACT07(t *T) {
	t.Log("— NOC moves the ticket out of NOC before rtutil checks it")
	tk, run, t0 := start(t, "11_bcs_success")
	t.SetTicket(tk, map[string]string{"Queue": "Customer Support"})
	r := t.WaitDone(run)
	t.Check(r.State == "RT_UPDATE_FAILED" && strings.Contains(strings.ToLower(r.Reason), "queue"),
		"stale instruction → %s · reason %q", r.State, r.Reason)
	t.Check(t.BCSStarts(r.CPEID, t0) == 0, "no BCS request for a moved ticket")
	rt := t.Ticket(tk)
	t.Check(rt.Queue == "Customer Support", "operator's queue kept (%s)", rt.Queue)
	t.Check(t.CommentCount(tk, runMarker(run)) == 0, "no automation comment on the moved ticket")

	t.Log("— NOC changes the status while the ticket stays in NOC")
	tk2, run2, _ := start(t, "30_transferred_ca1_broken")
	t.SetTicket(tk2, map[string]string{"Status": "open"})
	r2 := t.WaitDone(run2)
	rt2 := t.Ticket(tk2)
	t.Check(!r2.TicketCompleted() || rt2.Status == "open",
		"operator status change honored: run %s, RT status %q (automation must skip or hand off, not overwrite)", r2.State, rt2.Status)
}

func caseACT09(t *T) {
	msgs := map[string]string{}
	for _, c := range []string{"14_bcs_rejected", "15_bcs_unavailable"} {
		tk, run, _ := start(t, c)
		r := t.WaitDone(run)
		checkCompletedOnce(t, tk, r)
		t.Check(r.BCSSuccess.Valid && !r.BCSSuccess.Bool && r.BCSMessage != "", "%s: BCS failed with message %q", c, r.BCSMessage)
		msgs[c] = r.BCSMessage
	}
	t.Check(msgs["14_bcs_rejected"] != msgs["15_bcs_unavailable"],
		"confirmed rejection (401) and unavailable (503) are told apart")
	t.Warn("RT timeout before / after RT accepts needs an RT simulator that withholds the reply — not covered here")
}

func caseACT10(t *T) {
	tk := t.NewTicket("marker lookalike")
	t.Comment(tk, "operator note <!-- rr:00000000-0000-4000-8000-000000000000 --> rr: lookalike")
	t.Log("operator comment with another run's marker added")
	run := t.Admitted(t.Submit("30_transferred_ca1_broken", tk))
	r := t.WaitDone(run)
	checkCompletedOnce(t, tk, r)
}

// ---------------------------------------------------------------------------
// 5. BCS results / report

// waitBCSResult waits for the BCS sweeper's poll (BCS_RESULT_TIMEOUT_MINUTES
// after the job) to fill is_bcs_success.
func waitBCSResult(t *T, run string) runRow {
	d := time.Duration(t.nocInt("BCS_RESULT_TIMEOUT_MINUTES", 5)+3) * time.Minute
	return t.WaitRun(run, d, "with a BCS result", func(r runRow) bool { return r.BCSSuccess.Valid })
}

func caseOUT01(t *T) {
	want := map[string]string{
		"30_transferred_ca1_broken": "no_bcs_needed", "11_bcs_success": "bcs_ok",
		"12_bcs_failed": "bcs_failed", "13_bcs_pending": "bcs_pending",
	}
	runs := map[string]string{}
	for c := range want {
		_, run, _ := start(t, c)
		runs[c] = run
	}
	for c, run := range runs {
		r := t.WaitDone(run)
		t.Check(r.TicketCompleted(), "%s: %s", c, r.State)
	}
	waitBCSResult(t, runs["11_bcs_success"])
	waitBCSResult(t, runs["12_bcs_failed"])

	base := "http://" + reportAddr(defaultReportDir)
	for c, cs := range want {
		in, err := reportHas(t.ctx, base, cs, runs[c])
		if err != nil {
			t.Skip("pipeline_report at %s: %v", base, err)
		}
		t.Check(in, "%s shows in the report's %s list", c, cs)
	}
	t.Warn("submission unknown / result unknown have no report bucket yet (🟡)")
}

// reportItem is one run as a pipeline_report case list shows it.
type reportItem struct {
	RunID            string `json:"run_id"`
	CurrentState     string `json:"current_state"`
	Bucket           string `json:"bucket"`
	TargetQueue      string `json:"target_queue"`
	IsRemoteResolved *bool  `json:"is_remote_resolved"`
	IsBCSSuccess     *bool  `json:"is_bcs_success"`
	BCSJobID         string `json:"bcs_job_id"`
}

// reportFind returns runID's row in pipeline_report's case c list (today),
// or nil when the list does not have it.
func reportFind(ctx context.Context, base, c, runID string) (*reportItem, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/pipeline-runs/today?summary=0&limit=200&case="+c, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d for case %s", resp.StatusCode, c)
	}
	var out struct {
		Runs struct {
			Items []reportItem `json:"items"`
		} `json:"runs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	for i := range out.Runs.Items {
		if out.Runs.Items[i].RunID == runID {
			return &out.Runs.Items[i], nil
		}
	}
	return nil, nil
}

// reportHas reports whether pipeline_report lists runID under case c.
func reportHas(ctx context.Context, base, c, runID string) (bool, error) {
	it, err := reportFind(ctx, base, c, runID)
	return it != nil, err
}

func caseOUT04(t *T) {
	if strings.TrimSpace(t.env.noc["BCS_API_BASE_URL"]) == "" {
		t.Skip("BCS_API_BASE_URL is empty in %s — the BCS sweeper has nothing to poll", t.env.nocEnv)
	}
	_, run, t0 := start(t, "11_bcs_success")
	r := t.WaitDone(run)
	t.Check(r.State == "TICKET_COMPLETED" && r.BCSJob != "" && !r.BCSSuccess.Valid,
		"RT done, BCS job %q queued, result still open (%s, is_bcs_success %s)", r.BCSJob, r.State, nullBool(r.BCSSuccess))
	done := time.Now()
	t.Log("no webhook is sent (lost); waiting for the BCS sweeper to poll after BCS_RESULT_TIMEOUT_MINUTES=%d",
		t.nocInt("BCS_RESULT_TIMEOUT_MINUTES", 5))
	r = waitBCSResult(t, run)
	t.Log("result arrived %s after the RT update", time.Since(done).Round(time.Second))
	t.Check(r.BCSSuccess.Bool, "poll recorded success against the original job %s · %q", r.BCSJob, r.BCSMessage)
	polls := 0
	for _, c := range t.MockCalls() {
		if strings.EqualFold(c.Method, http.MethodGet) && c.Path == "/api/v2/channel-selections/"+r.BCSJob && !c.At.Before(t0) {
			polls++
		}
	}
	t.Check(polls >= 1, "Peppermint mock was polled %d time(s) for job %s", polls, r.BCSJob)
	n := countBy(t.Events(run), compBCSSweeper, "bcs_update_succeeded")
	t.Check(n == 1, "the BCS sweeper recorded the result itself: %d bcs_update_succeeded by %s (1 expected)", n, compBCSSweeper)
	t.Check(r.State == "FULLY_COMPLETED", "run moved to FULLY_COMPLETED, RT's terminal state kept (%s)", r.State)
}

func caseOUT06(t *T) {
	_, run, _ := start(t, "13_bcs_pending")
	t.WaitDone(run)
	giveUp := time.Duration(t.nocInt("BCS_RESULT_GIVE_UP_MINUTES", 10)+3) * time.Minute
	t.Log("the mock keeps the job running; waiting past the give-up time (%s)", giveUp)
	deadline := time.Now().Add(giveUp)
	var evs []eventRow
	for time.Now().Before(deadline) {
		evs = t.Events(run)
		if countEvents(evs, "bcs_result_gave_up") > 0 || countEvents(evs, "bcs_update_failed") > 0 {
			break
		}
		t.Sleep(15 * time.Second)
	}
	r := t.Run(run)
	t.Check(countBy(evs, compBCSSweeper, "bcs_result_gave_up") == 1, "the BCS sweeper recorded the give-up itself as bcs_result_gave_up (unknown), not bcs_update_failed (%d / %d)",
		countBy(evs, compBCSSweeper, "bcs_result_gave_up"), countEvents(evs, "bcs_update_failed"))
	t.Check(!r.BCSSuccess.Valid, "outcome stays unknown (is_bcs_success NULL), not a confirmed failure")
	t.Check(r.TicketCompleted(), "run stays ticket-completed")
	t.Warn("late authoritative callback after give-up is not sent by the mock — not covered")
}

// ---------------------------------------------------------------------------
// 6. Sweepers

func caseOPS01(t *T) {
	if t.nocBool("RETRY_WORKER_ENABLED") {
		t.Skip("RETRY_WORKER_ENABLED=true in %s — OPS-01 checks the retry-off release config", t.env.nocEnv)
	}
	tk := t.NewTicket("node-red down")
	t.StopMock()
	t.Defer(t.StartMock)
	run := t.Admitted(t.Submit("30_transferred_ca1_broken", tk))
	d := time.Duration(t.nocInt("CPE_FETCH_TIMEOUT_MINUTES", 5)+3) * time.Minute
	r := t.WaitRun(run, d, "finished", runRow.Done)
	t.Check(r.State == "FAILED_PERMANENT" || r.State == "CPE_NOT_FOUND", "Node-RED down → manual-check state %s", r.State)
	t.Check(r.Reason != "", "reason names the stage: %q", r.Reason)
	var retries int
	t.env.db.QueryRowContext(t.ctx, `SELECT COUNT(*) FROM retry_jobs WHERE run_id = ?`, run).Scan(&retries)
	t.Check(retries == 0, "%d retry job(s) queued (0 with retries off)", retries)
}

// seedOverdue inserts n synthetic runs stuck in state for age, on ticket ids
// no RT ticket uses, and deletes them (and their events) when the case ends.
func seedOverdue(t *T, state string, n int, age time.Duration) []string {
	base := uint64(4_000_000_000) + uint64(time.Now().UnixNano()%90_000_000)
	at := time.Now().Add(-age)
	ids := make([]string, n)
	for i := range ids {
		ids[i] = newRunID()
		t.Exec(`INSERT INTO pipeline_runs (run_id, ticket_id, current_state, last_state_reason, created_at, updated_at)
			VALUES (?, ?, ?, 'seeded by rt_web_ui acceptance', ?, ?)`, ids[i], base+uint64(i), state, at, at)
	}
	t.Defer(func() {
		for _, id := range ids {
			t.env.db.Exec(`DELETE FROM pipeline_run_events WHERE run_id = ?`, id)
			t.env.db.Exec(`DELETE FROM pipeline_runs WHERE run_id = ?`, id)
		}
	})
	t.Log("seeded %d %s run(s), last change %s ago", n, state, age)
	return ids
}

func waitSweeps(t *T, n int) {
	d := time.Duration(t.nocInt("PUBLISHED_SWEEP_INTERVAL_MS", 60000)*n)*time.Millisecond + 10*time.Second
	t.Log("waiting %s for %d sweep(s)", d.Round(time.Second), n)
	t.Sleep(d)
}

// drain seeds n overdue PUBLISHED runs and measures how the sweeper closes
// them: every run closed once, as FAILED_PERMANENT, within the time limit.
func drain(t *T, n int, limit time.Duration) {
	if !t.nocBool("PUBLISHED_TIMEOUT_ENABLED") {
		t.Skip("PUBLISHED_TIMEOUT_ENABLED is off in %s", t.env.nocEnv)
	}
	t.RequireAPI()
	age := time.Duration(t.nocInt("PUBLISHED_TIMEOUT_MINUTES", 5)+2) * time.Minute
	ids := seedOverdue(t, "PUBLISHED", n, age)
	t0 := time.Now()
	var first time.Duration
	closed := 0
	for time.Since(t0) < limit {
		closed = 0
		for _, id := range ids {
			if t.Run(id).Done() {
				closed++
			}
		}
		if closed > 0 && first == 0 {
			first = time.Since(t0)
			t.Log("first handoff visible after %s", first.Round(time.Second))
		}
		if closed == n {
			break
		}
		t.Sleep(2 * time.Second)
	}
	t.Check(closed == n, "%d of %d overdue runs closed in %s (limit %s)", closed, n, time.Since(t0).Round(time.Second), limit)
	bad := 0
	for _, id := range ids {
		r := t.Run(id)
		evs := 0
		for _, e := range t.Events(id) {
			if e.To == r.State {
				evs++
			}
		}
		if r.State != "FAILED_PERMANENT" || evs != 1 {
			bad++
		}
	}
	t.Check(bad == 0, "every closed run is FAILED_PERMANENT with exactly one closing event (%d not)", bad)
}

func caseOPS06(t *T) {
	interval := time.Duration(t.nocInt("PUBLISHED_SWEEP_INTERVAL_MS", 60000)) * time.Millisecond
	for _, n := range []int{20, 45} {
		t.Log("— %d overdue runs (batch %d)", n, t.nocInt("SWEEPER_BATCH_SIZE", 20))
		drain(t, n, 2*interval+30*time.Second)
	}
}

func caseOPS13(t *T) {
	interval := time.Duration(t.nocInt("PUBLISHED_SWEEP_INTERVAL_MS", 60000)) * time.Millisecond
	drain(t, 300, interval+2*time.Minute)
	t.Warn("pilot traffic during the drain and API/DB latency are not measured here — record them on staging")
}

// ---------------------------------------------------------------------------
// 7. V2 admission

func caseV201(t *T) {
	for _, g := range append([]gateCase{queueGate}, specGates...) {
		t.Log("— %s", g.title)
		apiRejects(t, g.criteria, g.sets...)
	}
}

func caseV202(t *T) {
	tk := t.NewTicket("dispositions")
	first := t.Submit("30_transferred_ca1_broken", tk)
	t.Check(first.Status == http.StatusAccepted && first.RunID != "", "admitted: 202 with run_id")
	active := t.Submit("30_transferred_ca1_broken", tk)
	t.Suppressed(active, "active run")

	tk2 := t.NewTicket("dispositions cooldown")
	seedRun(t, tk2, "TICKET_COMPLETED", time.Hour)
	cool := t.Submit("30_transferred_ca1_broken", tk2)
	t.Suppressed(cool, "cooldown")

	t.Check(active.Status != cool.Status || active.Message != cool.Message,
		"client can tell active-run from cooldown (%d %q vs %d %q)", active.Status, active.Message, cool.Status, cool.Message)
	t.Check(active.Message != first.Message || active.RunID != "",
		"a suppressed request does not read like a new admission (%q vs %q)", active.Message, first.Message)
}
