// Run beside puppeteer-core with two disposable copies of the tickets project.
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";
import { mkdir } from "node:fs/promises";

const out = process.env.SHOTS || "screenshots";
await mkdir(out, { recursive: true });
const browser = await puppeteer.launch({
  executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  headless: true,
});
const journeys = [
  ["list/all_tickets", "Update Go to 1.26.12"],
  ["kanban/ticket_board", "Ticket Board"],
  ["form/create_ticket", "Implements Feature"],
  ["entity/ticket/TKT-15RL", "Screens over rela named queries"],
];
const failures = [];
try {
  for (const [app, base] of Object.entries({
    sail: process.env.SAIL || "http://127.0.0.1:4768",
    deck: process.env.DECK || "http://127.0.0.1:4769",
  })) {
    for (const [width, height] of [[1440, 940], [375, 812]]) {
      for (const [path, text] of journeys) {
        const name = [app, width, path.split("/")[0]].join("-");
        const page = await browser.newPage();
        page.on("pageerror", e => failures.push([name, e.message]));
        try {
          await page.setViewport({ width, height });
          await page.goto(base + "/" + path, { waitUntil: "domcontentloaded" });
          await page.waitForFunction(t => document.body.innerText.includes(t), {timeout: 10000}, text);
          await page.evaluate(() => document.fonts.ready);
          await page.keyboard.press("Tab");
          const measured = await page.evaluate(() => document.documentElement.scrollWidth);
          assert.equal(measured, width, "Unexpected window scrolling");
        } catch (e) {
          failures.push([name, e.message]);
        } finally {
          await page.screenshot({path: out + "/" + name + ".png"});
          await page.close();
        }
      }
    }
  }
} finally {
  await browser.close();
}
assert.deepEqual(failures, []);
