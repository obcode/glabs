package gitlab

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/logrusorgru/aurora"
	"github.com/obcode/glabs/v3/config"
	"github.com/rs/zerolog/log"
	gitlab "gitlab.com/gitlab-org/api/client-go/v2"
)

// CopyIssueOptions controls CopyIssue.
type CopyIssueOptions struct {
	// DryRun reports what would happen and changes nothing.
	DryRun bool
	// Update overwrites title and description of an existing (marked) copy and adds the
	// source labels. Without it an existing copy is reported and left alone.
	Update bool
	// DueDate is set on the copied issue (and on an updated one).
	DueDate *gitlab.ISOTime
}

// IssueCopyOutcome is what happened to one source issue in one repository.
type IssueCopyOutcome string

const (
	IssueCopyCreated        IssueCopyOutcome = "created"
	IssueCopyWouldCreate    IssueCopyOutcome = "would create"
	IssueCopyPresent        IssueCopyOutcome = "already present"
	IssueCopyPresentByTitle IssueCopyOutcome = "probably present"
	IssueCopyUpdated        IssueCopyOutcome = "updated"
	IssueCopyWouldUpdate    IssueCopyOutcome = "would update"
	IssueCopyMissing        IssueCopyOutcome = "repository missing"
	IssueCopyArchived       IssueCopyOutcome = "repository archived"
	IssueCopyFailed         IssueCopyOutcome = "failed"
)

// IssueCopyResult is the outcome for one source issue in one repository. A repository that
// is missing or archived yields a single result with SourceIssue 0.
type IssueCopyResult struct {
	Repo        string
	SourceIssue int
	Outcome     IssueCopyOutcome
	// TargetIID is the issue in the repository, when one exists or was created.
	TargetIID int64
	Err       error
}

// IssueStatusRow is one repository in the read-only status overview.
type IssueStatusRow struct {
	Repo     string
	Outcome  IssueCopyOutcome // empty, IssueCopyMissing, IssueCopyArchived or IssueCopyFailed
	Archived bool
	// Issues maps a startercode issue number to the issue that carries its marker.
	Issues map[int]int64
	Err    error
}

// targetRepoNames lists the repositories of an assignment, restricted to the selected
// groups or students when the config was built with a selection.
func targetRepoNames(assignmentCfg *config.AssignmentConfig) []string {
	names := make([]string, 0)

	switch assignmentCfg.Per {
	case config.PerStudent:
		for _, student := range assignmentCfg.Students {
			names = append(names, assignmentCfg.RepoNameForStudent(student))
		}
	case config.PerGroup:
		for _, grp := range assignmentCfg.Groups {
			names = append(names, assignmentCfg.RepoNameForGroup(grp))
		}
	}

	return names
}

// lookupTargetProject loads a student/group repository. A missing one is reported as
// IssueCopyMissing, any other lookup error as IssueCopyFailed.
func (c *Client) lookupTargetProject(path string) (*gitlab.Project, IssueCopyOutcome, error) {
	project, resp, err := c.Projects.GetProject(path, &gitlab.GetProjectOptions{})
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, IssueCopyMissing, err
		}
		return nil, IssueCopyFailed, err
	}
	return project, "", nil
}

// existingStartercodeIssues indexes the issues of a target project: by the startercode
// marker, and — for copies made before the marker existed — unmarked issues by title.
type existingStartercodeIssues struct {
	byNumber        map[int]*gitlab.Issue
	unmarkedByTitle map[string]*gitlab.Issue
}

