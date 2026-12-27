import { useEffect, useState } from "react";
import {
  AreaChart,
  Area,
  ResponsiveContainer,
  XAxis,
  Tooltip,
  YAxis,
} from "recharts";
import {
  useApi,
  title,
  money,
  type Session,
  type Row,
  type Point,
  stages,
} from "./api";
import { Heading, MapView, ErrorNote, Skeleton, Empty, Status } from "./ui";
import { Pages } from "./Customer";
type Overview = {
  total: number;
  active: number;
  delivered: number;
  cancelled: number;
  pending: number;
  assignments: number;
  expired: number;
  dispatch: number | null;
  delivery: number | null;
  routes: number;
  open_routes: number;
  rejected: number;
  online: number;
  capacity: number;
  free: number;
  points: Point[];
  distribution: Record<string, number>;
  trend: { hour: string; orders: number }[];
  events: {
    order_id: string;
    event_type: string;
    new_status: string;
    created_at: string;
  }[];
};
type Pressure = {
  classification: string;
  policy: string;
  waiting_orders: number;
  available_capacity: number;
  zone_meters: number;
};
type Delays = {
  delays: { order_id: string; classification: string; explanation: string }[];
};
function clock(s: string) {
  return new Date(s).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
  });
}
export default function Admin({ session }: { session: Session }) {
  const [filter, set] = useState(""),
    [page, turn] = useState(1),
    [q, search] = useState(""),
    [term, find] = useState("");
  const [zone, center] = useState<Point>({ lat: 12.9716, lng: 77.5946 });
  useEffect(() => {
    const t = setTimeout(() => {
      turn(1);
      find(q);
    }, 350);
    return () => clearTimeout(t);
  }, [q]);
  const stats = useApi<Overview>("/admin/overview", session, 30000);
  const pressure = useApi<Pressure>(
    "/admin/live-surge?lat=" + zone.lat + "&lng=" + zone.lng,
    session,
    15000,
  );
  const delays = useApi<Delays>("/admin/delays?limit=6", session, 30000);
  const orders = useApi<Row[]>(
    "/orders?page=" +
      page +
      "&q=" +
      encodeURIComponent(term) +
      "&status=" +
      filter,
    session,
    15000,
  );
  const d = stats.data,
    s = pressure.data;
  const metrics = d
    ? [
        ["Total orders", d.total],
        ["Active orders", d.active],
        ["Delivered", d.delivered],
        ["Cancelled", d.cancelled],
        ["Riders online", d.online],
        ["Available slots", d.free],
        ["Awaiting dispatch", d.pending],
        ["Assignments", d.assignments],
        ["Offers expired", d.expired],
        [
          "Avg. first offer",
          d.dispatch == null ? "—" : d.dispatch.toFixed(2) + " s",
        ],
        [
          "Avg. delivery",
          d.delivery == null ? "—" : (d.delivery / 60).toFixed(1) + " min",
        ],
        ["Shared routes", d.routes],
      ]
    : [];
  return (
    <>
      <Heading label="Administrator" title="Operations">
        <button
          className="btn"
          onClick={() => {
            [stats, pressure, delays, orders].forEach((r) => r.refetch());
          }}
        >
          Refresh
        </button>
      </Heading>
      <p>
        Totals include all orders, including test accounts. Delivery time runs
        from placement to delivery.
      </p>
      <ErrorNote
        error={stats.error || pressure.error || delays.error || orders.error}
      />
      {d ? (
        <div className="stack mt-6">
          <div className="panel metrics">
            {metrics.map(([label, n]) => (
              <div key={label}>
                <p>{label}</p>
                <h2>{n}</h2>
              </div>
            ))}
          </div>
          <div className="duo">
            <section className="panel pad stack">
              <h2>Orders · last 12 hours</h2>
              <div style={{ height: 228 }}>
                <ResponsiveContainer width="100%" height="100%" minWidth={0}>
                  <AreaChart
                    data={d.trend.map((t) => ({ ...t, hour: clock(t.hour) }))}
                  >
                    <XAxis
                      dataKey="hour"
                      tickLine={false}
                      axisLine={false}
                      minTickGap={22}
                      fontSize={11}
                    />
                    <YAxis
                      width={32}
                      tickLine={false}
                      axisLine={false}
                      allowDecimals={false}
                      fontSize={12}
                    />
                    <Tooltip
                      contentStyle={{
                        background: "var(--solid)",
                        borderRadius: 14,
                      }}
                    />
                    <Area
                      type="monotone"
                      dataKey="orders"
                      stroke="#ff4d3d"
                      strokeWidth={3}
                      fill="#ff4d3d"
                      fillOpacity={0.11}
                      isAnimationActive={false}
                    />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
              <div className="row">
                <strong>Rider utilization</strong>
                {d.capacity
                  ? Math.round((1 - d.free / d.capacity) * 100) + "%"
                  : "No online capacity"}
              </div>
              <progress value={d.capacity - d.free} max={d.capacity || 1} />
              <p>
                {d.open_routes} open routes · {d.rejected} rejected pairs
              </p>
            </section>
            <section className="panel pad stack">
              <div className="row">
                <h2>Fleet & surge</h2>
                {s && (
                  <Status good={s.classification === "NORMAL"}>
                    {title(s.classification)}
                  </Status>
                )}
              </div>
              <MapView points={d.points} destination={zone} onPick={center} />
              <p>
                Up to 100 online riders. Tap to sample the registered fleet
                within {s?.zone_meters} m.
              </p>
              {s && (
                <strong>
                  {s.waiting_orders} waiting · {s.available_capacity} free slots
                  · {title(s.policy)}
                </strong>
              )}
            </section>
          </div>
          <div className="kanban admin">
            <div className="panel pad stack">
              <h2>Order status</h2>
              {Object.entries(d.distribution).map(([key, n]) => (
                <div key={key}>
                  <div className="row">
                    {title(key)}
                    <b>{n}</b>
                  </div>
                  <progress value={n} max={d.total || 1} />
                </div>
              ))}
            </div>
            <div className="panel pad stack">
              <h2>Delay review</h2>
              {delays.data?.delays.map((item) => (
                <details key={item.order_id}>
                  <summary>
                    #{item.order_id.slice(0, 6)} · {title(item.classification)}
                  </summary>
                  <p>{item.explanation}</p>
                </details>
              ))}
            </div>
            <div className="panel pad stack">
              <h2>Recent activity</h2>
              {d.events.map((e, i) => (
                <div key={i} className="row">
                  <small>{clock(e.created_at)}</small>
                  {title(
                    e.event_type === "STATUS" ? e.new_status : e.event_type,
                  )}
                  <small>#{e.order_id.slice(0, 6)}</small>
                </div>
              ))}
            </div>
          </div>
          <div className="panel pad stack">
            <div className="row wrap-row">
              <h2>Order ledger</h2>
              <input
                className="short"
                aria-label="Search orders"
                placeholder="Search order ID"
                maxLength={36}
                value={q}
                onChange={(e) => search(e.target.value)}
              />
              <select
                className="short"
                aria-label="Status"
                value={filter}
                onChange={(e) => {
                  set(e.target.value);
                  turn(1);
                }}
              >
                <option value="">All statuses</option>
                {[...stages, "CANCELLED"].map((s) => (
                  <option key={s} value={s}>
                    {title(s)}
                  </option>
                ))}
              </select>
            </div>
            {orders.isLoading ? (
              <Skeleton />
            ) : !orders.data?.length ? (
              <Empty>No orders found</Empty>
            ) : (
              orders.data.slice(0, 20).map((o) => (
                <div className="row list-item wrap-row" key={o.id}>
                  <strong title={o.id}>#{o.id.slice(0, 8)}</strong>
                  <span>{o.source}</span>
                  <span>{title(o.status)}</span>
                  <span>{title(o.payment_status)}</span>
                  <b>{money(o.total)}</b>
                </div>
              ))
            )}
            <Pages
              page={page}
              more={(orders.data?.length || 0) > 20}
              turn={turn}
            />
          </div>
        </div>
      ) : (
        stats.isLoading && <Skeleton />
      )}
    </>
  );
}
