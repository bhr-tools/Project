#!/usr/bin/env python3
"""Helper of the /project skill: talks to Project.

  project.py context                 the plan, as JSON (GET /api/context)
  project.py propose FILE            sends a proposal (JSON file: title, summary, ops)

Project: ~/.config/project/server and ~/.config/project/token (Settings →
Access for /project). The real hours are in the context (worked_hours, worked_since,
worked_days): the sessions app sends them to Project.
"""
import json
import pathlib
import sys
import urllib.error
import urllib.request


def config(app):
    base = pathlib.Path.home() / ".config" / app
    try:
        server = (base / "server").read_text().strip().rstrip("/")
        token = (base / "token").read_text().strip()
    except FileNotFoundError:
        sys.exit(f"Missing ~/.config/{app}/server or token")
    return server, token


def call(app, method, path, body=None):
    server, token = config(app)
    req = urllib.request.Request(server + path, method=method,
                                 data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Authorization": "Bearer " + token, "Content-Type": "application/json",
                                          "User-Agent": "project-skill"})
    try:
        with urllib.request.urlopen(req, timeout=30) as res:
            raw = res.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        detail = e.read().decode(errors="replace")
        try:
            detail = json.loads(detail).get("error", detail)
        except ValueError:
            pass
        sys.exit(f"{app} answered {e.code}: {detail}")


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    cmd = sys.argv[1]
    if cmd == "context":
        print(json.dumps(call("project", "GET", "/api/context"), ensure_ascii=False, indent=1))
    elif cmd == "propose" and len(sys.argv) == 3:
        body = json.loads(pathlib.Path(sys.argv[2]).read_text())
        print(json.dumps(call("project", "POST", "/api/proposals", body)))
    else:
        sys.exit(__doc__)


main()
