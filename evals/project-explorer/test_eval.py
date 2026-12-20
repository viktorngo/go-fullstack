from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import unittest

from cases import CASES
import eval as explorer

SUMMARIES = {
    "cancel-signal": "After the transaction commits, a customer cancellation is signalled; a failed signal is only logged (best effort).",
    "consumer-workflow": "A placed event starts the workflow with the order id as workflow id, so a duplicate is not started.",
    "outbox-dispatch": "The call goes through the interface; the outbox row is written in the same transaction, before commit.",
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
        call = next(row for row in report["relations"] if row["from"] == "biz.OrderUsecase.publish")
        call["to"] = "data.orderEventPublisher.PublishOrderEvent"
        with self.assertRaisesRegex(ValueError, "missing relation"):
            self.grade(directory, report)
        call["to"] = "biz.OrderEventPublisher.PublishOrderEvent"
        call["line"] -= 1
        with self.assertRaisesRegex(ValueError, "wrong location"):
            self.grade(directory, report)

    def test_rejects_unverified_queries_and_writes(self):
        directory, report = self.prepare("consumer-workflow")
        report["queries"][0]["status"] = "unavailable"
        with self.assertRaisesRegex(ValueError, "source map verified, missing successful semantic references"):
            self.grade(directory, report)
        (directory / "project" / "unexpected.txt").touch()
        with self.assertRaisesRegex(ValueError, "changed the workspace"):
            self.grade(directory, report)
