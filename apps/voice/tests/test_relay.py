"""Relay client tests against a small fake relay. Run: python -m unittest discover tests"""

from __future__ import annotations

import asyncio
import json
import sys
import unittest
from pathlib import Path

import websockets

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from rcagentx_voice import relay as relay_mod  # noqa: E402
from rcagentx_voice.relay import RelayClient, RelayError  # noqa: E402

DEVICE = "11111111-1111-1111-1111-111111111111"


class FakeRelay:
    """Accepts one grant and answers a few request types the way the real relay does."""

    def __init__(self, online: bool = True) -> None:
        self.online = online
        self.received: list[dict] = []
        self.clients: list = []

    async def handler(self, ws) -> None:
        auth = json.loads(await ws.recv())
        if auth.get("payload", {}).get("token") != "rcv_good":
            await ws.close(4001, "unauthorized")
            return
        await ws.send(json.dumps({"v": 1, "type": "auth.ok", "payload": {"online": [DEVICE] if self.online else []}}))
        self.clients.append(ws)
        async for raw in ws:
            env = json.loads(raw)
            self.received.append(env)
            reply = {"v": 1, "id": env["id"], "device_id": env["device_id"]}
            if env["type"] == "sessions.list":
                reply |= {"type": "sessions.list.result", "payload": {"sessions": [{"id": "s1", "status": "idle"}]}}
            elif env["type"] == "session.stop":
                reply |= {"type": "error", "payload": {"code": "not_found", "message": "No such session."}}
            elif env["type"] == "session.history":
                continue  # never answers: exercises the timeout
            await ws.send(json.dumps(reply))


class RelayClientTest(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self) -> None:
        self.fake = FakeRelay()
        self.server = await websockets.serve(self.fake.handler, "127.0.0.1", 0)
        port = self.server.sockets[0].getsockname()[1]
        self.url = f"ws://127.0.0.1:{port}"

    async def asyncTearDown(self) -> None:
        self.server.close()
        await self.server.wait_closed()

    async def test_request_reply_and_scoping(self) -> None:
        client = RelayClient(self.url, "rcv_good", DEVICE)
        await client.connect()
        self.assertTrue(client.online)
        result = await client.request("sessions.list")
        self.assertEqual(result["sessions"][0]["id"], "s1")
        # Every request is addressed to the one laptop this call is for.
        self.assertEqual(self.fake.received[0]["device_id"], DEVICE)
        await client.close()

    async def test_error_reply_becomes_relay_error(self) -> None:
        client = RelayClient(self.url, "rcv_good", DEVICE)
        await client.connect()
        with self.assertRaises(RelayError) as caught:
            await client.request("session.stop", {"session_id": "nope"})
        self.assertEqual(caught.exception.code, "not_found")
        await client.close()

    async def test_bad_grant_is_refused(self) -> None:
        client = RelayClient(self.url, "rcv_bad", DEVICE)
        with self.assertRaises(RelayError) as caught:
            await client.connect()
        self.assertEqual(caught.exception.code, "unauthorized")

    async def test_offline_laptop_fails_fast(self) -> None:
        self.fake.online = False
        client = RelayClient(self.url, "rcv_good", DEVICE)
        await client.connect()
        with self.assertRaises(RelayError) as caught:
            await client.request("sessions.list")
        self.assertEqual(caught.exception.code, "offline")
        self.assertEqual(self.fake.received, [])
        await client.close()

    async def test_timeout(self) -> None:
        relay_mod.REQUEST_TIMEOUT = 0.2
        client = RelayClient(self.url, "rcv_good", DEVICE)
        await client.connect()
        with self.assertRaises(RelayError) as caught:
            await client.request("session.history", {"session_id": "s1"})
        self.assertEqual(caught.exception.code, "timeout")
        await client.close()

    async def test_events_reach_listener_and_other_laptops_are_ignored(self) -> None:
        client = RelayClient(self.url, "rcv_good", DEVICE)
        seen: list[tuple[str, dict]] = []
        client.on_event(lambda typ, payload: seen.append((typ, payload)))
        await client.connect()
        await client.request("sessions.list")
        ws = self.fake.clients[0]
        await ws.send(json.dumps({"v": 1, "type": "session.updated", "device_id": "other", "payload": {"id": "x"}}))
        await ws.send(json.dumps({"v": 1, "type": "session.updated", "device_id": DEVICE, "payload": {"id": "s1", "status": "idle"}}))
        await ws.send(json.dumps({"v": 1, "type": "presence", "device_id": DEVICE, "payload": {"online": False}}))
        await asyncio.sleep(0.2)
        self.assertEqual([p["id"] for t, p in seen if t == "session.updated"], ["s1"])
        self.assertFalse(client.online)
        await client.close()

    async def test_unreachable(self) -> None:
        client = RelayClient("ws://127.0.0.1:1", "rcv_good", DEVICE)
        with self.assertRaises(RelayError) as caught:
            await client.connect()
        self.assertEqual(caught.exception.code, "unreachable")


if __name__ == "__main__":
    unittest.main()
