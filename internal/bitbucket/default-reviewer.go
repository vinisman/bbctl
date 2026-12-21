package bitbucket

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/vinisman/bbctl/internal/models"
	openapi "github.com/vinisman/bitbucket-sdk-go/openapi"
)

type defaultReviewerScope struct {
	projectKey     string
	repositorySlug string
}

type defaultReviewerScopeResult struct {
	conditions []models.DefaultReviewerCondition
	err        error
}

type defaultReviewerScopeOutcome struct {
	index      int
	conditions []models.DefaultReviewerCondition
	err        error
}

type defaultReviewerTask struct {
	index          int
	projectKey     string
	repositorySlug string
	conditionIndex int
	condition      models.DefaultReviewerCondition
}

type defaultReviewerTaskResult struct {
	condition models.DefaultReviewerCondition
	err       error
}

type defaultReviewerMutationFunc func(task defaultReviewerTask, req openapi.RestDefaultReviewersRequest) (*openapi.RestPullRequestCondition, *http.Response, error)

func defaultReviewerScopeLabel(scope defaultReviewerScope) string {
	if scope.repositorySlug == "" {
		return "project " + scope.projectKey
	}
	return scope.projectKey + "/" + scope.repositorySlug
}

func defaultReviewerValue[T any](v *T) T {
	var zero T
	if v == nil {
		return zero
	}
	return *v
}

func defaultReviewerMatcherFromAPI(m *openapi.UpdatePullRequestCondition1RequestSourceMatcher) *models.DefaultReviewerMatcher {
	if m == nil {
		return nil
	}
	out := &models.DefaultReviewerMatcher{
		DisplayId: defaultReviewerValue(m.DisplayId),
		Id:        defaultReviewerValue(m.Id),
	}
	if m.Type != nil {
		out.Type = &models.DefaultReviewerMatcherType{
			Id:   defaultReviewerValue(m.Type.Id),
			Name: defaultReviewerValue(m.Type.Name),
		}
	}
	return out
}

func defaultReviewerMatcherToAPI(m *models.DefaultReviewerMatcher) *openapi.UpdatePullRequestCondition1RequestSourceMatcher {
	if m == nil {
		return nil
	}
	out := &openapi.UpdatePullRequestCondition1RequestSourceMatcher{}
	if m.DisplayId != "" {
		v := m.DisplayId
		out.DisplayId = &v
	}
	if m.Id != "" {
		v := m.Id
		out.Id = &v
	}
	if m.Type != nil {
		t := &openapi.UpdatePullRequestCondition1RequestSourceMatcherType{}
		if m.Type.Id != "" {
			v := m.Type.Id
			t.Id = &v
		}
		if m.Type.Name != "" {
			v := m.Type.Name
			t.Name = &v
		}
		out.Type = t
	}
	return out
}

func defaultReviewerGroupFromAPI(g openapi.RestReviewerGroup) models.DefaultReviewerGroup {
	return models.DefaultReviewerGroup{
		Id:          defaultReviewerValue(g.Id),
		Name:        defaultReviewerValue(g.Name),
		Description: defaultReviewerValue(g.Description),
	}
}

func defaultReviewerConditionFromAPI(rc openapi.RestPullRequestCondition) models.DefaultReviewerCondition {
	out := models.DefaultReviewerCondition{
		Id:                defaultReviewerValue(rc.Id),
		RequiredApprovals: defaultReviewerValue(rc.RequiredApprovals),
		SourceMatcher:     defaultReviewerMatcherFromAPI(rc.SourceRefMatcher),
		TargetMatcher:     defaultReviewerMatcherFromAPI(rc.TargetRefMatcher),
	}

	for _, r := range rc.Reviewers {
		user := models.DefaultReviewerUser{Name: defaultReviewerValue(r.Name)}
		if r.Id != nil && *r.Id > 0 && *r.Id <= math.MaxInt32 {
			user.Id = int32(*r.Id)
		}
		out.Reviewers = append(out.Reviewers, user)
	}
	for _, g := range rc.ReviewerGroups {
		out.ReviewerGroups = append(out.ReviewerGroups, defaultReviewerGroupFromAPI(g))
	}
	out.Normalize()
	return out
}

func defaultReviewerUserToAPI(u models.DefaultReviewerUser) openapi.RestApplicationUser {
	out := openapi.RestApplicationUser{}
	if u.Id > 0 {
		id := u.Id
		out.Id = &id
	}
	if u.Name != "" {
		name := u.Name
		out.Name = &name
	}
	return out
}

