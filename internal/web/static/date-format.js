export function relativePublishedDate(value, now = Date.now()) {
  if (!value) return "";
  const date = new Date(value);
  const timestamp = date.getTime();
  if (
    Number.isNaN(timestamp) ||
    date.getUTCFullYear() < 1900 ||
    timestamp > now + 366 * 86400000
  )
    return "";
  const days = Math.round((timestamp - now) / 86400000);
  if (Math.abs(days) < 1) return "today";
  const relative = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });
  if (Math.abs(days) < 30) return relative.format(days, "day");
  const months = Math.round(days / 30.4375);
  if (Math.abs(months) < 12) return relative.format(months, "month");
  return relative.format(Math.round(days / 365.25), "year");
}
