package acceptance

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeStore struct {
	rows      []map[string][]map[string]any
	call      int
	seeded    map[string][]map[string]any
	resetCall int
}

func (f *fakeStore) Reset(context.Context, string) error { f.resetCall++; return nil }
func (f *fakeStore) Seed(_ context.Context, rows map[string][]map[string]any) error {
	f.seeded = rows
	return nil
}
func (f *fakeStore) Snapshot(context.Context, []string) (map[string][]map[string]any, error) {
	if f.call >= len(f.rows) {
		return f.rows[len(f.rows)-1], nil
	}
	rows := f.rows[f.call]
	f.call++
	return rows, nil
}

type fakeDoer struct {
	status int
	body   string
	req    *http.Request
}

type barrierDoer struct {
	mu      sync.Mutex
	active  int
	max     int
	arrived chan struct{}
	release chan struct{}
}

func (d *barrierDoer) Do(*http.Request) (*http.Response, error) {
	d.mu.Lock()
	d.active++
	if d.active > d.max {
		d.max = d.active
	}
	d.arrived <- struct{}{}
	d.mu.Unlock()
	<-d.release
	d.mu.Lock()
	d.active--
	d.mu.Unlock()
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	f.req = req
	return &http.Response{
		StatusCode: f.status,
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Header:     http.Header{},
	}, nil
}

func TestRunScenarioPasses(t *testing.T) {
	store := &fakeStore{rows: []map[string][]map[string]any{
		{"data.tables.account": {}},
		{"data.tables.account": {{"id": int64(1001), "status": int64(0), "number": "A-001"}}},
	}}
	doer := &fakeDoer{status: 201, body: `{"code":0,"msg":"ok","data":{"id":1001,"status":0,"number":"A-001"}}`}
	runner := &Runner{BaseURL: "http://api.test", Client: doer, Store: store}
	scenario := Scenario{
		ID:    "scenario.protocols.http.x.scenarios.create",
		Flow:  "feature.flows.x",
		Actor: Actor{Anonymous: false, Permissions: []string{"platform.rbac.permissions.account_update"}},
		Given: Given{
			Clock: "2026-01-01T00:00:00Z", IDSeq: []int64{1001},
			DB:      map[string][]map[string]any{"data.tables.account": {}},
			Request: RequestMeta{IP: "203.0.113.10", DeviceID: "acceptance-device", Location: "test"},
		},
		Steps: []Step{{
			ID:        "create",
			Operation: "cap.protocols.http.x.create",
			Clock:     "2026-01-01T00:01:00Z",
			HTTP:      HTTPInfo{Method: "post", Path: "/account/admin"},
			When:      When{Body: map[string]any{"number": "A-001"}},
			Then: Then{
				Response: Response{Status: 201, Body: map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"id": 1001, "status": 0, "number": "A-001"}}},
				DB: DBExpect{
					Added:     map[string][]map[string]any{"data.tables.account": {{"id": int64(1001), "status": int64(0), "number": "A-001"}}},
					Changed:   map[string][]map[string]any{},
					Removed:   map[string][]map[string]any{},
					Unchanged: "strict",
				},
			},
		}},
	}
	report := runner.RunScenario(context.Background(), scenario)
	if report.Err != nil {
		t.Fatal(report.Err)
	}
	if len(report.Steps) != 1 || len(report.Steps[0].Errors) != 0 {
		t.Fatalf("step errors: %+v", report.Steps)
	}
	if doer.req == nil || doer.req.Header.Get("X-Acceptance-Clock") != "2026-01-01T00:01:00Z" {
		t.Fatalf("missing acceptance clock header: %+v", doer.req)
	}
	if got := doer.req.Header.Get("X-Acceptance-Permissions"); got != "platform.rbac.permissions.account_update" {
		t.Fatalf("permissions header = %q", got)
	}
	if got := doer.req.Header.Get("X-Acceptance-Request-IP"); got != "203.0.113.10" {
		t.Fatalf("request ip header = %q", got)
	}
	if got := doer.req.Header.Get("X-Acceptance-Device-ID"); got != "acceptance-device" {
		t.Fatalf("device header = %q", got)
	}
	if got := doer.req.Header.Get("X-Acceptance-Request-Location"); got != "test" {
		t.Fatalf("location header = %q", got)
	}
}

