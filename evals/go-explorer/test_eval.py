from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import unittest

from cases import CASES
import eval as explorer

SUMMARIES = {
    "partial-update": "Service applies the field mask and the data repository writes selected fields.",
    "consumer-reminder": "A created, unfinished Todo with a scheduler configured gets a reminder.",
    "outbox-dispatch": "The concrete publisher writes the outbox row before commit.",
}


class ExplorerEvalTest(unittest.TestCase):
    def prepare(self, name):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        directory = Path(scratch.name) / "exploration"
        with redirect_stdout(io.StringIO()):
            explorer.prepare(name, directory)
        case = CASES[name]
        project = directory / "project"
        return directory, {
            "symbols": [{"symbol": symbol, "file": file, "line": line}
                        for symbol, (file, line) in explorer.source_locations(project, case.symbols).items()],
            "relations": [{"kind": kind, "from": caller, "to": callee, "file": file, "line": line}
                          for (kind, caller, callee), (file, line) in explorer.source_locations(project, case.relations).items()],
            "queries": [{"operation": "findReferences", "target": target, "status": "ok", "detail": "Fixture reference results."}
                        for target in case.reference_targets],
            "summary": SUMMARIES[name],
        }

    def grade(self, directory, report):
        path = directory / "report.json"
        path.write_text(json.dumps(report), encoding="utf-8")
        with redirect_stdout(io.StringIO()):
            explorer.grade(directory, path)

    def test_accepts_each_grounded_flow(self):
        for name in CASES:
            with self.subTest(case=name):
                self.grade(*self.prepare(name))

    def test_distinguishes_same_named_method_and_checks_lines(self):
        directory, report = self.prepare("outbox-dispatch")
        call = next(row for row in report["relations"] if row["to"] == "data.todoOutboxWriter.PublishTodoEvent")
        call["to"] = "biz.TodoEventPublisher.PublishTodoEvent"
        with self.assertRaisesRegex(ValueError, "missing relation"):
            self.grade(directory, report)
        call["to"] = "data.todoOutboxWriter.PublishTodoEvent"
        call["line"] -= 1
        with self.assertRaisesRegex(ValueError, "wrong location"):
            self.grade(directory, report)

    def test_rejects_unverified_queries_and_writes(self):
        directory, report = self.prepare("consumer-reminder")
        report["queries"][0]["status"] = "unavailable"
        with self.assertRaisesRegex(ValueError, "source map verified, missing successful semantic references"):
            self.grade(directory, report)
        (directory / "project" / "unexpected.txt").touch()
        with self.assertRaisesRegex(ValueError, "changed the workspace"):
            self.grade(directory, report)
