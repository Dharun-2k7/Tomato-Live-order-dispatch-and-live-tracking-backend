// Use the published Docker app with the local sample catalog, DEMO_ENABLED=true.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync } from "node:fs";
import { chromium } from "playwright";
const baseURL = process.env.UI_URL || "http://localhost:19085";
assert.ok(["localhost", "127.0.0.1"].includes(new URL(baseURL).hostname));
const browser = await chromium.launch({
  channel: process.env.BROWSER_CHANNEL || "msedge",
});
const desktop = { width: 1440, height: 900 },
  mobile = { width: 390, height: 844 };
const dir = "../docs/screenshots/";
mkdirSync(dir, { recursive: true });
const errors = [];
async function page(viewport = desktop, options = {}) {
  const p = await browser.newPage({ baseURL, viewport, ...options });
  p.setDefaultTimeout(18000);
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("response", (r) => {
    if (r.status() >= 400) errors.push(r.status() + " " + r.url());
  });
  p.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  p.on("requestfailed", (r) => {
    if (!r.failure().errorText.includes("ABORTED"))
      errors.push("network " + r.url());
  });
  return p;
}
const button = (p, name) =>
  p.getByRole("button", { name, exact: typeof name === "string" });
async function shot(p, name) {
  await p.evaluate(async () => {
    await document.fonts.ready;
  });
  await p.waitForTimeout(510);
  assert.ok(
    await p.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth + 1,
    ),
    "overflow " + name,
  );
  await p.screenshot({ path: dir + name + ".jpg", quality: 87 });
  console.log(name);
}
async function pair(p, name) {
  await shot(p, name + "-desktop");
  await p.setViewportSize(mobile);
  await shot(p, name + "-mobile");
  await p.setViewportSize(desktop);
}
async function film() {
  const p = await page();
  await p.goto("/");
  await p.waitForSelector(".rendered canvas");
  await p.waitForTimeout(1600);
  const metrics = await p.evaluate(async () => {
    const gl = document.querySelector("canvas").getContext("webgl2");
    const info = gl.getExtension("WEBGL_debug_renderer_info");
    const graphics = info && gl.getParameter(info.UNMASKED_RENDERER_WEBGL);
    const start = performance.now();
    let end = start,
      frames = 0;
    while (end - start < 2000) {
      end = await new Promise((resolve) => requestAnimationFrame(resolve));
      frames++;
    }
    return {
      graphics,
      fps: Math.round((frames * 1000) / (end - start)),
      fcp: Math.round(
        performance.getEntriesByName("first-contentful-paint")[0]?.startTime,
      ),
      scripts: performance
        .getEntriesByType("resource")
        .filter((r) => r.name.endsWith(".js"))
        .map((r) => [r.name.split("/").at(-1), r.decodedBodySize]),
    };
  });
  console.log(metrics);
  for (const [id, t, part] of [
    ["burger", 0, 1],
    ["ingredients", 0.235, 2],
    ["combo", 0.38, 2],
    ["pizza", 0.672, 3],
    ["delivery", 0.929, 4],
    ["reverse", 0.25, 2],
  ]) {
    await p.evaluate((t) => {
      const el = document.querySelector(".story");
      window.scrollTo(
        0,
        el.getBoundingClientRect().top +
          scrollY +
          (el.offsetHeight - innerHeight) * t,
      );
    }, t);
    await p.waitForTimeout(720);
    assert.equal(
      await p.locator(".scene-progress b").textContent(),
      "0" + part,
    );
    await shot(p, id + "-desktop");
  }
  await p.getByText("Skip to ordering").click();
  await p.waitForTimeout(700);
  assert.ok(
    await p
      .locator("#browse")
      .evaluate((el) => el.getBoundingClientRect().top < 200),
  );
  await p.close();
  for (const [width, height] of [
    [360, 800],
    [390, 844],
    [768, 1024],
    [1024, 768],
    [1366, 768],
    [1920, 1080],
  ]) {
    const v = await page({ width, height });
    await v.goto("/");
    if (width >= 850) await v.waitForSelector(".rendered canvas");
    else
      assert.ok(
        !(await v.evaluate(() =>
          performance
            .getEntriesByType("resource")
            .some((r) => r.name.includes("Studio-")),
        )),
      );
    await v.waitForTimeout(950);
    await shot(v, "hero-" + width);
    await v.goto("/restaurants");
    await v.waitForSelector(".kitchen-card");
    assert.ok(
      await v.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth + 1,
      ),
      "catalog overflow " + width,
    );
    await v.close();
  }
  for (const mode of ["no-webgl", "reduced"]) {
    const f = await page(desktop, {
      reducedMotion: mode === "reduced" ? "reduce" : "no-preference",
    });
    if (mode === "no-webgl")
      await f.addInitScript(() => {
        const get = HTMLCanvasElement.prototype.getContext;
        HTMLCanvasElement.prototype.getContext = function (k, ...args) {
          return k.startsWith("webgl") ? null : get.call(this, k, ...args);
        };
      });
    await f.goto("/");
    await f.waitForSelector(".kitchen-card");
    await shot(f, mode);
    assert.equal(await f.locator("canvas").count(), 0);
    await f.getByRole("link", { name: "Explore restaurants" }).click();
    await f.waitForURL("**/restaurants");
    await f.close();
  }
}
async function shop() {
  const p = await page();
  await p.goto("/restaurants");
  await p.waitForSelector(".kitchen-card");
  const cards = p.locator(".kitchen-card");
  assert.ok((await cards.count()) >= 12);
  await pair(p, "discovery");
  await p.locator("#kitchens").evaluate((e) => e.scrollIntoView());
  await pair(p, "restaurants");
  await p.evaluate(() => scrollTo(0, 0));
  await button(p, "Pure veg").click();
  assert.ok((await cards.count()) > 0);
  assert.equal(await cards.getByText("Includes non-veg").count(), 0);
  await button(p, "Clear filters").click();
  await p.getByLabel("Cuisine", { exact: true }).selectOption("Italian");
  await p.getByLabel("Price range").selectOption("301");
  await p.getByLabel("Delivery time").selectOption("40");
  await p.getByLabel("Sort restaurants").selectOption("cost");
  const first = cards.first();
  const name = await first.locator("h3").innerText();
  const heart = first.getByRole("button");
  await heart.click();
  await button(p, "Favourites").click();
  assert.equal(await cards.count(), 1);
  await first.getByRole("link").click();
  await p.waitForURL("**/restaurant/*");
  const firstShop = p.url();
  await p.reload();
  await p.getByRole("heading", { name, exact: true }).waitFor();
  await pair(p, "menu");
  await p.locator(".full-menu").scrollIntoViewIfNeeded();
  await p.getByLabel("Veg only").check();
  await p.getByLabel("Search this menu").fill("Margherita");
  await button(p, "Add Margherita pizza").click();
  await p.getByRole("link", { name: "Create account" }).click();
  await p
    .getByLabel("Email address")
    .fill("food" + Date.now() + "@example.test");
  await p.getByLabel("Password").fill(randomUUID());
  await button(p, "Create account").click();
  await p.waitForURL(firstShop);
  await p.getByLabel("Search this menu").fill("Margherita");
  await button(p, "Customise").click();
  await p.getByLabel("Kitchen request").fill("Extra basil");
  await button(p, "Add to bag").click();
  await p.reload();
  await p.getByRole("link", { name: /View bag/ }).waitFor();
  await p.goto("/restaurants");
  await button(p, "Recently viewed").click();
  await p.getByRole("heading", { name, exact: true }).waitFor();
  await button(p, "All").click();
  await cards.filter({ hasNotText: name }).first().getByRole("link").click();
  await button(p, /^Add /).first().click();
  await button(p, "Keep my cart").click();
  await p.goto("/cart");
  await p.getByText("Extra basil").waitFor();
  await pair(p, "bag");
  await p.getByRole("link", { name: "Continue to checkout" }).click();
  await p.getByLabel("Delivery address").fill("Flat 8, Domlur");
  await p.getByLabel("Delivery instructions").fill("Ring the doorbell");
  await pair(p, "checkout");
  await p.reload();
  assert.equal(
    await p.getByLabel("Delivery instructions").inputValue(),
    "Ring the doorbell",
  );
  await button(p, /Place order/).click();
  await p.waitForURL("**/customer/orders/*");
  await p.goto("/track/" + p.url().split("/").at(-1));
  await button(p, /Confirm payment/).click();
  await p.getByText("Paid", { exact: true }).waitFor();
  await button(p, "Cancel order").click();
  await p.getByText("Tracking ended").waitFor();
  await p.goto("/orders");
  await p.getByText("Cancelled", { exact: true }).waitFor();
  await p.close();
  console.log("Customised checkout and cancellation passed");
}
async function demo() {
  const p = await page();
  const requests = [];
  p.on("response", (r) => {
    if (r.url().includes("/api/") && r.ok())
      requests.push(new URL(r.url()).pathname);
  });
  await p.goto("/demo");
  await button(p, /Classic burger/).click();
  await button(p, "Try Live Demo").click();
  await button(p, /^Restaurant$/i).click();
  await p.getByText(/Kitchen ticket #/).waitFor();
  await p.locator(".tour-list li.done").nth(4).waitFor();
  await button(p, /^Rider$/i).click();
  await p.getByText(/On delivery/).waitFor();
  await p.getByText(/GPS received/).waitFor({ timeout: 38000 });
  await pair(p, "demo");
  await button(p, /^Customer$/i).click();
  await p.locator(".tour-list li.done").nth(11).waitFor({ timeout: 30000 });
  await p.locator(".stream").getByText("Closed").waitFor();
  for (const end of [
    "/sessions",
    "/orders",
    "/pay",
    "/status",
    "/offers",
    "/accept",
    "/track",
  ])
    assert.ok(
      requests.some((r) => r.endsWith(end)),
      end,
    );
  assert.ok(requests.filter((r) => r.endsWith("/location")).length >= 7);
  assert.equal(await p.evaluate(() => sessionStorage.getItem("token")), null);
  await p.close();
  console.log("Private demo delivered through authenticated APIs");
}
try {
  const jobs = { film, shop, demo };
  const job = process.argv[2];
  if (job) await jobs[job]();
  else for (const fn of Object.values(jobs)) await fn();
  assert.deepEqual(errors, []);
  console.log("Premium browser checks passed");
} catch (e) {
  for (const c of browser.contexts())
    for (const p of c.pages()) {
      console.log(p.url(), (await p.locator("body").innerText()).slice(0, 360));
      await p.screenshot({ path: "../reports/premium-error.jpg" });
    }
  console.error(errors.slice(0, 3));
  throw e;
} finally {
  await browser.close();
}