func TestRunScenarioDetectsMismatch(t *testing.T) {
	store := &fakeStore{rows: []map[string][]map[string]any{
		{"data.tables.account": {}},
		{"data.tables.account": {{"id": int64(1001), "number": "A-002"}}},
	}}
	doer := &fakeDoer{status: 500, body: `{"code":500}`}
	runner := &Runner{BaseURL: "http://api.test", Client: doer, Store: store}
	scenario := Scenario{
		Given: Given{Clock: "2026-01-01T00:00:00Z", DB: map[string][]map[string]any{"data.tables.account": {}}},
		Steps: []Step{{
			ID:   "create",
			HTTP: HTTPInfo{Method: "post", Path: "/x"},
			Then: Then{
				Response: Response{Status: 201, Body: map[string]any{"code": 0}},
				DB: DBExpect{
					Added:     map[string][]map[string]any{},
					Changed:   map[string][]map[string]any{},
					Removed:   map[string][]map[string]any{},
					Unchanged: "strict",
				},
			},
		}},
	}
	report := runner.RunScenario(context.Background(), scenario)
	if len(report.Steps[0].Errors) == 0 {
		t.Fatalf("expected errors, got %+v", report.Steps[0])
	}
}

func TestRunScenarioConcurrencyGroup(t *testing.T) {
	store := &fakeStore{rows: []map[string][]map[string]any{
		{"data.tables.account": {}},
		{"data.tables.account": {}},
	}}
	doer := &barrierDoer{arrived: make(chan struct{}, 2), release: make(chan struct{})}
	runner := &Runner{BaseURL: "http://api.test", Client: doer, Store: store}
	scenario := Scenario{
		ID:          "scenario.protocols.http.x.scenarios.concurrent",
		Concurrency: []string{"read_a", "read_b"},
		Steps: []Step{
			{
				ID:   "read_a",
				HTTP: HTTPInfo{Method: "get", Path: "/x"},
				Then: Then{Response: Response{Status: 200}},
			},
			{
				ID:   "read_b",
				HTTP: HTTPInfo{Method: "get", Path: "/x"},
				Then: Then{Response: Response{Status: 200}},
			},
		},
	}
	done := make(chan ScenarioReport, 1)
	go func() { done <- runner.RunScenario(context.Background(), scenario) }()
	for i := 0; i < 2; i++ {
		select {
		case <-doer.arrived:
		case <-time.After(2 * time.Second):
			t.Fatal("concurrent requests did not reach the barrier together")
		}
	}
	close(doer.release)
	report := <-done
	if report.Err != nil {
		t.Fatal(report.Err)
	}
	if doer.max != 2 {
		t.Fatalf("max concurrent requests = %d, want 2", doer.max)
	}
	if len(report.Steps) != 2 || len(report.Steps[0].Errors) != 0 || len(report.Steps[1].Errors) != 0 {
		t.Fatalf("concurrent steps failed: %+v", report.Steps)
	}
}

func TestDiffSnapshots(t *testing.T) {
	before := map[string][]map[string]any{
		"t": {
			{"id": 1, "name": "a"},
			{"id": 2, "name": "b"},
		},
	}
	after := map[string][]map[string]any{
		"t": {
			{"id": 1, "name": "a2"},
			{"id": 3, "name": "c"},
		},
	}
	diff := DiffSnapshots(before, after)
	if len(diff.Added["t"]) != 1 || diff.Added["t"][0]["name"] != "c" {
		t.Fatalf("added = %+v", diff.Added)
	}
	if len(diff.Changed["t"]) != 1 || diff.Changed["t"][0].Set["name"] != "a2" {
		t.Fatalf("changed = %+v", diff.Changed)
	}
	if len(diff.Removed["t"]) != 1 || diff.Removed["t"][0]["name"] != "b" {
		t.Fatalf("removed = %+v", diff.Removed)
	}
}

