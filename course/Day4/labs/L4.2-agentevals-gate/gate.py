#!/usr/bin/env python3
"""Score every recorded trace against the golden eval set. Exit 1 on a regression.

agentevals gives 1.0 even when it compared only some of the turns, so this gate also fails on missing or unexpected turns.
With LANGFUSE_HOST, LANGFUSE_PUBLIC_KEY and LANGFUSE_SECRET_KEY set, each score is posted to the trace in Langfuse.
"""
import base64, json, os, pathlib, subprocess, sys, urllib.request

HERE = pathlib.Path(__file__).parent
METRIC = "tool_trajectory_avg_score"


def post_score(trace_id, value, comment):
    host = os.environ.get("LANGFUSE_HOST")
    if not host:
        return "no Langfuse configured"
    keys = f"{os.environ['LANGFUSE_PUBLIC_KEY']}:{os.environ['LANGFUSE_SECRET_KEY']}"
    run = os.environ.get("GITHUB_RUN_ID", "local")
    body = {"id": f"gate-{run}-{trace_id}", "traceId": trace_id, "name": METRIC, "value": value,
            "dataType": "NUMERIC", "comment": comment}
    req = urllib.request.Request(f"{host}/api/public/scores", data=json.dumps(body).encode(), method="POST", headers={
        "Content-Type": "application/json", "Authorization": "Basic " + base64.b64encode(keys.encode()).decode()})
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return f"posted ({r.status})"
    except Exception as e:  # a report, not a gate: Langfuse being down must not fail a good change
        return f"NOT posted: {e}"


def main():
    traces = sorted((HERE / "traces").glob("*.jsonl"))
    if not traces:
        sys.exit("no traces to score")
    failed = False
    for path in traces:
        run = subprocess.run(["agentevals", "run", str(path), "-f", "otlp-json", "--eval-set", str(HERE / "eval-set.json"),
                              "-m", METRIC, "--trajectory-match-type", "IN_ORDER", "--threshold", "1.0", "-o", "json"],
                             capture_output=True, text=True)
        try:
            results = json.loads(run.stdout)["traces"]
        except (ValueError, KeyError):
            print(f"FAIL {path.name}: no result from agentevals (exit {run.returncode})\n{run.stderr[-1500:]}")
            failed = True
            continue
        bad = run.returncode != 0 or not results
        for t in results:
            m = t["metrics"][0]
            d = m.get("details") or {}
            turns = len(d.get("comparisons", []))
            gaps = d.get("missing_turns", 0) + d.get("unexpected_turns", 0)
            bad = bad or gaps > 0 or turns == 0
            print(f"{'FAIL' if bad else 'PASS'} {path.name}: score={m['score']} turns compared={turns} not compared={gaps}")
            for c in d.get("comparisons", []):
                if not c["matched"]:
                    print(f"     expected {c['expected']}\n     actual   {c['actual']}")
            print("     Langfuse score:", post_score(t["trace_id"], m["score"] or 0, f"{path.name}, {os.environ.get('GITHUB_SHA', 'local')[:8]}"))
        failed = failed or bad
    sys.exit(1 if failed else 0)


main()