func defaultReviewerGroupToAPI(g models.DefaultReviewerGroup) openapi.RestReviewerGroup {
	out := openapi.RestReviewerGroup{}
	if g.Id > 0 {
		id := g.Id
		out.Id = &id
	}
	if g.Name != "" {
		name := g.Name
		out.Name = &name
	}
	if g.Description != "" {
		desc := g.Description
		out.Description = &desc
	}
	return out
}

func defaultReviewerRequestToRepoUpdate(req openapi.RestDefaultReviewersRequest) openapi.UpdatePullRequestCondition1Request {
	return openapi.UpdatePullRequestCondition1Request{
		RequiredApprovals: req.RequiredApprovals,
		ReviewerGroups:    req.ReviewerGroups,
		Reviewers:         req.Reviewers,
		SourceMatcher:     req.SourceMatcher,
		TargetMatcher:     req.TargetMatcher,
	}
}

type defaultReviewerGroupKey struct {
	projectKey     string
	repositorySlug string
	name           string
}

type defaultReviewerLookup[T any] struct {
	ready chan struct{}
	value T
	err   error
}

// defaultReviewerResolver caches user and reviewer-group lookups for the
// duration of one mutation call so repeated names are fetched only once.
type defaultReviewerResolver struct {
	client *Client
	mu     sync.Mutex
	users  map[string]*defaultReviewerLookup[models.DefaultReviewerUser]
	groups map[defaultReviewerGroupKey]*defaultReviewerLookup[models.DefaultReviewerGroup]
}

func newDefaultReviewerResolver(c *Client) *defaultReviewerResolver {
	return &defaultReviewerResolver{
		client: c,
		users:  make(map[string]*defaultReviewerLookup[models.DefaultReviewerUser]),
		groups: make(map[defaultReviewerGroupKey]*defaultReviewerLookup[models.DefaultReviewerGroup]),
	}
}

func (c *Client) fetchDefaultReviewerUser(name string) (models.DefaultReviewerUser, error) {
	resp, err := c.getSingleUser(name)
	if err != nil {
		return models.DefaultReviewerUser{}, fmt.Errorf("failed to resolve user %q: %w", name, err)
	}
	if resp == nil || resp.Id == nil || *resp.Id <= 0 {
		return models.DefaultReviewerUser{}, fmt.Errorf("failed to resolve user %q: user ID not found", name)
	}

	resolvedName := name
	if resp.Name != nil && *resp.Name != "" {
		resolvedName = *resp.Name
	}
	return models.DefaultReviewerUser{Id: *resp.Id, Name: resolvedName}, nil
}

func (r *defaultReviewerResolver) lookupUser(name string) (models.DefaultReviewerUser, error) {
	r.mu.Lock()
	entry, ok := r.users[name]
	if !ok {
		entry = &defaultReviewerLookup[models.DefaultReviewerUser]{ready: make(chan struct{})}
		r.users[name] = entry
		r.mu.Unlock()
		entry.value, entry.err = r.client.fetchDefaultReviewerUser(name)
		close(entry.ready)
		return entry.value, entry.err
	}
	r.mu.Unlock()
	<-entry.ready
	return entry.value, entry.err
}

func (r *defaultReviewerResolver) resolveUser(user models.DefaultReviewerUser) (models.DefaultReviewerUser, error) {
	if user.Id > 0 {
		return user, nil
	}
	name := strings.TrimSpace(user.Name)
	if name == "" {
		return user, fmt.Errorf("id or name is required")
	}

	fetched, err := r.lookupUser(name)
	if err != nil {
		return user, err
	}
	resolved := user
	resolved.Id = fetched.Id
	if resolved.Name == "" {
		resolved.Name = fetched.Name
	}
	return resolved, nil
}

func (c *Client) findDefaultReviewerGroup(projectKey, repositorySlug, name string) (*models.DefaultReviewerGroup, error) {
	start := float32(0)
	limit := float32(c.pageSize())

	for {
		var (
			resp     *openapi.GetReviewerGroups1200Response
			httpResp *http.Response
			err      error
		)
		if repositorySlug == "" {
			resp, httpResp, err = c.api.PullRequestsAPI.GetReviewerGroups(c.authCtx, projectKey).
				Start(start).Limit(limit).Execute()
		} else {
			resp, httpResp, err = c.api.PullRequestsAPI.GetReviewerGroups1(c.authCtx, projectKey, repositorySlug).
				Start(start).Limit(limit).Execute()
		}
		if err != nil {
			if httpResp != nil {
				c.logHTTPResponse(httpResp)
			}
			return nil, err
		}
		if resp == nil {
			return nil, nil
		}

		for _, g := range resp.Values {
			if defaultReviewerValue(g.Name) == name {
				found := defaultReviewerGroupFromAPI(g)
				return &found, nil
			}
		}

		if resp.IsLastPage != nil && *resp.IsLastPage {
			break
		}
		if resp.NextPageStart == nil {
			break
		}
		next := float32(*resp.NextPageStart)
		if next <= start {
			break
		}
		start = next
	}
	return nil, nil
}

