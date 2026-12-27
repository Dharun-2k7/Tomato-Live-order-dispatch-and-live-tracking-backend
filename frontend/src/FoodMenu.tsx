import { useEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpDown,
  Heart,
  Minus,
  Plus,
  Search,
  X,
} from "lucide-react";
import { home, money, type Dish, type Shop, type Point } from "./api";
import { Empty } from "./ui";

// Restaurant owners can start with these dishes and edit or remove them before publishing.
import templates from "./dishes.json";
export const menu: Dish[] = templates;
export function photo(key: string) {
  return (
    "/food/" +
    (menu.slice(11).some((d) => d.img === key) ? "icon-" : "") +
    key +
    ".webp"
  );
}
export function Diet({ dish }: { dish: Dish }) {
  return dish.veg === undefined ? null : (
    <span
      title={dish.veg ? "Vegetarian" : "Non-vegetarian"}
      aria-label={dish.veg ? "Vegetarian" : "Non-vegetarian"}
      className={"diet " + (dish.veg ? "veg" : "")}
    />
  );
}
export type { Dish } from "./api";
export type Listing = Dish & { shop?: Shop };
export function distance(shop: Shop, to: Point) {
  const lat = ((shop.lat - to.lat) * Math.PI) / 180;
  const lng = ((shop.lng - to.lng) * Math.PI) / 180;
  const a =
    Math.sin(lat / 2) ** 2 +
    Math.cos((shop.lat * Math.PI) / 180) *
      Math.cos((to.lat * Math.PI) / 180) *
      Math.sin(lng / 2) ** 2;
  return 12742 * Math.asin(Math.sqrt(Math.min(1, a)));
}
function savedKey(dish: Listing, shopId: string) {
  return (dish.shop?.id || shopId) + ":" + encodeURIComponent(dish.name);
}
export const areas = [
  { name: "Indiranagar", point: home },
  { name: "Koramangala", point: { lat: 12.9352, lng: 77.6245 } },
  { name: "Domlur", point: { lat: 12.961, lng: 77.6387 } },
  { name: "MG Road", point: { lat: 12.9756, lng: 77.6067 } },
];

export function matchesDish(m: Dish, query: string) {
  return [m.name, m.cuisine, m.category].some((s) =>
    s.toLowerCase().includes(query.trim().toLowerCase()),
  );
}

export function FoodSearch({
  query,
  search,
  shops = false,
}: {
  query: string;
  search: (text: string) => void;
  shops?: boolean;
}) {
  const placeholder = "Search food or places";
  return (
    <form
      className="dish-search"
      role="search"
      onSubmit={(e) => {
        e.preventDefault();
        document
          .getElementById(
            shops && (!query || !menu.some((m) => matchesDish(m, query)))
              ? "restaurants"
              : "dishes",
          )
          ?.scrollIntoView({ block: "start" });
      }}
    >
      <Search aria-hidden="true" />
      <input
        type="search"
        aria-label={placeholder}
        placeholder={placeholder}
        value={query}
        onChange={(e) => search(e.target.value)}
      />
      <button aria-label="Search menu" type="submit">
        <ArrowRight />
      </button>
    </form>
  );
}

export function Quantity({
  dish,
  count,
  change,
}: {
  dish: Dish;
  count: number;
  change: (n: number) => void;
}) {
  return (
    <div className="quantity">
      {count > 0 && (
        <>
          <button
            aria-label={"Remove " + dish.name}
            onClick={() => change(count - 1)}
          >
            <Minus />
          </button>
          <strong key={count} className="qty-pop">
            {count}
          </strong>
        </>
      )}
      <button
        className={count ? "" : "add-dish"}
        aria-label={"Add " + dish.name}
        disabled={count >= 99}
        onClick={() => change(count + 1)}
      >
        {!count && "ADD"}
        <Plus />
      </button>
    </div>
  );
}

export function Categories({
  active,
  choices,
  choose,
}: {
  choices: Dish[];
  active: string;
  choose: (key: string) => void;
}) {
  const categories = [...new Map(choices.map((d) => [d.category, d])).values()];
  const rail = useRef<HTMLDivElement>(null);
  const [scrollable, scroll] = useState(false);
  useEffect(() => {
    const list = rail.current;
    if (!list) return;
    const observer = new ResizeObserver(() =>
      scroll(list.scrollWidth > list.clientWidth + 2),
    );
    observer.observe(list);
    return () => observer.disconnect();
  }, [categories.length]);
  function move(direction: number) {
    const list = rail.current;
    if (!list) return;
    const end = list.scrollWidth - list.clientWidth;
    let next = list.scrollLeft + direction * list.clientWidth * 0.75;
    if (direction === 1 && list.scrollLeft >= end - 2) next = 0;
    if (direction === -1 && list.scrollLeft <= 2) next = end;
    list.scrollTo({ left: next });
  }
  return (
    <section className="cravings" aria-label="Food categories">
      <div className="row">
        <h2>What’s on your mind?</h2>
        <div className="rail-controls" hidden={!scrollable}>
          <button
            className="icon"
            aria-label="Previous categories"
            onClick={() => move(-1)}
          >
            <ArrowLeft />
          </button>
          <button
            className="icon"
            aria-label="Next categories"
            onClick={() => move(1)}
          >
            <ArrowRight />
          </button>
        </div>
      </div>
      <div className="category-rail" ref={rail}>
        {categories.map((m) => (
          <button
            key={m.category}
            aria-pressed={active === m.category}
            onClick={() => choose(m.category)}
          >
            <img
              alt=""
              loading="lazy"
              className={
                ["salad", "sushi"].includes(m.img) ? "round-photo" : ""
              }
              src={
                "/food/" +
                (["salad", "sushi"].includes(m.img) ? "" : "icon-") +
                m.img +
                ".webp"
              }
            />
            {m.category}
          </button>
        ))}
      </div>
    </section>
  );
}

