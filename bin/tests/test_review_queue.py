"""bin/review-queue 的測試。

每個測試在拋棄式 git repo 裡跑工具本身（subprocess），不 import。案例取自分 session 寫作流程
實際出現的情形：同一個審查單位有好幾個草稿 commit、審查修正只列了其中幾個、正文裡解釋這個
做法的 commit 不是待審、Reviewed 的 hash 打錯。

跑法：python3 -m unittest discover -s bin/tests
"""

import os
import shutil
import subprocess
import tempfile
import unittest

TOOL = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "review-queue"))


def sh(args, cwd):
    r = subprocess.run(args, cwd=cwd, capture_output=True, text=True)
    if r.returncode != 0:
        raise AssertionError(f"{args} failed: {r.stdout}{r.stderr}")
    return r.stdout


class ReviewQueue(unittest.TestCase):
    def setUp(self):
        self.base = tempfile.mkdtemp(prefix="review-queue-test-")
        self.root = os.path.join(self.base, "repo")
        os.makedirs(self.root)
        sh(["git", "init", "-q", "-b", "main"], self.root)
        sh(["git", "config", "user.email", "t@example.com"], self.root)
        sh(["git", "config", "user.name", "t"], self.root)
        sh(["git", "config", "commit.gpgsign", "false"], self.root)
        self.n = 0

    def tearDown(self):
        shutil.rmtree(self.base, ignore_errors=True)

    def commit(self, path, msg):
        self.n += 1
        p = os.path.join(self.root, path)
        os.makedirs(os.path.dirname(p) or self.root, exist_ok=True)
        with open(p, "a", encoding="utf-8") as f:
            f.write(f"第 {self.n} 次\n")
        sh(["git", "add", path], self.root)
        r = subprocess.run(["git", "commit", "-q", "-F", "-"], cwd=self.root, input=msg, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        return sh(["git", "rev-parse", "HEAD"], self.root).strip()

    def run_tool(self):
        return subprocess.run([TOOL], cwd=self.root, capture_output=True, text=True)

    def test_unit_with_several_drafts_lists_all_and_latest(self):
        self.commit("x.md", "init\n")
        a = self.commit("skill/a.md", "草稿一\n\nReview-Pending: skill-x\n")
        b = self.commit("rules/r.md", "草稿二\n\nReview-Pending: skill-x\nCo-Authored-By: t <t@example.com>\n")
        r = self.run_tool()
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("unit: skill-x", r.stdout)
        self.assertIn(f"pending: {a[:8]} 草稿一", r.stdout)
        self.assertIn(f"latest: {b[:8]}", r.stdout)
        self.assertIn("file: skill/a.md", r.stdout)
        self.assertIn("file: rules/r.md", r.stdout)
        self.assertIn("1 pending unit(s), 2 pending commit(s) of 2 marked commit(s)", r.stderr)

    def test_reviewed_commits_drop_out_and_partial_review_keeps_the_rest(self):
        a = self.commit("a.md", "草稿一\n\nReview-Pending: u\n")
        b = self.commit("a.md", "草稿二\n\nReview-Pending: u\n")
        self.commit("a.md", f"修正\n\nReviewed: {a[:8]}\n")
        r = self.run_tool()
        self.assertNotIn(f"pending: {a[:8]}", r.stdout)
        self.assertIn(f"pending: {b[:8]}", r.stdout)
        self.commit("a.md", f"修正二\n\nReviewed: {b}\n")
        r = self.run_tool()
        self.assertEqual(r.stdout, "")
        self.assertIn("0 pending unit(s), 0 pending commit(s) of 2 marked commit(s)", r.stderr)

    def test_comma_separated_reviewed_and_two_units_in_order(self):
        a = self.commit("a.md", "甲\n\nReview-Pending: first\n")
        b = self.commit("b.md", "乙\n\nReview-Pending: second\n")
        c = self.commit("a.md", "甲二\n\nReview-Pending: first\n")
        r = self.run_tool()
        self.assertLess(r.stdout.index("unit: first"), r.stdout.index("unit: second"))
        self.assertIn(f"latest: {b[:8]}", r.stdout)
        self.commit("a.md", f"修正\n\nReviewed: {a[:7]}, {c[:7]}\n")
        r = self.run_tool()
        self.assertNotIn("unit: first", r.stdout)
        self.assertIn("unit: second", r.stdout)

    def test_words_in_body_are_not_trailers(self):
        self.commit("a.md", "規則\n\n草稿 commit 寫 Review-Pending: <單位>，修正寫 Reviewed: <hash>。\n\nCo-Authored-By: t <t@example.com>\n")
        r = self.run_tool()
        self.assertEqual(r.stdout, "")
        self.assertIn("of 0 marked commit(s)", r.stderr)

    def test_unknown_reviewed_hash_warns(self):
        self.commit("a.md", "草稿\n\nReview-Pending: u\n")
        self.commit("a.md", "修正\n\nReviewed: deadbeef\n")
        r = self.run_tool()
        self.assertIn("deadbeef 對不到任何 Review-Pending commit", r.stderr)
        self.assertIn("unit: u", r.stdout)

    def test_outside_repo_and_extra_args_exit_2(self):
        r = subprocess.run([TOOL], cwd=self.base, capture_output=True, text=True)
        self.assertEqual(r.returncode, 2)
        self.commit("a.md", "init\n")
        r = subprocess.run([TOOL, "x"], cwd=self.root, capture_output=True, text=True)
        self.assertEqual(r.returncode, 2)


if __name__ == "__main__":
    unittest.main()
