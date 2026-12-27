import { Check, Clock3, Bike, Store, House } from "lucide-react";
import {
  coords,
  eta,
  stages,
  title,
  useStream,
  type Session,
  type Row,
  type Snapshot,
} from "./api";
import { MapView, Status } from "./ui";

export function Progress({ status }: { status: string }) {
  if (status === "CANCELLED") return <p>Order cancelled</p>;
  return (
    <ol className="timeline">
      {stages.map((s, i) => (
        <li key={s} className={i <= stages.indexOf(status) ? "checked" : ""}>
          <span>{i <= stages.indexOf(status) && <Check size={14} />}</span>
          {title(s)}
        </li>
      ))}
    </ol>
  );
}
export function Trip({
  row,
  live,
  connection,
}: {
  row: Pick<Row, "pickup" | "destination" | "status">;
  live?: Snapshot;
  connection: string;
}) {
  const status = live?.status || row.status;
  return (
    <div className="trip">
      <MapView
        pickup={row.pickup}
        destination={row.destination}
        rider={live?.location}
      />
      <div className="trip-badge panel">
        <Clock3 />
        <div>
          <small>Delivery ETA</small>
          <h2>
            {status === "CANCELLED" ? "Cancelled" : eta(live?.eta_seconds)}
          </h2>
        </div>
      </div>
      <span className="stream">
        <Status good={connection === "Live"}>{connection}</Status>
      </span>
    </div>
  );
}
export default function Tracking({
  row,
  session,
  controls,
}: {
  row: Row;
  session: Session;
  controls: (status: string) => React.ReactNode;
}) {
  const { live, connection } = useStream(session.token, row.id);
  const status = live?.status || row.status;
  return (
    <div className="board">
      <Trip row={row} live={live} connection={connection} />
      <aside className="panel pad stack">
        <div className="row">
          <h2>{title(status)}</h2>
          <Status good={row.payment_status === "PAID"}>
            {title(row.payment_status)}
          </Status>
        </div>
        <Progress status={status} />
        <div className="info">
          <Store />
          Pickup · {coords(row.pickup)}
        </div>
        <div className="info">
          <House />
          Drop · {coords(row.destination)}
        </div>
        <div className="info">
          <Bike />
          {connection === "Closed"
            ? "Tracking ended"
            : !live?.rider_id
              ? "Awaiting rider"
              : live.location_stale
                ? "Rider offline"
                : live.location
                  ? "Rider online"
                  : "Waiting for ping"}
        </div>
        {live?.location && (
          <p>
            {coords(live.location)} ·{" "}
            {new Date(live.location_updated_at!).toLocaleTimeString()}
          </p>
        )}
        {controls(status)}
      </aside>
    </div>
  );
}
