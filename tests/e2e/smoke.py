"""Fills a fresh instance through a proposal, as /project would, then walks
every view in Chromium (desktop and phone) and fails on any page error.
Screenshots are written to $OUT."""
import datetime
import json
import os
import re
import sys
import urllib.request

from playwright.sync_api import sync_playwright, expect

BASE = os.environ.get("BASE_URL", "http://127.0.0.1:19930")
OUT = os.environ.get("OUT", "tests/e2e/out")
errors = []


def call(method, path, body=None):
    req = urllib.request.Request(BASE + path, method=method,
                                 data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req) as res:
        raw = res.read()
        return json.loads(raw) if raw else None


def day(n):
    return (datetime.date.today() + datetime.timedelta(days=n)).isoformat()


def seed():
    # A finished project waiting to be closed.
    old = call("POST", "/api/projects", {"name": "IDM 1", "focus": "IDM"})["id"]
    call("DELETE", f"/api/projects/{old}")
    ops = [
        {"op": "add_project", "ref": "fm", "name": "Formal methods", "date": day(46)},
        {"op": "add_steps", "project": "fm", "steps": [
            {"ref": "fm1", "title": "Revise lecture 5: CTL and LTL"},
            {"ref": "fm2", "title": "TD 6, exercises 1–3"},
            {"ref": "tp4", "title": "TP4: Tina reachability", "milestone": day(14)},
            {"ref": "fm4", "title": "TD 7, exercises 1–2"},
            {"ref": "fm5", "title": "Past exam 2024"}]},
        {"op": "set_left", "project": "fm", "left": 14, "unsplit": 6},
        {"op": "add_project", "ref": "idm", "name": "IDM 2", "date": day(28), "focus": "IDM 2"},
        {"op": "add_steps", "project": "idm", "steps": [
            {"ref": "i1", "title": "Read the subject and the given metamodel"},
            {"ref": "i2", "title": "Write the Ecore metamodel", "waits_for": ["fm1"]},
            {"ref": "i3", "title": "OCL constraints on the metamodel", "milestone": day(11)},
            {"ref": "i4", "title": "Sirius graphical editor"},
            {"ref": "i5", "title": "Check the nets with Tina", "waits_for": ["tp4"]},
            {"ref": "i6", "title": "Acceleo text generation: one template per element of the metamodel, then the whole document", "waits_for": ["fm4"]},
            {"ref": "i7", "title": "Report: outline"}],
            "why": "The next two weeks of the project, in order."},
        {"op": "set_left", "project": "idm", "left": 40, "unsplit": 22, "why": "At ≈ 1.3 h per step, measured on IDM 1."},
        {"op": "add_project", "ref": "job", "name": "Internship 2027", "date": day(41)},
        {"op": "add_steps", "project": "job", "steps": [
            {"ref": "j1", "title": "Update the CV for ETH", "waits_for": ["fm2"]},
            {"ref": "j2", "title": "Portfolio: IDM summary", "waits_for": ["i7"]},
            {"ref": "j3", "title": "Letter for ETH"}]},
        {"op": "set_left", "project": "job", "left": 12, "unsplit": 8},
        {"op": "add_project", "ref": "num", "name": "Numerical analysis exam (1A)", "date": day(60)},
        {"op": "add_steps", "project": "num", "steps": [
            {"ref": "n1", "title": "NUM 01: SVD, pseudo-inverse, least squares — lecture + exercises", "waits_for": ["fm1"]},
            {"ref": "n2", "title": "NUM 02: floating point, conditioning", "waits_for": ["fm2", "i2"]},
            {"ref": "n3", "title": "NUM 03: LU, Cholesky, QR by hand", "waits_for": ["tp4"]},
            {"ref": "n4", "title": "NUM 04: iterative methods, Krylov, conjugate gradient", "waits_for": ["fm4", "i3"]}]},
        {"op": "set_left", "project": "num", "left": 10, "unsplit": 4},
        {"op": "add_project", "ref": "wip", "name": "Wip", "weekly": 3},
        {"op": "add_steps", "project": "wip", "steps": [
            {"title": "Draft the Nix flakes entry"}, {"title": "Screenshots for the flakes entry"}, {"title": "Publish the flakes entry"}]},
        {"op": "set_left", "project": "wip", "left": 4, "unsplit": 1},
        {"op": "add_project", "ref": "ru", "name": "Russian", "weekly": 2, "left": 10},
        {"op": "calibration", "line": "Report writing: ≈ 0.3 × a first estimate (IDM 1: estimated 18 h, Focus 5 h)"},
    ]
    pid = call("POST", "/api/proposals", {"title": "First plan", "summary": "Split of the open projects.", "ops": ops})["id"]
    n = len(next(x for x in call("GET", "/api/state")["proposals"] if x["id"] == pid)["lines"])
    call("POST", f"/api/proposals/{pid}/apply", {"chosen": list(range(n))})
    for title, days in [("Drill", []), ("Anki Russian", [0, 2, 4])]:
        call("POST", "/api/recurrences", {"title": title, "per_week": 7 if not days else 3, "days": days})
    # One proposal left to review.
    ctx = call("GET", "/api/context")
    first = next(p for p in ctx["projects"] if p["name"] == "IDM 2")["steps"][0]["id"]
    call("PATCH", f"/api/steps/{first}", {"note": "Done when the 12 actions are placed in the phases. [[01-Projects/N7/IDM - Subject]]"})
    idm = next(p for p in ctx["projects"] if p["name"] == "IDM 2")
    call("POST", "/api/proposals", {"title": "IDM 2: next part", "summary": "Measured: 1.3 h per step. The report gets its steps.", "ops": [
        {"op": "measure", "project": idm["id"], "since": day(-7), "hours": 6.5, "steps_done": 5, "why": "Frozen here: kept even if the Focus project is renamed."},
        {"op": "add_steps", "project": idm["id"], "steps": [{"title": "Report: metamodel part", "note": "Done when the class diagram is drawn and each class has its paragraph.", "why": "The metamodel is finished."}, {"title": "Report: transformations"}], "why": "The next part, in order."},
        {"op": "set_left", "project": idm["id"], "left": 26, "unsplit": 6, "why": "At the measured pace."},
    ]})
    return ctx


