// Resolve a wall-clock datetime in the organization's IANA time zone.
export function organizationTimestamp(value: string, timeZone: string): string {
  const assumed = Date.parse(`${value}:00Z`);
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value) || !Number.isFinite(assumed))
    throw new Error("Укажите дату и время завершения.");

  const formatter = new Intl.DateTimeFormat("sv-SE", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  });
  const wallTime = (instant: number) => formatter.format(instant).replace(" ", "T");
  const day = 24 * 60 * 60 * 1000;
  const candidates = new Set<number>();
  for (const sample of [assumed - day, assumed, assumed + day]) {
    const offset = Date.parse(`${wallTime(sample)}:00Z`) - sample;
    const candidate = assumed - offset;
    if (wallTime(candidate) === value) candidates.add(candidate);
  }
  if (candidates.size !== 1)
    throw new Error("Это время неоднозначно или отсутствует в часовом поясе организации. Выберите другое время.");
  return new Date(candidates.values().next().value!).toISOString();
}
