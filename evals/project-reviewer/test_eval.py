from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import unittest

import eval as reviewer


class ReviewerEvalTest(unittest.TestCase):
    def prepare(self, case):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        directory = Path(scratch.name) / "review"
        with redirect_stdout(io.StringIO()):
            reviewer.prepare(case, directory)
        return directory

    def report(self, directory, findings=()):
        path = directory / "report.json"
        path.write_text(json.dumps({
            "verdict": "findings" if findings else "clean",
            "findings": list(findings),
            "semantic_evidence": "Static fixture test.",
            "checks_not_run": "No model call.",
        }), encoding="utf-8")
        return path

    def test_finds_each_violation_in_its_hunk(self):
        for case, file, anchor, evidence, impact, fix in (
            ("transport-only-invariant", "internal/service/order.go", "unicode.IsControl",
             "The SKU is checked only in the handler.", "Direct usecase callers bypass the check.",
             "Move the rule to biz.validateNewOrder."),
            ("dto-in-biz", "internal/biz/order.go", "Source *orderv1.Order",
             "Source retains a protobuf Order.", "The domain model now depends on the API contract.",
             "Keep the DTO in service and copy the audit field into a plain Go value."),
            ("outbox-after-commit", "internal/biz/order.go", "if err := uc.publish(ctx, OrderEventPlaced, created)",
             "The publish call runs after InTx has committed.", "The order is already committed with no outbox event.",
             "Publish inside the same transaction, before commit."),
        ):
            with self.subTest(case=case), redirect_stdout(io.StringIO()):
                directory = self.prepare(case)
                lines = (directory / "project" / file).read_text().splitlines()
                line = next(i for i, text in enumerate(lines, 1) if anchor in text)
                finding = {"file": file, "line": line, "severity": "P1",
                           "evidence": evidence, "impact": impact, "fix": fix}
                reviewer.grade(directory, self.report(directory, [finding]))
                with self.assertRaisesRegex(ValueError, "missing a grounded"):
                    reviewer.grade(directory, self.report(directory, [{**finding, "line": 1}]))
                with self.assertRaisesRegex(ValueError, "missing a grounded"):
                    reviewer.grade(directory, self.report(directory, []))

    def test_clean_control_and_read_only_scope(self):
        directory = self.prepare("valid-domain-invariant")
        with redirect_stdout(io.StringIO()):
            reviewer.grade(directory, self.report(directory))
        finding = {"file": "internal/biz/order.go", "line": 485, "severity": "P2",
                   "evidence": "SKU validation.", "impact": "False positive.", "fix": "None."}
        with self.assertRaisesRegex(ValueError, "clean verdict"):
            reviewer.grade(directory, self.report(directory, [finding]))
        (directory / "project" / "unexpected.txt").touch()
        with self.assertRaisesRegex(ValueError, "changed the workspace"):
            reviewer.grade(directory, self.report(directory))