def watch(page):
    page.on("console", lambda m: m.type in ("error", "warning") and "ERR_FAILED" not in m.text and "ERR_INTERNET_DISCONNECTED" not in m.text and errors.append(f"console {m.type}: {m.text}"))
    page.on("pageerror", lambda e: errors.append(f"page error: {e}"))


def shot(page, name):
    page.wait_for_timeout(300)
    page.screenshot(path=f"{OUT}/{name}.png", full_page=True)


def main():
    seed()
    with sync_playwright() as pw:
        browser = pw.chromium.launch()
        for scheme in ("dark", "light"):
            ctx = browser.new_context(viewport={"width": 1280, "height": 900}, color_scheme=scheme)
            ctx.grant_permissions(["clipboard-read", "clipboard-write"])
            page = ctx.new_page()
            watch(page)
            page.goto(BASE + "/#today")
            expect(page.locator(".card").first).to_be_visible()
            shot(page, f"d01-today-{scheme}")
            expect(page.locator(".card .next-step.blocked")).to_have_count(0)
            if scheme == "light":
                ctx.close()
                continue
            # Copy a command.
            page.locator(".command").first.click()
            expect(page.locator(".command.copied")).to_have_count(1)
            # Check the next step of the first card: the next one comes.
            first = page.locator(".card").first.locator(".next-title").inner_text()
            page.locator(".card").first.locator(".next-step .check").click()
            expect(page.locator(".card").first.locator(".next-title")).not_to_have_text(first)
            # Done steps leave Today at once (Undo brings them back).
            expect(page.locator(".cards")).not_to_contain_text(first)
            # A recurrence too.
            page.locator(".today-row", has_text="Drill").locator(".check").click()
            expect(page.locator(".today-row", has_text="Drill")).to_have_count(0)
            page.keyboard.press("u")
            expect(page.locator(".today-row", has_text="Drill")).to_have_count(1)
            # One button unfolds the whole row of cards, none in the cards.
            expect(page.locator(".card-toggle")).to_have_count(0)
            page.locator(".steps-toggle").click()
            expect(page.locator(".card-steps")).not_to_have_count(0)
            expect(page.locator(".steps-toggle")).to_have_text("Hide the next steps")
            # Each project has its colour, the same in every view.
            fill = page.locator(".bar-fill").first.evaluate("e => e.style.getPropertyValue('--project')")
            assert fill.startswith("#"), fill
            shot(page, "d02-today-checked")
            page.keyboard.press("u")
            expect(page.locator(".card").first.locator(".next-title")).to_have_text(first)
            # The proposal.
            page.get_by_role("button", name="Review").click()
            expect(page.locator(".op")).to_have_count(4)
            expect(page.locator(".op-note")).to_have_count(1)
            # Leaving out the first new step keeps the second.
            page.locator(".op-step .check").first.click()
            expect(page.locator(".op .check:checked")).to_have_count(3)
            shot(page, "d03-proposal")
            page.keyboard.press("Escape")
            # Projects, with the AZERTY key of 2.
            page.evaluate("window.dispatchEvent(new KeyboardEvent('keydown', { key: 'é', bubbles: true }))")
            expect(page.locator(".project-name")).to_be_visible()
            page.locator(".list-item", has_text="IDM 2").click()
            # Folded: one line a step, marks for a note or links.
            expect(page.locator(".link-line")).to_have_count(0)
            expect(page.locator(".step-note")).to_have_count(0)
            expect(page.locator(".step-mark").first).to_be_visible()
            step = lambda t: page.locator(".steps > .step", has_text=t)
            # A click unfolds a step; another click moves the unfolding.
            step("Read the subject").locator(".step-title").click()
            expect(page.locator(".step-note")).to_have_count(1)
            step("Write the Ecore").locator(".step-title").click()
            expect(page.locator(".step-note")).to_have_count(0)
            expect(page.locator(".link-line")).to_have_count(2)  # waits for, needed by
            # Controls inside do not toggle; a click on the unfolded step folds it.
            step("OCL constraints").locator(".badge").click()
            expect(page.locator(".link-line")).to_have_count(2)  # waits for, needed by
            step("Write the Ecore").locator(".step-title").click()
            expect(page.locator(".link-line")).to_have_count(0)
            # Enter unfolds the step under the cursor.
            page.keyboard.press("Enter")
            expect(page.locator(".link-line")).to_have_count(2)  # waits for, needed by
            page.keyboard.press("Enter")
            expect(page.locator(".link-line")).to_have_count(0)
            # J / K: next / previous project (D3, as Mail's folders).
            name = page.locator(".project-name").inner_text()
            page.keyboard.press("Shift+J")
            expect(page.locator(".project-name")).not_to_have_text(name)
            page.keyboard.press("Shift+K")
            expect(page.locator(".project-name")).to_have_text(name)
            step("Check the nets").locator(".step-title").click()
            shot(page, "d04-project")
            step("Check the nets").locator(".link-line a").click()
            expect(page.locator(".project-name")).to_have_text("Formal methods")
            # Another page: everything folded.
            expect(page.locator(".link-line")).to_have_count(0)
            # A step done leaves the page (kept for /project); no Measured box,
            # and a project without a Focus name says so, quietly.
            done_title = step("Revise lecture 5").locator(".step-title").inner_text()
            step("Revise lecture 5").locator(".check").click()
            expect(page.locator(".steps .step-title", has_text=done_title)).to_have_count(0)
            expect(page.locator(".step.done")).to_have_count(0)
            expect(page.locator(".measure")).to_have_count(0)
            expect(page.locator(".project .no-focus")).to_have_text("No Focus project")
            page.locator(".project-head .icon-button[aria-label='More']").click()
            expect(page.locator(".menu")).not_to_contain_text("Copy")
            page.keyboard.press("Escape")
            shot(page, "d05-project-followed")
            page.get_by_role("button", name="Edit", exact=True).click()
            expect(page.locator(".modal")).not_to_contain_text("Hours left")
            shot(page, "d06-project-dialog")
            page.keyboard.press("Escape")
            # Add a step, then wait for another project's step.
            # A failed add keeps the text and says what failed; a refresh keeps it too.
            page.fill("#new-step", "Extra exercise")
            page.route("**/api/projects/*/steps", lambda r: r.abort())
            page.keyboard.press("Enter")
            expect(page.locator(".toast")).to_contain_text("Could not add the step")
            expect(page.locator("#new-step")).to_have_value("Extra exercise")
            page.unroute("**/api/projects/*/steps")
            page.evaluate("window.projectApp.reload()")
            page.wait_for_timeout(300)
            expect(page.locator("#new-step")).to_have_value("Extra exercise")
            page.locator("#new-step").focus()
            page.keyboard.press("Enter")
            expect(page.locator("#new-step")).to_have_value("")
            expect(page.locator(".step-title", has_text="Extra exercise")).to_be_visible()
            page.keyboard.press("Escape")
            # Reorder by dragging, as in Todoist: the step leaves the list and
            # one line shows where it lands, in a gap, across no step.
            titles = lambda: page.locator(".steps > [data-key] .step-title").all_text_contents()
            before = titles()
            rows = page.locator(".steps > [data-key]")
            a = rows.nth(0).bounding_box()
            page.mouse.move(a["x"] + 200, a["y"] + a["height"] / 2)
            page.mouse.down()
            page.mouse.move(a["x"] + 210, a["y"] + a["height"] / 2 + 8, steps=3)
            expect(page.locator(".steps > .drag-source")).to_have_count(1)
            b2, b3 = rows.nth(2).bounding_box(), rows.nth(3).bounding_box()
            page.mouse.move(b2["x"] + 200, b2["y"] + b2["height"] + 2, steps=8)
            line = page.locator(".drop-line")
            expect(line).to_be_visible()
            y = line.bounding_box()["y"]
            assert b2["y"] + b2["height"] - 2 <= y <= b3["y"] + 2, (y, b2, b3)
            shot(page, "d05b-drag-step")
            page.mouse.up()
            expect(page.locator(".drag-source")).to_have_count(0)
            expect(page.locator(".steps > [data-key] .step-title")).to_have_text(before[1:3] + before[:1] + before[3:])
            # Undo puts it back.
            page.keyboard.press("u")
            expect(page.locator(".steps > [data-key] .step-title")).to_have_text(before)

            # Deadlines and links.
            page.keyboard.press("3")
            expect(page.locator(".tl-row").nth(2)).to_be_visible()
            shot(page, "d07-deadlines")
            page.get_by_role("button", name="6 weeks").click()
            shot(page, "d08-deadlines-6w")
            # The pace: a period tried at 0 h/day raises the pace around it.
            pace_before = page.locator(".pace-rate").first.inner_text()
            form = page.locator(".pace-form")
            form.locator(".pace-name").fill("Holidays")
            form.locator(".date-input").nth(0).fill(day(2)); form.locator(".date-input").nth(0).press("Tab")
            form.locator(".date-input").nth(1).fill(day(8)); form.locator(".date-input").nth(1).press("Tab")
            form.locator(".pace-hours").fill("0")
            form.get_by_role("button", name="Add").click()
            expect(page.locator(".pace-chart .band")).to_have_count(1)
            expect(page.locator(".pace-fixed")).to_contain_text("Holidays")
            assert float(page.locator(".pace-rate").first.inner_text().split()[0]) > float(pace_before.split()[0]), "the period should raise the pace before it"
            page.locator(".pace-chart .due-point").first.click()
            expect(page.locator(".pace-detail")).to_be_visible()
            page.locator(".pace-fixed").scroll_into_view_if_needed()
            shot(page, "d08b-pace")
            # Each step carries its date or milestone marks.
            expect(page.locator(".pace-chart .mark.date").first).to_be_attached()
            expect(page.locator(".pace-chart .mark.milestone").first).to_be_attached()
            # A second period over the first: the first is hidden; showing it
            # again hides the second. Never two overlapping bands.
            form.locator(".pace-name").fill("Half")
            form.locator(".date-input").nth(0).fill(day(5)); form.locator(".date-input").nth(0).press("Tab")
            form.locator(".date-input").nth(1).fill(day(12)); form.locator(".date-input").nth(1).press("Tab")
            form.locator(".pace-hours").fill("2")
            form.get_by_role("button", name="Add").click()
            expect(page.locator(".pace-period")).to_have_count(2)
            expect(page.locator(".pace-period.on")).to_contain_text("Half")
            expect(page.locator(".pace-chart .band")).to_have_count(1)
            page.locator(".pace-period", has_text="Holidays").get_by_role("button", name="Show the period").click()
            expect(page.locator(".pace-period.on")).to_contain_text("Holidays")
            expect(page.locator(".pace-period.off")).to_contain_text("Half")
            expect(page.locator(".pace-chart .band")).to_have_count(1)
            page.locator(".pace-period", has_text="Holidays").get_by_role("button", name="Hide the period").click()
            expect(page.locator(".pace-chart .band")).to_have_count(0)
            # Periods are kept on the server: the same on every device.
            page.wait_for_function("async () => (await (await fetch('/api/state')).json()).periods.every((p) => !p.shown)")
            assert [p["label"] for p in call("GET", "/api/state")["periods"]] == ["Holidays", "Half"]
            for _ in range(2):
                page.get_by_role("button", name="Remove the period").first.click()
            expect(page.locator(".pace-period")).to_have_count(0)
            # u gives back the last one removed.
            page.keyboard.press("u")
            expect(page.locator(".pace-period")).to_have_count(1)
            page.get_by_role("button", name="Remove the period").first.click()
            expect(page.locator(".pace-period")).to_have_count(0)
            page.wait_for_function("async () => (await (await fetch('/api/state')).json()).periods.length === 0")
            page.keyboard.press("4")
            expect(page.locator("path.link")).to_have_count(9)  # the links of the step checked above are gone
            shot(page, "d09-links")
            # The guide: its drawings and the target days of the settings.
            page.keyboard.press("5")
            expect(page.locator(".guide .gs")).to_have_count(7)
            expect(page.locator("#guide-figure")).to_contain_text("days before the date")
            shot(page, "d09b-guide")
            page.keyboard.press("4")
            # A single task.
            page.keyboard.press("t")
            page.fill(".modal input[name=name]", "Analysis test")
            page.fill(".modal input[name=date]", day(1))
            page.fill(".modal input[name=left]", "2")
            shot(page, "d12-task-dialog")
            page.get_by_role("button", name="Create").click()
            page.wait_for_timeout(500)
            shot(page, "d12b-after-create")
            page.keyboard.press("1")
            page.wait_for_timeout(400)
            shot(page, "d13-today-task")
            expect(page.locator(".card.single")).to_have_count(1)
            page.keyboard.press("2")
            page.locator(".list-item", has_text="IDM 2").click()
            page.locator(".step").nth(1).locator(".step-title").hover()
            page.locator(".step").nth(1).locator(".step-more").click()
            expect(page.locator(".menu")).to_be_visible()
            shot(page, "d14-step-menu")
            page.keyboard.press("Escape")
            page.locator(".step").nth(1).locator(".step-title").click()
            page.keyboard.press("e")
            expect(page.locator(".modal .date-field")).to_be_visible()
            page.locator(".modal .date-button").click()
            expect(page.locator(".cal")).to_be_visible()
            page.screenshot(path=f"{OUT}/d18-milestone-calendar.png")  # full_page resizes, which closes popovers
            page.locator(".cal-day:not(.outside)", has_text="20").first.click()
            expect(page.locator(".cal")).to_have_count(0)
            expect(page.locator(".modal input[name=milestone]")).not_to_have_value("")
            page.keyboard.press("Escape")
            page.keyboard.press("w")
            shot(page, "d15-waits-for")
            page.keyboard.press("Escape")
            # Reset a project: Today asks to split it, undo brings its steps back.
            page.locator(".list-item", has_text="Formal methods").click()
            page.locator(".project-head .icon-button").click()
            shot(page, "d16-project-menu")
            page.locator(".menu").get_by_text("Reset the steps").click()
            page.get_by_role("button", name="Reset").click()
            expect(page.locator(".step:not(.done)")).to_have_count(0)
            page.keyboard.press("1")
            expect(page.locator(".alert", has_text="Formal methods has no step left")).to_be_visible()
            shot(page, "d17-today-reset")
            page.keyboard.press("u")
            expect(page.locator(".alert", has_text="Formal methods has no step left")).to_have_count(0)
            page.keyboard.press(",")
            expect(page.locator(".settings")).to_be_visible()
            page.wait_for_timeout(300)
            shot(page, "d10-settings")
            # A habit gets a time: 30 min, shown in Settings and in Today.
            page.locator(".settings .row", has_text="Drill").get_by_role("button", name="Edit").click()
            page.locator(".modal").last.get_by_role("button", name="30 min").click()
            shot(page, "d10b-habit-time")
            page.locator(".modal").last.get_by_role("button", name="Save").click()
            expect(page.locator(".settings .row", has_text="Drill")).to_contain_text("30 min")
            page.keyboard.press("Escape")
            page.keyboard.press("1")
            expect(page.locator(".today-row", has_text="Drill")).to_contain_text("30 min")
            page.keyboard.press(",")
            expect(page.locator(".settings")).to_be_visible()
            # Target 30 days before the date: IDM 2 (in 28 days) is past it,
            # aims for its date and shows in red; undo brings the 5 days back.
            expect(page.locator(".target-days")).to_have_value("5")
            page.locator(".target-days").fill("30")
            page.locator(".target-days").press("Enter")
            page.keyboard.press("Escape")
            page.keyboard.press("2")
            page.locator(".list-item", has_text="IDM 2").click()
            expect(page.locator(".project-name.over")).to_be_visible()
            expect(page.locator(".facts .over")).to_contain_text("28 days left")
            shot(page, "d18-target-passed")
            # Past its target, IDM 2 comes first though Internship 2027 asks more.
            page.keyboard.press("1")
            expect(page.locator(".card .card-name").first).to_have_text("IDM 2")
            # The bars stay sorted by what each asks; IDM 2's label is red.
            expect(page.locator(".bar-label").first).to_contain_text("Internship 2027")
            expect(page.locator(".bar-label.over", has_text="IDM 2")).to_have_count(1)
            page.keyboard.press("2")
            page.locator(".list-item", has_text="Formal methods").click()
            expect(page.locator(".project-name.over")).to_have_count(0)
            expect(page.locator(".facts")).to_contain_text("Target")
            page.keyboard.press("u")
            page.locator(".list-item", has_text="IDM 2").click()
            expect(page.locator(".project-name.over")).to_have_count(0)
            expect(page.locator(".facts")).to_contain_text("23 days left")
            page.keyboard.press("?")
            shot(page, "d11-help")
            page.keyboard.press("Escape")
            # Offline: the app opens on its last copy; a change says it needs the connection.
            page.evaluate("window.dispatchEvent(new KeyboardEvent('keydown', { key: 'é', bubbles: true }))")
            page.locator(".list-item", has_text="IDM 2").click()
            page.evaluate("navigator.serviceWorker.ready.then(() => 0)")
            page.reload(); page.wait_for_timeout(800)
            ctx.set_offline(True)
            page.reload()
            page.wait_for_timeout(1500)
            # The offline pill is the kit's (its message can be missed by a page): not asserted.
            expect(page.locator(".project-name")).to_be_visible()
            page.fill("#new-step", "Offline step")
            page.keyboard.press("Enter")
            expect(page.locator(".toast")).to_contain_text("needs the connection")
            expect(page.locator("#new-step")).to_have_value("Offline step")
            shot(page, "d12-offline")
            ctx.set_offline(False)
            ctx.close()

        ctx = browser.new_context(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True, color_scheme="dark")
        page = ctx.new_page()
        watch(page)
        page.goto(BASE + "/#today")
        expect(page.locator(".card").first).to_be_visible()
        shot(page, "m01-today")
        page.locator(".tabbar .tab", has_text="Projects").click()
        expect(page.locator(".project-list")).to_be_visible()
        shot(page, "m02-projects")
        page.locator(".list-item", has_text="IDM 2").click()
        expect(page.locator(".project-name")).to_be_visible()
        page.locator(".steps > .step", has_text="Read the subject").locator(".step-title").tap()
        expect(page.locator(".step-note")).to_have_count(1)
        shot(page, "m03-project")
        expect(page.locator(".back-link")).to_have_count(0)  # the tab bar is the exit
        # Two tabs on a phone: Deadlines, Links and the Guide are for a big
        # screen; a link to one of them opens Today.
        expect(page.locator(".tabbar .tab")).to_have_text(["Today", "Projects"])
        page.goto(BASE + "/#deadlines")
        expect(page.locator(".card").first).to_be_visible()
        assert page.evaluate("location.hash") == "#today"
        expect(page.locator(".tabbar .tab.active")).to_have_text("Today")
        shot(page, "m04-tabs")
        ctx.close()

        # A date passed: the app shows only the dates to settle.
        late = call("POST", "/api/projects", {"name": "Old exam", "date": day(-3), "left": 4})["id"]
        state = call("GET", "/api/state")
        idm = next(p for p in state["projects"] if p["name"] == "IDM 2")
        ms = next(st for st in idm["steps"] if not st["done"])
        call("PATCH", f"/api/steps/{ms['id']}", {"milestone": day(-1)})
        for phone in (False, True):
            ctx = browser.new_context(**({"viewport": {"width": 390, "height": 844}, "is_mobile": True, "has_touch": True}
                                         if phone else {"viewport": {"width": 1280, "height": 900}}), color_scheme="light")
            page = ctx.new_page()
            watch(page)
            page.goto(BASE + "/#today")
            expect(page.locator(".late-title")).to_have_text("2 dates have passed")
            expect(page.locator(".late-card")).to_have_count(2)
            expect(page.locator(".card")).to_have_count(0)
            shot(page, ("m" if phone else "d") + "30-late")
            ctx.close()
        ctx = browser.new_context(viewport={"width": 1280, "height": 900}, color_scheme="dark")
        page = ctx.new_page()
        watch(page)
        page.goto(BASE + "/#projects")
        expect(page.locator(".late-card")).to_have_count(2)
        expect(page.locator(".tabs")).to_be_hidden()
        shot(page, "d31-late-dark")
        # A day in the past is refused; a day ahead moves the date.
        field = page.locator(".late-card", has_text="Old exam").locator(".date-input")
        field.fill(day(-1))
        field.press("Enter")
        expect(page.locator(".toast")).to_contain_text("after today")
        field.fill(day(10))
        field.press("Enter")
        expect(page.locator(".late-card")).to_have_count(1)
        expect(page.locator(".late-title")).to_have_text("A date has passed")
        page.locator(".late-card").get_by_role("button", name="Remove the milestone").click()
        expect(page.locator(".late-page")).to_have_count(0)
        expect(page.locator(".tabs")).to_be_visible()
        # Undo brings the milestone back, and the page of dates with it.
        page.keyboard.press("u")
        expect(page.locator(".late-card")).to_have_count(1)
        page.locator(".late-card").get_by_role("button", name="Step done").click()
        expect(page.locator(".late-page")).to_have_count(0)
        assert call("GET", "/api/state")["late"] == []
        call("DELETE", f"/api/projects/{late}")
        ctx.close()
        browser.close()

    if errors:
        print("\n".join(errors))
        sys.exit(1)
    print("smoke ok")


try:
    main()
finally:
    if errors:
        print("\n".join(errors))
