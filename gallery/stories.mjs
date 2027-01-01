import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { parse, stringify } from "yaml";

const templates = "cmd/sail-apple/templates";
const read = (app, name) => parse(readFileSync(join(templates, app, name + ".yaml"), "utf8"));
const row = (type, id, title, props = {}, body = "") => ({ type, id, properties: { title, ...props }, body });
const number = i => String(i + 1).padStart(4, "0");
const titles = [
  "Check the tide window before leaving the marina and agree on a sheltered alternative if the wind turns",
  "Charge the handheld radio", "Print the harbour chart", "Book the return ferry", "Pick up spare keys",
  "Confirm the crew list", "Check navigation lights", "Mark shallow water", "Refill the water tank",
  "Dry the sails", "Inspect the anchor line", "Clean the cabin", "Pack a first aid kit", "Collect life jackets",
  "Share the route", "Find a visitor berth", "Plan a lunch stop", "Check the forecast", "Label dry bags",
  "Buy breakfast supplies", "Secure the dinghy", "Return the equipment", "Reconcile expenses", "Upload photos",
];
const journal = [
  "We left the harbour just after sunrise. The water was still and the wind picked up as we cleared the breakwater.",
  "## First stop\n\nWe tied up near the old lighthouse. The small bakery behind the square opens early, but the grocery shop closes for lunch.",
  "## Before the next crossing\n\n- [x] Copy the new chart\n- [ ] Call the lock keeper\n- [ ] Pick up water and fresh bread",
  "> Take the eastern channel on the way home. The western approach dries out near low water.",
  "## Evening\n\nA row of cormorants followed us into the inlet. We waited for the ferry to pass and took the last berth beside the fishing boats.",
  "## Costs to share\n\n1. Two nights in the marina\n2. Groceries and drinking water\n3. Fuel for the return journey",
  "## The return trip\n\nThe wind turned overnight. We took the longer route through the canal and reached the station in time for the afternoon train.",
].join("\n\n");

