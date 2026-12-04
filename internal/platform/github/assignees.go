package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// AddAssignee adds one login to the assignees of an issue, and keeps the
// assignees that the issue has (CWK-ACCESS-010, cumin sets the assignee).
// Official: "Add assignees to an issue" (assignees; 201; "Users already
// assigned to an issue are not replaced"); Permissions required for GitHub
// Apps: Issues write. GitHub answers 201 also when it cannot assign the
// login: "Only users with push access can add assignees to an issue.
// Assignees are silently ignored otherwise." So an answer whose assignees
// do not list the login is an error. Logins are compared without case, as
// GitHub compares them.
func (c *AppClient) AddAssignee(ctx context.Context, token, owner, repo string, number int, login string) error {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/assignees", owner, repo, number)
	body := map[string]any{"assignees": []string{login}}
	var issue struct {
		Assignees []struct {
			Login string `json:"login"`
		} `json:"assignees"`
	}
	if err := c.do(ctx, token, http.MethodPost, path, path, body, http.StatusCreated, &issue); err != nil {
		return fmt.Errorf("github: add the assignee %s to %s/%s#%d: %w", login, owner, repo, number, err)
	}
	for _, assignee := range issue.Assignees {
		if strings.EqualFold(assignee.Login, login) {
			return nil
		}
	}
	return fmt.Errorf("github: add the assignee %s to %s/%s#%d: GitHub did not assign the login", login, owner, repo, number)
}
