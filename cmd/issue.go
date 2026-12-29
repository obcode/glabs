package cmd

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/logrusorgru/aurora/v4"
	"github.com/obcode/glabs/v3/config"
	"github.com/obcode/glabs/v3/gitlab"
	"github.com/spf13/cobra"
	gitlabapi "gitlab.com/gitlab-org/api/client-go/v2"
)

var (
	issueDryRun bool
	issueUpdate bool
	issueStatus bool
	issueDue    string
)

func init() {
	issueCmd.Flags().BoolVar(&issueDryRun, "dry-run", false, "show per repository what would happen, change nothing")
	issueCmd.Flags().BoolVar(&issueUpdate, "update", false, "overwrite title and description of an existing copy and add the source labels")
	issueCmd.Flags().BoolVar(&issueStatus, "status", false, "show which startercode issues each repository already has (read-only)")
	issueCmd.Flags().StringVar(&issueDue, "due", "", "due date of the copied issue (YYYY-MM-DD)")
	rootCmd.AddCommand(issueCmd)
}

var issueCmd = &cobra.Command{
	Use:   "issue course assignment issue-number [groups...|students...]",
	Short: "Copy an issue from the startercode project into existing repos",
	Long: `Copy an issue from the startercode project into the existing repositories
of an assignment, or only into the given groups or students. Title, description
and labels are copied as at generate.

Every copy carries an invisible marker in its description, so running the command
again creates no duplicate: repositories that already have the issue are reported
and skipped. Missing or archived repositories are reported, not fatal.

	glabs issue course assignment 3 --dry-run     # what would happen
	glabs issue course assignment 3 --due 2027-05-14
	glabs issue --status course assignment        # which repo has which issue`,
	Args: issueArgs,
	Run: func(cmd *cobra.Command, args []string) {
		if issueStatus {
			runIssueStatus(args)
			return
		}
		runIssueCopy(args)
	},
}

// issueArgs validates the positional arguments: the issue number is required for copying
// and not taken in --status mode, where everything after the assignment selects repos.
func issueArgs(cmd *cobra.Command, args []string) error {
	if issueStatus {
		if issueUpdate || issueDue != "" {
			return errors.New("--status is read-only and cannot be combined with --update or --due")
		}
		return cobra.MinimumNArgs(2)(cmd, args) //nolint:mnd
	}
	if err := cobra.MinimumNArgs(3)(cmd, args); err != nil { //nolint:mnd
		return err
	}
	if _, err := parseIssueNumber(args[2]); err != nil {
		return err
	}
	if _, err := parseDueDate(issueDue); err != nil {
		return err
	}
	return nil
}

func parseIssueNumber(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("issue number must be a positive integer, got %q", s)
	}
	return n, nil
}

func parseDueDate(s string) (*gitlabapi.ISOTime, error) {
	if s == "" {
		return nil, nil
	}
	due, err := gitlabapi.ParseISOTime(s)
	if err != nil {
		return nil, fmt.Errorf("--due must be a date like 2027-05-14, got %q", s)
	}
	return &due, nil
}

func runIssueStatus(args []string) {
	assignmentConfig, err := config.GetAssignmentConfig(args[0], args[1], args[2:]...)
	if err != nil {
		er(err)
	}
	c, err := gitlab.NewClientFromViper()
	if err != nil {
		er(err)
	}
	if _, err := c.IssueStatus(assignmentConfig); err != nil {
		er(err)
	}
}

func runIssueCopy(args []string) {
	issueNumber, _ := parseIssueNumber(args[2]) // validated in issueArgs
	due, _ := parseDueDate(issueDue)            // validated in issueArgs

	assignmentConfig, err := config.GetAssignmentConfig(args[0], args[1], args[3:]...)
	if err != nil {
		er(err)
	}

	if !issueDryRun {
		fmt.Println(assignmentConfig.Show())
		fmt.Println(aurora.Sprintf(aurora.Magenta("Copy startercode issue #%d into the repositories above?"), aurora.Yellow(issueNumber)))
		if issueUpdate {
			fmt.Println(aurora.Red("--update overwrites title and description of existing copies."))
		}
		fmt.Println(aurora.Magenta("Config okay? Press 'Enter' to continue or 'Ctrl-C' to stop ..."))
		fmt.Scanln() //nolint:errcheck
	}

	c, err := gitlab.NewClientFromViper()
	if err != nil {
		er(err)
	}
	if _, err := c.CopyIssue(assignmentConfig, issueNumber, gitlab.CopyIssueOptions{
		DryRun:  issueDryRun,
		Update:  issueUpdate,
		DueDate: due,
	}); err != nil {
		er(err)
	}
}