func TestParseManifest(t *testing.T) {
	data := []byte(`scenarios:
  - id: scenario.protocols.http.x.scenarios.create
    flow: feature.flows.x
    actor:
      anonymous: false
      permissions:
        - platform.rbac.permissions.x
    given:
      clock: "2026-01-01T00:00:00Z"
      id_seq: [ 1001 ]
      db:
        data.tables.x: [ ]
    steps:
      - id: create
        kind: create
        operation: cap.protocols.http.x.create
        rules: [ feature.flows.x.rules.r1 ]
        http:
          method: post
          path: /x
          service: cap.services.x.services.create
        scenario:
          when:
            body: { name: "a" }
          then:
            response:
              status: 201
              body: { code: 0 }
            db:
              added:
                data.tables.x:
                  - { id: 1001, name: "a" }
              changed: { }
              removed: { }
              unchanged: strict
`)
	manifest, err := ParseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Scenarios) != 1 {
		t.Fatalf("scenarios = %d", len(manifest.Scenarios))
	}
	sc := manifest.Scenarios[0]
	if sc.Given.Clock != "2026-01-01T00:00:00Z" || len(sc.Given.IDSeq) != 1 {
		t.Fatalf("given = %+v", sc.Given)
	}
	if len(sc.Steps) != 1 || sc.Steps[0].Then.Response.Status != 201 || sc.Steps[0].Then.DB.Unchanged != "strict" {
		t.Fatalf("step = %+v", sc.Steps)
	}
}

func TestParseManifestConcurrency(t *testing.T) {
	data := []byte(`scenarios:
  - id: scenario.protocols.http.x.scenarios.concurrent
    concurrency: [ read_a, read_b ]
    actor: { anonymous: false }
    given: { clock: "2026-01-01T00:00:00Z", id_seq: [ 1 ], db: {} }
    steps:
      - id: read_a
        operation: cap.protocols.http.x.get
        http: { method: get, path: /x }
        scenario:
          when: {}
          then: { response: { status: 200 }, db: { added: {}, changed: {}, removed: {}, unchanged: strict } }
      - id: read_b
        operation: cap.protocols.http.x.get
        http: { method: get, path: /x }
        scenario:
          when: {}
          then: { response: { status: 200 }, db: { added: {}, changed: {}, removed: {}, unchanged: strict } }
`)
	manifest, err := ParseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Scenarios) != 1 || len(manifest.Scenarios[0].Concurrency) != 2 {
		t.Fatalf("concurrency not parsed: %+v", manifest.Scenarios)
	}
}

func TestSplitStatementsSkipsComments(t *testing.T) {
	got := splitStatements("-- Code generated; DO NOT EDIT.\nCREATE TABLE \"t\" (\"id\" BIGINT);\n-- tail\n")
	if len(got) != 1 || got[0] != "CREATE TABLE \"t\" (\"id\" BIGINT)" {
		t.Fatalf("statements = %#v", got)
	}
}

func TestAssertDBIgnoreColumns(t *testing.T) {
	diff := Diff{
		Added: map[string][]map[string]any{
			"data.tables.verification_body": {
				{"id": int64(1), "code_hash": "random", "content": "secret"},
			},
		},
		Changed: map[string][]ChangedRow{
			"data.tables.verification_body": {
				{Key: map[string]any{"id": int64(1)}, Set: map[string]any{"code_hash": "rotated"}},
			},
		},
		Removed: map[string][]map[string]any{},
	}
	want := DBExpect{
		Added: map[string][]map[string]any{
			"data.tables.verification_body": {{"id": int64(1)}},
		},
		Changed:       map[string][]map[string]any{},
		Removed:       map[string][]map[string]any{},
		IgnoreColumns: map[string][]string{"data.tables.verification_body": {"code_hash", "content"}},
		Unchanged:     "strict",
	}
	if errs := assertDB(diff, want); len(errs) != 0 {
		t.Fatalf("assertDB = %v", errs)
	}
}

