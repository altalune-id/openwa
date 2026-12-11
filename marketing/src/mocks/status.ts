export type Status = "queued" | "sent" | "delivered" | "read";

export type StatusLabels = Record<Status, string>;
