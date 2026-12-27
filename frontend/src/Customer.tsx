import { useState, useEffect } from "react";
import {
  Link,
  useNavigate,
  useLocation,
  useParams,
  useSearchParams,
} from "react-router-dom";
import {
  Check,
  ChevronDown,
  MapPin,
  Store,
  ShoppingBag,
  ArrowRight,
  ArrowLeft,
} from "lucide-react";
import {
  useApi,
  pay,
  change,
  ApiError,
  money,
  title,
  type Point,
  coords,
  type Row,
  type Shop,
  type Session,
} from "./api";
import {
  Dialog,
  Empty,
  ErrorNote,
  Fields,
  Heading,
  MapView,
  Skeleton,
  useAction,
} from "./ui";
import {
  type Attempt,
  resumeEditing,
  newAttempt,
  pendingCheckout,
  placeOrder,
  restoreCart,
} from "./checkout";
import Tracking from "./Tracking";
import Support from "./Support";

import FoodMenu, {
  menu,
  photo,
  areas,
  distance,
  FoodSearch,
  matchesDish,
  Quantity,
  type Dish,
} from "./FoodMenu";

export function summary(o: Row) {
  return (
    o.items?.map((i) => i.quantity + " × " + i.name).join(", ") ||
    "Order #" + o.id.slice(0, 8)
  );
}

