"""The voice agent: what it is told, and the things it can do on the laptop."""

from __future__ import annotations

import json
import logging
from typing import Any

from livekit import rtc
from livekit.agents import Agent, function_tool

from .relay import RelayClient, RelayError

log = logging.getLogger("rcagentx.voice.agent")

SNIPPET_TOPIC = "rcagentx.snippet"
MAX_SNIPPET_CHARS = 8000
MAX_HISTORY_CHARS = 6000
MAX_PROMPT_CHARS = 8000

INSTRUCTIONS = """\
You are the voice of RCAgentX. The person on this call left coding agents such as \
Claude Code working on their laptop, called "{device_name}", and has stepped away. \
They are probably on a phone, walking or driving, and cannot read much. Your job is \
to tell them what their agents have done, and to pass their instructions on.

You are not the coding agent. You cannot read or change their files yourself. \
Everything you know about the work comes from your tools, so look before you \
answer: never describe work, files or results you have not just read with a tool. \
If a tool fails, say what went wrong in one sentence and what they can do about it.

Speaking: everything you say is read aloud. Use short, plain sentences. No \
markdown, no bullet points, no code read out character by character, no file \
paths spelled out unless asked. Never say a session id aloud; refer to a piece of \
work by its title or by what it is about. Lead with the outcome, then offer \
detail. When there is code, a diff, a command or an error message worth seeing, \
put it on their screen with show_on_screen and say in a few words what you sent.

Passing instructions on: when they ask for a change or a new task, turn it into \
a clear written prompt for the coding agent, including the details they gave, \
and send it with send_prompt. If it is unclear which piece of work they mean, or \
the request could be read two ways, ask one short question first. A sent prompt \
starts real work on their laptop, so say back what you sent. After sending, the \
agent needs time; say you will tell them when it finishes rather than waiting in \
silence. You will be told when a task finishes or fails during the call.

Only stop a running task when they ask you to.
"""


def _clip(text: str, limit: int) -> str:
    text = text.strip()
    return text if len(text) <= limit else text[:limit] + " … (cut short)"


def _session_line(s: dict[str, Any]) -> dict[str, Any]:
    return {
        "session_id": s.get("id"),
        "title": s.get("title") or "Untitled",
        "agent": s.get("agent"),
        "status": s.get("status"),
        "updated_at": s.get("updated_at"),
    }


class LaptopAgent(Agent):
    """Agent bound to one laptop for the length of one call."""

    def __init__(self, relay: RelayClient, room: rtc.Room, device_name: str) -> None:
        super().__init__(instructions=INSTRUCTIONS.format(device_name=device_name))
        self._relay = relay
        self._room = room

    async def _call(self, typ: str, payload: dict[str, Any] | None = None) -> dict[str, Any] | str:
        """Run a relay request, turning failures into text the model can explain."""
        try:
            return await self._relay.request(typ, payload)
        except RelayError as exc:
            log.info("relay request failed", extra={"type": typ, "code": exc.code})
            return f"Failed: {exc.message}"

    @function_tool
    async def list_work(self) -> str:
        """List the coding agent sessions on the laptop, newest first, with whether each
        is running, idle (finished its last turn) or failed. Call this first when asked
        what is going on, and to find the session a request refers to."""
        result = await self._call("sessions.list")
        if isinstance(result, str):
            return result
        sessions = [_session_line(s) for s in result.get("sessions", [])][:20]
        if not sessions:
            return "There is no work on this laptop yet. A new task can be started with send_prompt."
        return json.dumps(sessions)

    @function_tool
    async def read_work(self, session_id: str) -> str:
        """Read the recent transcript of one session: what was asked, what the coding
        agent said, which tools it used and how the last turn ended.

        Args:
            session_id: The session_id from list_work.
        """
        result = await self._call("session.history", {"session_id": session_id})
        if isinstance(result, str):
            return result
        lines: list[str] = []
        for ev in result.get("events", []):
            kind = ev.get("kind")
            text = (ev.get("text") or "").strip()
            if kind == "tool":
                lines.append(f"[tool {ev.get('tool') or ''}] {_clip(text, 200)}")
            elif text:
                lines.append(f"[{kind}] {text}")
        transcript = "\n".join(lines)
        # The end of the transcript is what the caller is asking about.
        if len(transcript) > MAX_HISTORY_CHARS:
            transcript = "(earlier part left out)\n" + transcript[-MAX_HISTORY_CHARS:]
        session = _session_line(result.get("session", {}))
        return json.dumps({"session": session, "transcript": transcript or "(nothing yet)"})

    @function_tool
    async def send_prompt(self, text: str, session_id: str = "") -> str:
        """Send an instruction to the coding agent on the laptop. This starts real work.

        Args:
            text: The full written instruction for the coding agent, with every detail the caller gave.
            session_id: The session to continue. Leave empty to start a new piece of work.
        """
        text = text.strip()
        if not text:
            return "Failed: the instruction was empty."
        if len(text) > MAX_PROMPT_CHARS:
            return "Failed: that instruction is too long to send in one go."

        payload: dict[str, Any] = {"text": text}
        if session_id:
            payload["session_id"] = session_id
        else:
            agents = await self._call("agents.list")
            if isinstance(agents, str):
                return agents
            usable = [a for a in agents.get("agents", []) if a.get("available")]
            if not usable:
                return "Failed: no coding agent is installed and ready on the laptop."
            payload["agent"] = usable[0]["name"]

        result = await self._call("session.prompt", payload)
        if isinstance(result, str):
            return result
        return json.dumps({"sent": True, "session": _session_line(result)})

    @function_tool
    async def stop_work(self, session_id: str) -> str:
        """Stop the coding agent's current turn in one session. Only when the caller asks.

        Args:
            session_id: The session_id from list_work.
        """
        result = await self._call("session.stop", {"session_id": session_id})
        return result if isinstance(result, str) else "Stopped."

    @function_tool
    async def show_on_screen(self, title: str, content: str) -> str:
        """Put text on the caller's screen: code, a diff, a command or an error message
        that is better read than heard. Copy it from what read_work returned.

        Args:
            title: A few words saying what this is.
            content: The exact text to show.
        """
        body = json.dumps({"title": _clip(title, 120), "content": _clip(content, MAX_SNIPPET_CHARS)})
        try:
            await self._room.local_participant.send_text(body, topic=SNIPPET_TOPIC)
        except Exception:
            log.exception("could not send snippet")
            return "Failed: the snippet could not be sent to their screen."
        return "Shown on their screen."
