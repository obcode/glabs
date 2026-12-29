package gitlab

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/obcode/glabs/v3/config"
	gitlabapi "gitlab.com/gitlab-org/api/client-go/v2"
)

func TestWithStartercodeMarker(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", "<!-- glabs: startercode issue 3 -->"},
		{"text", "Do it.\n", "Do it.\n\n<!-- glabs: startercode issue 3 -->"},
		{"replaces existing marker", "Do it.\n\n<!-- glabs: startercode issue 9 -->", "Do it.\n\n<!-- glabs: startercode issue 3 -->"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withStartercodeMarker(tt.in, 3); got != tt.want {
				t.Errorf("withStartercodeMarker(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if got := startercodeIssueNumbers(withStartercodeMarker(tt.in, 3)); len(got) != 1 || got[0] != 3 {
				t.Errorf("startercodeIssueNumbers() = %v, want [3]", got)
			}
		})
	}
}

// issueCopyFixture is a mock GitLab with a startercode project (id 1) and team repos:
// a (10) has nothing, b (11) has a marked copy of #3, c (12) has an unmarked issue with the
// source title, d does not exist, e (14) is archived.
type issueCopyFixture struct {
	t   *testing.T
	cfg *config.AssignmentConfig

	mu      sync.Mutex
	posts   map[string]map[string]any // path -> body
	puts    map[string]map[string]any
	issues  map[int64]string // target project id -> JSON list of its issues
	sources map[int]string   // source issue iid -> JSON
	graphql func(w http.ResponseWriter, variables map[string]any)
}

