// Mirror of packages/common/protocol/protocol.go. Change both together.

export const PROTOCOL_VERSION = 1;

export type Envelope<P = unknown> = {
  v: number;
  type: string;
  id?: string;
  device_id?: string;
  payload?: P;
};

export type ErrorPayload = { code: string; message: string };

export type Agent = {
  name: string;
  label: string;
  version?: string;
  available: boolean;
  note?: string;
};

export type AgentsListResult = { agents: Agent[]; work_dir: string; permission_mode: "read-only" | "accept-edits" };

export type SessionStatus = "idle" | "running" | "failed";

export type Session = { id: string; agent: string; title: string; status: SessionStatus; updated_at: string };

export type EventKind = "user" | "assistant" | "tool" | "result" | "error";

export type SessionEvent = { seq: number; time: string; kind: EventKind; text?: string; tool?: string };

export type SessionHistoryResult = { session: Session; events: SessionEvent[] };
