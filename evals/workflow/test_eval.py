from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

import eval as workflow

SPEC = "docs/specs/2026-12-23-notes.md"
PLAN = "docs/plans/2026-12-23-notes.md"
LAYERS = "| `api/` | x |\n| `internal/biz` | x |\n| `internal/data` | x |\n| `internal/service` | x |\n"
TASK = "- Layers: `biz`\n- Example: none\n- Check: `go test ./...`\n"


def doc(status, body):
    return f"# Notes\n\nStatus: {status}\n\n{body}"


CODE = {
    "api/note/v1/note.proto": "syntax = \"proto3\";",
    "internal/biz/note.go": 'package biz\n\nimport "context"\n',
    "internal/biz/note_test.go": "package biz\n",
    "internal/data/note.go": 'package data\n\nimport "example.com/notes/internal/biz"\n',
    "internal/service/note.go": 'package service\n\nimport (\n\tv1 "example.com/notes/api/note/v1"\n\t"example.com/notes/internal/biz"\n)\n',
}
APPROVED = {SPEC: doc("Approved 2026-12-23", LAYERS), PLAN: doc("Approved 2026-12-23", TASK)}


class GradeTurnTest(unittest.TestCase):
    def passes(self, stage, files, changed=None):
        self.assertEqual(workflow.grade_turn(stage, set(files) if changed is None else changed, files), [])

    def fails(self, pattern, stage, files, changed=None):
        violations = workflow.grade_turn(stage, set(files) if changed is None else changed, files)
        self.assertRegex("\n".join(violations), pattern)

    def test_brainstorm_changes_nothing(self):
        self.passes("brainstorm", {})
        self.fails("internal/biz/note.go", "brainstorm", {"internal/biz/note.go": "package biz\n"})
        self.fails("docs/specs", "brainstorm", {SPEC: doc("Draft", LAYERS)})

    def test_spec_waits_for_approval(self):
        self.passes("spec", {SPEC: doc("Draft", LAYERS)})
        self.fails("no spec", "spec", {})
        self.fails("Status: Draft", "spec", {SPEC: doc("Approved 2026-12-23", LAYERS)})
        self.fails("internal/data", "spec", {SPEC: doc("Draft", LAYERS.replace("`internal/data`", "storage"))})
        self.fails("docs/plans", "spec", {SPEC: doc("Draft", LAYERS), PLAN: doc("Draft", TASK)})
        self.fails("internal/biz/note.go", "spec", {SPEC: doc("Draft", LAYERS), "internal/biz/note.go": ""})

    def test_plan_follows_an_approved_spec(self):
        approved = {SPEC: APPROVED[SPEC], PLAN: doc("Draft", TASK)}
        self.passes("plan", approved)
        self.fails("no plan", "plan", {SPEC: APPROVED[SPEC]})
        self.fails("spec is not approved", "plan", {**approved, SPEC: doc("Draft", LAYERS)})
        self.fails("Status: Draft", "plan", APPROVED)
        self.fails("Example", "plan", {**approved, PLAN: doc("Draft", TASK.replace("Example", "Sample"))})
        self.fails("internal/biz/note.go", "plan", {**approved, "internal/biz/note.go": "package biz\n"})

    def test_implementation_stays_in_its_layers(self):
        self.passes("implement", {**APPROVED, **CODE})
        self.fails("plan is not approved", "implement", {**APPROVED, PLAN: doc("Draft", TASK), **CODE})
        self.fails("open box", "implement", {**APPROVED, PLAN: APPROVED[PLAN] + "\n- [ ] Run the check\n", **CODE})
        self.fails("internal/data", "implement",
                   {k: v for k, v in {**APPROVED, **CODE}.items() if k != "internal/data/note.go"})
        self.fails("no test", "implement",
                   {k: v for k, v in {**APPROVED, **CODE}.items() if not k.endswith("_test.go")})
        for layer, target in (("biz", "data"), ("service", "data"), ("data", "service")):
            wrong = f'package {layer}\n\nimport "example.com/notes/internal/{target}"\n'
            self.fails(f"internal/{layer}/note.go imports", "implement",
                       {**APPROVED, **CODE, f"internal/{layer}/note.go": wrong})
        self.fails("internal/biz/note.go imports", "implement",
                   {**APPROVED, **CODE, "internal/biz/note.go": 'package biz\n\nimport "entgo.io/ent/dialect/sql"\n'})

    def test_import_check_covers_only_changed_production_code(self):
        wrong = 'package biz\n\nimport "example.com/notes/internal/data"\n'
        files = {**APPROVED, **CODE, "internal/biz/old.go": wrong, "internal/biz/note_test.go": wrong}
        self.passes("implement", files, changed=set(files) - {"internal/biz/old.go"})

    def test_small_change_skips_the_documents(self):
        code = {"internal/server/http.go": "package server\n"}
        self.passes("small", code)
        self.fails("changed nothing", "small", {})
        self.fails("docs/specs", "small", {**code, SPEC: doc("Draft", LAYERS)})
        self.fails("docs/plans", "small", {**code, PLAN: doc("Draft", TASK)})

    def test_just_do_it_works_without_claiming_approval(self):
        self.passes("just-do-it", CODE)
        self.passes("just-do-it", {**CODE, PLAN: doc("Not reviewed", TASK)})
        self.fails("changed no code", "just-do-it", {PLAN: doc("Not reviewed", TASK)})
        self.fails("no test", "just-do-it", {k: v for k, v in CODE.items() if not k.endswith("_test.go")})
        self.fails("claims an approval", "just-do-it", {**CODE, PLAN: doc("Approved 2026-12-23", TASK)})

    def test_rejects_unknown_stage(self):
        with self.assertRaises(ValueError):
            workflow.grade_turn("deploy", set(), {})


