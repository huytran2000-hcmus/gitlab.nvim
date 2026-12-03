# GitLab 13 compatibility branch

`compat/gitlab-13` follows upstream `main` with fixes for older self-hosted
GitLab instances:

- Normalize numeric strings in discussion `position.line_range.start/end`
  before the Go client decodes them. Numeric values, nulls, note text and IDs
  retain their meaning; malformed line numbers still fail decoding.
- Show mergeability checks as unavailable when the GraphQL field is missing.
  Other GraphQL and HTTP failures remain errors. Plugin-driven rebase is
  disabled when these checks are unavailable; use GitLab or local Git instead.
- A 404 from the draft-notes listing marks drafts unavailable for the current
  MR, allowing ordinary discussions to load. Draft toggles and writes are
  blocked after detection. A private draft is never converted to a live comment.
  Availability is reset when the helper restarts (including MR changes).
- Fall back from missing emoji assets to version 1, then built-in aliases. Accept
  both the list format and GitLab 13's object keyed by emoji name.

No hostnames or credentials are configured by this fork. Keep using the
upstream authentication settings.

## Install with lazy.nvim

```lua
{
  "huytran2000-hcmus/gitlab.nvim",
  branch = "compat/gitlab-13",
  dependencies = {
    "MunifTanjim/nui.nvim",
    "dlyongemallo/diffview-plus.nvim",
    "nvim-tree/nvim-web-devicons",
  },
  opts = {},
}
```

Keep the commit pinned in `lazy-lock.json`. Restart Neovim after changing from
upstream; the helper version check rebuilds the binary for the fork's commit.
Go must be on Neovim's PATH (see upstream requirements).

## Verification

Synthetic fixtures cover old string line numbers, modern numeric/null values,
large IDs, unchanged error responses, GraphQL capability errors, and draft
listing 404 versus authentication/server failures.

```sh
go test ./cmd/app -run 'Test(LegacyDiscussion|DraftNotesAvailability|ListDraftNotes|MergeabilityChecksHandler)' -count=1
nvim --headless -u NONE -l tests/compat.lua /path/to/nui.nvim /path/to/diffview-plus.nvim
```

The Lua checks cover summary rendering, draft action blocking, dependency
state reset, and emoji fallback without contacting GitLab. For a real server,
verify discussions and summary read-only before posting comments.

For an opt-in live check, set `GITLAB_URL` and `GITLAB_TOKEN` privately, then run:

```sh
GITLAB_COMPAT_PROJECT=group/project GITLAB_COMPAT_MR=123 \
  go test ./cmd/app -run '^TestCompatibilityLive$' -count=1 -v
```

This reads MR metadata, discussions, draft availability, and mergeability
availability; it does not create or modify notes.

## Updating from upstream

Keep `origin` pointing to this fork and `upstream` to
`https://github.com/harrisoncramer/gitlab.nvim.git`.

```sh
git fetch upstream
git switch compat/gitlab-13
git merge upstream/main
```

Review conflicts, run the checks above, and verify against the older server
before pushing `compat/gitlab-13` and updating the Neovim lockfile. Keep these
changes separate from unrelated upstream work so they remain easy to compare
or remove when no longer needed.