func (c *Client) fetchDefaultReviewerGroup(projectKey, repositorySlug, name string) (models.DefaultReviewerGroup, error) {
	found, err := c.findDefaultReviewerGroup(projectKey, repositorySlug, name)
	if err != nil {
		return models.DefaultReviewerGroup{}, fmt.Errorf("failed to resolve reviewer group %q: %w", name, err)
	}
	if found == nil {
		scope := defaultReviewerScopeLabel(defaultReviewerScope{projectKey: projectKey, repositorySlug: repositorySlug})
		return models.DefaultReviewerGroup{}, fmt.Errorf("reviewer group %q not found in %s", name, scope)
	}
	return *found, nil
}

func (r *defaultReviewerResolver) lookupGroup(key defaultReviewerGroupKey) (models.DefaultReviewerGroup, error) {
	r.mu.Lock()
	entry, ok := r.groups[key]
	if !ok {
		entry = &defaultReviewerLookup[models.DefaultReviewerGroup]{ready: make(chan struct{})}
		r.groups[key] = entry
		r.mu.Unlock()
		entry.value, entry.err = r.client.fetchDefaultReviewerGroup(key.projectKey, key.repositorySlug, key.name)
		close(entry.ready)
		return entry.value, entry.err
	}
	r.mu.Unlock()
	<-entry.ready
	return entry.value, entry.err
}

func (r *defaultReviewerResolver) resolveGroup(projectKey, repositorySlug string, group models.DefaultReviewerGroup) (models.DefaultReviewerGroup, error) {
	if group.Id > 0 {
		return group, nil
	}
	name := strings.TrimSpace(group.Name)
	if name == "" {
		return group, fmt.Errorf("id or name is required")
	}

	found, err := r.lookupGroup(defaultReviewerGroupKey{projectKey: projectKey, repositorySlug: repositorySlug, name: name})
	if err != nil {
		return group, err
	}

	resolved := group
	resolved.Id = found.Id
	if resolved.Name == "" {
		resolved.Name = found.Name
	}
	if resolved.Description == "" {
		resolved.Description = found.Description
	}
	return resolved, nil
}

func (r *defaultReviewerResolver) buildRequest(projectKey, repositorySlug string, cond models.DefaultReviewerCondition) (openapi.RestDefaultReviewersRequest, error) {
	requiredApprovals := cond.RequiredApprovals
	req := openapi.RestDefaultReviewersRequest{
		RequiredApprovals: &requiredApprovals,
		SourceMatcher:     defaultReviewerMatcherToAPI(cond.SourceMatcher),
		TargetMatcher:     defaultReviewerMatcherToAPI(cond.TargetMatcher),
	}

	reviewers := make([]models.DefaultReviewerUser, 0, len(cond.Reviewers))
	for i, reviewer := range cond.Reviewers {
		resolved, err := r.resolveUser(reviewer)
		if err != nil {
			return req, fmt.Errorf("reviewers[%d]: %w", i, err)
		}
		reviewers = append(reviewers, resolved)
	}
	groups := make([]models.DefaultReviewerGroup, 0, len(cond.ReviewerGroups))
	for i, group := range cond.ReviewerGroups {
		resolved, err := r.resolveGroup(projectKey, repositorySlug, group)
		if err != nil {
			return req, fmt.Errorf("reviewerGroups[%d]: %w", i, err)
		}
		groups = append(groups, resolved)
	}

	normalized := models.DefaultReviewerCondition{
		Reviewers:      reviewers,
		ReviewerGroups: groups,
	}
	normalized.Normalize()
	for _, reviewer := range normalized.Reviewers {
		req.Reviewers = append(req.Reviewers, defaultReviewerUserToAPI(reviewer))
	}
	for _, group := range normalized.ReviewerGroups {
		req.ReviewerGroups = append(req.ReviewerGroups, defaultReviewerGroupToAPI(group))
	}
	return req, nil
}