func TestRunScenarioIgnoresResponseFields(t *testing.T) {
	store := &fakeStore{rows: []map[string][]map[string]any{{}, {}}}
	doer := &fakeDoer{status: 200, body: `{"code":0,"msg":"ok","data":{"tokens":{"access_token":"actual-token","expires":1}}}`}
	runner := &Runner{BaseURL: "http://api.test", Client: doer, Store: store}
	scenario := Scenario{
		Given: Given{Clock: "2026-01-01T00:00:00Z", DB: map[string][]map[string]any{}},
		Steps: []Step{{
			ID:   "login",
			HTTP: HTTPInfo{Method: "post", Path: "/login"},
			Then: Then{
				Response: Response{
					Status:       200,
					Body:         map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"tokens": map[string]any{"access_token": "expected", "expires": 1}}},
					IgnoreFields: []string{"data.tokens.access_token"},
				},
				DB: DBExpect{Added: map[string][]map[string]any{}, Changed: map[string][]map[string]any{}, Removed: map[string][]map[string]any{}, Unchanged: "strict"},
			},
		}},
	}
	report := runner.RunScenario(context.Background(), scenario)
	if len(report.Steps) != 1 || len(report.Steps[0].Errors) != 0 {
		t.Fatalf("errors: %+v", report.Steps)
	}
}

func TestRunScenarioIgnoresOptionalField(t *testing.T) {
	store := &fakeStore{rows: []map[string][]map[string]any{{}, {}}}
	doer := &fakeDoer{status: 200, body: `{"code":0,"msg":"ok","data":{"optional_token":"present","stable":1}}`}
	runner := &Runner{BaseURL: "http://api.test", Client: doer, Store: store}
	scenario := Scenario{
		Given: Given{Clock: "2026-01-01T00:00:00Z", DB: map[string][]map[string]any{}},
		Steps: []Step{{
			ID:   "x",
			HTTP: HTTPInfo{Method: "get", Path: "/x"},
			Then: Then{
				Response: Response{
					Status:       200,
					Body:         map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"stable": 1}},
					IgnoreFields: []string{"data.optional_token"},
				},
				DB: DBExpect{Added: map[string][]map[string]any{}, Changed: map[string][]map[string]any{}, Removed: map[string][]map[string]any{}, Unchanged: "strict"},
			},
		}},
	}
	report := runner.RunScenario(context.Background(), scenario)
	if len(report.Steps) != 1 || len(report.Steps[0].Errors) != 0 {
		t.Fatalf("errors: %+v", report.Steps)
	}
}

func TestParseManifestPending(t *testing.T) {
	manifest, err := ParseManifest([]byte(`scenarios:
  - id: scenario.protocols.http.x.scenarios.pending
    pending: true
    actor: { anonymous: true }
    given: { clock: "2026-01-01T00:00:00Z", id_seq: [ 1 ], db: { } }
    steps:
      - id: step
        operation: cap.protocols.http.x.get
        http: { method: get, path: /x }
        scenario:
          then:
            response: { status: 200 }
            db: { added: { }, changed: { }, removed: { }, unchanged: strict }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Scenarios) != 1 || !manifest.Scenarios[0].Pending {
		t.Fatalf("pending not parsed: %+v", manifest.Scenarios)
	}
}

func TestBuildRequestFaults(t *testing.T) {
	runner := &Runner{BaseURL: "http://api.test"}
	scenario := Scenario{Actor: Actor{Anonymous: true}}
	step := Step{
		ID:     "step",
		Faults: []string{"token.issue_invalid", "attachment.object_key_collision"},
		HTTP:   HTTPInfo{Method: "post", Path: "/auth/login"},
	}
	req, err := runner.BuildRequest(context.Background(), scenario, step)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("X-Acceptance-Faults"); got != "token.issue_invalid,attachment.object_key_collision" {
		t.Fatalf("faults header = %q", got)
	}
}
