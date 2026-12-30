/**
 * The facts the legal pages are built from. Change them here, then update
 * `updated` so readers can see the documents changed.
 */
export const legal = {
  product: "RCAgentX",
  /** The owners, as one phrase for sentences. Keep it in step with `operators`. */
  operator: "Naren S J and Pranava Pai N",
  operators: [
    { name: "Naren S J", social: "https://github.com/Naren1520" },
    { name: "Pranava Pai N", social: "https://github.com/Pranava-Pai-N" },
  ],
  contactEmail: "narensonu1520@gmail.com",
  governingLaw: "India",
  /** Shown as "Last updated". Use a plain date. */
  updated: "30 December 2026",
  /** How long we take to act on a deletion or access request. */
  requestDays: 30,
} as const;