func (c *Client) getDefaultReviewerConditions(scopes []defaultReviewerScope) []defaultReviewerScopeResult {
	results := make([]defaultReviewerScopeResult, len(scopes))
	if len(scopes) == 0 {
		return results
	}

	type outcome struct {
		index int
		res   defaultReviewerScopeResult
	}

	jobs := make(chan int, len(scopes))
	outcomes := make(chan outcome, len(scopes))
	workers := c.workerCount(len(scopes))

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				scope := scopes[idx]
				label := defaultReviewerScopeLabel(scope)

				var (
					resp     []openapi.RestPullRequestCondition
					httpResp *http.Response
					err      error
				)
				if scope.repositorySlug == "" {
					resp, httpResp, err = c.api.PullRequestsAPI.
						GetPullRequestConditions(c.authCtx, scope.projectKey).Execute()
				} else {
					resp, httpResp, err = c.api.PullRequestsAPI.
						GetPullRequestConditions1(c.authCtx, scope.projectKey, scope.repositorySlug).Execute()
				}
				if err != nil {
					if httpResp != nil {
						c.logHTTPResponse(httpResp)
					}
					c.logger.Error("Failed to get default reviewer conditions",
						"project", scope.projectKey,
						"repo", scope.repositorySlug,
						"error", err)
					outcomes <- outcome{
						index: idx,
						res: defaultReviewerScopeResult{
							err: fmt.Errorf("failed to get default reviewers for %s: %w", label, err),
						},
					}
					continue
				}

				conditions := make([]models.DefaultReviewerCondition, 0, len(resp))
				for _, rc := range resp {
					conditions = append(conditions, defaultReviewerConditionFromAPI(rc))
				}
				c.logger.Info("Retrieved default reviewer conditions",
					"project", scope.projectKey,
					"repo", scope.repositorySlug,
					"count", len(conditions))
				outcomes <- outcome{index: idx, res: defaultReviewerScopeResult{conditions: conditions}}
			}
		}()
	}

	for i := range scopes {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(outcomes)

	for o := range outcomes {
		results[o.index] = o.res
	}
	return results
}

func (c *Client) mutateDefaultReviewerConditions(tasks []defaultReviewerTask, requireID bool, action, logMessage string, op defaultReviewerMutationFunc) []defaultReviewerTaskResult {
	results := make([]defaultReviewerTaskResult, len(tasks))
	if len(tasks) == 0 {
		return results
	}

	type outcome struct {
		index  int
		result defaultReviewerTaskResult
	}

	jobs := make(chan defaultReviewerTask, len(tasks))
	outcomes := make(chan outcome, len(tasks))
	workers := c.workerCount(len(tasks))
	resolver := newDefaultReviewerResolver(c)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range jobs {
				scope := defaultReviewerScope{projectKey: task.projectKey, repositorySlug: task.repositorySlug}
				label := defaultReviewerScopeLabel(scope)

				if err := task.condition.Validate(requireID); err != nil {
					wrapped := fmt.Errorf("%s: defaultReviewers[%d]: %w", label, task.conditionIndex, err)
					c.logger.Error("Invalid default reviewer condition",
						"project", task.projectKey,
						"repo", task.repositorySlug,
						"index", task.conditionIndex,
						"error", err)
					outcomes <- outcome{index: task.index, result: defaultReviewerTaskResult{err: wrapped}}
					continue
				}

				req, err := resolver.buildRequest(task.projectKey, task.repositorySlug, task.condition)
				if err != nil {
					wrapped := fmt.Errorf("%s: defaultReviewers[%d]: %w", label, task.conditionIndex, err)
					c.logger.Error("Failed to prepare default reviewer condition",
						"project", task.projectKey,
						"repo", task.repositorySlug,
						"index", task.conditionIndex,
						"error", err)
					outcomes <- outcome{index: task.index, result: defaultReviewerTaskResult{err: wrapped}}
					continue
				}

				resp, httpResp, err := op(task, req)
				if err != nil {
					if httpResp != nil {
						c.logHTTPResponse(httpResp)
					}
					wrapped := fmt.Errorf("failed to %s default reviewer condition in %s: %w", action, label, err)
					c.logger.Error("Failed to "+action+" default reviewer condition",
						"project", task.projectKey,
						"repo", task.repositorySlug,
						"index", task.conditionIndex,
						"error", err)
					outcomes <- outcome{index: task.index, result: defaultReviewerTaskResult{err: wrapped}}
					continue
				}
				if resp == nil {
					wrapped := fmt.Errorf("failed to %s default reviewer condition in %s: empty response", action, label)
					c.logger.Error(wrapped.Error())
					outcomes <- outcome{index: task.index, result: defaultReviewerTaskResult{err: wrapped}}
					continue
				}

				condition := defaultReviewerConditionFromAPI(*resp)
				c.logger.Info(logMessage,
					"project", task.projectKey,
					"repo", task.repositorySlug,
					"id", condition.Id)
				outcomes <- outcome{index: task.index, result: defaultReviewerTaskResult{condition: condition}}
			}
		}()
	}

	for _, task := range tasks {
		jobs <- task
	}
	close(jobs)
	wg.Wait()
	close(outcomes)

	for o := range outcomes {
		results[o.index] = o.result
	}
	return results
}

