"""Refuse to run a test script against a server that would spend real Claude tokens.

The screen scripts drive many actions. Point them at a local server started without
ANTHROPIC_API_KEY (offline replies). To run against a live AI server on purpose, pass --live.
"""
import json
import sys
import urllib.request


def require_offline(url: str) -> None:
    if "--live" in sys.argv:
        print("--live: this run will spend real Claude tokens.")
        return
    try:
        with urllib.request.urlopen(url.rstrip("/") + "/api/health", timeout=10) as r:
            ai = json.load(r).get("ai")
    except Exception as e:  # noqa: BLE001
        sys.exit(f"can't reach {url}: {e}")
    if ai != "offline":
        sys.exit(f"{url} answers with real Claude (ai={ai!r}); these scripts would spend tokens. "
                 "Start a local server without ANTHROPIC_API_KEY, or pass --live if you mean it.")
