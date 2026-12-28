import { expect, test } from "@playwright/test";
import { parseMoneyToCents, pricedItems } from "../lib/money";

test("reads amounts the way people type them", () => {
  const accepted: Array<[string, number]> = [["", 0], ["0", 0], ["1200", 120000], ["1,200", 120000], ["$1,200.50", 120050], [" 19.9 ", 1990], [".5", 50], ["5.", 500], ["1,234,567.89", 123456789], ["1.15", 115]];
  for (const [typed, cents] of accepted) expect(parseMoneyToCents(typed), typed).toBe(cents);
  for (const typed of ["1,20", "1.200,50", "12,00.00", "1.234", "-5", "1e3", "abc", "$", ".", ",", "1 200", "9999999999"]) {
    expect(parseMoneyToCents(typed), typed).toBeNaN();
  }
});

test("never drops a typed amount silently", () => {
  expect(pricedItems([{ label: "Labor", amount: "100" }, { label: "Materials", amount: "1,20" }]).error).toContain("1,20");
  expect(pricedItems([{ label: "Labor", amount: "100" }, { label: "", amount: "50" }]).error).toBeTruthy();
  expect(pricedItems([{ label: "Labor", amount: "" }]).error).toBeTruthy();
  expect(pricedItems([{ label: "Labor", amount: "1,200" }])).toEqual({ items: [{ label: "Labor", amount_cents: 120000 }], error: null });
});
