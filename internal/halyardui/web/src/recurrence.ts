import type { InputRenderer } from "@sourcehaven/halyard/lit";
import { html, nothing, LitElement } from "lit";

const frequencies = ["DAILY", "WEEKLY", "MONTHLY", "YEARLY"];
const days = ["MO", "TU", "WE", "TH", "FR", "SA", "SU"];
type Rule = Record<string, string>;

// Only offer controls for rules we can round-trip. Keep other rules, including
// time zones, COUNT, ordinal weekdays and UNTIL, editable as their original text.
export function parseRule(raw: string): Rule | undefined {
  if (!raw) return {};
  const match = /^(?:DTSTART:(\d{8})T000000Z\r?\n)?(?:RRULE:)?([^\r\n]+)$/.exec(
    raw,
  );
  if (!match) return;
  const r: Rule = {};
  if (match[1]) {
    const d = match[1].replace(/^(....)(..)(..)$/, "$1-$2-$3");
    if (
      Number.isNaN(Date.parse(d)) ||
      new Date(d).toISOString().slice(0, 10) !== d
    )
      return;
    r.start = d;
  }
  for (const part of match[2]!.split(";")) {
    const pair = /^(FREQ|INTERVAL|BYDAY|BYMONTH|BYMONTHDAY)=([^=]+)$/.exec(
      part,
    );
    if (!pair || pair[1]! in r) return;
    r[pair[1]!] = pair[2]!;
  }
  if (!frequencies.includes(r.FREQ!)) return;
  if (r.INTERVAL && !/^[1-9]\d{0,8}$/.test(r.INTERVAL)) return;
  if (
    r.BYDAY &&
    (r.FREQ !== "WEEKLY" || !r.BYDAY.split(",").every((d) => days.includes(d)))
  )
    return;
  if (
    r.BYMONTH &&
    (r.FREQ !== "YEARLY" || !/^(?:[1-9]|1[012])$/.test(r.BYMONTH))
  )
    return;
  if (
    r.BYMONTHDAY &&
    (!["YEARLY", "MONTHLY"].includes(r.FREQ!) ||
      !/^(?:[1-9]|[12]\d|3[01])$/.test(r.BYMONTHDAY))
  )
    return;
  return r;
}

export function ruleText(r: Rule): string {
  if (!r.FREQ) return "";
  const parts = ["FREQ=" + r.FREQ];
  if (r.INTERVAL && r.INTERVAL !== "1") parts.push("INTERVAL=" + r.INTERVAL);
  if (r.FREQ === "WEEKLY" && r.BYDAY) parts.push("BYDAY=" + r.BYDAY);
  if (r.FREQ === "YEARLY" && r.BYMONTH) parts.push("BYMONTH=" + r.BYMONTH);
  if (["YEARLY", "MONTHLY"].includes(r.FREQ) && r.BYMONTHDAY)
    parts.push("BYMONTHDAY=" + r.BYMONTHDAY);
  return (
    (r.start ? "DTSTART:" + r.start.replaceAll("-", "") + "T000000Z\n" : "") +
    parts.join(";")
  );
}

export const recurrence: InputRenderer = (c) =>
  html`<sail-recurrence .control=${c}></sail-recurrence>`;