// findStartercodeIssues lists every issue of the project (all states) and scans the
// descriptions locally. GitLab's search is full-text and not a reliable way to find an HTML
// comment; student and team repositories hold few issues, so listing them all is cheap.
func (c *Client) findStartercodeIssues(project *gitlab.Project) (*existingStartercodeIssues, error) {
	found := &existingStartercodeIssues{
		byNumber:        make(map[int]*gitlab.Issue),
		unmarkedByTitle: make(map[string]*gitlab.Issue),
	}

	opts := &gitlab.ListProjectIssuesOptions{
		ListOptions: gitlab.ListOptions{PerPage: 100},
		State:       gitlab.Ptr("all"),
	}
	for {
		issues, resp, err := c.Issues.ListProjectIssues(project.ID, opts)
		if err != nil {
			return nil, fmt.Errorf("could not list issues of %s: %w", project.PathWithNamespace, err)
		}
		for _, issue := range issues {
			if issue == nil {
				continue
			}
			numbers := startercodeIssueNumbers(issue.Description)
			if len(numbers) == 0 {
				if prev, ok := found.unmarkedByTitle[issue.Title]; !ok || issue.IID < prev.IID {
					found.unmarkedByTitle[issue.Title] = issue
				}
				continue
			}
			for _, n := range numbers {
				// Duplicates from an earlier mishap: the oldest copy is the one that counts.
				if prev, ok := found.byNumber[n]; !ok || issue.IID < prev.IID {
					found.byNumber[n] = issue
				}
			}
		}
		if resp == nil || resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	return found, nil
}

// CopyIssue copies startercode issue issueNumber into every repository of the assignment
// (or the selected ones). It is idempotent: a repository that already carries a copy — found
// by the marker in its description — is reported and skipped. A missing or archived
// repository is reported, never fatal for the others.
//
// With `issues.includeChildTasks` the issue's child tasks come along, exactly like at
// generate; each carries its own marker, so idempotence holds per source issue.
//
// The returned error is reserved for failures that concern every repository (no
// startercode, source issue not found); per-repository problems are in the results.
func (c *Client) CopyIssue(assignmentCfg *config.AssignmentConfig, issueNumber int, opts CopyIssueOptions) ([]IssueCopyResult, error) {
	if assignmentCfg.Startercode == nil || assignmentCfg.Startercode.URL == "" {
		return nil, fmt.Errorf("assignment %s has no startercode, so there is no issue to copy", assignmentCfg.Name)
	}
	if assignmentCfg.Per != config.PerStudent && assignmentCfg.Per != config.PerGroup {
		return nil, fmt.Errorf("it is only possible to copy issues for students or groups, not for %v", assignmentCfg.Per)
	}

	starterProject, err := c.getStartercodeProject(assignmentCfg)
	if err != nil {
		return nil, err
	}

	includeChildTasks := assignmentCfg.Issues != nil && assignmentCfg.Issues.IncludeChildTasks
	plan, err := c.resolveIssuePlanForReplication(starterProject, []int{issueNumber}, includeChildTasks)
	if err != nil {
		return nil, err
	}

	payloads := make(map[int]*issueReplicationPayload, len(plan.OrderedIssues))
	for _, number := range plan.OrderedIssues {
		payload, loadErr := c.loadIssueForReplication(starterProject, number, false)
		if loadErr != nil {
			return nil, loadErr
		}
		payloads[number] = payload
	}

	c.rep.Println(aurora.Sprintf(aurora.Cyan("copying startercode issue #%d %q%s"),
		aurora.Yellow(issueNumber), payloads[issueNumber].Title, dryRunSuffix(opts.DryRun)))
	if len(plan.OrderedIssues) > 1 {
		c.rep.Println(aurora.Sprintf(aurora.Cyan("  including child tasks %v"), plan.OrderedIssues[1:]))
	}

	results := make([]IssueCopyResult, 0)
	for _, name := range targetRepoNames(assignmentCfg) {
		results = append(results, c.copyIssueToRepo(assignmentCfg, name, starterProject, plan, payloads, opts)...)
	}

	c.rep.Println(summarizeIssueCopy(results))
	return results, nil
}

func dryRunSuffix(dryRun bool) string {
	if dryRun {
		return " (dry run, nothing is changed)"
	}
	return ""
}

func (c *Client) copyIssueToRepo(assignmentCfg *config.AssignmentConfig, name string, starterProject *gitlab.Project,
	plan *issueReplicationPlan, payloads map[int]*issueReplicationPayload, opts CopyIssueOptions) []IssueCopyResult {
	path := assignmentCfg.Path + "/" + name

	project, outcome, err := c.lookupTargetProject(path)
	if err != nil {
		c.rep.Println(aurora.Sprintf(aurora.Red("  %s: %s (%v)"), aurora.Yellow(name), outcome, err))
		return []IssueCopyResult{{Repo: name, Outcome: outcome, Err: err}}
	}
	if project.Archived {
		c.rep.Println(aurora.Sprintf(aurora.Yellow("  %s: %s, skipped"), name, IssueCopyArchived))
		return []IssueCopyResult{{Repo: name, Outcome: IssueCopyArchived}}
	}

	existing, err := c.findStartercodeIssues(project)
	if err != nil {
		c.rep.Println(aurora.Sprintf(aurora.Red("  %s: %s (%v)"), aurora.Yellow(name), IssueCopyFailed, err))
		return []IssueCopyResult{{Repo: name, Outcome: IssueCopyFailed, Err: err}}
	}

	results := make([]IssueCopyResult, 0, len(plan.OrderedIssues))
	targetIIDs := make(map[int]int64, len(plan.OrderedIssues))
	createdNow := make(map[int]bool, len(plan.OrderedIssues))

	for _, number := range plan.OrderedIssues {
		payload := payloads[number]
		_, isChild := plan.ParentByChild[number]
		res := IssueCopyResult{Repo: name, SourceIssue: number}

		// The due date belongs to the milestone issue, not to its child tasks.
		var due *gitlab.ISOTime
		if !isChild {
			due = opts.DueDate
		}

		switch present, byTitle := existing.byNumber[number], existing.unmarkedByTitle[payload.Title]; {
		case present != nil && opts.Update:
			res.TargetIID = present.IID
			if opts.DryRun {
				res.Outcome = IssueCopyWouldUpdate
			} else if err := c.updateReplicatedIssue(starterProject, project, present, payload, due); err != nil {
				res.Outcome, res.Err = IssueCopyFailed, err
			} else {
				res.Outcome = IssueCopyUpdated
			}
		case present != nil:
			res.Outcome, res.TargetIID = IssueCopyPresent, present.IID
		case byTitle != nil:
			// A copy from before the marker existed, or a team issue that happens to share
			// the title. Either way it is not ours to overwrite, and creating a second one
			// is what this command promises not to do.
			res.Outcome, res.TargetIID = IssueCopyPresentByTitle, byTitle.IID
		case opts.DryRun:
			res.Outcome = IssueCopyWouldCreate
		default:
			iid, err := c.replicateIssuePayload(starterProject, project, payload, replicateOptions{AsTask: isChild, DueDate: due})
			if err != nil {
				res.Outcome, res.Err = IssueCopyFailed, err
			} else {
				res.Outcome, res.TargetIID = IssueCopyCreated, int64(iid)
				createdNow[number] = true
			}
		}

		if res.TargetIID != 0 {
			targetIIDs[number] = res.TargetIID
		}
		c.reportIssueCopy(res)
		results = append(results, res)
	}

	// Hang newly created child tasks under their parent, whether that parent was created now
	// or already existed. Children that were already there keep whatever parent they have.
	for child, parent := range plan.ParentByChild {
		if !createdNow[child] || targetIIDs[parent] == 0 {
			continue
		}
		if err := c.attachChildTaskToParent(project, int(targetIIDs[parent]), int(targetIIDs[child])); err != nil {
			log.Error().Err(err).Str("project", project.PathWithNamespace).
				Int("sourceParentIssue", parent).Int("sourceChildIssue", child).
				Msg("cannot attach copied child task to parent")
			c.rep.Println(aurora.Sprintf(aurora.Red("  %s: child task #%d not attached to its parent: %v"), name, child, err))
		}
	}

	return results
}

func (c *Client) reportIssueCopy(res IssueCopyResult) {
	var detail string
	switch {
	case res.Err != nil:
		detail = fmt.Sprintf(" (%v)", res.Err)
	case res.Outcome == IssueCopyPresentByTitle:
		detail = fmt.Sprintf(" as #%d (same title, no glabs marker), skipped", res.TargetIID)
	case res.Outcome == IssueCopyPresent:
		detail = fmt.Sprintf(" as #%d, skipped", res.TargetIID)
	case res.TargetIID != 0:
		detail = fmt.Sprintf(" as #%d", res.TargetIID)
	}

	line := fmt.Sprintf("  %s: startercode issue #%d %s%s", res.Repo, res.SourceIssue, res.Outcome, detail)
	switch res.Outcome {
	case IssueCopyFailed:
		c.rep.Println(aurora.Red(line))
	case IssueCopyCreated, IssueCopyUpdated:
		c.rep.Println(aurora.Green(line))
	default:
		c.rep.Println(line)
	}
}

func summarizeIssueCopy(results []IssueCopyResult) string {
	counts := make(map[IssueCopyOutcome]int)
	for _, r := range results {
		counts[r.Outcome]++
	}

	order := []IssueCopyOutcome{
		IssueCopyCreated, IssueCopyWouldCreate, IssueCopyUpdated, IssueCopyWouldUpdate,
		IssueCopyPresent, IssueCopyPresentByTitle, IssueCopyMissing, IssueCopyArchived, IssueCopyFailed,
	}
	parts := make([]string, 0, len(order))
	for _, o := range order {
		if counts[o] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[o], o))
		}
	}
	if len(parts) == 0 {
		return "summary: no repositories"
	}
	return "summary: " + strings.Join(parts, ", ")
}

