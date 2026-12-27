import { useState } from "react";
import { Link } from "react-router-dom";
import { Clock3, Heart, SlidersHorizontal, ArrowUpRight } from "lucide-react";
import { type Dish, type Shop, type Point, money } from "./api";
import { matchesDish, distance, photo } from "./FoodMenu";
import { Dialog } from "./ui";

export const cuisines = (s: Shop) => [...new Set(s.menu.map((m) => m.cuisine))];
export const est = (s: Shop, to: Point) => 15 + Math.ceil(distance(s, to) * 4);
export const vegetarian = (s: Shop) => s.menu.every((d) => d.veg === true);
function ids(key: string): string[] {
  try {
    const a = JSON.parse(localStorage.getItem(key) || "[]");
    return Array.isArray(a) ? a : [];
  } catch {
    return [];
  }
}
export function remember(id: string) {
  localStorage.setItem(
    "recent.kitchens",
    JSON.stringify(
      [id, ...ids("recent.kitchens").filter((i) => i !== id)].slice(0, 6),
    ),
  );
}
export function Favourite({ shop }: { shop: Shop }) {
  const [saved, update] = useState(() =>
    ids("liked.kitchens").includes(shop.id),
  );
  return (
    <button
      aria-label={"Favourite " + shop.name}
      aria-pressed={saved}
      className="icon heart"
      onClick={() => {
        const other = ids("liked.kitchens").filter((i) => i !== shop.id);
        localStorage.setItem(
          "liked.kitchens",
          JSON.stringify(saved ? other : [shop.id, ...other]),
        );
        update(!saved);
        window.dispatchEvent(new Event("likes"));
      }}
    >
      <Heart fill={saved ? "currentColor" : "none"} />
    </button>
  );
}
const defaults = {
  veg: false,
  cuisine: "",
  price: 0,
  time: 0,
  sort: "distance",
  only: "",
};
export default function Discovery({
  shops,
  point,
  query,
  filters,
  set,
}: {
  shops: Shop[];
  point: Point;
  query: string;
  filters: typeof defaults;
  set: (f: typeof defaults) => void;
}) {
  const [open, toggle] = useState(false);
  const recent = ids("recent.kitchens");
  const controls = (
    <div className="filter-controls">
      <button
        className="btn"
        aria-pressed={filters.veg}
        onClick={() => set({ ...filters, veg: !filters.veg })}
      >
        <span className="diet veg" /> Pure veg
      </button>
      <select
        aria-label="Cuisine"
        value={filters.cuisine}
        onChange={(e) => set({ ...filters, cuisine: e.target.value })}
      >
        <option value="">All cuisines</option>
        {[...new Set(shops.flatMap(cuisines))].sort().map((c) => (
          <option key={c}>{c}</option>
        ))}
      </select>
      <select
        aria-label="Delivery time"
        value={filters.time}
        onChange={(e) => set({ ...filters, time: +e.target.value })}
      >
        <option value={0}>Delivery time</option>
        <option value={25}>Up to 25 min</option>
        <option value={40}>Up to 40 min</option>
      </select>
      <select
        aria-label="Price range"
        value={filters.price}
        onChange={(e) => set({ ...filters, price: +e.target.value })}
      >
        <option value={0}>Any price</option>
        <option value={150}>Up to ₹150</option>
        <option value={300}>₹150 – ₹300</option>
        <option value={301}>Over ₹300</option>
      </select>
      <select
        aria-label="Sort restaurants"
        value={filters.sort}
        onChange={(e) => set({ ...filters, sort: e.target.value })}
      >
        <option value="distance">Nearest first</option>
        <option value="cost">Lowest price</option>
        <option value="popular">Popularity</option>
      </select>
      <button className="link" onClick={() => set(defaults)}>
        Clear filters
      </button>
    </div>
  );
  const list = filtered(shops, query, point, filters);
  return (
    <section className="restaurant-list">
      <div className="row wrap-row">
        <h2>Top restaurants near you</h2>
        <button className="btn filters-mobile" onClick={() => toggle(true)}>
          <SlidersHorizontal /> Filters
        </button>
        <div className="switches">
          {[
            ["", "All"],
            ["liked", "Favourites"],
            ["recent", "Recently viewed"],
          ].map(([value, text]) => (
            <button
              key={value}
              aria-pressed={filters.only === value}
              onClick={() => set({ ...filters, only: value })}
            >
              {text}
            </button>
          ))}
        </div>
      </div>
      {open ? (
        <Dialog title="Filter restaurants" onClose={() => toggle(false)}>
          {controls}
          <button className="btn primary" onClick={() => toggle(false)}>
            Show {list.length} restaurants
          </button>
        </Dialog>
      ) : (
        controls
      )}
      {list.length ? (
        <div className="shop-grid">
          {list.map((shop) => (
            <article className="kitchen-card" key={shop.id}>
              <Link to={"/restaurant/" + shop.id}>
                <div className="kitchen-cover">
                  <img src={photo(shop.menu[0].img)} alt="" loading="lazy" />
                  <span>
                    <Clock3 size={15} /> ~{est(shop, point)} min
                  </span>
                </div>
                <h3>{shop.name}</h3>
                <p>{cuisines(shop).slice(0, 3).join(" · ")}</p>
                <p>
                  {shop.address} · {distance(shop, point).toFixed(1)} km
                </p>
                <div className="row">
                  <b>From {money(minPrice(shop))}</b>
                  <small>
                    {vegetarian(shop)
                      ? "Pure veg"
                      : shop.menu.some((m) => m.veg === false)
                        ? "Includes non-veg"
                        : "Diet unspecified"}
                  </small>
                </div>
              </Link>
              <Favourite shop={shop} />
            </article>
          ))}
        </div>
      ) : (
        <p>
          {filters.only === "recent" && !recent.length
            ? "Restaurants you open will appear here."
            : "No open kitchens match these filters."}
        </p>
      )}
      <small>
        Estimates include 15 minutes for preparation plus travel at 4 minutes
        per kilometre. Live ETA follows assignment.
      </small>
    </section>
  );
}
export { defaults };
const minPrice = (s: Shop) => Math.min(...s.menu.map((d) => d.price));
const totalSold = (s: Shop) =>
  Object.values(s.popular || {}).reduce((a, b) => a + b, 0);
