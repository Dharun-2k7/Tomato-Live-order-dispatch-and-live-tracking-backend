import { useState, useEffect } from "react";
import { Link, useParams, useNavigate } from "react-router-dom";
import { ArrowLeft, ShoppingBag, Clock3 } from "lucide-react";
import { type Dish, type Shop, type Session, useApi, money } from "./api";
import { pendingCheckout, restoreCart, type CartDraft } from "./checkout";
import { areas, matchesDish, photo, Quantity, Diet } from "./FoodMenu";
import { cuisines, est, Favourite, remember } from "./Discovery";
import { Skeleton, ErrorNote, Dialog, Empty } from "./ui";

export default function MenuPage({ session }: { session?: Session }) {
  const { id } = useParams();
  const shops = useApi<Shop[]>("/catalog", undefined, 30000);
  const shop = shops.data?.find((s) => s.id === id);
  useEffect(() => {
    if (shop) remember(shop.id);
  }, [shop]);
  if (shops.error) return <ErrorNote error={shops.error} />;
  if (shops.isLoading) return <Skeleton />;
  if (!shop)
    return (
      <Empty>
        This restaurant is unavailable.
        <Link className="link" to="/restaurants">
          Find an open kitchen
        </Link>
      </Empty>
    );
  return <Menu key={shop.id} shop={shop} session={session} />;
}
function Menu({ shop, session }: { shop: Shop; session?: Session }) {
  const go = useNavigate();
  const customer = session?.user.role === "customer" ? session.user.id : "";
  const [draft, update] = useState<CartDraft | undefined>(() =>
    restoreCart(customer),
  );
  const [switching, confirm] = useState<CartDraft>();
  const [veg, only] = useState(false),
    [search, query] = useState("");
  const [dish, customise] = useState<Dish>(),
    [note, write] = useState("");
  const point =
    draft?.location ||
    (areas.find((a) => a.name === sessionStorage.area) || areas[0]).point;
  const current = draft?.shopId === shop.id ? draft : undefined;
  const count = (m: Dish) =>
    current && Object.hasOwn(current.qty, m.name) ? current.qty[m.name] : 0;
  const total = shop.menu.reduce((sum, d) => sum + count(d) * d.price, 0);
  const filtered = shop.menu.filter(
    (d) => (!veg || d.veg) && matchesDish(d, search),
  );
  const sections = [...new Set(filtered.map((d) => d.category))];
  const suggested = [...filtered].sort(
    (a, b) => (shop.popular?.[b.name] || 0) - (shop.popular?.[a.name] || 0),
  )[0];
  const needsLogin = () => go("/login?next=menu&shop=" + shop.id);
  function commit(next: CartDraft) {
    if (Object.values(next.qty).some((n) => n > 0)) {
      sessionStorage.setItem("tomato.cart", JSON.stringify(next));
      update(next);
    } else {
      sessionStorage.removeItem("tomato.cart");
      update(undefined);
    }
    window.dispatchEvent(new Event("cart"));
    confirm(undefined);
  }
  function change(d: Dish, n: number, text?: string) {
    if (!customer) {
      needsLogin();
      return;
    }
    if (pendingCheckout(customer)) {
      go("/checkout");
      return;
    }
    const notes = { ...current?.notes };
    if (text !== undefined) notes[d.name] = text.trim();
    if (!n) delete notes[d.name];
    const next = {
      customer,
      location: point,
      shopId: shop.id,
      destination: draft?.destination || "",
      instructions: draft?.instructions,
      qty: { ...current?.qty, [d.name]: n },
      notes,
    };
    customise(undefined);
    if (draft && !current) confirm(next);
    else commit(next);
  }
  const disabled = !!session && !customer;
  return (
    <div className="detail">
      <Link className="back" to="/restaurants">
        <ArrowLeft />
        Restaurants
      </Link>
      <header className="cover">
        <img src={photo(shop.menu[0].img)} alt="" />
        <div>
          <span>{shop.name.slice(0, 1)}</span>
          <h1>{shop.name}</h1>
          <p>{cuisines(shop).join(" · ")}</p>
          <p>{shop.address}</p>
          <strong className="info">
            <Clock3 size={17} /> Estimated {est(shop, point)} min
          </strong>
        </div>
        <Favourite shop={shop} />
      </header>
      <div className="menu-search">
        <input
          type="search"
          placeholder="Search this menu"
          aria-label="Search this menu"
          value={search}
          onChange={(e) => query(e.target.value)}
        />
        <label className="check">
          <input
            type="checkbox"
            checked={veg}
            onChange={(e) => only(e.target.checked)}
          />
          Veg only
        </label>
      </div>
      <div className="full-menu">
        <aside>
          <h2>Menu</h2>
          {sections.map((s, i) => (
            <a href={"#food-" + i} key={s}>
              {s}
            </a>
          ))}
        </aside>
        <section>
          {suggested ? (
            <div className="recommended">
              <small>Recommended</small>
              <a href={"#food-" + sections.indexOf(suggested.category)}>
                {suggested.name} · {money(suggested.price)}
              </a>
            </div>
          ) : (
            <Empty>No dishes match.</Empty>
          )}
          {sections.map((s, i) => (
            <details key={s} id={"food-" + i} open>
              <summary>{s}</summary>
              {filtered
                .filter((d) => d.category === s)
                .map((d) => (
                  <article key={d.name}>
                    <div>
                      <Diet dish={d} />
                      <h3>{d.name}</h3>
                      <b>{money(d.price)}</b>
                      <p>{d.description || d.cuisine}</p>
                      {!disabled && (
                        <button
                          className="link"
                          onClick={() => {
                            customise(d);
                            write(current?.notes?.[d.name] || "");
                          }}
                        >
                          Customise
                        </button>
                      )}
                    </div>
                    <div className="portion">
                      <img loading="lazy" src={photo(d.img)} alt="" />
                      {!disabled && (
                        <Quantity
                          dish={d}
                          count={count(d)}
                          change={(n) => change(d, n)}
                        />
                      )}
                    </div>
                  </article>
                ))}
            </details>
          ))}
        </section>
      </div>
      {total > 0 && (
        <Link className="btn primary floating-bag" to="/cart">
          <ShoppingBag />
          View bag · {money(total)}
        </Link>
      )}
      {dish && (
        <Dialog title={dish.name} onClose={() => customise(undefined)}>
          <img className="detail-photo" src={photo(dish.img)} alt="" />
          <label>
            Kitchen request
            <input
              value={note}
              maxLength={120}
              placeholder="Less spicy, sauce on the side…"
              onChange={(e) => write(e.target.value)}
            />
          </label>
          <small>
            Applies to every portion. Requests depend on the kitchen.
          </small>
          <button
            className="btn primary"
            disabled={new TextEncoder().encode(note).length > 120}
            onClick={() => change(dish, count(dish) || 1, note)}
          >
            {customer
              ? count(dish)
                ? "Save request"
                : "Add to bag"
              : "Log in to order"}
          </button>
        </Dialog>
      )}
      {switching && (
        <Dialog title="Switch restaurants?" onClose={() => confirm(undefined)}>
          <p>Ordering here will clear the food in your current bag.</p>
          <button className="btn primary" onClick={() => commit(switching)}>
            Clear cart and switch
          </button>
          <button className="btn" onClick={() => confirm(undefined)}>
            Keep my cart
          </button>
        </Dialog>
      )}
    </div>
  );
}
