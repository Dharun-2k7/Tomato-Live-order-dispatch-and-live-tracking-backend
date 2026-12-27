import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { ArrowRight, Store, Bike, Play } from "lucide-react";
import { money, useApi, type Shop } from "./api";
import { Dialog, ErrorNote, Skeleton } from "./ui";
import FoodMenu, { areas, distance, photo, type Listing } from "./FoodMenu";
import Story, { Finder } from "./Story";
import Discovery, { Banners, defaults, filtered, inMenu } from "./Discovery";
export default function Landing({
  href,
  browse = false,
}: {
  href: string;
  browse?: boolean;
}) {
  const [params] = useSearchParams();
  const [area, set] = useState(
    () =>
      areas.find((a) => a.name === sessionStorage.area)?.name || areas[0].name,
  );
  const setArea = (name: string) => {
    sessionStorage.area = name;
    set(name);
    window.dispatchEvent(new Event("area"));
  };
  const [query, search] = useState(params.get("q") || "");
  const [filters, filter] = useState(defaults);
  const [dish, view] = useState<Listing>();
  const catalog = useApi<Shop[]>("/catalog", undefined, 30000);
  const demo = useApi<{ demo: boolean }>("/features").data?.demo;
  const point = areas.find((a) => a.name === area)!.point;
  const shops = catalog.data || [];
  const matches = filtered(shops, query, point, filters);
  const listings = matches
    .flatMap((shop) =>
      shop.menu.filter((d) => inMenu(d, filters)).map((d) => ({ ...d, shop })),
    )
    .sort(
      (a, b) =>
        (b.shop.popular?.[b.name] || 0) - (a.shop.popular?.[a.name] || 0),
    );
  const hints = [
    ...new Set(shops.flatMap((s) => [s.name, ...s.menu.map((d) => d.name)])),
  ].slice(0, 80);
  useEffect(() => {
    function sync() {
      filter((f) => ({ ...f }));
    }
    function update() {
      set(sessionStorage.area);
    }
    window.addEventListener("likes", sync);
    window.addEventListener("area", update);
    if (params.has("search"))
      document.querySelector<HTMLInputElement>("input[type=search]")?.focus();
    return () => {
      window.removeEventListener("likes", sync);
      window.removeEventListener("area", update);
    };
  }, [params]);
  function choose(q: string) {
    search(q);
    filter(defaults);
    requestAnimationFrame(() =>
      document.getElementById("kitchens")?.scrollIntoView(),
    );
  }
  const finder = <Finder {...{ query, search, area, setArea, hints }} />;
  const watch =
    href === "/customer" ? "/orders" : demo ? "/demo" : "/login?next=orders";
  const selection =
    "?" +
    new URLSearchParams({
      area,
      shop: dish?.shop?.id || "",
      dish: dish?.name || "",
    });
  return (
    <>
      {browse ? (
        <header className="discovery-heading">
          <h1>
            Explore <em>{area}.</em>
          </h1>
          {finder}
        </header>
      ) : (
        <Story query={query} area={area} watch={watch} choose={choose}>
          {finder}
        </Story>
      )}
      <div id="browse">
        {!browse && demo && (
          <div className="demo-link">
            <span>
              Follow a simulated order through the kitchen, pickup and delivery.
            </span>
            <Link className="btn compact" to="/demo">
              <Play />
              Try Live Demo
            </Link>
          </div>
        )}

        <ErrorNote error={catalog.error} />
        {catalog.isLoading ? (
          <Skeleton />
        ) : (
          <FoodMenu
            items={listings}
            title={"Food delivery in " + area}
            query={query}
            search={search}
            preview={view}
          >
            <div id="kitchens">
              {shops.length > 0 && (
                <Discovery
                  shops={shops}
                  point={point}
                  query={query}
                  filters={filters}
                  set={filter}
                />
              )}
              {browse && <Banners choose={choose} />}
              {listings.some((m) => m.shop.popular?.[m.name]) && (
                <small>Popular dishes first · Based on recent deliveries</small>
              )}
            </div>
          </FoodMenu>
        )}
      </div>
      {dish && dish.shop && (
        <Dialog title={dish.name} onClose={() => view(undefined)}>
          <img className="detail-photo" src={photo(dish.img)} alt={dish.name} />
          <div className="row">
            <h3>{dish.shop.name}</h3>
            <strong>{money(dish.price)}</strong>
          </div>
          <p>
            {dish.cuisine} · {dish.shop.address}
            <br />
            {distance(dish.shop, point).toFixed(1)} km straight-line distance
            from {area}
          </p>
          <p>{dish.description}</p>
          <Link className="link" to={"/restaurant/" + dish.shop.id}>
            View full menu
          </Link>
          {href === "/register" ? (
            <>
              <Link to={"/login" + selection} className="btn primary">
                Log in to order <ArrowRight />
              </Link>
              <Link to={"/register" + selection} className="btn">
                Create account
              </Link>
            </>
          ) : href === "/customer" ? (
            <Link to={href + selection} className="btn primary">
              Order from {dish.shop.name} <ArrowRight />
            </Link>
          ) : (
            <p>Ordering requires a customer account.</p>
          )}
        </Dialog>
      )}
      <footer className="partner-links">
        {href === "/register" && (
          <>
            <Link to="/register?role=restaurant">
              <Store /> List your restaurant
            </Link>
            <Link to="/register?role=rider">
              <Bike /> Become a delivery partner
            </Link>
          </>
        )}
        <a href="/docs">API documentation</a>
      </footer>
    </>
  );
}
