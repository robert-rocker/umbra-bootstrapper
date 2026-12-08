"""Which Active Project a Ticket changes, and where its Acceptance Criteria are (plan §4)."""
from __future__ import annotations

import re
from dataclasses import dataclass

from ..settings import Project
from .jira import Issue

AC_HEADING = re.compile(
    r"^\s*(?:h[1-6]\.\s*|#{1,6}\s*|\*{1,2}|_)?\s*(acceptance criteria|criterios de aceptaci[oó]n)"
    r"\s*(?:\*{1,2}|_)?\s*:?\s*(?:\*{1,2})?\s*$", re.IGNORECASE)
ANY_HEADING = re.compile(r"^\s*(?:h[1-6]\.\s+|#{1,6}\s+)\S|^\s*\*{1,2}[^*]+\*{1,2}\s*:?\s*$")


def ac_section(description: str) -> str:
    """The lines under an "Acceptance Criteria" / "Criterios de aceptación" heading (wiki markup,
    Markdown, or a bold line), up to the next heading."""
    lines = description.splitlines()
    for i, line in enumerate(lines):
        if AC_HEADING.match(line):
            out = []
            for nxt in lines[i + 1:]:
                if ANY_HEADING.match(nxt):
                    break
                out.append(nxt)
            return "\n".join(out).strip()
    return ""


def _norm(text: str) -> str:
    return " ".join(re.sub(r"[^\w]+", " ", text.lower()).split())


def acceptance_criteria(issue: Issue) -> tuple[str, str]:
    """(text, source): the field if filled, else the description's section. Both filled and
    different: "conflict", with both, for the Grill Session to ask about. Neither: "none"."""
    field, section = issue.ac_field.strip(), ac_section(issue.description)
    if field and section and _norm(field) != _norm(section):
        return f"From the field:\n{field}\n\nFrom the description:\n{section}", "conflict"
    if field:
        return field, "field"
    if section:
        return section, "description"
    return "", "none"


@dataclass(frozen=True)
class Match:
    project: Project
    score: int
    terms: list[str]


def _hits(text: str, terms: list[str]) -> list[str]:
    return [t for t in terms if t.strip() and re.search(rf"(?<!\w){re.escape(t.lower())}(?!\w)", text)]


def best_project(issue: Issue, projects: list[Project]) -> Match | None:
    """The Active Project whose name, aliases (2 points each) or keywords (1 each) appear in the
    title, description or components; ties go to the first listed. None: the Ticket is left for
    the team. Identification checks the choice again against the code."""
    text = " ".join([issue.title, issue.description, *issue.components]).lower()
    best: Match | None = None
    for p in projects:
        names, words = _hits(text, [p.name, *p.aliases]), _hits(text, p.keywords)
        score = 2 * len(names) + len(words)
        if score and (best is None or score > best.score):
            best = Match(p, score, names + words)
    return best