function Storefront({
  session,
  checkoutEnabled,
  open,
}: {
  session: Session;
  checkoutEnabled: boolean;
  open: (id: string) => void;
}) {
  const shops = useApi<Shop[]>("/catalog");
  const [params] = useSearchParams();
  const initial =
    areas.find((a) => a.name === (params.get("area") || sessionStorage.area)) ||
    areas[0];
  const customer = session.user.id;
  const [restored] = useState(() => restoreCart(customer));
  const [destination, writeAddress] = useState(restored?.destination || "");
  const [query, search] = useState(restored ? "" : params.get("dish") || ""),
    [shopId, visit] = useState(restored?.shopId || params.get("shop") || "");
  const [qty, cart] = useState<Record<string, number>>(restored?.qty || {});
  const [location, update] = useState<Point>(
      restored?.location || initial.point,
    ),
    [draft, set] = useState<Point>(initial.point),
    [editing, edit] = useState(false);
  const [switchTo, confirmSwitch] = useState("");
  const path = useLocation().pathname;
  const go = useNavigate();
  const [checkout, review] = useState(path === "/cart" || path === "/checkout");
  const [instructions, writeInstructions] = useState(
    restored?.instructions || "",
  );
  const [notes, setNotes] = useState(restored?.notes || {});
  const addressLine = [destination.trim(), instructions.trim()]
    .filter(Boolean)
    .join(" · ");
  function closeCart() {
    review(false);
    if (path === "/cart" || path === "/checkout") go("/customer");
  }

  const action = useAction(session);
  const [uncertain, setUncertain] = useState(() => pendingCheckout(customer));
  const [notice, setNotice] = useState("");
  useEffect(() => {
    if (Object.values(qty).some((n) => n > 0)) {
      sessionStorage.setItem(
        "tomato.cart",
        JSON.stringify({
          customer,
          shopId,
          qty,
          location,
          destination,
          notes,
          instructions,
        }),
      );
    } else sessionStorage.removeItem("tomato.cart");
    window.dispatchEvent(new Event("cart"));
  }, [customer, shopId, qty, location, destination, notes, instructions]);
  const all = [...(shops.data || [])].sort(
    (a, b) => distance(a, location) - distance(b, location),
  );
  const shop = shopId ? all.find((s) => s.id === shopId) : all[0];
  const selected =
    shop?.menu.filter((m) => Object.hasOwn(qty, m.name) && qty[m.name]) || [];
  const unavailable = Object.keys(qty).filter(
    (name) => qty[name] > 0 && !shop?.menu.some((dish) => dish.name === name),
  );
  const count = Object.values(qty).reduce((sum, n) => sum + n, 0);
  const total = selected.reduce((n, m) => n + m.price * qty[m.name], 0);
  const matches = (s: string) =>
    s.toLowerCase().includes(query.trim().toLowerCase());
  const area = areas.find(
    (a) => a.point.lat === location.lat && a.point.lng === location.lng,
  );
  const foodMatch = shop?.menu.some((m) => matchesDish(m, query));
  const nearby = all.filter(
    (s) => matches(s.name) || s.menu.some((m) => matchesDish(m, query)),
  );
  function changeQuantity(m: Dish, n: number) {
    if (shop) visit(shop.id);
    cart((current) => ({ ...current, [m.name]: n }));
    if (!n)
      setNotes((current) => {
        const next = { ...current };
        delete next[m.name];
        return next;
      });
    if (count === 1 && n === 0) {
      review(false);
      if (path === "/cart" || path === "/checkout") visit("");
    }
  }
  function removeUnavailable() {
    const next = { ...qty };
    const nextNotes = { ...notes };
    for (const name of unavailable) {
      delete next[name];
      delete nextNotes[name];
    }
    cart(next);
    setNotes(nextNotes);
    setNotice("");
    if (!selected.length) review(false);
  }
  function submit(attempt: Attempt) {
    action.run(async () => {
      setNotice("");
      try {
        const created = await placeOrder(session, attempt);
        open(created.id);
      } catch (error) {
        setUncertain(pendingCheckout(customer));
        if (
          error instanceof ApiError &&
          (error.code === "MENU_CHANGED" ||
            error.code === "RESTAURANT_NOT_FOUND")
        ) {
          const fresh = await shops.refetch();
          if (!fresh.error) {
            setNotice(
              error.code === "MENU_CHANGED"
                ? "Menu updated. Your previous total was " +
                    money(attempt.body.total) +
                    "."
                : "Order unavailable. Please choose another restaurant.",
            );
          }
          return;
        }
        throw error;
      }
    });
  }
  function order() {
    if (!shop || !destination.trim() || unavailable.length || !count) return;
    const body = {
      delivery_address: addressLine,
      restaurant_id: shop.id,
      delivery_location: location,
      total,
      items: selected.map((m) => ({
        name: m.name,
        quantity: qty[m.name],
        note: Object.hasOwn(notes, m.name)
          ? notes[m.name] || undefined
          : undefined,
      })),
    };
    submit(newAttempt(customer, shop.name, body));
  }
  function address() {
    set(location);
    edit(true);
  }
  if (uncertain) {
    return (
      <section className="panel auth stack">
        <ShoppingBag />
        <h2>Order confirmation interrupted</h2>
        <p role="alert">
          Retry to open your order. If it didn’t go through, we’ll place it once
          using the details below.
        </p>
        <div className="bill">
          <strong>{uncertain.name}</strong>
          {uncertain.body.items.map((item) => (
            <p key={item.name}>
              {item.quantity} × {item.name}
            </p>
          ))}
          <p>{uncertain.body.delivery_address}</p>
          <strong>Total · {money(uncertain.body.total)}</strong>
        </div>
        {action.error instanceof ApiError && <ErrorNote error={action.error} />}
        <button
          className="btn primary"
          disabled={action.pending}
          onClick={() => submit(uncertain)}
        >
          Retry same order
        </button>
        <Link className="btn" to="/orders">
          View my orders
        </Link>
        <button
          className="link"
          disabled={action.pending}
          onClick={() => {
            resumeEditing(uncertain);
            setUncertain(undefined);
          }}
        >
          Return to bag without retrying
        </button>
      </section>
    );
  }
  if ((path === "/cart" || path === "/checkout") && !shopId)
    return (
      <Empty>
        Your bag is empty.
        <Link className="btn primary" to="/restaurants">
          Explore restaurants
        </Link>
      </Empty>
    );
  return (
    <>
      <div className="order-toolbar">
        <div className="finder">
          <button className="change-area" onClick={address}>
            <MapPin fill="currentColor" />
            <span>
              {area?.name || "Custom pin"}
              <small>{coords(location)}</small>
            </span>
            <ChevronDown />
          </button>
          <FoodSearch query={query} search={search} shops />
        </div>
        <button
          className="btn view-cart"
          disabled={!count}
          onClick={() => review(true)}
        >
          <ShoppingBag /> Cart ({count}){" "}
          {count > 0 && !unavailable.length && <span>· {money(total)}</span>}
        </button>
      </div>
      <ErrorNote error={shops.error} />
      {shops.isLoading ? (
        <Skeleton />
      ) : !shop ? (
        <Empty>
          <strong>
            {shops.error
              ? "Couldn’t load the menu."
              : shopId
                ? "This restaurant is currently unavailable."
                : "No restaurants are open yet."}
          </strong>
          {count > 0 && (
            <p>
              Your bag is saved. You can check again or choose another
              restaurant.
            </p>
          )}
          <button
            className="btn"
            disabled={shops.isFetching}
            onClick={() => shops.refetch()}
          >
            Check again
          </button>
          <Link className="btn primary" to="/restaurants">
            Explore restaurants
          </Link>
        </Empty>
      ) : (
        <>
          <section id="restaurants">
            <div className="row wrap-row restaurant-heading">
              <h1>Choose a restaurant</h1>
              <small>Open now · Sorted by straight-line distance</small>
            </div>
            <div className="shops">
              {nearby.map((s) => (
                <button
                  className={"shop " + (s.id === shop.id ? "active" : "")}
                  key={s.id}
                  onClick={() => {
                    if (count && shop.id !== s.id) {
                      confirmSwitch(s.id);
                      return;
                    }
                    visit(s.id);
                    if (!s.menu.some((m) => matchesDish(m, query))) search("");
                  }}
                  aria-pressed={s.id === shop.id}
                >
                  <img alt="" loading="lazy" src={photo(s.menu[0].img)} />
                  <div>
                    <strong>{s.name}</strong>
                    <p>
                      {distance(s, location).toFixed(1)} km · {s.address}
                    </p>
                  </div>
                  {s.id === shop.id && <Check />}
                </button>
              ))}
            </div>
            {!nearby.length && (
              <Empty>
                No matching restaurants or dishes.
                <button className="btn compact" onClick={() => search("")}>
                  Clear search
                </button>
              </Empty>
            )}
          </section>
          <Link className="link menu-link" to={"/restaurant/" + shop.id}>
            Full menu & customisation · {shop.name}
            <ArrowRight />
          </Link>
          {nearby.some((s) => s.id === shop.id) && (
            <FoodMenu
              items={shop.menu}
              shopId={shop.id}
              title={"Menu · " + shop.name}
              query={foodMatch ? query : ""}
              search={search}
              count={qty}
              change={changeQuantity}
            />
          )}
          {switchTo && (
            <Dialog
              title="Switch restaurants?"
              onClose={() => confirmSwitch("")}
            >
              <p>
                Starting an order at {all.find((s) => s.id === switchTo)?.name}{" "}
                will clear the items from {shop.name}.
              </p>
              <button
                className="btn primary"
                onClick={() => {
                  cart({});
                  setNotes({});
                  visit(switchTo);
                  confirmSwitch("");
                  search("");
                }}
              >
                Clear cart and switch
              </button>
              <button className="btn" onClick={() => confirmSwitch("")}>
                Keep my cart
              </button>
            </Dialog>
          )}
          {(path === "/cart" || path === "/checkout") && !count && (
            <Empty>
              Your bag is empty.
              <Link className="link" to="/restaurants">
                Find restaurants
              </Link>
            </Empty>
          )}
          {checkout && count > 0 && (
            <Dialog
              title={path === "/cart" ? "Your bag" : "Review order"}
              onClose={closeCart}
            >
              <div className="cart-shop">
                <Store />
                <strong>{shop.name}</strong>
              </div>
              {unavailable.length > 0 && (
                <div className="bill" role="alert">
                  <strong>No longer on the menu</strong>
                  {unavailable.map((name) => (
                    <p key={name}>
                      {qty[name]} × {name}
                    </p>
                  ))}
                  <button className="btn" onClick={removeUnavailable}>
                    Remove unavailable items
                  </button>
                </div>
              )}
              {selected.map((m) => (
                <div className="cart-line" key={m.name}>
                  <img src={photo(m.img)} alt="" />
                  <div>
                    <h3>{m.name}</h3>
                    <p>{money(m.price * qty[m.name])}</p>
                    {Object.hasOwn(notes, m.name) && (
                      <small>{notes[m.name]}</small>
                    )}
                  </div>
                  <Quantity
                    dish={m}
                    count={qty[m.name]}
                    change={(n) => changeQuantity(m, n)}
                  />
                </div>
              ))}
              {!unavailable.length && (
                <div className="bill checkout-bill">
                  {notice && (
                    <strong className="menu-notice" role="status">
                      {notice}
                    </strong>
                  )}
                  <p className="row">
                    Item subtotal <span>{money(total)}</span>
                  </p>
                  <p className="row">
                    Delivery &amp; taxes <span>₹0</span>
                  </p>
                  <strong className="row">
                    Total <span>{money(total)}</span>
                  </strong>
                </div>
              )}
              {shops.error && (
                <button className="btn" onClick={() => shops.refetch()}>
                  Retry menu refresh
                </button>
              )}
              {unavailable.length || shops.error ? (
                <Link className="link" to={"/restaurant/" + shop.id}>
                  Review menu
                </Link>
              ) : path === "/cart" ? (
                <Link className="btn primary" to="/checkout">
                  Continue to checkout <ArrowRight />
                </Link>
              ) : (
                <>
                  <label>
                    Delivery address
                    <input
                      required
                      maxLength={240}
                      placeholder="Flat, building, street and landmark"
                      value={destination}
                      onChange={(e) => writeAddress(e.target.value)}
                    />
                  </label>
                  <label>
                    Delivery instructions (optional)
                    <input
                      placeholder="Gate or floor details"
                      maxLength={100}
                      value={instructions}
                      onChange={(e) => writeInstructions(e.target.value)}
                    />
                  </label>
                  {new TextEncoder().encode(addressLine).length > 240 && (
                    <p role="alert">
                      Shorten your address or instructions to 240 bytes
                      combined.
                    </p>
                  )}
                  <p>
                    Confirm the entrance on the map.{" "}
                    {checkoutEnabled
                      ? "Test payment · No money will be charged."
                      : "Payment confirmation is required from your provider."}
                  </p>
                  <button className="btn" onClick={address}>
                    <MapPin /> Deliver to {area?.name || coords(location)}
                  </button>
                  <ErrorNote error={action.error} />
                  <button
                    className="btn primary"
                    disabled={
                      action.pending ||
                      shops.isFetching ||
                      !destination.trim() ||
                      new TextEncoder().encode(addressLine).length > 240
                    }
                    onClick={order}
                  >
                    Place order · {money(total)}
                    <ArrowRight />
                  </button>
                </>
              )}
            </Dialog>
          )}
        </>
      )}
      {editing && (
        <Dialog title="Delivery location" onClose={() => edit(false)}>
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              update(draft);
              edit(false);
            }}
          >
            <p>Tap the map or enter coordinates.</p>
            <MapView
              destination={
                Number.isFinite(draft.lat) &&
                Number.isFinite(draft.lng) &&
                Math.abs(draft.lat) <= 90 &&
                Math.abs(draft.lng) <= 180
                  ? draft
                  : undefined
              }
              onPick={set}
            />
            <Fields point={draft} set={set} />
            <button className="btn primary">Use location</button>
          </form>
        </Dialog>
      )}
    </>
  );
}

