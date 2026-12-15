/** Who made the change. Email when the audit row has one, otherwise the actor id. */
export function auditWho(entry: {
  actorEmail?: string;
  actorId?: string;
}): string {
  const email = entry.actorEmail?.trim() ?? "";
  if (email !== "") {
    return email;
  }
  const id = entry.actorId?.trim() ?? "";
  return id !== "" ? id : "Unknown";
}

/** A short line: Created, Updated: name, reason, or Deleted. */
export function auditWhat(entry: {
  action: string;
  changed?: string[] | null;
}): string {
  const action =
    entry.action === "create"
      ? "Created"
      : entry.action === "delete"
        ? "Deleted"
        : "Updated";
  const fields = (entry.changed ?? [])
    .map((field) => field.trim())
    .filter((field) => field !== "");
  if (
    fields.length === 0 ||
    entry.action === "create" ||
    entry.action === "delete"
  ) {
    return action;
  }
  return `${action}: ${fields.join(", ")}`;
}
