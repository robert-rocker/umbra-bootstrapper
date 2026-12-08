"""JIRA over REST with the operator's own token (ADR 0056: no MCP server outside the company account).

Cloud (*.atlassian.net): email and API token, REST v3, the enhanced `search/jql`, rich text as
Atlassian Document Format. Server and Data Center: a personal access token, REST v2, wiki markup.
The Scout sees one shape, `Issue`, whichever it is.

The only writes, both in a Claim: assign the Ticket to the operator, and one comment.
"""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any

import httpx

from .. import settings

PAGE = 50
MAX_ISSUES = 500


class JiraError(Exception):
    """JIRA refused or could not be reached; the message says what to check."""


@dataclass(frozen=True)
class Me:
    id: str  # Cloud accountId, Server username
    display_name: str


@dataclass(frozen=True)
class Issue:
    key: str
    title: str
    description: str  # plain text, whatever JIRA's format
    ac_field: str  # the Acceptance Criteria field as plain text, "" when empty or not configured
    components: list[str] = field(default_factory=list)
    assignee: str | None = None  # the same kind of id as Me.id
    assignee_name: str = ""
    done: bool = False  # its status is in the "done" category
    status: str = ""


# --- Atlassian Document Format → text ---------------------------------------------------------

def adf_text(node: Any) -> str:
    """Enough of ADF for descriptions: paragraphs, headings, lists, code, mentions, line breaks."""
    if node is None:
        return ""
    if isinstance(node, str):
        return node
    if isinstance(node, list):
        return "".join(adf_text(n) for n in node)
    kind, content = node.get("type"), node.get("content", [])
    if kind == "text":
        return node.get("text", "")
    if kind == "hardBreak":
        return "\n"
    if kind in ("mention", "emoji", "inlineCard"):
        attrs = node.get("attrs", {})
        return attrs.get("text") or attrs.get("shortName") or attrs.get("url", "")
    if kind == "heading":
        return "#" * node.get("attrs", {}).get("level", 1) + " " + adf_text(content) + "\n"
    if kind in ("bulletList", "orderedList"):
        return "".join("- " + adf_text(item).strip() + "\n" for item in content) + "\n"
    if kind in ("paragraph", "codeBlock", "blockquote", "panel"):
        return adf_text(content) + "\n\n"
    return adf_text(content)


def _text(value: Any) -> str:
    if isinstance(value, dict):  # ADF on Cloud
        return adf_text(value).strip()
    if isinstance(value, list):  # a multi-value field
        return "\n".join(_text(v) for v in value).strip()
    return (value or "").strip() if isinstance(value, str) else ""


def adf_doc(text: str) -> dict:
    paragraph = {"type": "paragraph", "content": [{"type": "text", "text": text}]}
    return {"type": "doc", "version": 1, "content": [paragraph]}


# --- the client -------------------------------------------------------------------------------

class Jira:
    def __init__(self, cfg: settings.Jira, secrets: settings.Secrets, transport: httpx.BaseTransport | None = None):
        self.cfg = cfg
        api_token = secrets.jira_token.get_secret_value()
        if cfg.cloud:
            if not secrets.jira_email:
                raise JiraError(f"{cfg.url} is Atlassian Cloud: add JIRA_EMAIL to {settings.secrets_path()}")
            auth: httpx.Auth | None = httpx.BasicAuth(secrets.jira_email, api_token)
            headers = {}
        else:
            auth, headers = None, {"Authorization": f"Bearer {api_token}"}
        self.api = "/rest/api/3" if cfg.cloud else "/rest/api/2"
        self.http = httpx.Client(base_url=cfg.url, auth=auth, headers={"Accept": "application/json", **headers},
                                 timeout=30, transport=transport)
        self._me: Me | None = None

    def close(self) -> None:
        self.http.close()

    def _call(self, method: str, path: str, **kw) -> Any:
        try:
            r = self.http.request(method, self.api + path, **kw)
        except httpx.HTTPError as e:
            raise JiraError(f"could not reach {self.cfg.url}: {e}") from None
        if r.status_code in (401, 403) and path == "/myself":
            raise JiraError(f"{self.cfg.url} refused the token ({r.status_code}): check JIRA_TOKEN"
                            f"{' and JIRA_EMAIL' if self.cfg.cloud else ''} in {settings.secrets_path()}")
        if r.status_code >= 400:
            try:
                body = r.json()
                why = "; ".join([*body.get("errorMessages", []), *body.get("errors", {}).values()])
            except ValueError:
                why = r.text[:200]
            raise JiraError(f"{method} {path}: {r.status_code} {why}".strip())
        return r.json() if r.content else None

    # --- reads ---------------------------------------------------------------------------

    def me(self) -> Me:
        if self._me is None:
            u = self._call("GET", "/myself")
            self._me = Me(u["accountId"] if self.cfg.cloud else u["name"], u.get("displayName") or u.get("name", ""))
        return self._me

    def fields(self) -> list[str]:
        f = ["summary", "description", "components", "assignee", "status"]
        return [*f, self.cfg.ac_field] if self.cfg.ac_field else f

    def search(self, jql: str) -> list[Issue]:
        raw: list[dict] = []
        if self.cfg.cloud:
            token = None
            while len(raw) < MAX_ISSUES:
                body: dict[str, Any] = {"jql": jql, "fields": self.fields(), "maxResults": PAGE}
                if token:
                    body["nextPageToken"] = token
                page = self._call("POST", "/search/jql", json=body)
                raw += page.get("issues", [])
                token = page.get("nextPageToken")
                if page.get("isLast", True) or not token:
                    break
        else:
            while len(raw) < MAX_ISSUES:
                page = self._call("POST", "/search", json={"jql": jql, "fields": self.fields(), "maxResults": PAGE,
                                                            "startAt": len(raw)})
                issues = page.get("issues", [])
                raw += issues
                if not issues or len(raw) >= page.get("total", 0):
                    break
        return [self._issue(i) for i in raw]

    def _issue(self, raw: dict) -> Issue:
        f = raw.get("fields", {})
        a = f.get("assignee") or {}
        st = f.get("status") or {}
        return Issue(
            key=raw["key"], title=f.get("summary") or "", description=_text(f.get("description")),
            ac_field=_text(f.get(self.cfg.ac_field)) if self.cfg.ac_field else "",
            components=[c.get("name", "") for c in f.get("components") or []],
            assignee=(a.get("accountId") if self.cfg.cloud else a.get("name")) if a else None,
            assignee_name=a.get("displayName", "") if a else "",
            done=(st.get("statusCategory") or {}).get("key") == "done", status=st.get("name", ""))

    def browse_url(self, key: str) -> str:
        return f"{self.cfg.url}/browse/{key}"

    # --- the Claim -----------------------------------------------------------------------

    def assign_to_me(self, key: str) -> None:
        who = {"accountId": self.me().id} if self.cfg.cloud else {"name": self.me().id}
        self._call("PUT", f"/issue/{key}/assignee", json=who)

    def comment(self, key: str, text: str) -> None:
        self._call("POST", f"/issue/{key}/comment", json={"body": adf_doc(text) if self.cfg.cloud else text})
