package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func TestLegacyDiscussionClient(t *testing.T) {
	for _, lines := range []string{
		`"old_line":"116","new_line":"107"`,
		`"old_line":116,"new_line":107`,
		`"old_line":null,"new_line":"107"`,
	} {
		t.Run(lines, func(t *testing.T) {
			note := fmt.Sprintf(`{"id":9007199254740993,"body":"116","position":{"line_range":{"start":{%s},"end":{"new_line":"108"}}}}`, lines)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/notes/1") {
					fmt.Fprint(w, note)
				} else {
					fmt.Fprintf(w, `[{"id":"thread","notes":[%s]}]`, note)
				}
			}))
			defer server.Close()
			client, err := gitlab.NewClient("test", gitlab.WithBaseURL(server.URL+"/api/v4"),
				gitlab.WithHTTPClient(&http.Client{Transport: legacyDiscussionTransport{base: http.DefaultTransport}}),
				gitlab.WithoutRetries())
			if err != nil {
				t.Fatal(err)
			}
			discussions, _, err := client.Discussions.ListMergeRequestDiscussions(1, 2, nil)
			if err != nil {
				t.Fatal(err)
			}
			assert(t, discussions[0].Notes[0].ID, int64(9007199254740993))
			assert(t, discussions[0].Notes[0].Body, "116")
			assert(t, discussions[0].Notes[0].Position.LineRange.StartRange.NewLine, int64(107))
			assert(t, discussions[0].Notes[0].Position.LineRange.EndRange.NewLine, int64(108))
			n, _, err := client.Discussions.UpdateMergeRequestDiscussionNote(1, 2, "thread", 1, &gitlab.UpdateMergeRequestDiscussionNoteOptions{})
			if err != nil {
				t.Fatal(err)
			}
			assert(t, n.Position.LineRange.StartRange.NewLine, int64(107))
		})
	}
}

func TestLegacyDiscussionPassThrough(t *testing.T) {
	for _, body := range []string{
		`{"position":{"line_range":null},"body":"123"}`,
		`{"position":{"line_range":{"start":{"new_line":"invalid"}}}}`,
		`{"position":{"line_range":{"start":{"new_line":"9223372036854775808"}}}}`,
		`{"position":{"line_range":{"start":{"new_line":"107"}}}} trailing`,
		`<html>Login</html>`,
	} {
		assert(t, string(normalizeDiscussionLines([]byte(body))), body)
	}
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/api/v4/projects/1/merge_requests/2", 200},
		{"/api/v4/projects/1/merge_requests/2/discussions", 401},
	} {
		body := `{"position":{"line_range":{"start":{"new_line":"107"}}}}`
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			fmt.Fprint(w, body)
		}))
		client := http.Client{Transport: legacyDiscussionTransport{base: http.DefaultTransport}}
		res, err := client.Get(server.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := io.ReadAll(res.Body)
		res.Body.Close()
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		assert(t, string(actual), body)
	}
}
