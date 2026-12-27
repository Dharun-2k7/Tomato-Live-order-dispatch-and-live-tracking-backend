// Use the isolated local Compose project described in docs/phase-09-5.md.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdirSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import { chromium } from "playwright";

const baseURL = process.env.UI_URL || "http://localhost:19087";
assert.ok(["localhost", "127.0.0.1"].includes(new URL(baseURL).hostname));
async function api(path, data, token) {
  const response = await fetch(baseURL + "/api" + path, {
    method: data ? "POST" : "GET",
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: JSON.stringify(data),
  });
  assert.ok(response.ok, path + " returned " + response.status);
  return response.json();
}
const flags = await api("/features");
assert.ok(
  flags.demo && flags.mock_checkout,
  "Enable demo registration and mock checkout",
);
assert.equal(
  (await api("/catalog")).length,
  0,
  "Use a disposable empty catalog",
);
const pickup = { lat: 12.9784, lng: 77.6364 };
async function register(role) {
  const login = {
    email: randomUUID() + "@example.test",
    password: randomUUID(),
  };
  await api(role === "customer" ? "/demo/register" : "/auth/register", {
    ...login,
    role,
    ...(role === "restaurant" ? { pickup } : {}),
  });
  return login;
}
const buyer = await register("customer");
const shop = await api("/auth/login", await register("restaurant"));
const rider = await api("/auth/login", await register("rider"));
const dosa = {
  name: "Masala dosa",
  price: 12000,
  category: "Dosa",
  cuisine: "South Indian",
  img: "dosa",
};
const coffee = {
  name: "Filter coffee",
  price: 5000,
  category: "Drinks",
  cuisine: "South Indian",
  img: "coffee",
};
const publish = (menu, accepting = true) =>
  api(
    "/restaurant/menu",
    {
      name: "Market Street Kitchen",
      address: "12 Market Street",
      menu,
      accepting,
    },
    shop.token,
  );

const browser = await chromium.launch({
  channel: process.env.BROWSER_CHANNEL || "msedge",
});
const page = await browser.newPage({
  baseURL,
  viewport: { width: 390, height: 844 },
});
page.setDefaultTimeout(18000);
const button = (name) =>
  page.getByRole("button", { name, exact: typeof name === "string" });
