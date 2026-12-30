import { api } from "@/shared/api";
import { collectPages, cursorOf, pageQuery, type Page } from "@/shared/pagination";

export type Device = {
  id: string;
  name: string;
  platform: "windows" | "darwin" | "linux";
  created_at: string;
  last_seen_at: string | null;
};

export const platformName: Record<Device["platform"], string> = { windows: "Windows", darwin: "macOS", linux: "Linux" };

const PAGE_SIZE = 50;

/** One page of the account's laptops. Leave `cursor` out for the first page. */
export async function listDevicesPage(cursor?: string): Promise<Page<Device>> {
  const reply = await api<{ devices?: Device[]; next_cursor?: string | null }>(`/v1/devices${pageQuery(PAGE_SIZE, cursor)}`);
  return { items: reply.devices ?? [], nextCursor: cursorOf(reply.next_cursor) };
}

/** Every laptop on the account. An account has few, so the pages are simply read to the end. */
export function listDevices(): Promise<Device[]> {
  return collectPages(listDevicesPage, (device) => device.id);
}

/** Removes a laptop. `idempotencyKey` makes a repeat of the same request harmless. */
export function removeDevice(id: string, idempotencyKey?: string): Promise<void> {
  return api<void>(`/v1/devices/${encodeURIComponent(id)}`, { method: "DELETE", idempotencyKey });
}

/** Which laptop a code belongs to, without approving it. */
export function lookupPairingCode(code: string): Promise<{ device_name: string; platform: Device["platform"] }> {
  return api("/v1/pairing/lookup", { method: "POST", body: { code } });
}

/** Connects the laptop showing this code to the account. `idempotencyKey` makes a repeat of the same request harmless. */
export function claimPairingCode(
  code: string,
  idempotencyKey?: string,
): Promise<{ device_name: string; platform: Device["platform"] }> {
  return api("/v1/pairing/claim", { method: "POST", body: { code }, idempotencyKey });
}
