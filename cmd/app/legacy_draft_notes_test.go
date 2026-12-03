package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func TestDraftNotesAvailability(t *testing.T) {
	for _, status := range []int{200, 404, 401, 403, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status == 200 {
					fmt.Fprint(w, "[]")
				} else {
					fmt.Fprint(w, `{"message":"API error"}`)
				}
			}))
			defer server.Close()
			client, err := gitlab.NewClient("test", gitlab.WithBaseURL(server.URL+"/api/v4"), gitlab.WithoutRetries())
			if err != nil {
				t.Fatal(err)
			}
			res := httptest.NewRecorder()
			draftNoteService{testProjectData, client.DraftNotes}.ServeHTTP(res,
				makeRequest(t, http.MethodGet, "/mr/draft_notes/", nil))
			if status == 200 || status == 404 {
				assert(t, res.Code, http.StatusOK)
				var response ListDraftNotesResponse
				assert(t, json.Unmarshal(res.Body.Bytes(), &response), nil)
				assert(t, response.Available, status == 200)
				if response.DraftNotes == nil {
					t.Fatal("expected an empty JSON array, not null")
				}
			} else {
				assert(t, res.Code, http.StatusInternalServerError)
			}
		})
	}
}
