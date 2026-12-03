package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

type MergeabilityCheck struct {
	Identifier string `json:"identifier"`
	Status     string `json:"status"`
}

type MergeabilityChecksResponse struct {
	SuccessResponse
	MergeabilityChecks []*MergeabilityCheck `json:"mergeability_checks"`
	Available          bool                 `json:"available"`
}

type mergeabilityChecksGraphQLResponse struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Data struct {
		Project struct {
			MergeRequest struct {
				MergeabilityChecks []*MergeabilityCheck `json:"mergeabilityChecks"`
			} `json:"mergeRequest"`
		} `json:"project"`
	} `json:"data"`
}

const mergeabilityChecksQuery = `
query GetMergeabilityChecks($projectPath: ID!, $iid: String!) {
	project(fullPath: $projectPath) {
		mergeRequest(iid: $iid) {
			mergeabilityChecks {
				identifier
				status
			}
		}
	}
}
`

type mergeabilityChecksService struct {
	data
	client gitlab.GraphQLInterface
}

func (a mergeabilityChecksService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	checks, err := a.fetchMergeabilityChecks()
	if err != nil {
		handleError(w, err, "Could not get mergeability checks", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	response := MergeabilityChecksResponse{
		SuccessResponse:    SuccessResponse{Message: "Mergeability checks retrieved"},
		MergeabilityChecks: checks,
		Available:          checks != nil,
	}
	if response.MergeabilityChecks == nil {
		response.MergeabilityChecks = []*MergeabilityCheck{}
	}

	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		handleError(w, err, "Could not encode response", http.StatusInternalServerError)
	}
}

func (a mergeabilityChecksService) fetchMergeabilityChecks() ([]*MergeabilityCheck, error) {
	var response mergeabilityChecksGraphQLResponse

	_, err := a.client.Do(gitlab.GraphQLQuery{
		Query: mergeabilityChecksQuery,
		Variables: map[string]any{
			"projectPath": a.gitInfo.ProjectPath(),
			"iid":         fmt.Sprintf("%d", a.projectInfo.MergeId),
		},
	}, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch mergeability checks: %w", err)
	}

	// GraphQL schema errors can arrive with HTTP 200. Only the missing optional
	// field is a compatibility fallback; authentication and other errors remain errors.
	for _, graphErr := range response.Errors {
		message := graphErr.Message
		missingField := strings.Contains(message, "mergeabilityChecks") &&
			(strings.Contains(message, "doesn't exist on type") ||
				strings.Contains(message, "Cannot query field"))
		if !missingField {
			return nil, fmt.Errorf("failed to fetch mergeability checks: %s", message)
		}
	}
	if len(response.Errors) > 0 {
		return nil, nil
	}

	return response.Data.Project.MergeRequest.MergeabilityChecks, nil
}
