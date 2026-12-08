"""The operator's inbox: `umbra-orchestrator ui`, on http://localhost:8501 (Streamlit).

It reads our tables and writes only answers (ui/actions.py); the worker resumes the Run.
`?run=<id>` opens a Run, so a notification can link straight to it.
"""
from __future__ import annotations

from contextlib import closing

import streamlit as st

from umbra_orchestrator import settings
from umbra_orchestrator.state import db
from umbra_orchestrator.ui import actions

STATE_ICON = {"queued": "⏳", "running": "⚙️", "waiting": "✋", "blocked": "⛔", "done": "✅", "cancelled": "✖️"}

st.set_page_config(page_title="Umbra Orchestrator", page_icon="✋", layout="wide")


def open_run(run_id: int | None) -> None:
    if run_id is None:
        st.query_params.clear()
    else:
        st.query_params["run"] = str(run_id)
    st.rerun()


def run_button(run, where=st, place: str = "main") -> None:
    label = f"{STATE_ICON.get(run['state'], '')} {actions.describe(run)}"
    if where.button(label, key=f"open-{place}-{run['id']}", width="stretch"):
        open_run(run["id"])


# --- the overview -----------------------------------------------------------------------------

@st.fragment(run_every="15s")
def overview() -> None:
    """Refreshed on its own every 15 s, with its own connection: the page's is closed by then."""
    with closing(actions.connect()) as conn:
        overview_body(conn)


def overview_body(conn) -> None:
    st.header("Needs you")
    waiting = actions.needs_you(conn)
    if not waiting:
        st.caption("Nothing is waiting for you.")
    for r in waiting:
        c1, c2 = st.columns([2, 3])
        with c1:
            run_button(r)
        c2.write(r["title"])

    st.header("Inbox")
    show_seen = st.toggle("Show seen", key="show-seen")
    events = actions.inbox(conn, include_seen=show_seen)
    if not events:
        st.caption("No new Attention Events.")
    for e in events:
        c1, c2 = st.columns([2, 3])
        if c1.button(f"{e['ticket_key']} · {e['kind'].replace('_', ' ')}", key=f"event-{e['id']}",
                     width="stretch"):
            open_run(e["run_id"])
        c2.write(f"{e['message']}  \n:gray[{e['created_at']}]")

    st.header("Runs")
    runs = actions.all_runs(conn)
    if not runs:
        st.caption("No Runs yet: the Scout queues them, or `umbra-orchestrator enqueue`.")
    else:
        st.dataframe([{"Run": r["id"], "Ticket": r["ticket_key"], "Title": r["title"], "State": r["state"],
                       "Gate": r["gate"], "Grill rounds": r["grill_rounds"], "Fix attempts": r["fix_attempts"],
                       "Updated": r["updated_at"]} for r in runs], hide_index=True, width="stretch")


# --- one Run ----------------------------------------------------------------------------------

def grill_form(conn, v: actions.RunView) -> None:
    n = v.open_round
    st.subheader(f"Grill Session · round {n} of 3")
    st.caption("Answer every question; the worker continues the Run once you send them.")
    questions = v.rounds.get(n, [])
    with st.form(f"grill-{v.run['id']}-{n}"):
        answers = {q["id"]: st.text_area(f"{q['position']}. {q['text']}", key=f"q-{q['id']}")
                   for q in questions}
        if st.form_submit_button("Send answers", type="primary"):
            try:
                actions.submit_answers(conn, v.run["id"], n, answers)
            except actions.UIError as e:
                st.error(str(e)[:1].upper() + str(e)[1:])
            else:
                st.success("Answers sent. The worker continues the Run.")