export default function FoodMenu({
  query,
  search,
  title,
  items,
  shopId = "",
  preview,
  children,
  count,
  change,
}: {
  query: string;
  search: (q: string) => void;
  title: string;
  items: Listing[];
  shopId?: string;
  children?: React.ReactNode;
  preview?: (m: Listing) => void;
  count?: Record<string, number>;
  change?: (m: Dish, n: number) => void;
}) {
  const [sort, order] = useState("");
  const [budget, limit] = useState(false);
  const [savedOnly, filter] = useState(false);
  const [saved, save] = useState(
    () =>
      new Set(
        (localStorage.getItem("tomato.savedDishes") || "")
          .split(",")
          .filter(Boolean),
      ),
  );
  function favourite(m: Listing) {
    const next = new Set(saved);
    if (next.has(savedKey(m, shopId))) next.delete(savedKey(m, shopId));
    else next.add(savedKey(m, shopId));
    save(next);
    localStorage.setItem("tomato.savedDishes", [...next].join(","));
  }
  function clear() {
    search("");
    limit(false);
    filter(false);
  }
  const dishes = items.filter(
    (m) =>
      (matchesDish(m, query) ||
        m.shop?.name.toLowerCase().includes(query.toLowerCase().trim())) &&
      (!budget || m.price < 30000) &&
      (!savedOnly || saved.has(savedKey(m, shopId))),
  );
  if (sort)
    dishes.sort((a, b) =>
      sort === "low" ? a.price - b.price : b.price - a.price,
    );

  return (
    <>
      <Categories
        choices={preview ? [...menu, ...items] : items.length ? items : menu}
        active={query}
        choose={(key) => {
          limit(false);
          filter(false);
          search(key === query ? "" : key);
          document
            .getElementById(preview ? "kitchens" : "dishes")
            ?.scrollIntoView({ block: "start" });
        }}
      />
      {children}
      <section id="dishes" className="dish-section">
        <div className="row wrap-row dish-heading">
          <div className="dish-title">
            <h2>{title}</h2>
          </div>
          <div className="dish-tools" hidden={!items.length}>
            <button aria-pressed={budget} onClick={() => limit(!budget)}>
              Under ₹300
            </button>
            <button aria-pressed={savedOnly} onClick={() => filter(!savedOnly)}>
              <Heart fill={savedOnly ? "currentColor" : "none"} />
              Saved
            </button>
            <label>
              <ArrowUpDown />
              <select
                aria-label="Sort dishes"
                value={sort}
                onChange={(e) => order(e.target.value)}
              >
                <option value="">Sort by</option>
                <option value="low">Price ↑</option>
                <option value="high">Price ↓</option>
              </select>
            </label>
          </div>
        </div>
        {query && (
          <button className="clear-query" onClick={clear}>
            {query}
            <X size={14} />
          </button>
        )}
        <div className="food-grid">
          {dishes.map((m) => (
            <article key={savedKey(m, shopId)} className="dish-card">
              <div className="dish-cover">
                <img src={photo(m.img)} alt="" loading="lazy" />
                <button
                  className="save-dish icon"
                  onClick={() => favourite(m)}
                  aria-label={"Save " + m.name}
                  aria-pressed={saved.has(savedKey(m, shopId))}
                >
                  <Heart
                    fill={
                      saved.has(savedKey(m, shopId)) ? "currentColor" : "none"
                    }
                  />
                </button>
              </div>
              <div className="dish-details">
                <div>
                  <h3>
                    {preview ? (
                      <button className="open-dish" onClick={() => preview(m)}>
                        {m.name}
                      </button>
                    ) : (
                      m.name
                    )}
                  </h3>
                  <p>
                    <Diet dish={m} /> {m.shop?.name || m.cuisine}
                  </p>
                </div>
                {change && (
                  <Quantity
                    dish={m}
                    count={
                      count && Object.hasOwn(count, m.name) ? count[m.name] : 0
                    }
                    change={(n) => change(m, n)}
                  />
                )}
                <strong>{money(m.price)}</strong>
              </div>
            </article>
          ))}
        </div>
        {items.length === 0 && (
          <Empty>
            <strong>No menus available</strong>Menus appear here when a
            restaurant is open and matches your search.
          </Empty>
        )}
        {items.length > 0 && !dishes.length && (
          <Empty>
            {savedOnly && !saved.size
              ? "Tap the heart on a dish to save it on this device."
              : "No dishes match these filters."}
            <button className="btn compact" onClick={clear}>
              Show all dishes
            </button>
          </Empty>
        )}
      </section>
    </>
  );
}
