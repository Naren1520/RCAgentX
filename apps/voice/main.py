"""RCAgentX voice worker.

Run for local development:   python main.py dev
Run in production:           python main.py start
"""

from __future__ import annotations

import asyncio
import json
import logging
import os
from pathlib import Path
from typing import Any

import sentry_sdk
from livekit.agents import AgentServer, AgentSession, JobContext, JobProcess, cli
from livekit.agents import llm as agents_llm
from livekit.plugins import anthropic, openai, sarvam, silero

from rcagentx_voice import config
from rcagentx_voice.agent import LaptopAgent
from rcagentx_voice.limits import WARNING_SECONDS, call_limit, warning_delay
from rcagentx_voice.relay import RelayClient, RelayError

AGENT_NAME = "rcagentx-voice"  # must match AgentName in apps/api/internal/voice

log = logging.getLogger("rcagentx.voice")


def _build_llm(providers: tuple[config.Provider, ...]) -> agents_llm.LLM:
    """The model the assistant thinks with: the first provider, with the rest
    standing by to take over when it fails or runs out of quota."""
    built: list[agents_llm.LLM] = []
    for p in providers:
        if p.kind == "anthropic":
            built.append(anthropic.LLM(model=p.model, api_key=p.api_key, effort=p.effort))
        else:
            built.append(openai.LLM(model=p.model, api_key=p.api_key, base_url=p.base_url))
    log.info("language models, in order: %s", ", ".join(f"{p.name} ({p.model})" for p in providers))
    return built[0] if len(built) == 1 else agents_llm.FallbackAdapter(built)


def _load_dotenv(path: Path) -> None:
    """Read KEY=VALUE lines from .env without overriding the real environment."""
    if not path.is_file():
        return
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, value = line.partition("=")
        os.environ.setdefault(key.strip(), value.strip().strip('"').strip("'"))


# This folder's .env first, then the one at the top of the repository, so
# keys can live in either place. Neither overrides the real environment.
_load_dotenv(Path(__file__).with_name(".env"))
_load_dotenv(Path(__file__).resolve().parents[2] / ".env")

# Error reports are off unless SENTRY_DSN is set. Nothing said on a call is
# attached: no request data, no local variables, and logs are not forwarded.
if os.environ.get("SENTRY_DSN"):
    sentry_sdk.init(
        dsn=os.environ["SENTRY_DSN"],
        environment=os.environ.get("APP_ENV", "development"),
        release=os.environ.get("RELEASE") or None,
        server_name="voice",
        send_default_pii=False,
        include_local_variables=False,
        traces_sample_rate=0,
    )


def prewarm(proc: JobProcess) -> None:
    proc.userdata["vad"] = silero.VAD.load()


# VOICE_METRICS_PORT exposes Prometheus metrics for the worker; keep it private.
_metrics_port = os.environ.get("VOICE_METRICS_PORT")
server = AgentServer(setup_fnc=prewarm, prometheus_port=int(_metrics_port) if _metrics_port else None)


@server.rtc_session(agent_name=AGENT_NAME)
async def entrypoint(ctx: JobContext) -> None:
    cfg = config.load()

    # The API put a grant for one user and one laptop in the job metadata.
    try:
        meta = json.loads(ctx.job.metadata or "{}")
        grant, device_id = str(meta["grant"]), str(meta["device_id"])
        device_name = str(meta.get("device_name") or "your laptop")[:80]
        limit = call_limit(meta)
    except (ValueError, KeyError, TypeError):
        log.error("job has no usable call metadata; leaving the room")
        ctx.shutdown(reason="bad metadata")
        return

    await ctx.connect()

    relay = RelayClient(cfg.relay_url, grant, device_id)
    relay_problem: str | None = None
    try:
        await relay.connect()
    except RelayError as exc:
        log.warning("relay connect failed: %s", exc.code)
        relay_problem = exc.message
    ctx.add_shutdown_callback(relay.close)

    tts_options: dict[str, Any] = {"target_language_code": cfg.sarvam_language}
    if cfg.sarvam_speaker:
        tts_options["speaker"] = cfg.sarvam_speaker

    session = AgentSession(
        stt=sarvam.STT(language=cfg.sarvam_language),
        llm=_build_llm(cfg.providers),
        tts=sarvam.TTS(**tts_options),
        vad=ctx.proc.userdata["vad"],
    )

    # Tell the caller when work finishes while they are on the line.
    status: dict[str, str] = {}

    def on_relay_event(typ: str, payload: dict[str, Any]) -> None:
        if typ != "session.updated":
            return
        session_id, now = str(payload.get("id", "")), str(payload.get("status", ""))
        before = status.get(session_id)
        status[session_id] = now
        if before == "running" and now in ("idle", "failed"):
            outcome = "finished" if now == "idle" else "failed"
            session.generate_reply(
                instructions=(
                    f'The work titled "{payload.get("title") or "Untitled"}" (session_id {session_id}) '
                    f"just {outcome}. Read it with read_work, then tell the caller briefly what happened."
                )
            )

    relay.on_event(on_relay_event)

    # If speech or the model fails for good, leave the room so the caller's
    # screen shows the call ended instead of leaving them in silence.
    def on_close(event: Any) -> None:
        if getattr(event, "error", None) is not None:
            log.error("call ended by an unrecoverable error")
            sentry_sdk.capture_message(
                f"voice call ended by {type(event.error).__name__}", level="error"
            )
            ctx.shutdown(reason="session error")

    session.on("close", on_close)

    await session.start(agent=LaptopAgent(relay, ctx.room, device_name), room=ctx.room)

    if relay_problem:
        opening = f"Tell the caller you could not reach their laptop: {relay_problem} Suggest they try the call again."
    elif not relay.online:
        opening = (
            f'Tell the caller that "{device_name}" is offline, so you cannot see or send anything yet, '
            "and that it needs to be on with RCAgentX running."
        )
    else:
        opening = (
            f'Greet the caller in one short sentence, say you are connected to "{device_name}", '
            "then check what is going on with list_work and give a brief summary."
        )
    session.generate_reply(instructions=opening)

    # The caller's plan sets how long a call may last. The API counts the time
    # until the room closes, so the room is closed here when the limit is up.
    if limit is not None:

        async def end_at_limit() -> None:
            await asyncio.sleep(warning_delay(limit))
            session.generate_reply(
                instructions="Tell the caller, in one short sentence, that the call time in their plan is "
                "almost used up and the call will end in a few seconds."
            )
            await asyncio.sleep(min(limit, WARNING_SECONDS))
            log.info("call reached its plan limit; closing the room")
            try:
                await ctx.delete_room()
            except Exception:  # noqa: BLE001 - leaving is the fallback whatever went wrong
                log.warning("could not close the room; leaving it instead")
                ctx.shutdown(reason="call limit")

        timer = asyncio.create_task(end_at_limit())

        async def cancel_timer() -> None:
            timer.cancel()

        ctx.add_shutdown_callback(cancel_timer)


if __name__ == "__main__":
    cli.run_app(server)
