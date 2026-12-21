package bitbucket

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vinisman/bbctl/internal/models"
)

func testMatcher(id, matcherType string) *models.DefaultReviewerMatcher {
	return &models.DefaultReviewerMatcher{
		Id:        id,
		DisplayId: "display-" + id,
		Type:      &models.DefaultReviewerMatcherType{Id: matcherType, Name: matcherType},
	}
}

func testConditionJSON(id int) string {
	return fmt.Sprintf(`{"id":%d,"requiredApprovals":2,`+
		`"reviewers":[{"id":52,"name":"admin"}],`+
		`"reviewerGroups":[{"id":3,"name":"devs","description":"desc"}],`+
		`"sourceRefMatcher":{"id":"feature/*","displayId":"feature/*","type":{"id":"PATTERN","name":"Pattern"}},`+
		`"targetRefMatcher":{"id":"refs/heads/main","displayId":"main","type":{"id":"BRANCH","name":"Branch"}}}`, id)
}

func TestGetProjectDefaultReviewers_FromAPI(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/conditions") {
			_, _ = w.Write([]byte("[" + testConditionJSON(7) + "]"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 2)

	got, err := c.GetProjectDefaultReviewers([]models.ProjectDefaultReviewers{{ProjectKey: "PK"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || len(got[0].DefaultReviewers) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	cond := got[0].DefaultReviewers[0]
	if cond.Id != 7 || cond.RequiredApprovals != 2 {
		t.Fatalf("unexpected condition header: %+v", cond)
	}
	if len(cond.Reviewers) != 1 || cond.Reviewers[0].Id != 52 || cond.Reviewers[0].Name != "admin" {
		t.Fatalf("unexpected reviewers: %+v", cond.Reviewers)
	}
	if len(cond.ReviewerGroups) != 1 || cond.ReviewerGroups[0].Id != 3 || cond.ReviewerGroups[0].Name != "devs" {
		t.Fatalf("unexpected reviewer groups: %+v", cond.ReviewerGroups)
	}
	if cond.SourceMatcher == nil || cond.SourceMatcher.Id != "feature/*" || cond.SourceMatcher.Type == nil || cond.SourceMatcher.Type.Id != "PATTERN" {
		t.Fatalf("unexpected source matcher: %+v", cond.SourceMatcher)
	}
	if cond.TargetMatcher == nil || cond.TargetMatcher.Id != "refs/heads/main" || cond.TargetMatcher.Type == nil || cond.TargetMatcher.Type.Id != "BRANCH" {
		t.Fatalf("unexpected target matcher: %+v", cond.TargetMatcher)
	}
}

func TestGetRepositoryDefaultReviewers_FromAPI(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/repos/r1/conditions") {
			_, _ = w.Write([]byte("[" + testConditionJSON(11) + "]"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 2)

	got, err := c.GetRepositoryDefaultReviewers([]models.ExtendedRepository{{ProjectKey: "PK", RepositorySlug: "r1"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].DefaultReviewers == nil || len(*got[0].DefaultReviewers) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if (*got[0].DefaultReviewers)[0].Id != 11 {
		t.Fatalf("unexpected condition: %+v", (*got[0].DefaultReviewers)[0])
	}
}

func TestCreateRepositoryDefaultReviewers_EnrichesUsersAndGroups(t *testing.T) {
	var (
		mu             sync.Mutex
		groupPages     []string
		requestBody    map[string]any
		postWasCalled  bool
		serverRequests int
	)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		serverRequests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/api/latest/users/admin"):
			_, _ = w.Write([]byte(`{"id":52,"name":"admin","displayName":"Admin"}`))

		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/api/latest/projects/PK/repos/r1/settings/reviewer-groups"):
			start := r.URL.Query().Get("start")
			mu.Lock()
			groupPages = append(groupPages, start)
			mu.Unlock()
			if start == "" || start == "0" {
				_, _ = w.Write([]byte(`{"size":1,"limit":25,"isLastPage":false,"nextPageStart":1,"start":0,` +
					`"values":[{"id":1,"name":"other"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"size":1,"limit":25,"isLastPage":true,"start":1,` +
				`"values":[{"id":3,"name":"devs","description":"desc"}]}`))

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/repos/r1/condition"):
			if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
				t.Errorf("failed to decode request body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			postWasCalled = true
			mu.Unlock()
			_, _ = w.Write([]byte(testConditionJSON(9)))

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	c.config.PageSize = 25
	setWorkers(t, 2)

	conditions := []models.DefaultReviewerCondition{{
		RequiredApprovals: 1,
		Reviewers:         []models.DefaultReviewerUser{{Name: "admin"}},
		ReviewerGroups:    []models.DefaultReviewerGroup{{Name: "devs"}},
		SourceMatcher:     testMatcher("feature/*", "PATTERN"),
		TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
	}}
	repos := []models.ExtendedRepository{{
		ProjectKey:       "PK",
		RepositorySlug:   "r1",
		DefaultReviewers: &conditions,
	}}

	got, err := c.CreateRepositoryDefaultReviewers(repos)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].DefaultReviewers == nil || len(*got[0].DefaultReviewers) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if (*got[0].DefaultReviewers)[0].Id != 9 {
		t.Fatalf("unexpected condition id: %+v", (*got[0].DefaultReviewers)[0])
	}

	mu.Lock()
	defer mu.Unlock()
	if !postWasCalled {
		t.Fatalf("POST was not called")
	}
	if len(groupPages) != 2 {
		t.Fatalf("expected two reviewer-group pages, got %v", groupPages)
	}
	if requestBody == nil {
		t.Fatalf("request body was not captured")
	}
	if got := requestBody["requiredApprovals"]; got != float64(1) {
		t.Fatalf("requiredApprovals = %v", got)
	}
	reviewers, _ := requestBody["reviewers"].([]any)
	if len(reviewers) != 1 {
		t.Fatalf("reviewers = %v", requestBody["reviewers"])
	}
	reviewer, _ := reviewers[0].(map[string]any)
	if reviewer["id"] != float64(52) || reviewer["name"] != "admin" {
		t.Fatalf("unexpected reviewer payload: %v", reviewer)
	}
	groups, _ := requestBody["reviewerGroups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("reviewerGroups = %v", requestBody["reviewerGroups"])
	}
	group, _ := groups[0].(map[string]any)
	if group["id"] != float64(3) || group["name"] != "devs" {
		t.Fatalf("unexpected reviewer group payload: %v", group)
	}
	sourceMatcher, _ := requestBody["sourceMatcher"].(map[string]any)
	if sourceMatcher["id"] != "feature/*" {
		t.Fatalf("unexpected sourceMatcher payload: %v", sourceMatcher)
	}
	if _, exists := requestBody["sourceRefMatcher"]; exists {
		t.Fatalf("request must use sourceMatcher, got %v", requestBody)
	}
}

func TestCreateRepositoryDefaultReviewers_CachesLookups(t *testing.T) {
	var (
		mu            sync.Mutex
		userRequests  int
		groupRequests int
		postRequests  int
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/api/latest/users/admin"):
			mu.Lock()
			userRequests++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":52,"name":"admin"}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/settings/reviewer-groups"):
			mu.Lock()
			groupRequests++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"isLastPage":true,"values":[{"id":3,"name":"devs"}]}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/repos/r1/condition"):
			mu.Lock()
			postRequests++
			id := 20 + postRequests
			mu.Unlock()
			_, _ = w.Write([]byte(testConditionJSON(id)))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 4)

	conditions := []models.DefaultReviewerCondition{
		{
			RequiredApprovals: 1,
			Reviewers:         []models.DefaultReviewerUser{{Name: "admin"}},
			ReviewerGroups:    []models.DefaultReviewerGroup{{Name: "devs"}},
			SourceMatcher:     testMatcher("feature/*", "PATTERN"),
			TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
		},
		{
			RequiredApprovals: 2,
			Reviewers:         []models.DefaultReviewerUser{{Name: "admin"}},
			ReviewerGroups:    []models.DefaultReviewerGroup{{Name: "devs"}},
			SourceMatcher:     testMatcher("bugfix/*", "PATTERN"),
			TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
		},
	}
	got, err := c.CreateRepositoryDefaultReviewers([]models.ExtendedRepository{{
		ProjectKey:       "PK",
		RepositorySlug:   "r1",
		DefaultReviewers: &conditions,
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].DefaultReviewers == nil || len(*got[0].DefaultReviewers) != 2 {
		t.Fatalf("unexpected result: %+v", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if userRequests != 1 {
		t.Fatalf("expected 1 user lookup, got %d", userRequests)
	}
	if groupRequests != 1 {
		t.Fatalf("expected 1 reviewer-group lookup, got %d", groupRequests)
	}
	if postRequests != 2 {
		t.Fatalf("expected 2 POST requests, got %d", postRequests)
	}
}

func TestCreateRepositoryDefaultReviewers_GroupNotFound(t *testing.T) {
	var mu sync.Mutex
	postCalled := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/settings/reviewer-groups"):
			_, _ = w.Write([]byte(`{"isLastPage":true,"values":[{"id":1,"name":"other"}]}`))
		case r.Method == http.MethodPost:
			mu.Lock()
			postCalled = true
			mu.Unlock()
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 1)

	conditions := []models.DefaultReviewerCondition{{
		RequiredApprovals: 1,
		ReviewerGroups:    []models.DefaultReviewerGroup{{Name: "missing"}},
		SourceMatcher:     testMatcher("refs/heads/main", "BRANCH"),
		TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
	}}
	_, err := c.CreateRepositoryDefaultReviewers([]models.ExtendedRepository{{
		ProjectKey:       "PK",
		RepositorySlug:   "r1",
		DefaultReviewers: &conditions,
	}})
	if err == nil || !strings.Contains(err.Error(), `reviewer group "missing" not found in PK/r1`) {
		t.Fatalf("unexpected error: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if postCalled {
		t.Fatalf("POST must not be called when reviewer group cannot be resolved")
	}
}

func TestCreateProjectDefaultReviewers_UsesProjectEndpoint(t *testing.T) {
	var (
		mu     sync.Mutex
		body   map[string]any
		called bool
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/condition") {
			var decoded map[string]any
			_ = json.NewDecoder(r.Body).Decode(&decoded)
			mu.Lock()
			called = true
			body = decoded
			mu.Unlock()
			_, _ = w.Write([]byte(testConditionJSON(4)))
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/api/latest/projects/PK/settings/reviewer-groups") {
			_, _ = w.Write([]byte(`{"isLastPage":true,"values":[{"id":3,"name":"devs"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 1)

	projects := []models.ProjectDefaultReviewers{{
		ProjectKey: "PK",
		DefaultReviewers: []models.DefaultReviewerCondition{{
			RequiredApprovals: 1,
			ReviewerGroups:    []models.DefaultReviewerGroup{{Name: "devs"}},
			SourceMatcher:     testMatcher("refs/heads/main", "BRANCH"),
			TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
		}},
	}}
	got, err := c.CreateProjectDefaultReviewers(projects)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !called {
		t.Fatalf("project POST was not called")
	}
	if len(got) != 1 || len(got[0].DefaultReviewers) != 1 || got[0].DefaultReviewers[0].Id != 4 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if body == nil {
		t.Fatalf("request body was not captured")
	}
}

func TestUpdateRepositoryDefaultReviewers_UsesID(t *testing.T) {
	var (
		mu     sync.Mutex
		called bool
		body   map[string]any
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/repos/r1/condition/5") {
			var decoded map[string]any
			_ = json.NewDecoder(r.Body).Decode(&decoded)
			mu.Lock()
			called = true
			body = decoded
			mu.Unlock()
			_, _ = w.Write([]byte(testConditionJSON(5)))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 1)

	conditions := []models.DefaultReviewerCondition{{
		Id:                5,
		RequiredApprovals: 2,
		Reviewers:         []models.DefaultReviewerUser{{Id: 52, Name: "admin"}},
		ReviewerGroups:    []models.DefaultReviewerGroup{{Id: 3, Name: "devs"}},
		SourceMatcher:     testMatcher("refs/heads/main", "BRANCH"),
		TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
	}}
	got, err := c.UpdateRepositoryDefaultReviewers([]models.ExtendedRepository{{
		ProjectKey:       "PK",
		RepositorySlug:   "r1",
		DefaultReviewers: &conditions,
	}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !called {
		t.Fatalf("PUT was not called")
	}
	if len(got) != 1 || got[0].DefaultReviewers == nil || (*got[0].DefaultReviewers)[0].Id != 5 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if body == nil {
		t.Fatalf("request body was not captured")
	}
	if body["sourceMatcher"] == nil || body["targetMatcher"] == nil {
		t.Fatalf("update must send sourceMatcher/targetMatcher, got %v", body)
	}
	if _, exists := body["id"]; exists {
		t.Fatalf("update body must not contain id field: %v", body)
	}
}

func TestUpdateProjectDefaultReviewers_UsesID(t *testing.T) {
	var (
		mu     sync.Mutex
		called bool
		body   map[string]any
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/condition/6") {
			var decoded map[string]any
			_ = json.NewDecoder(r.Body).Decode(&decoded)
			mu.Lock()
			called = true
			body = decoded
			mu.Unlock()
			_, _ = w.Write([]byte(testConditionJSON(6)))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := newTestClient(t, ts.URL)
	setWorkers(t, 1)

	projects := []models.ProjectDefaultReviewers{{
		ProjectKey: "PK",
		DefaultReviewers: []models.DefaultReviewerCondition{{
			Id:                6,
			RequiredApprovals: 2,
			Reviewers:         []models.DefaultReviewerUser{{Id: 52, Name: "admin"}},
			ReviewerGroups:    []models.DefaultReviewerGroup{{Id: 3, Name: "devs"}},
			SourceMatcher:     testMatcher("refs/heads/main", "BRANCH"),
			TargetMatcher:     testMatcher("refs/heads/main", "BRANCH"),
		}},
	}}
	got, err := c.UpdateProjectDefaultReviewers(projects)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !called {
		t.Fatalf("PUT was not called")
	}
	if len(got) != 1 || len(got[0].DefaultReviewers) != 1 || got[0].DefaultReviewers[0].Id != 6 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if body == nil {
		t.Fatalf("request body was not captured")
	}
	if body["sourceMatcher"] == nil || body["targetMatcher"] == nil {
		t.Fatalf("update must send sourceMatcher/targetMatcher, got %v", body)
	}
	if _, exists := body["id"]; exists {
		t.Fatalf("update body must not contain id field: %v", body)
	}
}

func TestDeleteDefaultReviewers_NotFoundIsSkipped(t *testing.T) {
	t.Run("project", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/condition/7") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer ts.Close()

		c := newTestClient(t, ts.URL)
		setWorkers(t, 1)

		err := c.DeleteProjectDefaultReviewers([]models.ProjectDefaultReviewers{{
			ProjectKey:       "PK",
			DefaultReviewers: []models.DefaultReviewerCondition{{Id: 7}},
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("repository", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/default-reviewers/latest/projects/PK/repos/r1/condition/8") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer ts.Close()

		c := newTestClient(t, ts.URL)
		setWorkers(t, 1)

		conditions := []models.DefaultReviewerCondition{{Id: 8}}
		err := c.DeleteRepositoryDefaultReviewers([]models.ExtendedRepository{{
			ProjectKey:       "PK",
			RepositorySlug:   "r1",
			DefaultReviewers: &conditions,
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