func (c *Client) deleteDefaultReviewerConditions(tasks []defaultReviewerTask) []error {
	results := make([]error, len(tasks))
	if len(tasks) == 0 {
		return results
	}

	type outcome struct {
		index int
		err   error
	}

	jobs := make(chan defaultReviewerTask, len(tasks))
	outcomes := make(chan outcome, len(tasks))
	workers := c.workerCount(len(tasks))

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range jobs {
				scope := defaultReviewerScope{projectKey: task.projectKey, repositorySlug: task.repositorySlug}
				label := defaultReviewerScopeLabel(scope)
				if task.condition.Id <= 0 {
					wrapped := fmt.Errorf("%s: defaultReviewers[%d]: id is required", label, task.conditionIndex)
					c.logger.Error("Invalid default reviewer condition",
						"project", task.projectKey,
						"repo", task.repositorySlug,
						"index", task.conditionIndex,
						"error", "id is required")
					outcomes <- outcome{index: task.index, err: wrapped}
					continue
				}

				var (
					httpResp *http.Response
					err      error
				)
				if task.repositorySlug == "" {
					httpResp, err = c.api.PullRequestsAPI.
						DeletePullRequestCondition(c.authCtx, task.projectKey, strconv.FormatInt(int64(task.condition.Id), 10)).
						Execute()
				} else {
					httpResp, err = c.api.PullRequestsAPI.
						DeletePullRequestCondition1(c.authCtx, task.projectKey, task.condition.Id, task.repositorySlug).
						Execute()
				}
				if err != nil {
					if httpResp != nil {
						c.logHTTPResponse(httpResp)
						if httpResp.StatusCode == http.StatusNotFound {
							c.logger.Info("Default reviewer condition was already absent (404), skipping",
								"project", task.projectKey,
								"repo", task.repositorySlug,
								"id", task.condition.Id)
							continue
						}
					}
					wrapped := fmt.Errorf("failed to delete default reviewer condition %d in %s: %w", task.condition.Id, label, err)
					c.logger.Error("Failed to delete default reviewer condition",
						"project", task.projectKey,
						"repo", task.repositorySlug,
						"id", task.condition.Id,
						"error", err)
					outcomes <- outcome{index: task.index, err: wrapped}
					continue
				}

				c.logger.Info("Deleted default reviewer condition",
					"project", task.projectKey,
					"repo", task.repositorySlug,
					"id", task.condition.Id)
			}
		}()
	}

	for _, task := range tasks {
		jobs <- task
	}
	close(jobs)
	wg.Wait()
	close(outcomes)

	for o := range outcomes {
		results[o.index] = o.err
	}
	return results
}