// updateReplicatedIssue brings an existing copy up to date with the source: title and
// description (with marker) are replaced, source labels are added — labels the team set
// itself stay. State and assignees are the team's business and are left alone.
func (c *Client) updateReplicatedIssue(sourceProject, targetProject *gitlab.Project, existing *gitlab.Issue,
	issue *issueReplicationPayload, due *gitlab.ISOTime) error {
	updateOpts := &gitlab.UpdateIssueOptions{
		Title:       gitlab.Ptr(issue.Title),
		Description: gitlab.Ptr(withStartercodeMarker(issue.Description, issue.Number)),
		DueDate:     due,
	}
	if len(issue.Labels) > 0 {
		if _, err := c.ensureLabels(sourceProject, targetProject, issue.Labels); err != nil {
			log.Debug().Err(err).Str("targetProject", targetProject.PathWithNamespace).
				Msg("could not prepare labels in target project; updating without them")
		} else {
			updateOpts.AddLabels = gitlab.Ptr(gitlab.LabelOptions(issue.Labels))
		}
	}

	if _, _, err := c.Issues.UpdateIssue(targetProject.ID, existing.IID, updateOpts); err != nil {
		return fmt.Errorf("could not update issue #%d in %s: %w", existing.IID, targetProject.PathWithNamespace, err)
	}
	return nil
}