// Halyard records a draft without necessarily redrawing the page.
// Update the dependent controls immediately, keeping them in the form's DOM.
class Recurrence extends LitElement {
  static properties = { control: { attribute: false } };
  declare control: Parameters<InputRenderer>[0];
  override createRenderRoot() {
    return this;
  }
  override render() {
    const c = this.control;
    const commit = (value: string) => {
      c.set(value);
      this.control = { ...c, value };
      c.keep();
    };
    const r = parseRule(c.value);
    const lang = document.documentElement.lang || navigator.language;
    const nl = lang.startsWith("nl");
    const names = nl
      ? ["Dagelijks", "Wekelijks", "Maandelijks", "Jaarlijks"]
      : ["Daily", "Weekly", "Monthly", "Yearly"];
    const update = (key: string) => (event: Event) => {
      const field = event.target as HTMLInputElement | HTMLSelectElement;
      if (!field.validity.valid) return;
      commit(ruleText({ ...r, [key]: field.value }));
    };
    const selected = r?.BYDAY?.split(",") ?? [];
    const toggle = (day: string) => {
      const next = days.filter((d) =>
        d === day ? !selected.includes(d) : selected.includes(d),
      );
      commit(ruleText({ ...r, BYDAY: next.join(",") }));
    };
    const stop = (e: Event) => e.stopPropagation();
    const needsStart = Number(r?.INTERVAL) > 1 && !r?.start;
    const raw = html`<textarea
      id=${r ? nothing : c.id}
      aria-label=${nl ? "Herhalingsregel" : "Recurrence rule"}
      rows="2"
      .value=${c.value}
      @input=${(e: Event) => c.set((e.target as HTMLTextAreaElement).value)}
      @change=${(e: Event) => {
      this.control = { ...c, value: (e.target as HTMLTextAreaElement).value };
    }}
      @keydown=${(e: KeyboardEvent) => {
      if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        c.enter();
      }
    }}
    ></textarea>`;
    return html`<div class="sail-recurrence" @input=${stop} @change=${stop}>
      ${
      r
        ? html`<select
              id=${c.id}
              aria-labelledby=${c.labelId}
              @change=${update("FREQ")}
            >
              <option value="" .selected=${!r.FREQ}>
                ${nl ? "Geen herhaling" : "Does not repeat"}
              </option>
              ${frequencies.map((f, i) => html`<option value=${f} .selected=${r.FREQ === f}>${names[i]}</option>`)}
            </select>
            ${
      r.FREQ
        ? html`
            <label
              >Interval<input
                type="number"
                min="1"
                max="999999999"
                .value=${r.INTERVAL ?? "1"}
                @change=${update("INTERVAL")}
            /></label>
            <label
              >${nl ? "Begindatum" : "Starts"}<input
                type="date"
                .value=${r.start ?? ""}
                @change=${update("start")}
            /></label>
            ${needsStart ? html`<small role="status">${nl ? "Kies een begindatum voor een interval groter dan 1." : "Choose a start date for intervals greater than 1."}</small>` : nothing}
            ${
        r.FREQ === "WEEKLY"
          ? html`<div class="sail-days">
              ${days.map(
                (d, i) =>
                  html` <label
                    ><input
                      type="checkbox"
                      .checked=${selected.includes(d)}
                      @change=${() => toggle(d)}
                    />
                    ${new Date(2024, 0, 1 + i).toLocaleDateString(lang, { weekday: "short" })}</label
                  >`,
              )}
            </div>`
          : nothing
      }
            ${
        r.FREQ === "YEARLY"
          ? html`<label
              >${nl ? "Maand" : "Month"}<select @change=${update("BYMONTH")}>
                <option value="" .selected=${!r.BYMONTH}>—</option>
                ${Array.from({ length: 12 }, (_, i) => html`<option value=${i + 1} .selected=${r.BYMONTH === String(i + 1)}>${new Date(2024, i, 1).toLocaleDateString(lang, { month: "long" })}</option>`)}
              </select></label
            >`
          : nothing
      }
            ${["YEARLY", "MONTHLY"].includes(r.FREQ) ? html`<label>${nl ? "Dag" : "Day"}<input type="number" min="1" max="31" .value=${r.BYMONTHDAY ?? ""} @change=${update("BYMONTHDAY")} /></label>` : nothing}
          `
        : nothing
    }`
        : nothing
    }
      <details ?open=${!r}>
        <summary>${nl ? "Herhalingsregel" : "Recurrence rule"}</summary>
        ${raw}
      </details>
    </div>`;
  }
}
customElements.define("sail-recurrence", Recurrence);
