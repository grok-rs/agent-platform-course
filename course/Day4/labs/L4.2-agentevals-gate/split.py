# Split one OTLP JSON capture into a file per conversation, in order: split.py in.jsonl outdir
# Without this agentevals groups all conversations by agentevals.session_name and compares only the first turns.
import json,sys,copy,pathlib
docs=[json.loads(l) for l in open(sys.argv[1]) if l.strip()]
A=lambda s:{a["key"]:next(iter(a["value"].values())) for a in s.get("attributes",[])}
conv,order={},[]
spans=[s for d in docs for r in d["resourceSpans"] for c in r["scopeSpans"] for s in c["spans"]]
for s in sorted(spans,key=lambda s:int(s["startTimeUnixNano"])):
    c=A(s).get("gen_ai.conversation.id")
    if c: conv.setdefault(s["traceId"],c); order.append(c) if c not in order else None
for i,c in enumerate(order):
    out=[]
    for d in copy.deepcopy(docs):
        for r in d["resourceSpans"]:
            for sc in r["scopeSpans"]: sc["spans"]=[s for s in sc["spans"] if conv.get(s["traceId"])==c]
            r["scopeSpans"]=[x for x in r["scopeSpans"] if x["spans"]]
        d["resourceSpans"]=[r for r in d["resourceSpans"] if r["scopeSpans"]]
        if d["resourceSpans"]: out.append(json.dumps(d))
    pathlib.Path(sys.argv[2],["sum-two-numbers","sum-two-turns"][i]+".jsonl").write_text("\n".join(out)+"\n")
