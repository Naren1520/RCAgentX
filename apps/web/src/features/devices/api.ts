import { api } from "@/shared/api";

export type Device = {
  id: string;
  name: string;
  platform: "windows" | "darwin" | "linux";
  created_at: string;
  last_seen_at: string | null;
};

export const platformName: Record<Device["platform"], string> = { windows: "Windows", darwin: "macOS", linux: "Linux" };

export async function listDevices(): Promise<Device[]> {
  const { devices } = await api<{ devices: Device[] }>("/v1/devices");
  return devices;
}

export function removeDevice(id: string): Promise<void> {
  return api<void>(`/v1/devices/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export function claimPairingCode(code: string): Promise<{ device_name: string; platform: Device["platform"] }> {
  return api("/v1/pairing/claim", { method: "POST", body: { code } });
}
