// Run only against an isolated local database with MOCK_CHECKOUT_ENABLED=true and no published restaurants.
import { chromium } from "playwright";
import { mkdirSync } from "node:fs";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const base = process.env.UI_URL || "http://localhost:19085";
assert.ok(["localhost", "127.0.0.1"].includes(new URL(base).hostname));
const browser = await chromium.launch({
  channel: process.env.BROWSER_CHANNEL || "msedge",
});
const dir = "../docs/screenshots";
mkdirSync(dir, { recursive: true });
const errors = [];
const pass = randomUUID();
const run = Date.now();
const desktop = { width: 1440, height: 920 },
  mobile = { width: 360, height: 800 };
let last;
async function page(path) {
  const p = await browser.newPage({ viewport: desktop, baseURL: base });
  last = p;
  p.setDefaultTimeout(22000);
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("console", (m) => {
    if (m.type() === "error") {
      console.log("console", m.text(), m.location().url);
      errors.push(m.text());
    }
  });
  p.on("response", (r) => {
    if (r.status() >= 400) console.log("HTTP", r.status(), r.url());
  });
  await p.goto(path, { waitUntil: "domcontentloaded" });
  return p;
}
const btn = (p, name) =>
  p.getByRole("button", { name, exact: typeof name === "string" });
async function shots(p, name) {
  last = p;
  for (const [size, viewport] of Object.entries({ desktop, mobile })) {
    await p.setViewportSize(viewport);
    await p.evaluate(() => {
      window.scrollTo(0, 0);
      return document.fonts.ready;
    });
    await p.waitForTimeout(720);
    const overflow = await p.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    );
    if (overflow > 1) errors.push(name + " overflow " + overflow);
    await p.screenshot({
      path: dir + "/" + name + "-" + size + ".jpg",
      quality: 86,
      fullPage: !["cart", "support"].includes(name),
    });
  }
  await p.setViewportSize(desktop);
  console.log("Captured", name);
}
async function credentials(p, email, password) {
  await p.getByLabel("Email address").fill(email);
  await p.getByLabel("Password").fill(password);
}
async function register(role, fromDish = false) {
  const p = await page(fromDish ? "/" : "/register");
  if (fromDish) {
    await p.getByLabel("Delivery area").selectOption("Domlur");
    await btn(p, "Pizza").click();
    await btn(p, "Margherita pizza").click();
    await p
      .getByRole("dialog")
      .getByRole("link", { name: "Log in to order" })
      .click();
    await p.getByRole("link", { name: "Create account" }).click();
    await p.waitForURL(
      (url) =>
        url.pathname === "/register" &&
        url.searchParams.get("dish") === "Margherita pizza",
    );
  }

  await p.getByLabel("Role").selectOption(role);
  await credentials(p, role + run + "@example.test", pass);
  await btn(p, "Create account").click();
  await p.waitForURL((url) => url.pathname === "/" + role);
  if (fromDish)
    assert.equal(new URL(p.url()).searchParams.get("area"), "Domlur");
  return p;
}
async function landing() {
  const p = await page("/");
  await btn(p, "Chicken dum biryani").waitFor();
  assert.doesNotMatch(
    await p.locator("body").innerText(),
    /demo|practice|simulate/i,
  );
  await shots(p, "landing");
  await btn(p, "Dark mode").click();
  await shots(p, "dark");
  await btn(p, "Light mode").click();
  await p.setViewportSize(mobile);
  await p.getByLabel("Delivery area").selectOption("Koramangala");
  await p.getByText("Food delivery in Koramangala").waitFor();
  const search = p.getByRole("searchbox");
  await search.fill("Italian");
  await search.press("Enter");
  assert.equal(await p.locator(".dish-card").count(), 2);
  await btn(p, "Under ₹300").click();
  assert.equal(await p.locator(".dish-card").count(), 1);
  await btn(p, "Biryani").click();
  await btn(p, "Save Chicken dum biryani").click();
  await p.reload();
  await btn(p, "Chicken dum biryani").waitFor();
  await btn(p, "Saved").click();
  assert.equal(await p.locator(".dish-card").count(), 1);
  await btn(p, "Chicken dum biryani").click();
  await p.getByRole("dialog").getByText("₹329").waitFor();
  await btn(p, "Close").click();
  await btn(p, "Saved").click();
  await p.getByLabel("Sort dishes").selectOption("low");
  assert.equal(
    await p.locator(".dish-card h3").first().innerText(),
    "Masala dosa",
  );
  await btn(p, "Next categories").click();
  await p.waitForFunction(
    () => document.querySelector(".category-rail").scrollLeft > 0,
  );
  await btn(p, "Coffee").click();
  await btn(p, "House coffee").waitFor();
  console.log(
    "Mobile search, categories, area, budget, saved dishes and price sorting passed",
  );
  await p.goto("/register");
  await p.getByLabel("Email address").waitFor();
  await shots(p, "register");
  await p.goto("/login");
  await p.getByLabel("Password").waitFor();
  await shots(p, "login");
  await p.close();
}
let chef;
async function publish() {
  chef = await register("restaurant");
  await btn(chef, "Manage menu").click();
  await chef.getByLabel("Restaurant name").fill("Curry Leaf Kitchen");
  await chef.getByLabel("Pickup address").fill("12 Market Lane, Indiranagar");
  await btn(chef, "Use starter menu").click();
  await chef.getByLabel(/Open for orders and publish/).check();
  await shots(chef, "menu-editor");
  await btn(chef, "Publish menu").click();
  await chef.getByText("Open for orders", { exact: true }).waitFor();
  console.log("Registered restaurant published menu");
}
async function flow() {
  const rider = await register("rider");
  await rider.context().grantPermissions(["geolocation"]);
  await rider
    .context()
    .setGeolocation({ latitude: 12.9785, longitude: 77.6365 });
  await btn(rider, "Share GPS").click();
  await rider.getByText("Online", { exact: true }).waitFor();
  const buyer = await register("customer", true);
  await btn(buyer, /Domlur/).waitFor();
  assert.equal(
    await buyer.getByRole("searchbox").inputValue(),
    "Margherita pizza",
  );
  await buyer.getByRole("searchbox").fill("");
  await btn(buyer, "Add Margherita pizza").click();
  const alternate = buyer.locator('.shop[aria-pressed="false"]');
  if (await alternate.count()) {
    await alternate.first().click();
    await btn(buyer, "Keep my cart").click();
  }
  await shots(buyer, "customer");
  await btn(buyer, /Cart/).click();
  const cartDialog = buyer.getByRole("dialog");
  await btn(cartDialog, "Add Margherita pizza").click();
  await btn(buyer, /Place order · ₹698/).waitFor();
  await btn(cartDialog, "Remove Margherita pizza").click();
  await btn(buyer, /Place order · ₹349/).waitFor();
  await cartDialog
    .getByLabel("Delivery address")
    .fill("Flat 8, Market Street, Domlur");
  await shots(buyer, "cart");
  await buyer.reload();
  await btn(buyer, /Cart .*349/).click();
  assert.equal(
    await buyer.getByLabel("Delivery address").inputValue(),
    "Flat 8, Market Street, Domlur",
  );
  await btn(buyer, /Place order/).click();
  await buyer.waitForURL(/customer\/orders\//);
  await buyer.reload();
  await btn(buyer, /Confirm payment/).click();
  await btn(chef, "Accept order").first().click();
  await btn(chef, "Mark ready").first().waitFor();
  await shots(chef, "restaurant");
  await btn(chef, "Mark ready").first().click();
  await btn(rider, "Accept offer").first().waitFor();
  await shots(rider, "offer");
  await btn(rider, "Accept offer").first().click();
  await rider.getByText("Flat 8, Market Street, Domlur").waitFor();
  await btn(rider, "Mark picked up").first().click();
  await rider
    .context()
    .setGeolocation({ latitude: 12.9721, longitude: 77.6371 });
  await buyer.getByText("Rider online", { exact: true }).waitFor();
  await buyer.getByText(/12.9721/).waitFor();
  await shots(buyer, "tracking");
  await btn(buyer, "Support").click();
  await btn(buyer, "Where is my order?").click();
  await buyer.getByText("Order data · fallback").waitFor();
  await shots(buyer, "support");
  await btn(buyer, "Minimize").click();
  await shots(rider, "rider");
  await btn(rider, "Mark delivered").first().click();
  await buyer.getByText("Tracking ended").waitFor();
  await btn(rider, "Stop sharing").click();
  await buyer.goto("/admin");
  await buyer.getByText("Access restricted").waitFor();
  await buyer.goto("/profile");
  await shots(buyer, "profile");
  await btn(buyer, "Log out").click();
  await buyer.goto("/login");
  await credentials(buyer, "customer" + run + "@example.test", pass);
  await btn(buyer, "Log in").click();
  await buyer.waitForURL("/customer");
  await btn(buyer, "My orders").click();
  await buyer.getByText("Delivered", { exact: true }).waitFor();
  await shots(buyer, "history");
  for (const p of [rider, buyer]) await p.close();
  console.log("Three-role flow delivered");
}
// End the first real stream after its first bytes. The replacement stream
// must come from the API. Simulate an unreadable tile without contacting OSM.
async function recovery() {
  const p = await browser.newPage({
    baseURL: base,
    viewport: { width: 820, height: 1024 },
  });
  last = p;
  p.on("pageerror", (e) => errors.push(e.message));
  await p.route("https://tile.openstreetmap.org/**", (route) =>
    route.fulfill({ contentType: "image/png", body: "unavailable" }),
  );
  await p.addInitScript(() => {
    const real = window.fetch.bind(window);
    window.connections = 0;
    window.fetch = async (url, options) => {
      const response = await real(url, options);
      if (String(url).endsWith("/track") && ++window.connections === 1) {
        const reader = response.body.getReader();
        const { value } = await reader.read();
        await reader.cancel();
        return new Response(value, { headers: response.headers });
      }
      return response;
    };
  });
  await p.goto("/login");
  await credentials(p, "customer" + run + "@example.test", pass);
  await btn(p, "Log in").click();
  await btn(p, "Add Classic burger").click();
  await btn(p, /Cart/).click();
  await p.getByLabel("Delivery address").fill("17 Park Lane");
  await btn(p, /Place order/).click();
  await p.waitForFunction(() => window.connections >= 2);
  await p.locator(".stream").getByText("Live").waitFor();
  await p.getByText(/Map tiles unavailable/).waitFor();
  await btn(p, "Cancel order").click();
  await p.getByText("Tracking ended").waitFor();
  assert.equal(
    await p.evaluate(() => document.documentElement.scrollWidth - innerWidth),
    0,
  );
  await p.close();
  console.log("Tablet, tile fallback and SSE reconnection passed");
}
async function admin() {
  if (!process.env.UI_ADMIN_EMAIL) {
    console.log("Admin browser login skipped");
    return;
  }
  const p = await page("/login");
  await credentials(
    p,
    process.env.UI_ADMIN_EMAIL,
    process.env.UI_ADMIN_PASSWORD,
  );
  await btn(p, "Log in").click();
  await p.getByText("Order ledger").waitFor();
  await shots(p, "admin");
  await p.getByLabel("Search orders").fill("no-such-order");
  await p.getByText("No orders found").waitFor();
  await p.close();
}
try {
  const flags = await (await fetch(base + "/api/features")).json();
  assert.equal(flags.demo, false);
  assert.equal(flags.mock_checkout, true);
  if (process.argv[2] !== "admin") {
    const stores = await (await fetch(base + "/api/catalog")).json();
    assert.equal(stores.length, 0, "Use a disposable, empty local catalog");
    await publish();
    await landing();
    await flow();
    await recovery();
  }
  await admin();
  assert.deepEqual(errors, []);
  console.log("PASS · no page errors, console errors or horizontal overflow");
} catch (e) {
  for (const ctx of browser.contexts())
    for (const p of ctx.pages())
      console.log(p.url(), (await p.locator("body").innerText()).slice(0, 650));
  if (last && !last.isClosed())
    await last.screenshot({ path: "../reports/failed-ui.png" });
  throw e;
} finally {
  try {
    if (chef && !chef.isClosed()) {
      await chef.goto("/restaurant");
      await btn(chef, "Manage menu").click();
      const toggle = chef.getByLabel(/Open for orders and publish/);
      if (await toggle.isChecked()) {
        await toggle.uncheck();
        await btn(chef, "Save closed menu").click();
        await chef.getByText("Closed", { exact: true }).waitFor();
        console.log("Test kitchen closed");
      }
    }
  } finally {
    await browser.close();
  }
}
