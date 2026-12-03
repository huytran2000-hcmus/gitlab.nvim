-- Run with: nvim --headless -u NONE -l tests/compat.lua /path/to/nui.nvim /path/to/diffview-plus.nvim
-- Local fixtures only; never contacts GitLab or publishes comments.
vim.opt.runtimepath:prepend(vim.fn.getcwd())
for _, path in ipairs(arg) do
  vim.opt.runtimepath:append(path)
end

local state = require("gitlab.state")
local client = require("gitlab.client")
local u = require("gitlab.utils")
local drafts = require("gitlab.actions.draft_notes")
local discussions = require("gitlab.actions.discussions")
local notices = {}
u.notify = function(message)
  table.insert(notices, message)
end
local requests = 0
client.send_request = function(_, _, _, cb)
  requests = requests + 1
  cb({ draft_notes = {}, available = false })
end
local loaded = false
drafts.load_draft_notes(function()
  loaded = true
end)
assert(loaded and state.DRAFT_NOTES_AVAILABLE == false and #state.DRAFT_NOTES == 0)
assert(state.discussion_tree.updating == 0)
drafts.load_draft_notes(function() end)
assert(requests == 1, "unavailable drafts should not be fetched repeatedly")
drafts.publish_all_drafts()
drafts.confirm_publish_all_drafts()
drafts.confirm_publish_draft({})
drafts.confirm_delete_draft_note(1, false)
drafts.confirm_edit_draft_note(1, false)("private draft")
state.settings.discussion_tree.draft_mode = false
discussions.toggle_draft_mode()
assert(not state.settings.discussion_tree.draft_mode)
assert(requests == 1, "unavailable draft actions must not make write requests")

-- Exercise the real popup callbacks, including a stale draft selection.
local comment = require("gitlab.actions.comment")
local layout = comment.create_comment_layout({ unlinked = true })
layout:mount()
vim.wait(50)
vim.api.nvim_set_current_win(comment.draft_popup.winid)
local function mapping(buf, lhs)
  for _, map in ipairs(vim.api.nvim_buf_get_keymap(buf, "n")) do
    if map.lhs == lhs then
      return map.callback
    end
  end
  error("Missing mapping: " .. lhs)
end
mapping(comment.draft_popup.bufnr, "ZA")()
assert(u.get_buffer_text(comment.draft_popup.bufnr) == "false")
vim.bo[comment.draft_popup.bufnr].modifiable = true
vim.api.nvim_buf_set_lines(comment.draft_popup.bufnr, 0, -1, false, { "true" })
vim.api.nvim_buf_set_lines(comment.comment_popup.bufnr, 0, -1, false, { "private draft" })
mapping(comment.comment_popup.bufnr, "ZZ")()
assert(requests == 1, "a blocked draft must never be published as a live comment")
layout:unmount()

local original_rebuild = discussions.rebuild_view
discussions.rebuild_view = function() end
client.send_request = function(endpoint, method, body, cb)
  assert(endpoint == "/mr/comment" and method == "POST" and body.comment == "public note")
  requests = requests + 1
  cb({})
end
layout = comment.create_comment_layout({ unlinked = true })
layout:mount()
vim.wait(50)
vim.api.nvim_buf_set_lines(comment.comment_popup.bufnr, 0, -1, false, { "public note" })
mapping(comment.comment_popup.bufnr, "ZZ")()
assert(requests == 2, "ordinary notes must remain available")
layout:unmount()
discussions.rebuild_view = original_rebuild

state.INFO = {
  author = { username = "reviewer", name = "Reviewer" },
  created_at = "2026-01-01T00:00:00Z",
  updated_at = "2026-01-01T00:00:00Z",
  assignees = {},
  reviewers = {},
  labels = {},
}
state.settings.info.fields = { "mergeability_checks" }
local summary = require("gitlab.actions.summary")
state.MERGEABILITY = vim.NIL
assert(table.concat(summary.build_info_lines()):find("Unavailable", 1, true))
state.MERGEABILITY = { { identifier = "CONFLICT", status = "SUCCESS" } }
state.MERGEABILITY_AVAILABLE = true
assert(table.concat(summary.build_info_lines()):find("Merge conflicts must be resolved", 1, true))

-- Both dependency entry points must retain availability, including JSON false.
state.initialized, state.go_server_running = true, true
state.MERGEABILITY = nil
client.send_request = function(_, _, _, cb)
  cb({ mergeability_checks = {}, available = false })
end
local sequenced = false
require("gitlab.async").sequence({ state.dependencies.mergeability }, function()
  sequenced = true
end)()
assert(sequenced and state.MERGEABILITY_AVAILABLE == false)
assert(table.concat(summary.build_info_lines()):find("Unavailable", 1, true))
state.clear_data()
assert(state.MERGEABILITY_AVAILABLE == nil and state.DRAFT_NOTES_AVAILABLE == nil)
assert(state.MERGEABILITY == nil and state.DRAFT_NOTES == nil)

-- Public draft actions discover capability before offering a write or toggling mode.
state.INFO = {}
state.settings.discussion_tree.draft_mode = false
local probes = 0
client.send_request = function(endpoint, method, _, cb)
  assert(endpoint == "/mr/draft_notes/" and method == "GET")
  probes = probes + 1
  cb({ draft_notes = {}, available = false })
end
require("gitlab").toggle_draft_mode()
require("gitlab").publish_all_drafts()
assert(probes == 1 and not state.settings.discussion_tree.draft_mode)

-- Missing assets (including HTTP-200 login HTML) fall back once to version 1.
local urls = {}
local original_system = vim.system
vim.system = function(command, _, cb)
  table.insert(urls, command[#command])
  cb({
    code = 0,
    stdout = #urls == 1 and "<html>Login</html>"
      or '[{"d":"Grinning face","n":"grinning","e":"😀","c":"People"}]',
  })
end
state.settings.gitlab_url = "https://gitlab.example.com"
state.settings.emojis.version = "4"
local emoji = require("gitlab.emoji")
emoji.init()
assert(vim.wait(1000, function()
  return emoji.emoji_map.grinning ~= nil
end))
assert(#urls == 2 and urls[2]:find("/emojis/1/", 1, true))

-- GitLab 13 serves version 1 as an object keyed by emoji name.
vim.system = function(_, _, cb)
  cb({
    code = 0,
    stdout = '{"thumbsup":{"c":"people","e":"👍","d":"thumbs up sign"},"100":{"c":"symbols","e":"💯","d":"hundred points symbol"}}',
  })
end
emoji.init()
assert(vim.wait(1000, function()
  return emoji.emoji_map["100"] ~= nil
end))
assert(emoji.emoji_map.thumbsup.moji == "👍" and emoji.emoji_map.thumbsup.shortname == ":thumbsup:")
assert(emoji.emoji_map.grinning == nil, "a successful fetch replaces earlier entries")
assert(#emoji.emoji_list == 4)
urls = {}
state.settings.emojis.version = "1"
vim.system = function(_, _, cb)
  table.insert(urls, true)
  cb({ code = 0, stdout = "null" })
end
emoji.init()
vim.wait(50)
assert(#urls == 1, "fallback must terminate when version 1 is unavailable")
vim.system = original_system
print("GitLab compatibility Lua checks passed")
