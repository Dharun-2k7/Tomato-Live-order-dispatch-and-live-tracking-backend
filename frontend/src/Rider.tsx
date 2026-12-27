import { useEffect, useState } from "react";
import { Navigation, Radio, Power } from "lucide-react";
import {
  useApi,
  coords,
  change,
  request,
  title,
  type Session,
  type Activity,
  type Route,
  type Offer,
  type Row,
} from "./api";
import {
  Address,
  Empty,
  ErrorNote,
  Heading,
  MapView,
  Skeleton,
  Status,
  useAction,
} from "./ui";
import { summary } from "./Customer";
function usePings(session: Session, mode: string) {
  const [error, fail] = useState<unknown>();
  useEffect(() => {
    if (!mode) return;
    const stop = new AbortController();
    let pending = false;
    function send(p: { lat: number; lng: number }) {
      if (stop.signal.aborted) return;
      request(
        "/riders/" + session.user.id + "/location",
        session.token,
        p,
        stop.signal,
      )
        .then(() => fail(null))
        .catch((e) => {
          if (!stop.signal.aborted) fail(e);
        })
        .finally(() => {
          pending = false;
        });
    }
    function ping() {
      if (pending) return;
      pending = true;
      if (!navigator.geolocation) {
        fail("Location unavailable. Open this page over HTTPS and enable GPS.");
        return;
      }
      navigator.geolocation.getCurrentPosition(
        (p) => send({ lat: p.coords.latitude, lng: p.coords.longitude }),
        (e) => {
          if (!stop.signal.aborted) {
            fail(e.message);
            pending = e.code === 1;
          }
        },
        { timeout: 4500, maximumAge: 0 },
      );
    }
    ping();
    const id = setInterval(ping, 5000);
    return () => {
      stop.abort();
      clearInterval(id);
    };
  }, [mode, session]);
  return error;
}
export function Countdown({
  expires,
  now,
  at,
}: {
  expires: string;
  now: string;
  at: number;
}) {
  const [tick, set] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => set(Date.now()), 250);
    return () => clearInterval(timer);
  }, []);
  const left = Math.max(
    0,
    Math.ceil(
      (Date.parse(expires) - Date.parse(now) - Math.max(0, tick - at)) / 1000,
    ),
  );
  return (
    <strong className="accent">{left ? left + "s left" : "Expired"}</strong>
  );
}
export default function Rider({ session }: { session: Session }) {
  const path = "/riders/" + session.user.id;
  const [mode, set] = useState("");
  const error = usePings(session, mode);
  const inbox = useApi<{ offers: Offer[] }>(path + "/offers", session, 3000);
  const activity = useApi<Activity>(path + "/activity", session, 3000);
  const route = useApi<Route>(path + "/route", session, 6000);
  const active = useApi<Row[]>("/orders?status=ACTIVE", session, 5000);
  const action = useAction(session);
  const a = activity.data;
  const hasOffers = !!a?.offers.length;
  const [clock, tick] = useState(Date.now());
  useEffect(() => {
    if (!hasOffers) return;
    const timer = setInterval(() => tick(Date.now()), 250);
    return () => clearInterval(timer);
  }, [hasOffers]);
  const rows = active.data || [];
  const stops = route.data?.stops || [];
  const current = rows.find((o) => o.id === stops[0]?.order_id) || rows[0];
  return (
    <>
      <Heading title="Rider station" label="Delivery partner">
        <Status good={!!a?.online}>{a?.online ? "Online" : "Offline"}</Status>
      </Heading>
      <ErrorNote
        error={
          activity.error ||
          active.error ||
          inbox.error ||
          route.error ||
          action.error ||
          error
        }
      />
      {!a ? (
        <Skeleton />
      ) : (
        <div className="board">
          <section className="panel pad stack">
            <div className="row">
              <h2>{mode ? "Device location" : "Location sharing off"}</h2>
              <Radio />
            </div>
            <MapView
              rider={a.position}
              pickup={current?.pickup || a.offers[0]?.pickup}
              destination={current?.destination}
            />
            <p>
              {a.position
                ? "Latest · " + coords(a.position)
                : "No heartbeat yet"}
              {!mode ? " · Offline 60s after last ping" : ""}
            </p>
            <div className="flex gap-2 flex-wrap">
              {mode ? (
                <button className="btn" onClick={() => set("")}>
                  <Power />
                  Stop sharing
                </button>
              ) : (
                <>
                  <button className="btn primary" onClick={() => set("device")}>
                    <Navigation />
                    Share GPS
                  </button>
                </>
              )}
            </div>
          </section>
          <div className="stack">
            <div className="panel pad stack">
              <div className="row">
                <h2>Capacity</h2>
                <b>
                  {a.active + a.reserved} / {a.capacity}
                </b>
              </div>
              <progress value={a.active + a.reserved} max={a.capacity} />
              <p>
                {a.active} active · {a.reserved} reserved ·{" "}
                {a.capacity - a.active - a.reserved} free
              </p>
            </div>
            <h2>Incoming offers</h2>
            {!a.offers.length && <Empty>Waiting for dispatch</Empty>}
            {a.offers.map((f) => (
              <article className="panel pad stack" key={f.offer_id}>
                <div className="row">
                  #{f.order_id.slice(0, 8)}
                  <Countdown
                    expires={f.expires_at}
                    now={a.now}
                    at={activity.dataUpdatedAt}
                  />
                </div>
                <strong>{f.restaurant_name}</strong>
                <p>{f.pickup_address}</p>Pickup <Address point={f.pickup} />
                <button
                  className="btn primary"
                  disabled={
                    action.pending ||
                    !inbox.data?.offers.some(
                      (o) => o.offer_id === f.offer_id,
                    ) ||
                    Date.parse(f.expires_at) <=
                      Date.parse(a.now) +
                        Math.max(0, clock - activity.dataUpdatedAt)
                  }
                  onClick={() =>
                    action.run(() =>
                      request(
                        path + "/offers/" + f.offer_id + "/accept",
                        session.token,
                        {},
                      ),
                    )
                  }
                >
                  Accept offer
                </button>
              </article>
            ))}
            {stops.length > 0 && (
              <div className="panel pad stack">
                <h2>Shared route</h2>
                {stops.map((s, i) => (
                  <div key={i}>
                    {i + 1}. {s.kind === "PICKED_UP" ? "Pickup" : "Deliver"} · #
                    {s.order_id.slice(0, 8)}
                  </div>
                ))}
                <p>
                  Version {route.data?.version} · +{route.data?.detour_seconds}s
                  planned detour
                </p>
              </div>
            )}
            <h2>Active deliveries</h2>
            {!rows.length && <p>No assigned orders.</p>}
            {rows.map((o) => (
              <div key={o.id} className="panel pad stack">
                <strong>
                  #{o.id.slice(0, 8)} · {summary(o)}
                </strong>
                <small>{title(o.status)}</small>
                <strong>{o.restaurant_name}</strong>
                <p>{o.pickup_address}</p>
                <p>Pickup · {coords(o.pickup)}</p>
                <p>{o.delivery_address}</p>
                <p>Drop · {coords(o.destination)}</p>
                <button
                  className="btn primary"
                  disabled={action.pending}
                  onClick={() =>
                    action.run(() =>
                      change(
                        session,
                        o.id,
                        o.status === "READY" ? "PICKED_UP" : "DELIVERED",
                      ),
                    )
                  }
                >
                  {o.status === "READY" ? "Mark picked up" : "Mark delivered"}
                </button>
              </div>
            ))}
          </div>
        </div>
      )}
    </>
  );
}
