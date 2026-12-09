"""Send saved model requests to real Haiku N times each and print the replies side by side.

Spends real tokens (a few cents for 20 calls), so only run it on purpose. Build each request
file with a throwaway Go test that replays a game log and writes json.Marshal(npcRequest(...))
(see docs/lessons.md L13), then:

    ADMIN_TOKEN=... python3 scripts/prompt_eval.py https://dwm.up.railway.app 10 old.json new.json
"""
import concurrent.futures as cf
import json
import os
import sys
import urllib.request

base, n, files = sys.argv[1].rstrip("/"), int(sys.argv[2]), sys.argv[3:]
token = os.environ["ADMIN_TOKEN"]


def call(path):
    req = urllib.request.Request(base + "/api/admin/call", open(path, "rb").read(),
                                 {"Authorization": "Bearer " + token, "Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=120) as f:
        return json.load(f)


for path in files:
    with cf.ThreadPoolExecutor(5) as ex:
        replies = list(ex.map(lambda _: call(path), range(n)))
    print("=====", path)
    for i, r in enumerate(replies):
        print(i, r.get("here_now"), "|", r.get("reply"))
