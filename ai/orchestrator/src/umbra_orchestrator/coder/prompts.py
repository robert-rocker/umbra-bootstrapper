"""What each Gate asks its Agent, and the answer it expects.

Agents hold no state between calls (ADR 0053), so every prompt carries the whole Ticket and
everything the operator has said so far. The answer models validate what the CLI returns.
"""
from __future__ import annotations

from typing import Any

from pydantic import BaseModel, ConfigDict, Field

MAX_GRILL_ROUNDS = 3
MAX_FIX_ATTEMPTS = 2

AC_NOTE = {
    "field": "from the Ticket's Acceptance Criteria field",
    "description": "from the description's Acceptance Criteria section",
    "none": "the Ticket has none",
    "conflict": "the Acceptance Criteria field and the description's section disagree; both are below",
}
# Asked by the Coder itself when the Agent does not: no plan without Acceptance Criteria.
AC_QUESTION = {
    "none": "The Ticket has no Acceptance Criteria. What must be true when it is done?",
    "conflict": "The Ticket's Acceptance Criteria field and the description's section disagree. Which apply?",
}


class Identification(BaseModel):
    model_config = ConfigDict(extra="ignore")
    summary: str = Field(description="What the change touches: files, dependencies, micro-frontend contracts, "
                                     "Web APIs, risks")
    questions: list[str] = Field(default_factory=list, max_length=5,
                                 description="For the operator; empty when the context is enough")


class Planning(BaseModel):
    model_config = ConfigDict(extra="ignore")
    plan: str = Field(min_length=1, description="The plan, in Markdown")


def schema(model: type[BaseModel]) -> dict[str, Any]:
    return model.model_json_schema()


def _ticket(t: dict[str, Any]) -> str:
    ac = t["acceptance_criteria"].strip() or "(none)"
    return (f"Ticket {t['key']}: {t['title']}\n{t['url']}\n\n"
            f"Description:\n{t['description'].strip() or '(empty)'}\n\n"
            f"Acceptance Criteria ({AC_NOTE[t['ac_source']]}):\n{ac}\n")


def _answers(qa: list[dict[str, Any]]) -> str:
    if not qa:
        return ""
    lines = ["The operator has answered these questions:"]
    for item in qa:
        lines.append(f"- (round {item['round']}) Q: {item['question']}\n  A: {item['answer']}")
    return "\n".join(lines) + "\n"


def identification(t: dict[str, Any], *, project: str, branch: str, others: list[str],
                   qa: list[dict[str, Any]], rounds: int) -> str:
    context = ""
    if others:
        context = ("Other Active Projects are readable as context, for example for micro-frontend contracts: "
                   + ", ".join(others) + ".\n")
    left = MAX_GRILL_ROUNDS - rounds
    return f"""You are the Identification Gate of Umbra's Coder. Before anyone plans or writes code, decide \
whether the context is enough to change the code for this JIRA Ticket.

{_ticket(t)}
The working directory is a git worktree of the Active Project "{project}", on branch {branch}.
{context}
Read the code you need. Do not change any file. Check:
- that the Ticket belongs to {project} and changes only this repository; if it needs a change in another \
repository, ask whether to split the Ticket;
- the dependencies the change touches, and the micro-frontend contracts and Web APIs it relies on;
- that the Acceptance Criteria are clear and testable.

{_answers(qa)}
Ask only what neither the code nor the Ticket can tell you: at most 5 questions, each answerable in a \
sentence or two. The operator can answer {left} more round(s) of questions; after that the Run stops. \
If the context is enough, ask nothing.

Answer with `summary` (what the change touches) and `questions` (empty if none).
"""


def planning(t: dict[str, Any], *, project: str, summary: str, qa: list[dict[str, Any]],
             previous: str = "", feedback: str = "") -> str:
    change = ""
    if previous:
        change = (f"The operator asked for changes to the previous plan:\n{feedback.strip() or '(no comment)'}\n\n"
                  f"The previous plan:\n{previous}\n\n")
    return f"""You are the Planning Gate of Umbra's Coder. Write the plan the operator will approve before \
any code is written.

{_ticket(t)}
What Identification found:
{summary}

{_answers(qa)}
{change}Do not change any file. Write the plan in Markdown: the files to change and how, the tests to add or \
update, how each Acceptance Criterion will be met, and what is out of scope. It must fit one repository \
({project}) and one commit.

Answer with `plan`.
"""


def implementation(t: dict[str, Any], *, plan: str, checks: list[str]) -> str:
    return f"""You are the Verification Gate of Umbra's Coder. Make the change the operator approved, in \
this working directory.

{_ticket(t)}
The approved plan:
{plan}

Rules:
- Change only files in this working directory, and only what the plan says.
- Add or update the tests the plan names.
- Do not commit, push or switch branches: Umbra runs the checks and makes the commit.
- The directory may already hold part of the change, from an attempt that was interrupted: continue from it.

These checks run after you: {', '.join(f'`{c}`' for c in checks)}.
When you are done, say in a few lines what you changed.
"""


def fix(t: dict[str, Any], *, plan: str, failure: str, attempt: int) -> str:
    return f"""You are the Verification Gate of Umbra's Coder. The checks failed after the change for \
Ticket {t['key']}. Fix attempt {attempt} of {MAX_FIX_ATTEMPTS}.

{failure}

Fix the cause, not the check: do not disable lint rules, skip or delete tests, or loosen types. Stay within \
the approved plan:
{plan}

Do not commit, push or switch branches. When you are done, say in a few lines what you changed.
"""


def commit_message(t: dict[str, Any], *, plan_version: int, checks: list[str]) -> str:
    return (f"{t['key']}: {t['title']}\n\n{t['url']}\n\n"
            f"Plan v{plan_version} approved in Umbra. Checks passed: {', '.join(checks)}.\n")