// A fixture is one app installation. Stories can share it without copying data.
export function catalog() {
  const fixtures = new Map(), stories = [];
  function install(app, density, rows, configure) {
    const fixture = app + "-" + density;
    fixtures.set(fixture, { app, rows, configure });
    const config = read(app, "app");
    configure?.(config, read(app, "schema"));
    const split = Object.keys(config.lists ?? {}).filter(id => config.ui?.sail?.lists?.[id]?.layout === "split");
    return (key, name, path, expect) => stories.push({
      reader: path.startsWith("entity/") ? split.find(id => config.lists[id].entity_type === path.split("/")[1]) : undefined,
      id: app + "-" + key, app, fixture, density, name, route: "/s/main/" + path, expect,
      count: rows.filter(r => !r.to).length,
    });
  }
  for (const app of ["tasks", "notes", "inventory", "contacts", "recipes"]) {
    const empty = install(app, "empty", []);
    empty("empty", "First launch", "list/" + app);
    empty("new", "New record", "form/entry");
  }

  const sample = read("tasks", "starter").example.rows;
  const route = sample.find(r => r.id === "TAS-PLAN" && !r.to);
  const sparse = install("tasks", "sparse", [row("task", "TAS-MINI", "Buy tea", { status: "todo" }), route]);
  sparse("minimal", "Title and status only", "entity/task/TAS-MINI", "Buy tea");
  sparse("summary", "Dates above the note", "entity/task/TAS-PLAN", route.properties.title);
  const grouped = install("tasks", "grouped", [route], app => {
    for (const f of app.ui.sail.types.task.detail) {
      if (["start", "deadline"].includes(f.property)) Object.assign(f, { place: "section", section: "Schedule", edit: f.property === "deadline" });
    }
  });
  grouped("schedule", "Dates below the note", "entity/task/TAS-PLAN", route.properties.title);
  const starter = install("tasks", "sample", sample);
  starter("project", "Starter project", "entity/project/PRJ-WKND");
  starter("linked", "Assigned project", "entity/task/TAS-PLAN", route.properties.title);
  const tasks = titles.map((title, i) => ({
    ...row("task", "TAS-" + number(i), title, { status: ["in_progress", "done", "todo"][i % 3] }, i === 0 ? journal : ""),
    dates: { start: i - 10, deadline: i - 7 },
  }));
  const full = install("tasks", "busy", [...sample, ...tasks,
    ...tasks.map((r, i) => ({ id: "PRJ-WKND", type: "contains", to: r.id, properties: { _order_out: i + 4 } }))]);
  full("list", "Tasks by due date", "list/tasks");
  const rows = fixtures.get("tasks-busy").rows;
  install("tasks", "status", rows, app => {
    app.lists.tasks.group_by = { property: "status" };
    app.ui.sail.lists.tasks.density = "comfortable";
  })("status", "Tasks by status", "list/tasks");
  install("tasks", "quiet", rows, app => {
    delete app.lists.tasks.group_by;
    delete app.ui.sail.lists.tasks.badges;
    app.ui.sail.lists.tasks.density = "compact";
  })("quiet", "Compact checklist", "list/tasks");
  full("long", "Long title and checklist", "entity/task/TAS-0001", titles[0]);
  full("relations", "Project with 27 tasks", "entity/project/PRJ-WKND");
  full("board", "Board with uneven card heights", "kanban/board");
  full("calendar", "Due dates", "calendar/deadlines");
  full("timeline", "Project timeline", "gantt/plan");

  const notes = titles.map((title, i) => row("note", "NOT-" + number(i), title,
    { topic: ["Planning", "Crew", "Logbook"][i % 3], pinned: i < 4, archived: i >= 21 }, i % 4 ? journal.split("\n\n")[0] : journal));
  const book = install("notes", "busy", notes);
  book("list", "Mixed note previews", "list/notes");
  book("pinned", "Four pinned notes", "list/pinned");
  book("archive", "Archived notes", "list/archive");
  book("journal", "Headings, quotes and lists", "entity/note/NOT-0001", titles[0]);
  install("notes", "sparse", [row("note", "NOT-IDEA", "A quiet place to read")])("idea", "Empty body", "entity/note/NOT-IDEA");

  const goods = ["Handheld radio", "Rechargeable headlamp", "Waterproof chart case", "First aid kit", "Folding bicycle", "Battery pack"];
  const items = Array.from({ length: 30 }, (_, i) => row("item", "ITE-" + number(i), goods[i % 6], {
    quantity: i % 8, serial: "NW-2026-8847-" + number(i), location: ["Cabin", "Locker", "Workshop", "Stores", "Office"][Math.floor(i / 6)],
    purchased: "2025-03-19", warranty: "2028-03-19",
  }, i ? "" : "Keep the receipt and spare cable together."));
  const stock = install("inventory", "busy", items);
  stock("stock", "30 items across five locations", "list/inventory");
  stock("zero", "Zero stock and serial number", "entity/item/ITE-0001", goods[0]);

  const people = ["Renée van der Meer", "Alex Park", "João Silva", "Mei Chen", "Samir Ali", "Norah O’Neill", "Sofia Costa", "Jules Brown"];
  const contacts = install("contacts", "sample", people.map((name, i) => row("contact", "CON-" + number(i), name, i ? {} : {
    email: "renee.vandermeer@example.com", organization: "North Sea Maritime Education and Research Cooperative",
    phone: "+1 202 555 0146", birthday: "1986-03-27", followup: "2027-01-21",
  })).map((person, i) => {
    const portrait = [2, 3, 5].indexOf(i);
    if (portrait >= 0) person.portrait = portrait + 1;
    return person;
  }));
  contacts("people", "Profile pictures, initials and missing details", "list/contacts");
  contacts("full", "Long organization and contact links", "entity/contact/CON-0001", people[0]);
  contacts("name", "Name only", "entity/contact/CON-0002", people[1]);

  const dishes = ["Roasted tomato soup with white beans and fresh basil", "Rye bread", "Lemon tart", "Pumpkin risotto",
    "Spiced lentils", "Pear crumble", "Chickpea salad", "Pesto", "Apple pancakes", "Vegetable curry", "Mushroom pie", "Herb omelette"];
  const cookbook = install("recipes", "sample", dishes.map((name, i) => row("recipe", "REC-" + number(i), name,
    { servings: i % 4 + 2, minutes: 25 + i * 5, stage: ["favorite", "try", "cooked"][i % 3],
      ...(i ? {} : { ingredients: "Tomatoes, cannellini beans, vegetable stock, basil, garlic, olive oil and black pepper" }) },
    i ? "" : "## Method\n\n1. Roast the tomatoes and garlic.\n2. Simmer with beans and stock.\n3. Blend until smooth and finish with basil.")));
  cookbook("cookbook", "Three collections", "kanban/cookbook");
  cookbook("method", "Ingredients and numbered steps", "entity/recipe/REC-0001", dishes[0]);
  // The added columns belong to these examples only. Leave installed
  // templates and the existing photo, board and stock stories unchanged.
  function binary(app, source, kind, key, label) {
    const data = fixtures.get(app + "-" + source).rows.map((r, i) => ({
      ...r, properties: { ...r.properties, [key]: i % 3 === 0 },
    }));
    install(app, kind, data, (config, schema) => {
      const list = config.lists[app];
      const props = schema.entities[list.entity_type].properties;
      props[key] = { type: "boolean", label };
      list.columns.push({ property: key });
      config.ui ??= {};
      config.ui.sail ??= { version: 1 };
      config.ui.sail.lists ??= {};
      config.ui.sail.lists[app] = { ...config.ui.sail.lists[app], layout: "split", leading: kind, control: key };
    })(kind, label, "list/" + app);
  }
  binary("inventory", "busy", "checkbox", "verified", "Stock verified");
  binary("inventory", "busy", "switch", "available", "Available to borrow");
  binary("contacts", "sample", "flag", "important", "Important contacts");
  binary("recipes", "sample", "favourite", "starred", "Favourite recipes");
  install("notes", "pin", notes, config => {
    Object.assign(config.ui.sail.lists.notes, { leading: "pin", control: "pinned" });
  })("pin", "Pin a note", "list/notes");
  const phases = ["mistral", "sirocco", "bora"];
  const checklist = items.slice(0, 9).map((r, i) => ({
    ...r, properties: { ...r.properties, inspection: phases[i % phases.length] },
  }));
  install("inventory", "pill", checklist, (config, schema) => {
    schema.entities.item.properties.inspection = { type: "enum", values: phases, label: "Inspection",
      labels: { mistral: "Ready", sirocco: "In review", bora: "Repair" } };
    config.lists.inventory.columns.push({ property: "inspection" });
    Object.assign(config.ui.sail.lists.inventory, { layout: "split", leading: "pill", control: "inspection" });
    config.ui.sail.types ??= {};
    config.ui.sail.types.item ??= {};
    config.ui.sail.types.item.tones = { inspection: { mistral: "success", sirocco: "active", bora: "danger" } };
  })("pill", "Pick an inspection result", "list/inventory");
  install("inventory", "indicator", checklist, (config, schema) => {
    fixtures.get("inventory-pill").configure(config, schema);
    config.ui.sail.lists.inventory.leading = "status";
    config.ui.sail.lists.inventory.badges = ["inspection"];
    Object.assign(config.ui.sail.types.item, {
      symbols: { inspection: { mistral: "checklist", sirocco: "clock", bora: "wrench" } },
      colors: { inspection: { mistral: 3, sirocco: 2, bora: 5 } },
    });
  })("indicator", "Read-only inspection indicators", "list/inventory");
  return { fixtures, stories };
}