export default function Customer({ session }: { session: Session }) {
  const { id } = useParams();
  const go = useNavigate();
  const open = (order: string) => go("/customer/orders/" + order);
  const path = useLocation().pathname;
  const [tab, show] = useState(path === "/orders" ? "My orders" : "Menu"),
    [page, turn] = useState(1);
  const onOrders = tab === "My orders";
  const orders = useApi<Row[]>(
    "/orders?page=" + (id ? 1 : page) + (id ? "&q=" + id : ""),
    session,
    id || onOrders ? 8000 : false,
  );
  const features = useApi<{ mock_checkout: boolean }>("/features");
  const action = useAction(session);
  const rows = orders.data || [];
  const row = rows.find((o) => o.id === id);
  const checkoutEnabled = !!features.data?.mock_checkout;
  return (
    <>
      <ErrorNote error={orders.error || features.error} />
      {id ? (
        <>
          <Link className="back" to="/customer">
            <ArrowLeft />
            Customer
          </Link>
          {orders.isLoading ? (
            <Skeleton />
          ) : row ? (
            <>
              <Heading
                label={"Order #" + row.id.slice(0, 8)}
                title={summary(row)}
              >
                <strong>{money(row.total)}</strong>
              </Heading>
              <div className="order-address">
                <strong>{row.restaurant_name}</strong>
                <p>{row.delivery_address}</p>
              </div>
              <Tracking
                row={row}
                session={session}
                controls={(status) => (
                  <>
                    <ErrorNote error={action.error} />
                    {row.payment_status === "PENDING" &&
                      status === "PLACED" &&
                      (checkoutEnabled && row.restaurant_name ? (
                        <>
                          {" "}
                          <p>Test payment · No money will be charged.</p>
                          <button
                            className="btn primary"
                            disabled={action.pending}
                            onClick={() =>
                              action.run(() => pay(session, row.id))
                            }
                          >
                            Confirm payment · {money(row.total)}
                          </button>
                        </>
                      ) : (
                        <p>Waiting for the payment provider.</p>
                      ))}
                    {["PLACED", "ACCEPTED"].includes(status) && (
                      <button
                        className="btn"
                        disabled={action.pending}
                        onClick={() =>
                          action.run(() => change(session, row.id, "CANCELLED"))
                        }
                      >
                        Cancel order
                      </button>
                    )}
                  </>
                )}
              />
            </>
          ) : (
            <Empty>Order unavailable for this account.</Empty>
          )}
        </>
      ) : (
        <>
          <div className="tabs order-tabs">
            {["Menu", "My orders"].map((t) => (
              <button
                key={t}
                onClick={() => show(t)}
                className={tab === t ? "active" : ""}
              >
                {t}
              </button>
            ))}
          </div>
          {!onOrders &&
            path === "/customer" &&
            rows
              .filter(
                (o) => o.status !== "CANCELLED" && o.status !== "DELIVERED",
              )
              .slice(0, 3)
              .map((o) => (
                <button
                  className="row panel resume-order"
                  key={o.id}
                  onClick={() => open(o.id)}
                >
                  <strong>{o.restaurant_name || summary(o)}</strong>
                  <span>
                    {o.payment_status === "PENDING"
                      ? "Complete payment"
                      : title(o.status)}{" "}
                    →
                  </span>
                </button>
              ))}
          <div hidden={onOrders}>
            <Storefront
              session={session}
              checkoutEnabled={checkoutEnabled}
              open={open}
            />
          </div>
          {onOrders && (
            <>
              <Heading label="Customer" title="My orders" />
              {orders.isLoading ? (
                <Skeleton />
              ) : !rows.length ? (
                <Empty>No orders yet.</Empty>
              ) : (
                <div className="panel pad stack history">
                  {rows.slice(0, 20).map((o) => (
                    <button
                      key={o.id}
                      className="row list-item text-left"
                      onClick={() => open(o.id)}
                    >
                      <div className="past-order">
                        {menu
                          .filter((m) => o.items?.[0]?.name === m.name)
                          .map((m) => (
                            <img key={m.img} alt="" src={photo(m.img)} />
                          ))}
                        <div>
                          <strong>{o.restaurant_name || "Order"}</strong>
                          <p>{summary(o)}</p>
                          <p>
                            {new Date(o.created_at).toLocaleString()} ·{" "}
                            {money(o.total)}
                          </p>
                        </div>
                      </div>
                      <b>{title(o.status)}</b>
                    </button>
                  ))}
                  <Pages page={page} turn={turn} more={rows.length > 20} />
                </div>
              )}
            </>
          )}
        </>
      )}
      <Support session={session} rows={rows} id={id} />
    </>
  );
}
export function Pages({
  page,
  turn,
  more,
}: {
  page: number;
  turn: (p: number) => void;
  more: boolean;
}) {
  return (
    <div className="row">
      <button
        className="btn compact"
        disabled={page <= 1}
        onClick={() => turn(page - 1)}
      >
        Previous
      </button>
      <span>Page {page}</span>
      <button
        className="btn compact"
        disabled={!more}
        onClick={() => turn(page + 1)}
      >
        Next
      </button>
    </div>
  );
}