// validateDefaultReviewerConditions performs pre-flight validation of all
// conditions (schema and reviewer/group name resolution) without mutating
// anything in Bitbucket. It lets diff --apply fail before the first delete
// instead of leaving a partially applied state.
func (c *Client) validateDefaultReviewerConditions(tasks []defaultReviewerTask, requireID bool) error {
	if len(tasks) == 0 {
		return nil
	}
	resolver := newDefaultReviewerResolver(c)
	var errs []string
	for _, task := range tasks {
		scope := defaultReviewerScope{projectKey: task.projectKey, repositorySlug: task.repositorySlug}
		label := defaultReviewerScopeLabel(scope)
		if err := task.condition.Validate(requireID); err != nil {
			errs = append(errs, fmt.Sprintf("%s: defaultReviewers[%d]: %v", label, task.conditionIndex, err))
			continue
		}
		if _, err := resolver.buildRequest(task.projectKey, task.repositorySlug, task.condition); err != nil {
			errs = append(errs, fmt.Sprintf("%s: defaultReviewers[%d]: %v", label, task.conditionIndex, err))
			continue
		}
		if len(task.condition.Reviewers) == 0 && len(task.condition.ReviewerGroups) == 0 {
			c.logger.Warn("Default reviewer condition has no reviewers or reviewer groups",
				"project", task.projectKey,
				"repo", task.repositorySlug,
				"index", task.conditionIndex)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("default reviewer validation failed: %s", strings.Join(errs, "; "))
	}
	return nil
}

// ValidateProjectDefaultReviewerConditions validates project default reviewer
// conditions and resolves reviewer/group names without applying changes.
func (c *Client) ValidateProjectDefaultReviewerConditions(projects []models.ProjectDefaultReviewers, requireID bool) error {
	return c.validateDefaultReviewerConditions(projectDefaultReviewerTasks(projects), requireID)
}

// ValidateRepositoryDefaultReviewerConditions validates repository default
// reviewer conditions and resolves reviewer/group names without applying changes.
func (c *Client) ValidateRepositoryDefaultReviewerConditions(repos []models.ExtendedRepository, requireID bool) error {
	return c.validateDefaultReviewerConditions(repositoryDefaultReviewerTasks(repos), requireID)
}

func projectDefaultReviewerTasks(projects []models.ProjectDefaultReviewers) []defaultReviewerTask {
	var tasks []defaultReviewerTask
	for _, project := range projects {
		for i, cond := range project.DefaultReviewers {
			tasks = append(tasks, defaultReviewerTask{
				index:          len(tasks),
				projectKey:     project.ProjectKey,
				conditionIndex: i,
				condition:      cond,
			})
		}
	}
	return tasks
}

func repositoryDefaultReviewerTasks(repos []models.ExtendedRepository) []defaultReviewerTask {
	var tasks []defaultReviewerTask
	for _, repo := range repos {
		if repo.DefaultReviewers == nil {
			continue
		}
		for i, cond := range *repo.DefaultReviewers {
			tasks = append(tasks, defaultReviewerTask{
				index:          len(tasks),
				projectKey:     repo.ProjectKey,
				repositorySlug: repo.RepositorySlug,
				conditionIndex: i,
				condition:      cond,
			})
		}
	}
	return tasks
}

func assembleProjectDefaultReviewerResults(projects []models.ProjectDefaultReviewers, results []defaultReviewerTaskResult, errPrefix string) ([]models.ProjectDefaultReviewers, error) {
	out := make([]models.ProjectDefaultReviewers, len(projects))
	offset := 0
	var errs []string

	for i, project := range projects {
		out[i] = models.ProjectDefaultReviewers{
			ProjectKey:       project.ProjectKey,
			DefaultReviewers: []models.DefaultReviewerCondition{},
		}
		for range project.DefaultReviewers {
			if offset >= len(results) {
				break
			}
			res := results[offset]
			offset++
			if res.err != nil {
				errs = append(errs, res.err.Error())
				continue
			}
			out[i].DefaultReviewers = append(out[i].DefaultReviewers, res.condition)
		}
	}

	if len(errs) > 0 {
		return out, fmt.Errorf("%s: %s", errPrefix, strings.Join(errs, "; "))
	}
	return out, nil
}

func assembleRepositoryDefaultReviewerResults(repos []models.ExtendedRepository, results []defaultReviewerTaskResult, errPrefix string) ([]models.ExtendedRepository, error) {
	out := make([]models.ExtendedRepository, len(repos))
	offset := 0
	var errs []string

	for i, repo := range repos {
		out[i] = repo
		conditions := []models.DefaultReviewerCondition{}
		count := 0
		if repo.DefaultReviewers != nil {
			count = len(*repo.DefaultReviewers)
		}
		for range count {
			if offset >= len(results) {
				break
			}
			res := results[offset]
			offset++
			if res.err != nil {
				errs = append(errs, res.err.Error())
				continue
			}
			conditions = append(conditions, res.condition)
		}
		out[i].DefaultReviewers = &conditions
	}

	if len(errs) > 0 {
		return out, fmt.Errorf("%s: %s", errPrefix, strings.Join(errs, "; "))
	}
	return out, nil
}

// GetProjectDefaultReviewers fetches default reviewer conditions for multiple projects.
func (c *Client) GetProjectDefaultReviewers(projects []models.ProjectDefaultReviewers) ([]models.ProjectDefaultReviewers, error) {
	scopes := make([]defaultReviewerScope, len(projects))
	for i, project := range projects {
		scopes[i] = defaultReviewerScope{projectKey: project.ProjectKey}
	}

	scopeResults := c.getDefaultReviewerConditions(scopes)
	out := make([]models.ProjectDefaultReviewers, len(projects))
	var errs []string
	for i, project := range projects {
		conditions := []models.DefaultReviewerCondition{}
		if scopeResults[i].err != nil {
			errs = append(errs, scopeResults[i].err.Error())
		} else if scopeResults[i].conditions != nil {
			conditions = scopeResults[i].conditions
		}
		out[i] = models.ProjectDefaultReviewers{
			ProjectKey:       project.ProjectKey,
			DefaultReviewers: conditions,
		}
	}

	if len(errs) > 0 {
		return out, fmt.Errorf("errors occurred fetching project default reviewers: %s", strings.Join(errs, "; "))
	}
	return out, nil
}

// CreateProjectDefaultReviewers creates default reviewer conditions for multiple projects.
func (c *Client) CreateProjectDefaultReviewers(projects []models.ProjectDefaultReviewers) ([]models.ProjectDefaultReviewers, error) {
	tasks := projectDefaultReviewerTasks(projects)
	results := c.mutateDefaultReviewerConditions(tasks, false, "create", "Created default reviewer condition",
		func(task defaultReviewerTask, req openapi.RestDefaultReviewersRequest) (*openapi.RestPullRequestCondition, *http.Response, error) {
			return c.api.PullRequestsAPI.
				CreatePullRequestCondition(c.authCtx, task.projectKey).
				RestDefaultReviewersRequest(req).
				Execute()
		})
	return assembleProjectDefaultReviewerResults(projects, results, "errors occurred creating project default reviewers")
}

// UpdateProjectDefaultReviewers updates default reviewer conditions for multiple projects.
func (c *Client) UpdateProjectDefaultReviewers(projects []models.ProjectDefaultReviewers) ([]models.ProjectDefaultReviewers, error) {
	tasks := projectDefaultReviewerTasks(projects)
	results := c.mutateDefaultReviewerConditions(tasks, true, "update", "Updated default reviewer condition",
		func(task defaultReviewerTask, req openapi.RestDefaultReviewersRequest) (*openapi.RestPullRequestCondition, *http.Response, error) {
			id := strconv.FormatInt(int64(task.condition.Id), 10)
			return c.api.PullRequestsAPI.
				UpdatePullRequestCondition(c.authCtx, task.projectKey, id).
				RestDefaultReviewersRequest(req).
				Execute()
		})
	return assembleProjectDefaultReviewerResults(projects, results, "errors occurred updating project default reviewers")
}

// DeleteProjectDefaultReviewers deletes default reviewer conditions for multiple projects.
func (c *Client) DeleteProjectDefaultReviewers(projects []models.ProjectDefaultReviewers) error {
	tasks := projectDefaultReviewerTasks(projects)
	errs := c.deleteDefaultReviewerConditions(tasks)
	var msgs []string
	for _, err := range errs {
		if err != nil {
			msgs = append(msgs, err.Error())
		}
	}
	if len(msgs) > 0 {
		return fmt.Errorf("errors occurred deleting project default reviewers: %s", strings.Join(msgs, "; "))
	}
	return nil
}

// GetRepositoryDefaultReviewers fetches default reviewer conditions for multiple repositories.
func (c *Client) GetRepositoryDefaultReviewers(repos []models.ExtendedRepository) ([]models.ExtendedRepository, error) {
	scopes := make([]defaultReviewerScope, len(repos))
	for i, repo := range repos {
		scopes[i] = defaultReviewerScope{projectKey: repo.ProjectKey, repositorySlug: repo.RepositorySlug}
	}

	scopeResults := c.getDefaultReviewerConditions(scopes)
	out := make([]models.ExtendedRepository, len(repos))
	var errs []string
	for i, repo := range repos {
		conditions := []models.DefaultReviewerCondition{}
		if scopeResults[i].err != nil {
			errs = append(errs, scopeResults[i].err.Error())
		} else if scopeResults[i].conditions != nil {
			conditions = scopeResults[i].conditions
		}
		out[i] = repo
		out[i].DefaultReviewers = &conditions
	}

	if len(errs) > 0 {
		return out, fmt.Errorf("errors occurred fetching repository default reviewers: %s", strings.Join(errs, "; "))
	}
	return out, nil
}

// CreateRepositoryDefaultReviewers creates default reviewer conditions for multiple repositories.
func (c *Client) CreateRepositoryDefaultReviewers(repos []models.ExtendedRepository) ([]models.ExtendedRepository, error) {
	tasks := repositoryDefaultReviewerTasks(repos)
	results := c.mutateDefaultReviewerConditions(tasks, false, "create", "Created default reviewer condition",
		func(task defaultReviewerTask, req openapi.RestDefaultReviewersRequest) (*openapi.RestPullRequestCondition, *http.Response, error) {
			return c.api.PullRequestsAPI.
				CreatePullRequestCondition1(c.authCtx, task.projectKey, task.repositorySlug).
				RestDefaultReviewersRequest(req).
				Execute()
		})
	return assembleRepositoryDefaultReviewerResults(repos, results, "errors occurred creating repository default reviewers")
}

// UpdateRepositoryDefaultReviewers updates default reviewer conditions for multiple repositories.
func (c *Client) UpdateRepositoryDefaultReviewers(repos []models.ExtendedRepository) ([]models.ExtendedRepository, error) {
	tasks := repositoryDefaultReviewerTasks(repos)
	results := c.mutateDefaultReviewerConditions(tasks, true, "update", "Updated default reviewer condition",
		func(task defaultReviewerTask, req openapi.RestDefaultReviewersRequest) (*openapi.RestPullRequestCondition, *http.Response, error) {
			id := strconv.FormatInt(int64(task.condition.Id), 10)
			return c.api.PullRequestsAPI.
				UpdatePullRequestCondition1(c.authCtx, task.projectKey, id, task.repositorySlug).
				UpdatePullRequestCondition1Request(defaultReviewerRequestToRepoUpdate(req)).
				Execute()
		})
	return assembleRepositoryDefaultReviewerResults(repos, results, "errors occurred updating repository default reviewers")
}

// AreDefaultReviewerConditionsEqual compares two default reviewer conditions
// semantically for diff/apply. Reviewers and reviewer groups are compared as
// unordered sets. When both sides have an ID it is used for matching,
// otherwise the name is used. DisplayId and matcher type Name are derived
// metadata and are ignored, as is the reviewer group description.
func AreDefaultReviewerConditionsEqual(a, b models.DefaultReviewerCondition) bool {
	if a.RequiredApprovals != b.RequiredApprovals {
		return false
	}
	if !defaultReviewerMatchersEqual(a.SourceMatcher, b.SourceMatcher) {
		return false
	}
	if !defaultReviewerMatchersEqual(a.TargetMatcher, b.TargetMatcher) {
		return false
	}
	if !defaultReviewerUsersEqual(a.Reviewers, b.Reviewers) {
		return false
	}
	return defaultReviewerGroupsEqual(a.ReviewerGroups, b.ReviewerGroups)
}

func defaultReviewerMatchersEqual(a, b *models.DefaultReviewerMatcher) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.Id != b.Id {
		return false
	}
	if (a.Type == nil) != (b.Type == nil) {
		return false
	}
	if a.Type != nil && a.Type.Id != b.Type.Id {
		return false
	}
	return true
}

