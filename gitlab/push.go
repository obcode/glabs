package gitlab

import (
	"fmt"

	"github.com/obcode/glabs/v3/config"
	"github.com/obcode/glabs/v3/git"
)

func (c *Client) Push(assignmentCfg *config.AssignmentConfig, branchname string) error {
	branch, ok := assignmentCfg.DeferredBranches[branchname]
	if !ok {
		return fmt.Errorf("no config for deferred branch %q found", branchname)
	}

	sourceRepo, err := git.PrepareSourceRepo(c.rep, c.gitAuth(), c.committer, branch.URL, branch.FromBranch, branch.Orphan, branch.OrphanMessage)
	if err != nil {
		return err
	}

	for _, name := range targetRepoNames(assignmentCfg) {
		projectname := assignmentCfg.Path + "/" + name

		project, err := c.getProjectByName(projectname)
		if err != nil {
			return err
		}

		err = git.Push(c.rep, assignmentCfg, projectname, sourceRepo, branch.ToBranch, true, project)
		if err != nil {
			return err
		}
	}

	return nil
}
