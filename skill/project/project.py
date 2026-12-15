#!/usr/bin/env python3
"""Helper of the /project skill: talks to Project and reads Focus.

  project.py context                 the plan, as JSON (GET /api/context)
  project.py check FILE              dry run of a proposal (JSON file: title, summary, ops), nothing kept
  project.py apply FILE              applies a proposal Ben agreed to; prints its id
  project.py undo ID                 puts the plan back as it was before that proposal
  project.py focus NAME SINCE        Focus hours of the project NAME from SINCE (YYYY-MM-DD) to now

Project: ~/.config/project/server and ~/.config/project/token (Settings →
Access for /project). Focus: ~/.config/focus/server and token (focus login).
"""
import datetime
import json
import pathlib
import sys
import urllib.error
import urllib.parse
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


def focus_hours(name, since):
    start = datetime.date.fromisoformat(since)
    today = datetime.date.today()
    total = 0.0
    days = {}
    y, m = start.year, start.month
    while (y, m) <= (today.year, today.month):
        data = call("focus", "GET", "/api/month?" + urllib.parse.urlencode({"year": y, "month": m}))
        for day in data.get("days", []):
            d = datetime.date.fromisoformat(day["date"])
            if d < start or d > today:
                continue
            for seg in day.get("sessions") or []:
                if seg.get("project_name", "").strip().lower() != name.strip().lower():
                    continue
                a = datetime.datetime.fromisoformat(seg["segment_start"].replace("Z", "+00:00"))
                b = datetime.datetime.fromisoformat(seg["segment_end"].replace("Z", "+00:00"))
                h = max(0.0, (b - a).total_seconds() / 3600)
                total += h
                days[day["date"]] = days.get(day["date"], 0) + h
        y, m = (y + 1, 1) if m == 12 else (y, m + 1)
    return {"project": name, "since": since, "until": today.isoformat(), "hours": round(total, 2),
            "days": {k: round(v, 2) for k, v in sorted(days.items())}}


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    cmd = sys.argv[1]
    if cmd == "context":
        print(json.dumps(call("project", "GET", "/api/context"), ensure_ascii=False, indent=1))
    elif cmd in ("check", "apply") and len(sys.argv) == 3:
        body = json.loads(pathlib.Path(sys.argv[2]).read_text())
        print(json.dumps(call("project", "POST", "/api/proposals?mode=" + cmd, body)))
    elif cmd == "undo" and len(sys.argv) == 3:
        call("project", "POST", f"/api/proposals/{int(sys.argv[2])}/undo", {})
        # Undo opens it again in Review: Ben already said no in the chat.
        call("project", "POST", f"/api/proposals/{int(sys.argv[2])}/dismiss", {})
        print(json.dumps({"undone": int(sys.argv[2])}))
    elif cmd == "focus" and len(sys.argv) == 4:
        print(json.dumps(focus_hours(sys.argv[2], sys.argv[3]), ensure_ascii=False, indent=1))
    else:
        sys.exit(__doc__)


main()