// IssueStatus shows, read-only, which startercode issues each repository of the assignment
// already carries (by marker). Missing and archived repositories are listed as such.
func (c *Client) IssueStatus(assignmentCfg *config.AssignmentConfig) ([]IssueStatusRow, error) {
	if assignmentCfg.Per != config.PerStudent && assignmentCfg.Per != config.PerGroup {
		return nil, fmt.Errorf("it is only possible to show issues for students or groups, not for %v", assignmentCfg.Per)
	}

	rows := make([]IssueStatusRow, 0)
	for _, name := range targetRepoNames(assignmentCfg) {
		row := IssueStatusRow{Repo: name, Issues: map[int]int64{}}

		project, outcome, err := c.lookupTargetProject(assignmentCfg.Path + "/" + name)
		if err != nil {
			row.Outcome, row.Err = outcome, err
			rows = append(rows, row)
			c.reportIssueStatus(row)
			continue
		}
		// Archived repositories can still be read, so they are listed with their issues.
		row.Archived = project.Archived

		existing, err := c.findStartercodeIssues(project)
		if err != nil {
			row.Outcome, row.Err = IssueCopyFailed, err
		} else {
			for number, issue := range existing.byNumber {
				row.Issues[number] = issue.IID
			}
		}
		rows = append(rows, row)
		c.reportIssueStatus(row)
	}

	return rows, nil
}

func (c *Client) reportIssueStatus(row IssueStatusRow) {
	if row.Err != nil {
		c.rep.Println(aurora.Sprintf(aurora.Red("%s: %s (%v)"), aurora.Yellow(row.Repo), row.Outcome, row.Err))
		return
	}

	numbers := make([]int, 0, len(row.Issues))
	for n := range row.Issues {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)

	parts := make([]string, 0, len(numbers))
	for _, n := range numbers {
		parts = append(parts, fmt.Sprintf("#%d", n))
	}
	list := strings.Join(parts, " ")
	if list == "" {
		list = "no startercode issues"
	}

	suffix := ""
	if row.Archived {
		suffix = aurora.Yellow(" (archived)").String()
	}
	c.rep.Println(aurora.Sprintf("%s: %s%s", aurora.Yellow(row.Repo), list, suffix))
}
