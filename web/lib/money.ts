export type PricedItem = { label: string; amount_cents: number };

const dollars = /^\$?\s*(\d{1,3}(?:,\d{3})+|\d*)(?:\.(\d{0,2}))?$/;

// Reads "1200", "1,200.50", or "$1,200". Blank is 0. Anything unclear is NaN, so callers can stop and ask.
export function parseMoneyToCents(value: FormDataEntryValue | null | undefined): number {
  const raw = typeof value === "string" ? value.trim() : "";
  if (raw === "") return 0;
  const match = dollars.exec(raw);
  if (!match || !/\d/.test(raw)) return Number.NaN;
  const whole = (match[1] || "0").replaceAll(",", "");
  if (whole.length > 9) return Number.NaN;
  return Number(whole) * 100 + Number((match[2] || "").padEnd(2, "0"));
}

// Builds estimate or change-order lines. Nothing typed is ever dropped without an error.
export function pricedItems(rows: Array<{ label: string; amount: FormDataEntryValue | null }>): { items: PricedItem[]; error: string | null } {
  const items: PricedItem[] = [];
  for (const row of rows) {
    const label = row.label.trim();
    const cents = parseMoneyToCents(row.amount);
    if (Number.isNaN(cents)) {
      return { items: [], error: `“${String(row.amount).trim()}” is not a clear amount. Use a format like 1,200 or 1200.50.` };
    }
    if (cents > 0 && !label) return { items: [], error: "Name the extra item you priced." };
    if (cents > 0) items.push({ label, amount_cents: cents });
  }
  return items.length ? { items, error: null } : { items, error: "Add at least one priced item before sending." };
}
