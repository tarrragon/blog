"""bin/review-queue 的測試。

每個測試在拋棄式 git repo 裡跑工具本身（subprocess），不 import。案例取自分 session 寫作流程
實際出現的情形：同一個審查單位有好幾個草稿 commit、審查修正只列了其中幾個、正文裡解釋這個
做法的 commit 不是待審、Reviewed 的 hash 打錯、Reviewed 列了標記開始使用之前的草稿。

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
        self.assertIn("deadbeef 對不到任何 commit", r.stderr)
        self.assertIn("unit: u", r.stdout)

    def test_reviewed_hash_of_unmarked_commit_is_silent(self):
        old = self.commit("a.md", "標記之前的草稿\n")
        self.commit("a.md", f"修正\n\nReviewed: {old[:8]}\n")
        r = self.run_tool()
        self.assertNotIn("警告", r.stderr)
        self.assertIn("0 pending unit(s), 0 pending commit(s) of 0 marked commit(s)", r.stderr)

    def test_short_ref_and_space_only_separator(self):
        a = self.commit("a.md", "甲\n\nReview-Pending: u\n")
        b = self.commit("a.md", "乙\n\nReview-Pending: u\n")
        self.commit("a.md", f"修正\n\nReviewed: {a[:6]}\n")
        r = self.run_tool()
        self.assertIn(f"{a[:6]} 對不到任何 commit", r.stderr)
        self.assertIn(f"pending: {a[:8]}", r.stdout)
        self.assertLess(r.stdout.index(a[:8]), r.stdout.index(b[:8]))
        self.commit("a.md", f"修正二\n\nReviewed: {a[:7]} {b[:7]}\n")
        r = self.run_tool()
        self.assertEqual(r.stdout, "")

    def test_trailer_block_with_non_trailer_line_is_not_marked(self):
        self.commit("a.md", "草稿\n\n級別：規則級\nReview-Pending: u\n")
        self.commit("a.md", "草稿二\n\nReview-Pending: v\n\n後面還有一段\n")
        r = self.run_tool()
        self.assertEqual(r.stdout, "")
        self.assertIn("of 0 marked commit(s)", r.stderr)

    def test_commit_with_two_units_warns(self):
        h = self.commit("a.md", "草稿\n\nReview-Pending: x1\nReview-Pending: x2\n")
        r = self.run_tool()
        self.assertIn(f"{h[:8]} 帶了 2 個單位的 Review-Pending", r.stderr)
        self.assertIn("unit: x1", r.stdout)
        self.assertIn("unit: x2", r.stdout)
        fix = self.commit("a.md", f"x1 修正\n\nReviewed: {h[:8]}\n")
        r = self.run_tool()
        self.assertNotIn(f"{fix[:8]} 的 Reviewed 列到", r.stderr)

    def test_older_draft_left_out_of_reviewed_warns(self):
        a = self.commit("a.md", "草稿一\n\nReview-Pending: u\n")
        b = self.commit("a.md", "草稿二\n\nReview-Pending: u\n")
        fix = self.commit("a.md", f"u 修正\n\nReviewed: {b[:8]}\n")
        r = self.run_tool()
        self.assertIn(f"{a[:8]} 比 {fix[:8]} 舊", r.stderr)
        self.assertIn(f"latest: {a[:8]}", r.stdout)

    def test_reviewed_spanning_two_units_warns(self):
        a = self.commit("a.md", "甲\n\nReview-Pending: ua\n")
        b = self.commit("b.md", "乙\n\nReview-Pending: ub\n")
        fix = self.commit("a.md", f"ua 修正\n\nReviewed: {a[:8]} {b[:8]}\n")
        r = self.run_tool()
        self.assertIn(f"{fix[:8]} 的 Reviewed 列到 2 個單位", r.stderr)

    def test_same_unit_twice_in_one_commit_counts_once(self):
        h = self.commit("a.md", "草稿\n\nReview-Pending: d\nReview-Pending: d\n")
        r = self.run_tool()
        self.assertNotIn("警告", r.stderr)
        self.assertEqual(r.stdout.count(f"pending: {h[:8]}"), 1)

    def test_merge_commit_lists_files(self):
        self.commit("base.md", "init\n")
        sh(["git", "checkout", "-q", "-b", "side"], self.root)
        self.commit("side.md", "side\n")
        sh(["git", "checkout", "-q", "main"], self.root)
        self.commit("main.md", "main\n")
        r = subprocess.run(
            ["git", "merge", "-q", "--no-ff", "side", "-m", "合併草稿\n\nReview-Pending: mu\n"],
            cwd=self.root, capture_output=True, text=True,
        )
        self.assertEqual(r.returncode, 0, r.stderr)
        r = self.run_tool()
        self.assertIn("unit: mu", r.stdout)
        self.assertIn("file: side.md", r.stdout)
        self.assertNotIn("file: main.md", r.stdout)

    def test_history_lists_drafts_and_the_commits_that_reviewed_them(self):
        a = self.commit("a.md", "草稿一\n\nReview-Pending: u\n")
        self.commit("b.md", "別的單位\n\nReview-Pending: v\n")
        b = self.commit("a.md", "草稿二\n\nReview-Pending: u\n")
        fix = self.commit(
            "a.md", f"u 修正\n\nReviewed: {a[:8]}\n  {b[:8]}\nCo-Authored-By: t <t@example.com>\n"
        )
        r = subprocess.run([TOOL, "--history", "u"], cwd=self.root, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(
            r.stdout,
            f"draft: {a[:8]} 草稿一\n  reviewed-by: {fix[:8]} u 修正\n"
            f"draft: {b[:8]} 草稿二\n  reviewed-by: {fix[:8]} u 修正\n",
        )
        self.assertIn("review-queue: u: 2 draft commit(s), 2 reviewed", r.stderr)
        r = subprocess.run([TOOL, "--history", "U"], cwd=self.root, capture_output=True, text=True)
        self.assertEqual(r.stdout, "")
        self.assertIn("review-queue: U: 0 draft commit(s), 0 reviewed", r.stderr)

    def write_commit(self, path, text, msg):
        p = os.path.join(self.root, path)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w", encoding="utf-8") as f:
            f.write(text)
        sh(["git", "add", path], self.root)
        r = subprocess.run(["git", "commit", "-q", "-F", "-"], cwd=self.root, input=msg, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        return sh(["git", "rev-parse", "HEAD"], self.root).strip()

    def check(self, unit, cwd=None):
        """跑 --check；第一行 base: 驗過之後拿掉，其餘的 stdout 照原樣比對。"""
        r = subprocess.run([TOOL, "--check", unit], cwd=cwd or self.root, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        first, _, rest = r.stdout.partition("\n")
        head = sh(["git", "rev-parse", "--short=8", "main"], self.root).strip()
        self.assertEqual(first, f"base: {head}")
        r.stdout = rest
        return r

    def check_fails(self, *args, cwd=None):
        r = subprocess.run([TOOL, "--check", *args], cwd=cwd or self.root, capture_output=True, text=True)
        self.assertEqual(r.returncode, 2, r.stdout + r.stderr)
        self.assertNotIn("round commit(s)", r.stderr)
        return r

    def test_branch_behind_main_still_sees_drafts_pushed_to_main(self):
        self.commit("x.md", "init\n")
        sh(["git", "branch", "side"], self.root)
        d = self.commit("a.md", "草稿\n\nReview-Pending: u\n")
        sh(["git", "checkout", "-q", "side"], self.root)
        r = self.run_tool()
        self.assertIn(f"pending: {d[:8]}", r.stdout)
        self.assertIn("1 pending unit(s), 1 pending commit(s) of 1 marked commit(s)", r.stderr)
        side = sh(["git", "rev-parse", "--short=8", "HEAD"], self.root).strip()
        self.assertTrue(self.check("u").stdout.startswith(f"behind: {side}\nstate: ready"))
        sh(["git", "checkout", "-q", "main"], self.root)
        self.assertNotIn("behind:", self.check("u").stdout)

    def test_check_round_commits_mark_review_in_progress_until_reviewed(self):
        d = self.commit("a.md", "草稿\n\nReview-Pending: u\n")
        r = self.check("u")
        self.assertEqual(r.stdout, "state: ready\n")
        self.assertIn(
            "review-queue: u: ready, 1 pending commit(s), 0 round commit(s), 0 dirty file(s), 0 new draft(s)", r.stderr
        )
        rnd = self.commit("new.md", "u Round 1 修正\n\nReview-Round: u\n")
        r = self.check("u")
        self.assertIn("state: in-progress", r.stdout)
        self.assertIn(f"round: {rnd[:8]} u Round 1 修正", r.stdout)
        self.assertIn("file: new.md", self.run_tool().stdout)  # 審查期間新加進單位的檔案也列出
        self.commit("a.md", f"u 最後一輪\n\nReviewed: {d[:8]}\n")
        self.assertIn("u 沒有待審 commit", self.check_fails("u").stderr)  # 審完之後不再是可以審的單位
        # 改稿再送審：上一次審查的 Review-Round 在 Reviewed 之前，不算進行中
        self.commit("a.md", "改稿\n\nReview-Pending: u\n")
        r = self.check("u")
        self.assertEqual(r.stdout, "state: ready\n")
        self.assertNotIn("file: new.md", self.run_tool().stdout)

    def test_check_lists_uncommitted_changes_to_the_units_files(self):
        self.commit("中文.md", "草稿\n\nReview-Pending: u\n")
        self.commit("other.md", "init\n")
        for name in ("中文.md", "other.md"):
            with open(os.path.join(self.root, name), "a", encoding="utf-8") as f:
                f.write("改\n")
        r = self.check("u")
        self.assertIn("dirty: 中文.md", r.stdout)
        self.assertNotIn("other.md", r.stdout)
        self.assertIn("1 dirty file(s)", r.stderr)

    def test_check_new_drafts_only_from_the_units_pending_commits(self):
        draft = "---\ntitle: x\ndraft: true\n---\n正文\n"
        self.write_commit("content/m/a.md", draft, "新文章\n\nReview-Pending: u\n")
        self.write_commit("content/m/wip.md", draft, "別人的筆記\n")
        self.write_commit("content/m/b.md", draft, "別的單位\n\nReview-Pending: v\n")
        r = self.check("u")
        self.assertIn("new-draft: content/m/a.md", r.stdout)
        self.assertNotIn("wip.md", r.stdout)
        self.assertNotIn("b.md", r.stdout)
        self.write_commit("content/m/a.md", "---\ntitle: x\n---\n正文\n", "拿掉 draft\n")
        self.assertNotIn("new-draft", self.check("u").stdout)

    def test_check_new_draft_reads_only_the_frontmatter(self):
        code = "---\ntitle: x\n---\n```yaml\ndraft: true\n```\n"
        self.write_commit("content/m/code.md", code, "正文的程式碼區塊\n\nReview-Pending: u\n")
        self.write_commit("content/m/toml.md", '+++\ntitle = "x"\ndraft = true\n+++\n正文\n', "TOML\n\nReview-Pending: u\n")
        r = self.check("u")
        self.assertNotIn("code.md", r.stdout)
        self.assertIn("new-draft: content/m/toml.md", r.stdout)

    def test_check_from_a_subdirectory_sees_the_same_files(self):
        draft = "---\ndraft: true\n---\n"
        self.write_commit("content/m/a.md", draft, "新文章\n\nReview-Pending: u\n")
        with open(os.path.join(self.root, "content/m/a.md"), "a", encoding="utf-8") as f:
            f.write("改\n")
        r = self.check("u", cwd=os.path.join(self.root, "content", "m"))
        self.assertIn("dirty: content/m/a.md", r.stdout)
        self.assertIn("new-draft: content/m/a.md", r.stdout)

    def test_check_unit_without_pending_commits_exits_2(self):
        self.commit("x.md", "init\n")
        self.check_fails("u")
        # Review-Pending 寫在最後一段之前：git 不把它讀成 trailer，這個單位沒有待審 commit
        self.commit("a.md", "草稿\n\nReview-Pending: u\n\n補一段\n")
        self.assertIn("0 marked commit(s)", self.run_tool().stderr)
        self.assertIn("u 沒有待審 commit", self.check_fails("u").stderr)
        self.check_fails("u", "deadbeef")  # 多給參數是用法錯誤

    def test_shallow_clone_exits_2(self):
        self.commit("a.md", "草稿一\n\nReview-Pending: u\n")
        self.commit("a.md", "草稿二\n\nReview-Pending: v\n")
        clone = os.path.join(self.base, "shallow")
        sh(["git", "clone", "-q", "--depth", "1", f"file://{self.root}", clone], self.base)
        for args in ([], ["--check", "v"], ["--history", "u"], ["--file", "a.md"]):
            r = subprocess.run([TOOL, *args], cwd=clone, capture_output=True, text=True)
            self.assertEqual(r.returncode, 2, args)
            self.assertIn("淺 clone", r.stderr)

    def test_no_main_reads_head(self):
        sh(["git", "checkout", "-q", "-b", "trunk"], self.root)  # 還沒有 commit，main 從來不存在
        d = self.commit("a.md", "草稿\n\nReview-Pending: u\n")
        self.assertEqual(sh(["git", "branch", "--list", "main"], self.root), "")
        self.assertIn(f"pending: {d[:8]}", self.run_tool().stdout)

    def test_file_lists_marked_commits_across_renames(self):
        self.commit("x.md", "init\n")
        a = self.commit("content/m/old.md", "綜論草稿\n\nReview-Pending: m\n")
        sh(["git", "mv", "content/m/old.md", "content/m/_index.md"], self.root)
        sh(["git", "commit", "-q", "-m", "改名"], self.root)
        sub = os.path.join(self.root, "content")
        r = subprocess.run([TOOL, "--file", "m/_index.md"], cwd=sub, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(r.stdout, f"marked: {a[:8]} m 綜論草稿\n")
        self.assertIn("content/m/_index.md: 1 marked commit(s), 0 listed commit(s)", r.stderr)
        r = subprocess.run([TOOL, "--file", "x.md"], cwd=self.root, capture_output=True, text=True)
        self.assertEqual((r.returncode, r.stdout), (0, ""))
        self.assertIn("x.md: 0 marked commit(s), 0 listed commit(s)", r.stderr)
        r = subprocess.run([TOOL, "--file", "nope.md"], cwd=self.root, capture_output=True, text=True)
        self.assertEqual(r.returncode, 2)
        self.assertNotIn("marked commit(s)", r.stderr)

    def test_file_counts_unmarked_commits_listed_by_reviewed(self):
        # cost-dimensions 的綜論草稿 e9c102a9 提交在標記開始使用之前、沒有 Review-Pending，之後由 7e4a974b 的 Reviewed 列到
        def run_file():
            return subprocess.run([TOOL, "--file", "content/m/overview.md"], cwd=self.root, capture_output=True, text=True)

        self.commit("x.md", "init\n")
        old = self.commit("content/m/overview.md", "綜論草稿\n")
        r = run_file()
        self.assertEqual((r.returncode, r.stdout), (0, ""))
        self.assertIn("content/m/overview.md: 0 marked commit(s), 0 listed commit(s)", r.stderr)
        self.commit("x.md", f"短前綴不算\n\nReviewed: {old[:6]}\n")
        self.assertIn("0 marked commit(s), 0 listed commit(s)", run_file().stderr)
        fix = self.commit("content/m/overview.md", f"審查修正\n\nReviewed: {old[:8]}\n")
        self.commit("x.md", f"再列一次\n\nReviewed: {old}\n")
        r = run_file()
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertEqual(r.stdout, f"listed: {old[:8]} {fix[:8]} 綜論草稿\n")
        self.assertIn("content/m/overview.md: 0 marked commit(s), 1 listed commit(s)", r.stderr)
        # 被 Reviewed 列到、但沒改過這個檔案的 commit 不算；帶 Review-Pending 又被列到的只算在 marked
        other = self.commit("x.md", "別的草稿\n")
        draft = self.commit("content/m/overview.md", "綜論改稿\n\nReview-Pending: m\n")
        self.commit("x.md", f"修正\n\nReviewed: {other[:8]} {draft[:8]}\n")
        r = run_file()
        self.assertEqual(r.stdout, f"listed: {old[:8]} {fix[:8]} 綜論草稿\nmarked: {draft[:8]} m 綜論改稿\n")
        self.assertIn("content/m/overview.md: 1 marked commit(s), 1 listed commit(s)", r.stderr)

    def test_outside_repo_and_extra_args_exit_2(self):
        r = subprocess.run([TOOL], cwd=self.base, capture_output=True, text=True)
        self.assertEqual(r.returncode, 2)
        self.commit("a.md", "init\n")
        for args in (["x"], ["--history"], ["--history", "u", "v"], ["--check"], ["--check", " "], ["--file"]):
            r = subprocess.run([TOOL, *args], cwd=self.root, capture_output=True, text=True)
            self.assertEqual(r.returncode, 2, args)
            self.assertNotIn("pending unit(s)", r.stderr)


if __name__ == "__main__":
    unittest.main()
