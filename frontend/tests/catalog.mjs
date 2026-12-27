// Local authoring tool. These kitchens take real test orders on the local installation.
import { readFileSync, mkdirSync, writeFileSync, existsSync } from "node:fs";
import { randomBytes } from "node:crypto";
import { setTimeout as sleep } from "node:timers/promises";
import assert from "node:assert/strict";

const root = new URL(process.env.UI_URL || "http://localhost:19085");
assert.ok(["localhost", "127.0.0.1"].includes(root.hostname));
const api = new URL("/api/", root);
const close = process.argv.includes("--close");
const templates = JSON.parse(
  readFileSync(new URL("../src/dishes.json", import.meta.url)),
);
const file = new URL("../../reports/local-kitchens.key", import.meta.url);
mkdirSync(new URL(".", file), { recursive: true });
if (!existsSync(file))
  writeFileSync(file, randomBytes(24).toString("hex"), {
    flag: "wx",
    mode: 0o600,
  });
const password = readFileSync(file, "utf8").trim();
const catalog = [
  ["Dum & Saffron", "1st Main, Domlur", 0, 14, 6, 15, 19, 17, 8, 7],
  ["Oven No. 7", "100 Feet Road, Indiranagar", 1, 6, 7, 8, 9, 19, 16, 17],
  ["Stack Society", "12th Main, Indiranagar", 2, 19, 15, 8, 6, 17, 7, 9],
  ["Filter & Fold", "Old Airport Road", 3, 11, 12, 18, 14, 17, 16, 8],
  ["Chopstick Courtyard", "Kodihalli", 4, 13, 5, 9, 10, 8, 16, 17],
  ["The Wok Room", "Halasuru", 5, 13, 4, 10, 15, 17, 7, 8],
  ["Flour & Fork", "Cambridge Layout", 6, 1, 9, 8, 17, 7, 16, 19],
  ["Cocoa Alley", "Jeevan Bima Nagar", 7, 16, 8, 17, 19, 6, 1, 9],
  ["Bean District", "Defence Colony", 8, 1, 6, 7, 9, 16, 17, 19],
  ["Garden Table", "HAL 2nd Stage", 9, 17, 6, 5, 8, 3, 11, 18],
  ["Coastal Bento", "Murugeshpalya", 10, 4, 5, 13, 9, 8, 17, 16],
  ["Noor Wrap House", "New Thippasandra", 15, 19, 12, 0, 14, 9, 7, 17],
];
async function send(path, body, token) {
  for (let retry = 0; retry < 6; retry++) {
    const res = await fetch(new URL(path, api), {
      redirect: "error",
      method: body ? "POST" : "GET",
      body: JSON.stringify(body),
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: "Bearer " + token } : {}),
      },
    });
    if (res.status === 429) {
      await sleep(7000);
      continue;
    }
    if (res.status === 409 && path === "auth/register") return;
    if (!res.ok) throw Error(path + " returned " + res.status);
    return res.json();
  }
  throw Error("Rate limit persisted. Please retry later.");
}
assert.equal(
  (await send("features")).mock_checkout,
  true,
  "Use a local test database with mock checkout enabled",
);
for (const [i, [name, address, ...indices]] of catalog.entries()) {
  const credentials = {
    email: "kitchen" + (i + 1) + "@catalog.example.test",
    password,
  };
  if (!close)
    await send("auth/register", {
      ...credentials,
      role: "restaurant",
      pickup: { lat: 12.969 + i * 0.0015, lng: 77.644 + (i % 5) * 0.002 },
    });
  const { token } = await send("auth/login", credentials);
  const current = await send("restaurant/menu", undefined, token);
  const label = name + " · Sample";
  if (current.name && current.name !== label)
    throw Error("Refusing to overwrite an edited kitchen.");
  if (!current.name || current.accepting === close) {
    const menu = current.menu || indices.map((n) => templates[n]);
    await send(
      "restaurant/menu",
      {
        name: label,
        address: current.address || address,
        menu,
        accepting: !close,
      },
      token,
    );
  }
  console.log(credentials.email, label, close ? "closed" : "open");
}