const address = page.getByLabel("Delivery address");
const errors = [];
page.on("pageerror", (error) => errors.push(error.message));
const attempts = [];
page.on("request", (req) => {
  if (req.url() === baseURL + "/api/orders" && req.method() === "POST")
    attempts.push({
      key: req.headers()["idempotency-key"],
      body: req.postData(),
    });
});
mkdirSync("../reports", { recursive: true });
async function capture(name) {
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(300);
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth + 1,
    ),
  );
  await page.screenshot({ path: "../reports/checkout-" + name + ".png" });
}
async function rejectedOrder() {
  const response = page.waitForResponse(
    (r) =>
      r.request().method() === "POST" && r.url() === baseURL + "/api/orders",
  );
  await button(/Place order/).click();
  const reply = await response;
  assert.equal(reply.status(), 409);
  assert.equal((await reply.json()).error.code, "MENU_CHANGED");
}
try {
  await publish([dosa, coffee]);
  await page.goto("/login");
  await page.getByLabel("Email address").fill(buyer.email);
  await page.getByLabel("Password").fill(buyer.password);
  await button("Log in").click();
  await page.waitForURL("**/customer");
  await page.goto("/restaurant/" + shop.user.id);
  await button("Add Masala dosa").click();
  await button("Add Filter coffee").click();
  await page.getByRole("link", { name: /View bag/ }).click();
  await page.getByRole("link", { name: "Continue to checkout" }).click();
  await address.fill("Flat 9, Market Street");
  await button(/Place order.*170/).waitFor();

  await publish([dosa, coffee], false);
  await rejectedOrder();
  await page.getByText("Your bag is saved.", { exact: false }).waitFor();
  await capture("closed");
  await page.reload();
  await button("Check again").waitFor();
  await publish([dosa, coffee]);
  await button("Check again").click();
  await button(/Place order.*170/).waitFor();
  assert.equal(await address.inputValue(), "Flat 9, Market Street");
  console.log(
    "Closed kitchen and reopening preserved both items and the address",
  );

  const updated = { ...dosa, price: 14000 };
  await publish([updated, coffee]);
  await rejectedOrder();
  await button(/Place order.*190/).waitFor();
  await page.getByText(/previous total was ₹170/).waitFor();
  await capture("price");
  await publish([updated]);
  await rejectedOrder();
  await button("Remove unavailable items").waitFor();
  assert.equal(await button(/Place order/).count(), 0);
  await capture("unavailable");
  await button("Remove unavailable items").click();
  await button(/Place order.*140/).waitFor();
  assert.equal(await address.inputValue(), "Flat 9, Market Street");
  assert.equal(attempts.length, 3);
  console.log(
    "Price changes required review and unavailable items required explicit removal",
  );

  // Lose the first submission before it reaches Go. Editing an unchanged
  // bag should retain its key because the client cannot tell where it failed.
  await page.route("**/api/orders", (route) => route.abort("failed"), {
    times: 1,
  });
  await button(/Place order/).click();
  await button("Return to bag without retrying").click();
  await button(/Place order.*140/).waitFor();
  assert.equal(attempts.length, 4);

  // Let the API commit, then drop just its reply. No fake order or SSE data.
  let created;
  await page.route(
    "**/api/orders",
    async (route) => {
      const response = await route.fetch();
      assert.equal(response.status(), 201);
      created = await response.json();
      await route.abort("failed");
    },
    { times: 1 },
  );
  await button(/Place order/).click();
  await button("Retry same order").waitFor();
  await publish([updated], false);
  await page.reload();
  await button("Retry same order").waitFor();
  await capture("retry");
  assert.equal(attempts.length, 5);
  await button("Retry same order").click();
  await page.waitForURL("**/customer/orders/" + created.id);
  assert.equal(attempts.length, 6);
  assert.ok(attempts[3].key);
  assert.deepEqual(attempts[4], attempts[3]);
  assert.deepEqual(attempts[5], attempts[3]);
  assert.equal(created.total, 14000);
  const orders = await api("/orders", undefined, shop.token);
  assert.equal(orders.length, 1);
  assert.equal(orders[0].id, created.id);
  console.log("Lost reply, reload and closed menu returned one original order");

  await button(/Confirm payment/).click();
  await page.getByText("Paid", { exact: true }).waitFor();
  const status = (status, actor) =>
    api("/orders/" + created.id + "/status", { status }, actor.token);
  await status("ACCEPTED", shop);
  const riderPath = "/riders/" + rider.user.id;
  await api(riderPath + "/location", pickup, rider.token);
  await status("READY", shop);
  let offer;
  for (let i = 0; i < 40 && !offer; i++) {
    await wait(400);
    const inbox = await api(riderPath + "/offers", undefined, rider.token);
    offer = inbox.offers.find((o) => o.order_id === created.id);
  }
  assert.ok(offer, "River did not offer the order to the registered rider");
  await api(
    riderPath + "/offers/" + offer.offer_id + "/accept",
    {},
    rider.token,
  );
  await status("PICKED_UP", rider);
  await api(
    riderPath + "/location",
    { lat: 12.9753, lng: 77.6371 },
    rider.token,
  );
  await page.getByText("Rider online", { exact: true }).waitFor();
  await page.getByText(/12.9753/).waitFor();
  await status("DELIVERED", rider);
  await page.getByText("Tracking ended").waitFor();
  await page.goto("/orders");
  await page.getByText("Delivered", { exact: true }).waitFor();
  assert.equal(
    await page.evaluate(() => sessionStorage.getItem("tomato.pending")),
    null,
  );
  assert.equal(
    await page.evaluate(() => sessionStorage.getItem("tomato.cart")),
    null,
  );
  assert.deepEqual(errors, []);
  console.log(
    "Legacy customer, payment, River offer, rider GPS, SSE and delivery history passed",
  );
} catch (error) {
  await page.screenshot({ path: "../reports/checkout-failure.png" });
  throw error;
} finally {
  await browser.close();
  await publish([dosa], false);
}