def plan_form(conn, v: actions.RunView) -> None:
    plan = v.plans[0]
    st.subheader(f"Plan Approval · plan v{plan['version']}")
    with st.container(border=True):
        st.markdown(plan["body"])
    with st.form(f"plan-{plan['id']}"):
        choice = st.radio("Decision", ["approve", "changes", "reject"], horizontal=True, index=None,
                          format_func={"approve": "Approve", "changes": "Ask for changes", "reject": "Reject"}.get)
        feedback = st.text_area("Comment (needed to ask for changes)")
        if st.form_submit_button("Send decision", type="primary"):
            try:
                actions.submit_decision(conn, v.run["id"], plan["id"], choice, feedback)
            except actions.UIError as e:
                st.error(str(e)[:1].upper() + str(e)[1:])
            else:
                st.success("Decision sent. The worker continues the Run.")


def run_page(conn, run_id: int) -> None:
    try:
        v = actions.run_view(conn, run_id)
    except db.StateError as e:
        st.error(str(e))
        return
    r, t = v.run, v.ticket
    st.title(f"{t['key']}: {t['title']}")
    st.caption(f"{STATE_ICON.get(r['state'], '')} {r['state']} · Gate: {r['gate'].replace('_', ' ')} · "
               f"branch `{r['branch']}` · Grill rounds {r['grill_rounds']}/3 · fix attempts {r['fix_attempts']}/2")
    st.link_button("Open in JIRA", t["url"])
    actions.mark_seen(conn, run_id)

    if r["flagged"]:
        st.warning(f"{r['flagged']}: the Run goes on with the text it Claimed. Check the Ticket in JIRA.")
    if r["state"] == "blocked":
        first, _, rest = (r["blocked_reason"] or "").partition("\n")
        st.error(f"Blocked: {first}")
        if rest.strip():
            st.code(rest, language=None)
        st.caption(f"If it was an error, not a limit: `umbra-orchestrator retry {r['id']}` once it is fixed.")
    elif r["state"] == "cancelled":
        st.warning(r["blocked_reason"] or "Cancelled")
    elif r["state"] == "done":
        st.success(f"Committed `{r['commit_sha'][:10]}` on `{r['branch']}`. Nothing was pushed.")

    with st.expander("Ticket", expanded=not (v.asks_answers or v.asks_decision)):
        st.markdown(t["description"] or "_No description._")
        st.markdown(f"**Acceptance Criteria** ({t['ac_source']})")
        st.markdown(t["acceptance_criteria"] or "_None._")

    if v.asks_answers:
        grill_form(conn, v)
    if v.asks_decision:
        plan_form(conn, v)

    answered = {n: qs for n, qs in v.rounds.items() if not (v.asks_answers and n == v.open_round)}
    for n, qs in sorted(answered.items()):
        with st.expander(f"Grill Session · round {n}"):
            for q in qs:
                st.markdown(f"**{q['position']}. {q['text']}**  \n{q['answer'] or '_unanswered_'}")
    for p in v.plans:
        if v.asks_decision and p["id"] == v.plans[0]["id"]:
            continue
        with st.expander(f"Plan v{p['version']} · {p['decision'] or 'undecided'}"):
            if p["feedback"]:
                st.info(p["feedback"])
            st.markdown(p["body"])
    if v.events:
        with st.expander("Attention Events"):
            for e in v.events:
                st.markdown(f"- {e['created_at']} · {e['kind'].replace('_', ' ')} · {e['message']}")


# --- the page ---------------------------------------------------------------------------------

def main() -> None:
    try:
        conn = actions.connect()
    except db.SchemaError as e:
        st.title("Umbra Orchestrator")
        st.info(str(e))
        return
    with closing(conn):
        page(conn)


def page(conn) -> None:
    with st.sidebar:
        st.title("Umbra")
        try:
            st.caption(f"Mode: {settings.read_mode()}")
        except settings.SettingsError as e:
            st.warning(str(e))
        if st.button("Inbox", width="stretch"):
            open_run(None)
        for r in actions.needs_you(conn):
            run_button(r, st.sidebar, "sidebar")
    run_id = st.query_params.get("run")
    if run_id and run_id.isdigit():
        run_page(conn, int(run_id))
    else:
        overview()


main()