export function inMenu(d: Dish, f: typeof defaults) {
  return (
    (!f.cuisine || d.cuisine === f.cuisine) &&
    (!f.price ||
      (f.price === 301
        ? d.price > 30000
        : f.price === 150
          ? d.price <= 15000
          : d.price > 15000 && d.price <= 30000))
  );
}
export function filtered(
  shops: Shop[],
  q: string,
  to: Point,
  f: typeof defaults,
) {
  const liked = ids("liked.kitchens"),
    recent = ids("recent.kitchens");
  return shops
    .filter(
      (s) =>
        (!f.veg || vegetarian(s)) &&
        (!f.time || est(s, to) <= f.time) &&
        (!f.only || (f.only === "recent" ? recent : liked).includes(s.id)) &&
        s.menu.some(
          (d) =>
            inMenu(d, f) &&
            (!q ||
              matchesDish(d, q) ||
              s.name.toLowerCase().includes(q.trim().toLowerCase())),
        ),
    )
    .sort((a, b) =>
      f.only === "recent"
        ? recent.indexOf(a.id) - recent.indexOf(b.id)
        : f.sort === "cost"
          ? minPrice(a) - minPrice(b)
          : f.sort === "popular"
            ? totalSold(b) - totalSold(a)
            : distance(a, to) - distance(b, to),
    );
}
export function Banners({ choose }: { choose: (name: string) => void }) {
  return (
    <div className="campaigns">
      {[
        ["South Indian", "A southern breakfast", "dosa"],
        ["Biryani", "A feast in every layer", "biryani"],
      ].map(([q, label, img]) => (
        <button key={q} onClick={() => choose(q)}>
          <strong>{label}</strong>
          <span>
            Explore {q} <ArrowUpRight size={16} />
          </span>
          <img alt="" src={"/food/icon-" + img + ".webp"} />
        </button>
      ))}
    </div>
  );
}