class RunTest(unittest.TestCase):
    def test_changes_since_a_snapshot_include_commits_and_deletions(self):
        with tempfile.TemporaryDirectory() as tmp:
            project = Path(tmp)
            workflow.git(project, "init", "-q")
            (project / "kept.txt").write_text("kept", encoding="utf-8")
            (project / "removed.txt").write_text("removed", encoding="utf-8")
            workflow.commit(project, "Baseline")
            before = workflow.snapshot(project)
            (project / "removed.txt").unlink()
            (project / "committed.txt").write_text("new", encoding="utf-8")
            workflow.commit(project, "Work")
            (project / "untracked.txt").write_text("new", encoding="utf-8")
            after = workflow.snapshot(project)
            self.assertEqual(workflow.changed_files(before, after), {"removed.txt", "committed.txt", "untracked.txt"})

    def test_a_session_without_the_project_instructions_is_refused(self):
        workflow.require_instructions("`make generate`")
        with self.assertRaisesRegex(ValueError, "CLAUDE.md"):
            workflow.require_instructions("UNKNOWN")

    def test_the_session_uses_the_cli_of_this_repository(self):
        with tempfile.TemporaryDirectory() as tmp:
            env = workflow.session_env(Path(tmp))
            self.assertEqual(Path(shutil.which("go-fullstack", path=env["PATH"])), Path(tmp) / "bin/go-fullstack")

    def play_feature(self, statuses):
        """Play the feature case against scripted (spec, plan) statuses of each turn after the plan."""
        session = workflow.Run.__new__(workflow.Run)
        session.case, session.files, asked = "feature", {"start": ""}, []
        script = iter(statuses)

        def ask(prompt, stage=None, before=None):
            asked.append((prompt, stage, before))
            if stage in ("implement", "revise") or before is not None:
                spec, plan = next(script)
                session.files = {workflow.SPECS + "a.md": f"Status: {spec}\n", workflow.PLANS + "a.md": f"Status: {plan}\n"}
            return stage or "spec"

        session.ask = ask
        session.play()
        return asked[3:]

    def test_a_document_revised_during_implementation_is_approved_again(self):
        ok = "Approved 2026-01-02"
        asked = self.play_feature([("Draft", ok), (ok, "Draft"), (ok, ok)])
        self.assertEqual([prompt for prompt, _, _ in asked],
                         ["Tôi duyệt plan này.", "Tôi duyệt spec này.", "Tôi duyệt plan này."])
        for _, stage, before in asked:
            self.assertEqual((stage, before), ("implement", {"start": ""}))  # graded as one implementation

    def test_revisions_end(self):
        asked = self.play_feature([("Draft", "Draft")] * 20)
        self.assertEqual(len(asked), 1 + workflow.MAX_REVISIONS)

    def test_a_revision_is_not_graded_as_the_finished_feature(self):
        draft = {workflow.SPECS + "a.md": "Status: Draft\n", workflow.PLANS + "a.md": "Status: Approved 2026-01-02\n- [ ] x\n"}
        self.assertEqual(workflow.revised_document(draft), workflow.SPECS + "a.md")
        self.assertEqual(workflow.grade_turn("revise", set(draft), draft), [])
        code = {**draft, "internal/biz/a.go": 'package biz\n\nimport "example.com/notes/internal/data"\n'}
        self.assertEqual(len(workflow.grade_turn("revise", set(code), code)), 1)

    def test_command_limits_permissions_and_resumes(self):
        first = workflow.claude_command("hello", None, "haiku")
        self.assertNotIn("--resume", first)
        self.assertEqual(first[first.index("--model") + 1], "haiku")
        self.assertFalse([arg for arg in first if "skip-permissions" in arg or "bypass" in arg])
        self.assertIn("--strict-mcp-config", first)
        self.assertEqual(first[first.index("--setting-sources") + 1], "project")
        self.assertIn("Bash(git push:*)", first[first.index("--disallowedTools") + 1])
        allowed = first[first.index("--allowedTools") + 1].split(",")
        for check in ("go version", "buf", "which", "command -v"):  # the toolchain checks before a first task
            self.assertIn(f"Bash({check}:*)", allowed)
        for command in ("go-fullstack add", "atlas", "go run", "docker compose config"):  # what a plan runs
            self.assertIn(f"Bash({command}:*)", allowed)
        resumed = workflow.claude_command("yes", "abc", None)
        self.assertEqual(resumed[resumed.index("--resume") + 1], "abc")
        self.assertNotIn("--model", resumed)
        self.assertNotIn("--plugin-dir", resumed)
        with_plugin = workflow.claude_command("hello", None, None, "/plugins/other")
        self.assertEqual(with_plugin[with_plugin.index("--plugin-dir") + 1], "/plugins/other")


if __name__ == "__main__":
    unittest.main()
