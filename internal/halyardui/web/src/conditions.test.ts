import { expect, test } from "vitest";
import { formPresentation } from "./conditions";

test("draft values control visibility, clearing and requirements independently", () => {
  const config = {
    kinds: { amount: "decimal", name: "string" },
    rules: [{
      name: "p:note", confirm: "clear:note",
      visible: { op: ">", args: [{ op: "field", text: "amount" }, { op: "number", text: "2" }] },
      required: { op: "=~", args: [{ op: "field", text: "name" }, { op: "string", text: "(?i)^hi" }] },
    }],
  };
  const draft = new Map([["p:amount", "10"], ["p:name", "Hi there"]]);
  const result = () => Object.fromEntries(formPresentation(config, draft));
  expect(result()).toEqual({"p:note": "required", "clear:note": "hidden"});
  draft.set("p:amount", "0");
  expect(result()).toEqual({"p:note": "hidden", "clear:note": "required"});
  draft.set("p:amount", "-");
  expect(result()).toEqual({});
});