func newIssueCopyFixture(t *testing.T) *issueCopyFixture {
	t.Helper()
	cfg := &config.AssignmentConfig{
		Name:        "projekt",
		Path:        "mpd/ss27/projekt",
		Per:         config.PerGroup,
		Startercode: &config.Startercode{URL: "git@gitlab.example.org:mpd/startercode/projekt.git"},
		Groups: []*config.Group{
			{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"},
		},
	}
	return &issueCopyFixture{
		t:     t,
		cfg:   cfg,
		posts: map[string]map[string]any{},
		puts:  map[string]map[string]any{},
		issues: map[int64]string{
			10: `[]`,
			11: `[{"id":1105,"iid":5,"title":"Renamed by the team","description":"x\n\n<!-- glabs: startercode issue 3 -->"}]`,
			12: `[{"id":1207,"iid":7,"title":"Meilenstein 3","description":"old copy without marker"}]`,
			14: `[]`,
		},
		sources: map[int]string{
			3: `{"id":3003,"iid":3,"title":"Meilenstein 3","description":"Build the thing."}`,
		},
	}
}

func (f *issueCopyFixture) client() *Client {
	repoIDs := map[string]int64{}
	for i, g := range f.cfg.Groups {
		if g.Name == "d" {
			continue
		}
		repoIDs[f.cfg.Path+"/"+f.cfg.RepoNameForGroup(g)] = int64(10 + i)
	}

	return newContractClient(f.t, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		readBody := func() map[string]any {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			return body
		}

		switch {
		case r.Method == http.MethodPost && path == "/api/graphql":
			var req struct {
				Variables map[string]any `json:"variables"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if f.graphql != nil {
				f.graphql(w, req.Variables)
				return
			}
			w.WriteHeader(http.StatusNotFound)

		case r.Method == http.MethodGet && path == "/api/v4/projects/mpd/startercode/projekt":
			_, _ = w.Write([]byte(`{"id":1,"path_with_namespace":"mpd/startercode/projekt"}`))

		case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v4/projects/1/issues/"):
			var iid int
			_, _ = fmt.Sscanf(strings.TrimPrefix(path, "/api/v4/projects/1/issues/"), "%d", &iid)
			if src, ok := f.sources[iid]; ok {
				_, _ = w.Write([]byte(src))
				return
			}
			w.WriteHeader(http.StatusNotFound)

		case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v4/projects/mpd/ss27/projekt/"):
			id, ok := repoIDs[strings.TrimPrefix(path, "/api/v4/projects/")]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"404 Project Not Found"}`))
				return
			}
			_, _ = fmt.Fprintf(w, `{"id":%d,"path_with_namespace":%q,"archived":%t}`,
				id, strings.TrimPrefix(path, "/api/v4/projects/"), id == 14)

		case r.Method == http.MethodGet && strings.HasSuffix(path, "/issues"):
			var id int64
			_, _ = fmt.Sscanf(path, "/api/v4/projects/%d/issues", &id)
			if got := r.URL.Query().Get("state"); got != "all" {
				f.t.Errorf("issue list without state=all (got %q): closed copies would be missed", got)
			}
			_, _ = w.Write([]byte(f.issues[id]))

		case r.Method == http.MethodPost && strings.HasSuffix(path, "/issues"):
			f.mu.Lock()
			f.posts[path] = readBody()
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"id":9001,"iid":42}`))

		case r.Method == http.MethodPut && strings.Contains(path, "/issues/"):
			f.mu.Lock()
			f.puts[path] = readBody()
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"id":1105,"iid":5}`))

		default:
			f.t.Logf("unexpected request %s %s", r.Method, path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func outcomesByRepo(cfg *config.AssignmentConfig, results []IssueCopyResult) map[string]IssueCopyOutcome {
	byGroup := map[string]IssueCopyOutcome{}
	for _, g := range cfg.Groups {
		for _, r := range results {
			if r.Repo == cfg.RepoNameForGroup(g) {
				byGroup[g.Name] = r.Outcome
			}
		}
	}
	return byGroup
}

func TestCopyIssue_CreatesOnlyWhereMissingAndToleratesBrokenRepos(t *testing.T) {
	f := newIssueCopyFixture(t)
	due, _ := gitlabapi.ParseISOTime("2027-05-14")

	results, err := f.client().CopyIssue(f.cfg, 3, CopyIssueOptions{DueDate: &due})
	if err != nil {
		t.Fatalf("CopyIssue() error = %v", err)
	}

	got := outcomesByRepo(f.cfg, results)
	want := map[string]IssueCopyOutcome{
		"a": IssueCopyCreated,
		"b": IssueCopyPresent,
		"c": IssueCopyPresentByTitle,
		"d": IssueCopyMissing,
		"e": IssueCopyArchived,
	}
	for g, o := range want {
		if got[g] != o {
			t.Errorf("repo %s: outcome %q, want %q", g, got[g], o)
		}
	}

	if len(f.posts) != 1 {
		t.Fatalf("issues created in %d repos (%v), want exactly 1", len(f.posts), f.posts)
	}
	body := f.posts["/api/v4/projects/10/issues"]
	if body == nil {
		t.Fatalf("no issue created in repo a; posts = %v", f.posts)
	}
	if body["title"] != "Meilenstein 3" {
		t.Errorf("title = %v", body["title"])
	}
	if desc, _ := body["description"].(string); !strings.HasSuffix(desc, "<!-- glabs: startercode issue 3 -->") ||
		!strings.HasPrefix(desc, "Build the thing.") {
		t.Errorf("description = %q, want source text plus marker", desc)
	}
	if body["due_date"] != "2027-05-14" {
		t.Errorf("due_date = %v, want 2027-05-14", body["due_date"])
	}
	if len(f.puts) != 0 {
		t.Errorf("existing issues must not be touched without --update, got PUTs %v", f.puts)
	}
}

func TestCopyIssue_DryRunChangesNothing(t *testing.T) {
	f := newIssueCopyFixture(t)

	results, err := f.client().CopyIssue(f.cfg, 3, CopyIssueOptions{DryRun: true, Update: true})
	if err != nil {
		t.Fatalf("CopyIssue() error = %v", err)
	}
	if len(f.posts) != 0 || len(f.puts) != 0 {
		t.Fatalf("dry run wrote: posts %v, puts %v", f.posts, f.puts)
	}
	got := outcomesByRepo(f.cfg, results)
	if got["a"] != IssueCopyWouldCreate || got["b"] != IssueCopyWouldUpdate || got["c"] != IssueCopyPresentByTitle {
		t.Errorf("dry run outcomes = %v", got)
	}
}

func TestCopyIssue_UpdateOverwritesMarkedCopyOnly(t *testing.T) {
	f := newIssueCopyFixture(t)

	if _, err := f.client().CopyIssue(f.cfg, 3, CopyIssueOptions{Update: true}); err != nil {
		t.Fatalf("CopyIssue() error = %v", err)
	}

	if len(f.puts) != 1 {
		t.Fatalf("PUTs = %v, want exactly one (the marked copy in repo b)", f.puts)
	}
	body := f.puts["/api/v4/projects/11/issues/5"]
	if body == nil {
		t.Fatalf("marked copy in repo b not updated; puts = %v", f.puts)
	}
	if body["title"] != "Meilenstein 3" {
		t.Errorf("title = %v", body["title"])
	}
	if desc, _ := body["description"].(string); !strings.HasSuffix(desc, "<!-- glabs: startercode issue 3 -->") {
		t.Errorf("description lost the marker: %q", desc)
	}
	if _, ok := body["state_event"]; ok {
		t.Error("update must not touch the state the team set")
	}
}

func TestCopyIssue_FindsMarkerOnLaterPage(t *testing.T) {
	var listCalls int
	client := newContractClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/projects/7/issues":
			listCalls++
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write([]byte(`[{"id":2,"iid":2,"title":"x","description":"<!-- glabs: startercode issue 4 -->"}]`))
				return
			}
			w.Header().Set("X-Next-Page", "2")
			_, _ = w.Write([]byte(`[{"id":1,"iid":1,"title":"team issue","description":"ours"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	found, err := client.findStartercodeIssues(&gitlabapi.Project{ID: 7})
	if err != nil {
		t.Fatalf("findStartercodeIssues() error = %v", err)
	}
	if listCalls != 2 {
		t.Errorf("list calls = %d, want 2", listCalls)
	}
	if found.byNumber[4] == nil || found.byNumber[4].IID != 2 {
		t.Errorf("marker on page 2 not found: %v", found.byNumber)
	}
	if found.unmarkedByTitle["team issue"] == nil {
		t.Error("unmarked issue not indexed by title")
	}
}

func TestCopyIssue_ChildTasksAreCheckedOneByOne(t *testing.T) {
	f := newIssueCopyFixture(t)
	f.cfg.Issues = &config.IssueReplication{IncludeChildTasks: true}
	f.cfg.Groups = f.cfg.Groups[:2] // a and b
	f.sources[5] = `{"id":3005,"iid":5,"title":"Teilaufgabe","description":"Child"}`
	// Repo b already has the child, but not its parent.
	f.issues[11] = `[{"id":1106,"iid":6,"title":"Teilaufgabe","description":"<!-- glabs: startercode issue 5 -->"}]`
	f.graphql = func(w http.ResponseWriter, variables map[string]any) {
		if iid, _ := variables["iid"].(string); iid == "3" {
			_, _ = w.Write([]byte(`{"data":{"project":{"issue":{"workItem":{"widgets":[{"children":{"nodes":[{"iid":"5"}]}}]}}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"project":{"issue":{"workItem":{"widgets":[]}}}}}`))
	}

	results, err := f.client().CopyIssue(f.cfg, 3, CopyIssueOptions{DryRun: true})
	if err != nil {
		t.Fatalf("CopyIssue() error = %v", err)
	}

	got := map[string]IssueCopyOutcome{}
	for _, r := range results {
		got[fmt.Sprintf("%s#%d", r.Repo, r.SourceIssue)] = r.Outcome
	}
	a, b := f.cfg.RepoNameForGroup(f.cfg.Groups[0]), f.cfg.RepoNameForGroup(f.cfg.Groups[1])
	want := map[string]IssueCopyOutcome{
		a + "#3": IssueCopyWouldCreate,
		a + "#5": IssueCopyWouldCreate,
		b + "#3": IssueCopyWouldCreate,
		b + "#5": IssueCopyPresent,
	}
	for k, o := range want {
		if got[k] != o {
			t.Errorf("%s: outcome %q, want %q (all: %v)", k, got[k], o, got)
		}
	}
}

func TestCopyIssue_GlobalFailures(t *testing.T) {
	f := newIssueCopyFixture(t)

	if _, err := f.client().CopyIssue(f.cfg, 99, CopyIssueOptions{}); err == nil {
		t.Error("expected an error for a source issue that does not exist")
	}

	f.cfg.Startercode = nil
	if _, err := f.client().CopyIssue(f.cfg, 3, CopyIssueOptions{}); err == nil {
		t.Error("expected an error without startercode")
	}
	if len(f.posts) != 0 {
		t.Errorf("nothing may be created on a global failure, got %v", f.posts)
	}
}

func TestIssueStatus_ListsMarkersPerRepo(t *testing.T) {
	f := newIssueCopyFixture(t)
	f.issues[10] = `[{"id":1,"iid":1,"title":"M1","description":"<!-- glabs: startercode issue 1 -->"},
		{"id":2,"iid":2,"title":"M2","state":"closed","description":"<!-- glabs: startercode issue 2 -->"}]`

	rows, err := f.client().IssueStatus(f.cfg)
	if err != nil {
		t.Fatalf("IssueStatus() error = %v", err)
	}
	if len(f.posts) != 0 || len(f.puts) != 0 {
		t.Fatal("status must be read-only")
	}

	byGroup := map[string]IssueStatusRow{}
	for i, g := range f.cfg.Groups {
		byGroup[g.Name] = rows[i]
	}
	if r := byGroup["a"]; len(r.Issues) != 2 || r.Issues[1] != 1 || r.Issues[2] != 2 {
		t.Errorf("repo a issues = %v, want #1 and #2", r.Issues)
	}
	if r := byGroup["b"]; len(r.Issues) != 1 || r.Issues[3] != 5 {
		t.Errorf("repo b issues = %v, want #3 as 5", r.Issues)
	}
	if r := byGroup["c"]; len(r.Issues) != 0 {
		t.Errorf("repo c has no marker, got %v", r.Issues)
	}
	if byGroup["d"].Outcome != IssueCopyMissing {
		t.Errorf("repo d outcome = %q, want missing", byGroup["d"].Outcome)
	}
	if !byGroup["e"].Archived {
		t.Error("repo e should be listed as archived")
	}
}

// generate writes the marker too, so `glabs issue` after `generate` creates no duplicate.
func TestReplicateIssue_WritesMarker(t *testing.T) {
	var createBody map[string]any
	client := newContractClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/projects/1/issues/1":
			_, _ = w.Write([]byte(`{"id":7001,"iid":1,"title":"M1","description":"Start here."}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v4/projects/2/issues":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			_, _ = w.Write([]byte(`{"id":9901,"iid":1}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	source := &gitlabapi.Project{ID: 1, PathWithNamespace: "mpd/startercode/projekt"}
	target := &gitlabapi.Project{ID: 2, PathWithNamespace: "mpd/ss27/projekt/team1"}
	if _, err := client.replicateIssue(source, target, 1, false); err != nil {
		t.Fatalf("replicateIssue() error = %v", err)
	}

	if got := createBody["description"]; got != "Start here.\n\n<!-- glabs: startercode issue 1 -->" {
		t.Errorf("description = %q", got)
	}
	if _, ok := createBody["due_date"]; ok {
		t.Error("generate sets no due date")
	}
}
