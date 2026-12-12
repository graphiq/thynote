"""Print a Markdown table of a repeated eval run: every run, pass or fail, its time.

    python3 scripts/eval_summary.py eval.json      # from: thynote eval ... --runs 5 --json eval.json
    python3 scripts/eval_summary.py --selftest

CI appends the output to the GitHub Actions step summary, so the run page shows
all 5 runs and the pass count.
"""

import json
import sys


def markdown(summary):
    out = []
    for case in summary["results"]:
        each = case.get("each") or [case]  # one run: the case itself is the run
        passes = sum(1 for r in each if r.get("passed"))
        out += [
            f"### Eval: {case['name']}",
            "",
            f"**{passes} / {len(each)} runs passed** · {summary.get('suite', '')}",
            "",
            "| Run | Result | Seconds | Detail |",
            "|---|---|---|---|",
        ]
        for i, r in enumerate(each, 1):
            ok = "✅ pass" if r.get("passed") else "❌ fail"
            detail = (r.get("detail") or "").replace("|", "/")
            out.append(f"| {i} | {ok} | {r.get('seconds', 0):.2f} | {detail} |")
        out.append("")
    return "\n".join(out)


def selftest():
    md = markdown({"suite": "s", "results": [{"name": "c", "each": [
        {"passed": True, "seconds": 2.0}, {"passed": False, "seconds": 0.5, "detail": "a|b"}]}]})
    assert "1 / 2 runs passed" in md and "| 2 | ❌ fail | 0.50 | a/b |" in md, md
    assert "1 / 1 runs passed" in markdown({"results": [{"name": "c", "passed": True, "seconds": 1}]})
    print("eval_summary selftest ok")


if __name__ == "__main__":
    if sys.argv[1:] == ["--selftest"]:
        selftest()
    else:
        with open(sys.argv[1]) as f:
            print(markdown(json.load(f)))
