# Phase <N> Report — <Phase Title>

- **Phase:** <N> (`<phase/N-branch-name>` or `main` for Phase 0)
- **Task Brief:** `work/tasks/TASK-00X-<slug>.md`
- **Date:** YYYY-MM-DD
- **Base Commit:** `<short-sha>`
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Summarize concrete deliverables, files added/modified, and multi-agent worker breakdown (or single-pass scope):

- **Deliverables:**
  - `<path/to/file>` — brief description
- **Worker Breakdown (if applicable):**
  - **Worker A (<Role>):** ...
  - **Worker B (<Role>):** ...

---

## 2. Major Decisions & Rationale

Document architectural, schema, library, UX, security, or tooling choices made in this phase and *why* each was chosen over alternatives:

- **Decision:** ...
  - **Rationale:** ...

---

## 3. Drawbacks, Trade-offs & Concerns

Provide an honest accounting of limitations, edge cases, performance/security considerations, `TBD` placeholders (Invariant #12), or technical debt deferred to later phases:

- ...

---

## 4. Verification Results & Metrics

Record exact automated verification command outputs, pass/fail counts, coverage/size metrics, and `.gitignore` / `.dockerignore` hygiene observations:

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Toolchain / Invariants | `...` | PASS / FAIL | ... |
| Repo Hygiene | `bash scripts/check-repo-hygiene.sh` | PASS / FAIL | Secrets, forbidden paths, >1 MB files, CRLF check, `git status --ignored --short` |
| Unit / Integration / E2E | `...` | PASS / FAIL | Pass/fail counts, coverage %, binary/bundle/image size |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- ...

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Run any manual smoke/preview steps listed in the phase task brief.
- [ ] Confirm `work/phase-log.md` and this report accurately capture phase metrics and lessons forward.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
git add <scoped-files-or-all-verified-files>
git commit -m "<conventional-commit-message>"
git push -u origin <branch-name>
```