export function materialize(root, key, { app, rows, configure }, day) {
  const dir = join(root, key);
  const config = read(app, "app");
  const schema = read(app, "schema");
  configure?.(config, schema);
  for (const folder of ["entities", "relations"]) mkdirSync(join(dir, folder), { recursive: true });
  const save = (path, text) => writeFileSync(join(dir, path), text);
  save("schema.yaml", stringify(schema));
  save("app.yaml", stringify(config));
  for (const { id, type, to, properties, dates, portrait, body = "" } of rows) {
    const fields = to ? { from: id, relation: type, to, ...properties } : { id, type, ...properties };
    for (const [k, offset] of Object.entries(dates ?? {})) {
      fields[k] = new Date(Date.parse(day) + offset * 86400000).toISOString().slice(0, 10);
    }
    if (portrait) {
      const folder = "attachments/" + id + "/photo";
      mkdirSync(join(dir, folder), { recursive: true });
      fields.photo = folder + "/portrait.png";
      save(fields.photo, readFileSync(new URL("./portraits/" + portrait + ".png", import.meta.url)));
    }
    const folder = to ? "relations" : "entities/" + type + "s";
    mkdirSync(join(dir, folder), { recursive: true });
    const file = to ? [id, type, to].join("--") : id;
    save(folder + "/" + file + ".md", "---\n" + stringify(fields) + "---\n\n" + body + "\n");
  }
}