func defaultReviewerUsersEqual(a, b []models.DefaultReviewerUser) bool {
	if len(a) != len(b) {
		return false
	}
	matched := make([]bool, len(b))
	for _, x := range a {
		found := false
		for j, y := range b {
			if matched[j] {
				continue
			}
			if defaultReviewerUsersMatch(x, y) {
				matched[j] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func defaultReviewerUsersMatch(a, b models.DefaultReviewerUser) bool {
	if a.Id > 0 && b.Id > 0 {
		return a.Id == b.Id
	}
	return a.Name != "" && b.Name != "" && a.Name == b.Name
}

func defaultReviewerGroupsEqual(a, b []models.DefaultReviewerGroup) bool {
	if len(a) != len(b) {
		return false
	}
	matched := make([]bool, len(b))
	for _, x := range a {
		found := false
		for j, y := range b {
			if matched[j] {
				continue
			}
			if defaultReviewerGroupsMatch(x, y) {
				matched[j] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func defaultReviewerGroupsMatch(a, b models.DefaultReviewerGroup) bool {
	if a.Id > 0 && b.Id > 0 {
		return a.Id == b.Id
	}
	return a.Name != "" && b.Name != "" && a.Name == b.Name
}

// DeleteRepositoryDefaultReviewers deletes default reviewer conditions for multiple repositories.
func (c *Client) DeleteRepositoryDefaultReviewers(repos []models.ExtendedRepository) error {
	tasks := repositoryDefaultReviewerTasks(repos)
	errs := c.deleteDefaultReviewerConditions(tasks)
	var msgs []string
	for _, err := range errs {
		if err != nil {
			msgs = append(msgs, err.Error())
		}
	}
	if len(msgs) > 0 {
		return fmt.Errorf("errors occurred deleting repository default reviewers: %s", strings.Join(msgs, "; "))
	}
	return nil
}
