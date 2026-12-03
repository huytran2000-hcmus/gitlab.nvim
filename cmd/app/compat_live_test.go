package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/harrisoncramer/gitlab.nvim/cmd/app/git"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// Opt-in, read-only verification. No fixture or credential is saved to disk.
func TestCompatibilityLive(t *testing.T) {
	project := os.Getenv("GITLAB_COMPAT_PROJECT")
	if project == "" {
		t.Skip("set GITLAB_COMPAT_PROJECT and GITLAB_COMPAT_MR for read-only live verification")
	}
	mr, err := strconv.ParseInt(os.Getenv("GITLAB_COMPAT_MR"), 10, 64)
	if err != nil {
		t.Fatal("GITLAB_COMPAT_MR must be an integer")
	}
	originalOptions := pluginOptions
	t.Cleanup(func() { pluginOptions = originalOptions })
	pluginOptions.GitlabUrl = os.Getenv("GITLAB_URL")
	pluginOptions.AuthToken = os.Getenv("GITLAB_TOKEN")
	client, err := NewClient()
	if err != nil {
		t.Fatal("could not initialize client")
	}
	info, _, err := client.GetMergeRequest(project, mr, nil)
	if err != nil {
		t.Fatal("could not read MR")
	}
	discussions, _, err := client.ListMergeRequestDiscussions(project, mr,
		&gitlab.ListMergeRequestDiscussionsOptions{ListOptions: gitlab.ListOptions{PerPage: 100}})
	if err != nil {
		t.Fatal("could not decode discussions")
	}
	parts := strings.Split(project, "/")
	d := data{
		projectInfo: &ProjectInfo{ProjectId: strconv.FormatInt(info.ProjectID, 10), MergeId: mr},
		gitInfo: &git.GitData{
			Namespace:   strings.Join(parts[:len(parts)-1], "/"),
			ProjectName: parts[len(parts)-1],
		},
	}
	mergeability := httptest.NewRecorder()
	mergeabilityChecksService{d, client}.ServeHTTP(mergeability,
		httptest.NewRequest(http.MethodGet, "/mr/info/mergeability", nil))
	assert(t, mergeability.Code, http.StatusOK)
	var checks MergeabilityChecksResponse
	assert(t, json.Unmarshal(mergeability.Body.Bytes(), &checks), nil)
	if checks.MergeabilityChecks == nil {
		t.Fatal("mergeability checks must be an array")
	}
	drafts := httptest.NewRecorder()
	draftNoteService{d, client}.ServeHTTP(drafts,
		httptest.NewRequest(http.MethodGet, "/mr/draft_notes/", nil))
	assert(t, drafts.Code, http.StatusOK)
	var notes ListDraftNotesResponse
	assert(t, json.Unmarshal(drafts.Body.Bytes(), &notes), nil)
	t.Logf("discussions decoded: %d; mergeability available: %t; drafts available: %t",
		len(discussions), checks.Available, notes.Available)
}
