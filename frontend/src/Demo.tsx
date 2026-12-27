import { useEffect, useState, useRef } from "react";
import { Link } from "react-router-dom";
import { Check, Play, Bike, ShoppingBag, ChefHat } from "lucide-react";
import {
  useApi,
  useStream,
  change,
  home,
  kitchen,
  money,
  request,
  type Order,
  type Session,
  type Offer,
  type Activity,
  title,
} from "./api";
import { menu, photo } from "./FoodMenu";
import { ErrorNote, Skeleton } from "./ui";
import { Trip } from "./Tracking";

type Role = "customer" | "restaurant" | "rider";
type Actors = Record<Role, { id: string; token: string }>;
const steps = [
  "Food selected",
  "Order placed",
  "Mock payment verified",
  "Restaurant accepted",
  "Preparing food",
  "Ready for pickup",
  "River dispatched offer",
  "Rider received offer",
  "Offer accepted",
  "Rider at restaurant",
  "Food picked up",
  "Delivered",
];
const options = [menu[1], menu[0], menu[2]];
function wait(ms: number, signal: AbortSignal) {
  return new Promise<void>((done, reject) => {
    const abort = () => {
      clearTimeout(timer);
      reject(signal.reason);
    };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", abort);
      done();
    }, ms);
    if (signal.aborted) abort();
    else signal.addEventListener("abort", abort, { once: true });
  });
}
export default function Demo() {
  const flags = useApi<{ demo: boolean }>("/features");
  const [choice, choose] = useState(0),
    [step, mark] = useState(-1),
    [role, switchTo] = useState<Role>("customer");
  const [courier, setCourier] = useState<Session>();
  const riderInfo = useApi<Activity>(
    "/riders/" + courier?.user.id + "/activity",
    courier,
    2500,
    !!courier && role === "rider" && step < 11,
  );
  const [buyer, setBuyer] = useState<Session>(),
    [order, save] = useState<Order>();
  const [offer, show] = useState<Offer>(),
    [error, fail] = useState<unknown>();
  const { live, connection } = useStream(buyer?.token || "", order?.id);
  const run = useRef<AbortController | null>(null);
  useEffect(() => () => run.current?.abort(), []);
  const dish = options[choice];
  async function start() {
    if (run.current) return;
    const ctl = new AbortController(),
      signal = ctl.signal;
    run.current = ctl;
    mark(0);
    fail(undefined);
    const pause = (ms = 1100) => wait(ms, signal);
    try {
      const actors = await request<Actors>(
        "/demo/sessions",
        undefined,
        {},
        signal,
      );
      const as = (role: Role): Session => ({
        token: actors[role].token,
        user: { role, id: actors[role].id },
      });
      const customer = as("customer"),
        shop = as("restaurant"),
        rider = as("rider");
      setBuyer(customer);
      setCourier(rider);
      const path = "/riders/" + rider.user.id;
      const ping = (t: number) =>
        request(
          path + "/location",
          rider.token,
          {
            lat: kitchen.lat + t * (home.lat - kitchen.lat),
            lng: kitchen.lng + t * (home.lng - kitchen.lng),
          },
          signal,
        );
      const created = await request<Order>(
        "/orders",
        customer.token,
        {
          restaurant_id: shop.user.id,
          delivery_location: home,
          total: dish.price,
          items: [{ name: dish.name, quantity: 1 }],
        },
        signal,
        crypto.randomUUID(),
      );
      save(created);
      mark(1);
      await pause();
      save(
        await request<Order>(
          "/demo/orders/" + created.id + "/pay",
          customer.token,
          {},
          signal,
        ),
      );
      mark(2);
      await pause();
      save(await change(shop, created.id, "ACCEPTED", signal));
      mark(3);
      await pause();
      mark(4);
      await ping(-0.2);
      await pause(1850);
      save(await change(shop, created.id, "READY", signal));
      mark(5);
      // Only an offer returned by the authenticated inbox permits acceptance.
      let pending: Offer | undefined;
      for (let attempt = 0; attempt < 24 && !pending; attempt++) {
        await pause(1000);
        const inbox = await request<{ offers: Offer[] }>(
          path + "/offers",
          rider.token,
          undefined,
          signal,
        );
        pending = inbox.offers.find((o) => o.order_id === created.id);
      }
      if (!pending)
        throw Error("The dispatch queue did not return an offer in time.");
      mark(6);
      await pause(650);
      show(pending);
      mark(7);
      await pause();
      await request(
        path + "/offers/" + pending.offer_id + "/accept",
        rider.token,
        {},
        signal,
      );
      mark(8);
      await pause();
      await ping(0);
      mark(9);
      await pause();
      save(await change(rider, created.id, "PICKED_UP", signal));
      mark(10);
      for (let i = 1; i <= 5; i++) {
        await pause(2150);
        await ping(i / 5);
      }
      await pause(1300);
      save(await change(rider, created.id, "DELIVERED", signal));
      mark(11);
    } catch (e) {
      if (!signal.aborted) fail(e);
    }
  }
  if (flags.isLoading) return <Skeleton />;
  if (!flags.data?.demo)
    return (
      <div className="auth stack panel">
        <h1>Delivery tour unavailable</h1>
        <ErrorNote error={flags.error} />
        <Link className="btn" to="/restaurants">
          Explore food
        </Link>
      </div>
    );
  return (
    <section className="tour">
      <header className="heading">
        <small>Simulated delivery · Private session · No charge</small>
        <h1>Follow a delivery</h1>
      </header>
      <div className="board">
        <div className="stack">
          {step < 0 ? (
            <>
              <h2>Pick a favourite</h2>
              <div className="choices">
                {options.map((d, i) => (
                  <button
                    key={d.name}
                    aria-pressed={choice === i}
                    onClick={() => choose(i)}
                  >
                    <img src={photo(d.img)} alt="" />
                    {d.name}
                    <b>{money(d.price)}</b>
                  </button>
                ))}
              </div>
              <button className="btn primary" onClick={start}>
                <Play />
                Try Live Demo
              </button>
              <p>
                One order runs automatically through a private kitchen and
                rider. Keep this tab open. GPS pings and payment are simulated.
              </p>
            </>
          ) : (
            <>
              <div className="switches">
                {(["customer", "restaurant", "rider"] as const).map((r, i) => {
                  const Icon = [ShoppingBag, ChefHat, Bike][i];
                  return (
                    <button
                      key={r}
                      aria-pressed={r === role}
                      onClick={() => switchTo(r)}
                    >
                      <Icon size={16} />
                      {title(r)}
                    </button>
                  );
                })}
              </div>
              <div className="row tour-detail">
                <img src={photo(dish.img)} alt="" />
                <div>
                  <strong>
                    {dish.name} · {money(dish.price)}
                  </strong>
                  <p>
                    {role === "customer"
                      ? order?.payment_status
                      : role === "restaurant"
                        ? order?.status
                        : offer
                          ? "Offer #" +
                            offer.offer_id.slice(0, 8) +
                            (step >= 8 ? " · Accepted" : "")
                          : "Waiting for dispatch"}
                  </p>
                </div>
                <b>{steps[step]}</b>
              </div>
              {role === "rider" && riderInfo.data && step < 11 && (
                <div className="row panel pad">
                  <b>{riderInfo.data.online ? "Online" : "Offline"}</b>
                  <small>
                    On delivery · {riderInfo.data.active}/
                    {riderInfo.data.capacity}
                  </small>
                  <small>Reserved · {riderInfo.data.reserved}</small>
                </div>
              )}
              {role === "restaurant" && order && (
                <div className="panel pad">
                  <div className="row">
                    <strong>Kitchen ticket #{order.id.slice(0, 8)}</strong>
                    <b>{title(order.status)}</b>
                  </div>
                  <p>
                    1 × {dish.name} · {title(order.payment_status)} ·{" "}
                    {live?.rider_id
                      ? "Rider #" + live.rider_id.slice(0, 8)
                      : "Awaiting rider"}
                  </p>
                </div>
              )}
              {role === "customer" && order && (
                <div className="row">
                  <strong>Order #{order.id.slice(0, 8)}</strong>
                  <small>{title(live?.status || order.status)}</small>
                </div>
              )}
              {order && (
                <Trip
                  row={{
                    pickup: kitchen,
                    destination: home,
                    status: order.status,
                  }}
                  live={live}
                  connection={connection}
                />
              )}
              {role === "rider" && (
                <p>
                  {live?.location
                    ? "GPS received · " +
                      live.location.lat.toFixed(4) +
                      ", " +
                      live.location.lng.toFixed(4)
                    : "Awaiting rider coordinates"}
                </p>
              )}
              {role === "rider" && <ErrorNote error={riderInfo.error} />}
            </>
          )}
          <ErrorNote error={error} />
          {(!!error || step === 11) && (
            <button className="btn" onClick={() => location.reload()}>
              New private session
            </button>
          )}
        </div>
        <ol className="panel pad tour-list">
          {steps.map((label, i) => (
            <li
              key={i}
              className={i <= step ? "done" : ""}
              aria-current={i === step ? "step" : undefined}
            >
              <span>{i <= step ? <Check size={16} /> : i + 1}</span>
              {label}
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}
