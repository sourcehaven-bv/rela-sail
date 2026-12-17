import { RE2JS } from "re2js";

interface Expr { op: string; text?: string; args?: Expr[] }
interface Rule { name: string; visible?: Expr; required?: Expr; always?: boolean; confirm?: string }
interface Config { kinds: Record<string, string>; rules: Rule[] }
type Value = string | number | boolean | null;

function numeric(text: string): number | undefined {
  if (!/^[+-]?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?$/.test(text)) return;
  const n = Number(text);
  return Number.isFinite(n) ? n : undefined;
}

function read(kind: string, value: unknown): Value {
  if (value == null) return null;
  const text = Array.isArray(value) ? value.join(", ") : String(value);
  if (kind === "integer" || kind === "decimal") {
    if (!text) return null;
    const n = numeric(text);
    if (n === undefined) throw Error("Incomplete number");
    return n;
  }
  if (kind === "boolean") {
    if (!text) return null;
    if (text !== "true" && text !== "false") throw Error("Incomplete boolean");
    return text === "true";
  }
  return text;
}

// Mirrors uiconf.FormCondition. Only the server can decide what to store.
function compare(op: string, a: Value, b: Value): boolean {
  const x = String(a), y = String(b);
  const m = numeric(x), n = numeric(y);
  if (["==", "!=", "~="].includes(op)) {
    let equal = a === b;
    if (a !== null && b !== null) {
      if (typeof a === "boolean" || typeof b === "boolean") equal = x.toLowerCase() === y.toLowerCase();
      else if (typeof a === "number" || typeof b === "number") equal = m !== undefined && m === n;
    }
    return op === "==" ? equal : !equal;
  }
  if (a === null || b === null) return false;
  if (op === "=~") return new TextEncoder().encode(x).length <= 10000 && RE2JS.compile(y).matcher(x).find();
  const c = m !== undefined && n !== undefined ? m - n : x === y ? 0 : x < y ? -1 : 1;
  switch (op) {
    case "<": return c < 0;
    case ">": return c > 0;
    case "<=": return c <= 0;
    case ">=": return c >= 0;
    default: throw Error("Unknown comparison");
  }
}

export function formPresentation(config: unknown, values: ReadonlyMap<string, unknown>) {
  const { kinds, rules } = config as Config;
  const result = new Map<string, "hidden" | "required">();
  function evaluate({ op, text = "", args = [] }: Expr): Value {
    switch (op) {
      case "field": return read(kinds[text]!, values.get("p:" + text));
      case "nil": return null;
      case "string": return text;
      case "number": return Number(text);
      case "true": case "false": return op === "true";
      case "not": return !evaluate(args[0]!);
      case "and": return evaluate(args[0]!) && evaluate(args[1]!);
      case "or": return evaluate(args[0]!) || evaluate(args[1]!);
      default: return compare(op, evaluate(args[0]!), evaluate(args[1]!));
    }
  }
  for (const rule of rules) {
    try {
      if (rule.visible && !evaluate(rule.visible)) {
        result.set(rule.name, "hidden");
        if (rule.confirm) result.set(rule.confirm, "required");
      } else {
        if (rule.confirm) result.set(rule.confirm, "hidden");
        if (rule.always || (rule.required && evaluate(rule.required))) result.set(rule.name, "required");
      }
    } catch {
      // Keep the input accessible while a draft operand is incomplete.
    }
  }
  return result;
}
