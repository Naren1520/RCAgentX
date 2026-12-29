"""Client for the RCAgentX relay, speaking the same envelope protocol as the website.

The voice agent signs in with a voice grant, which the relay limits to one
user and one laptop. See packages/common/protocol/protocol.go for the protocol.
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import uuid
from collections.abc import Callable
from typing import Any

import websockets
from websockets.exceptions import ConnectionClosed

log = logging.getLogger("rcagentx.voice.relay")

PROTOCOL_VERSION = 1
MAX_MESSAGE_BYTES = 256 * 1024
CONNECT_TIMEOUT = 10.0
REQUEST_TIMEOUT = 15.0


class RelayError(Exception):
    """A failure the agent can explain to the caller in plain words."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code
        self.message = message


Listener = Callable[[str, dict[str, Any]], None]


class RelayClient:
    """One authenticated connection to the relay, scoped to a single laptop."""

    def __init__(self, url: str, grant: str, device_id: str) -> None:
        self._url = url.rstrip("/") + "/ws/browser"
        self._grant = grant
        self._device_id = device_id
        self._ws: Any = None
        self._reader: asyncio.Task[None] | None = None
        self._pending: dict[str, asyncio.Future[tuple[str, dict[str, Any]]]] = {}
        self._listeners: list[Listener] = []
        self._lock = asyncio.Lock()
        self._closed = False
        self.online = False

    def on_event(self, listener: Listener) -> None:
        """Register a callback for messages the laptop sends on its own."""
        self._listeners.append(listener)

    async def connect(self) -> None:
        try:
            ws = await asyncio.wait_for(
                websockets.connect(self._url, max_size=MAX_MESSAGE_BYTES), CONNECT_TIMEOUT
            )
        except (OSError, asyncio.TimeoutError, websockets.WebSocketException) as exc:
            raise RelayError("unreachable", "I could not reach the RCAgentX service.") from exc

        try:
            await ws.send(json.dumps({"v": PROTOCOL_VERSION, "type": "auth", "payload": {"token": self._grant}}))
            first = json.loads(await asyncio.wait_for(ws.recv(), CONNECT_TIMEOUT))
        except (ConnectionClosed, asyncio.TimeoutError, ValueError) as exc:
            with contextlib.suppress(Exception):
                await ws.close()
            raise RelayError("unauthorized", "This call is no longer allowed to reach the laptop.") from exc

        if first.get("type") != "auth.ok":
            await ws.close()
            raise RelayError("unauthorized", "This call is no longer allowed to reach the laptop.")

        self.online = self._device_id in (first.get("payload") or {}).get("online", [])
        self._ws = ws
        self._reader = asyncio.create_task(self._read(ws))

    async def _read(self, ws: Any) -> None:
        try:
            async for raw in ws:
                try:
                    env = json.loads(raw)
                except ValueError:
                    continue
                if not isinstance(env, dict):
                    continue
                self._dispatch(env)
        except ConnectionClosed:
            pass
        finally:
            self._fail_pending(RelayError("disconnected", "I lost the connection to the RCAgentX service."))

    def _dispatch(self, env: dict[str, Any]) -> None:
        # Messages about any other laptop are not ours to act on.
        if env.get("device_id") not in (None, "", self._device_id):
            return
        typ = str(env.get("type", ""))
        payload = env.get("payload") if isinstance(env.get("payload"), dict) else {}

        if typ == "presence":
            self.online = bool(payload.get("online"))

        future = self._pending.pop(str(env.get("id") or ""), None)
        if future is not None and not future.done():
            if typ == "error":
                future.set_exception(
                    RelayError(str(payload.get("code", "error")), str(payload.get("message", "The laptop refused that.")))
                )
            else:
                future.set_result((typ, payload))
            return

        for listener in self._listeners:
            try:
                listener(typ, payload)
            except Exception:  # a listener must never break the read loop
                log.exception("relay listener failed")

    def _fail_pending(self, error: RelayError) -> None:
        pending, self._pending = self._pending, {}
        for future in pending.values():
            if not future.done():
                future.set_exception(error)

    async def _ensure_connected(self) -> None:
        async with self._lock:
            if self._closed:
                raise RelayError("closed", "The call has ended.")
            if self._ws is None or self._reader is None or self._reader.done():
                await self.connect()

    async def request(self, typ: str, payload: dict[str, Any] | None = None) -> dict[str, Any]:
        """Send one request to the laptop and wait for its reply."""
        await self._ensure_connected()
        if not self.online:
            raise RelayError("offline", "The laptop is offline right now.")

        request_id = uuid.uuid4().hex
        future: asyncio.Future[tuple[str, dict[str, Any]]] = asyncio.get_running_loop().create_future()
        self._pending[request_id] = future
        env = {"v": PROTOCOL_VERSION, "type": typ, "id": request_id, "device_id": self._device_id}
        if payload is not None:
            env["payload"] = payload
        try:
            await self._ws.send(json.dumps(env))
            _, result = await asyncio.wait_for(future, REQUEST_TIMEOUT)
            return result
        except ConnectionClosed as exc:
            raise RelayError("disconnected", "I lost the connection to the RCAgentX service.") from exc
        except asyncio.TimeoutError as exc:
            raise RelayError("timeout", "The laptop did not answer in time.") from exc
        finally:
            self._pending.pop(request_id, None)

    async def close(self) -> None:
        self._closed = True
        if self._ws is not None:
            with contextlib.suppress(Exception):
                await self._ws.close()
        if self._reader is not None:
            self._reader.cancel()
            with contextlib.suppress(asyncio.CancelledError, Exception):
                await self._reader
