import KitchenMenu from "./KitchenMenu";
import { useState } from "react";
import { change, money, title, useApi, type Row, type Session } from "./api";
import {
  Address,
  Empty,
  ErrorNote,
  Heading,
  Skeleton,
  Status,
  useAction,
} from "./ui";
import { summary, Pages } from "./Customer";
const columns = [
  ["New", "PLACED"],
  ["Preparing", "ACCEPTED"],
  ["Ready", "READY", "PICKED_UP"],
  ["Completed", "DELIVERED", "CANCELLED"],
];
export function Ticket({
  o,
  session,
  refresh,
}: {
  o: Row;
  session: Session;
  refresh?: () => void;
}) {
  const { pending, run, error } = useAction(session);
  const next =
    o.status === "PLACED" ? "ACCEPTED" : o.status === "ACCEPTED" ? "READY" : "";
  function act(status: string) {
    run(async () => {
      await change(session, o.id, status);
      refresh?.();
    });
  }
  return (
    <article className="panel ticket stack">
      <div className="row">
        <small>#{o.id.slice(0, 8)}</small>
        <Status good={o.payment_status === "PAID"}>
          {title(o.payment_status)}
        </Status>
      </div>
      <strong>{summary(o)}</strong>
      {o.items
        ?.filter((i) => i.note)
        .map((i) => (
          <p key={i.name}>
            <b>{i.name}</b> · {i.note}
          </p>
        ))}
      <div className="row">
        <b>{money(o.total)}</b>
        <small>{title(o.status)}</small>
      </div>
      <p>
        {o.rider_id
          ? "Rider #" + o.rider_id.slice(0, 6)
          : o.status === "READY"
            ? "Looking for a rider"
            : "No rider assigned"}
      </p>
      <details>
        <summary>Order details</summary>
        <p>{new Date(o.created_at).toLocaleString()}</p>
        <Address point={o.destination} />
        <p>{o.id}</p>
      </details>
      <ErrorNote error={error} />
      {next && (
        <button
          className="btn primary"
          disabled={pending || o.payment_status !== "PAID"}
          onClick={() => act(next)}
        >
          {next === "READY"
            ? "Mark ready"
            : o.payment_status === "PAID"
              ? "Accept order"
              : "Awaiting payment"}
        </button>
      )}
      {["PLACED", "ACCEPTED", "READY"].includes(o.status) && (
        <button
          className="link"
          disabled={pending}
          onClick={() => act("CANCELLED")}
        >
          Cancel order
        </button>
      )}
    </article>
  );
}
export default function Restaurant({ session }: { session: Session }) {
  const [page, turn] = useState(1),
    [filter, set] = useState("");
  const query = useApi<Row[]>(
    "/orders?page=" + page + "&status=" + filter,
    session,
    5000,
  );
  const rows = query.data?.slice(0, 20) || [];
  const sales = rows.reduce(
    (n, r) => n + (r.status === "DELIVERED" ? r.total : 0),
    0,
  );
  return (
    <>
      <Heading label="Restaurant" title="Kitchen board">
        <select
          aria-label="Order filter"
          className="short"
          value={filter}
          onChange={(e) => {
            turn(1);
            set(e.target.value);
          }}
        >
          <option value="">All orders</option>
          <option value="ACTIVE">Active</option>
          <option value="DELIVERED">Delivered</option>
          <option value="CANCELLED">Cancelled</option>
        </select>
      </Heading>
      <KitchenMenu session={session} />
      <div className="mt-5" />
      <ErrorNote error={query.error} />
      {query.isLoading ? (
        <Skeleton />
      ) : (
        <>
          <div className="row wrap-row">
            <p>
              This page · {rows.length} orders · {money(sales)} delivered
            </p>
            <Pages
              page={page}
              turn={turn}
              more={(query.data?.length || 0) > 20}
            />
          </div>
          <div className="kanban">
            {columns.map(([name, ...states]) => {
              const tickets = rows.filter((o) => states.includes(o.status));
              return (
                <section key={name} className="stack">
                  <h3>
                    {name} <span>{tickets.length}</span>
                  </h3>
                  {!tickets.length ? (
                    <Empty>No orders</Empty>
                  ) : (
                    tickets.map((o) => (
                      <Ticket key={o.id} o={o} session={session} />
                    ))
                  )}
                </section>
              );
            })}
          </div>
        </>
      )}
    </>
  );
}
