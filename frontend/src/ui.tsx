import {
  Component,
  lazy,
  Suspense,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { CircleAlert, Inbox, LoaderCircle, MapPin, X } from "lucide-react";
import { coords, type Point, type Session } from "./api";
import { useQueryClient } from "@tanstack/react-query";

const Leaf = lazy(() => import("./Map"));
export function MapView(props: {
  pickup?: Point;
  destination?: Point;
  rider?: Point | null;
  points?: Point[];
  onPick?: (p: Point) => void;
}) {
  return (
    <Suspense fallback={<Skeleton />}>
      <Leaf {...props} />
    </Suspense>
  );
}
export function Skeleton() {
  return <div role="status" aria-label="Loading" className="skeleton" />;
}
export function ErrorNote({ error }: { error: unknown }) {
  return error ? (
    <div className="error" role="alert">
      <CircleAlert size={17} />
      {error instanceof Error ? error.message : String(error)}
    </div>
  ) : null;
}
export function Empty({ children }: { children: ReactNode }) {
  return (
    <div className="empty">
      <Inbox size={24} />
      {children}
    </div>
  );
}
export function Spin() {
  return <LoaderCircle className="animate-spin" size={17} />;
}
export function Status({
  children,
  good = true,
}: {
  children: ReactNode;
  good?: boolean;
}) {
  return (
    <span className={"tag " + (good ? "good" : "")}>
      <i />
      {children}
    </span>
  );
}
export function Heading({
  label,
  title,
  children,
}: {
  label: string;
  title: string;
  children?: ReactNode;
}) {
  return (
    <header className="heading flex items-center justify-between gap-3 flex-wrap">
      <div>
        <small>{label}</small>
        <h1>{title}</h1>
      </div>
      {children}
    </header>
  );
}
export function Dialog({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <dialog
      aria-label={title}
      ref={(el) => {
        if (el && !el.open) el.showModal();
      }}
      onCancel={onClose}
      className="panel modal"
    >
      <div className="row">
        <h2>{title}</h2>
        <button aria-label="Close" className="icon" onClick={onClose}>
          <X />
        </button>
      </div>
      {children}
    </dialog>
  );
}
export function Fields({
  point,
  set,
}: {
  point: Point;
  set: (p: Point) => void;
}) {
  return (
    <div className="grid grid-cols-2 gap-3">
      {(["lat", "lng"] as const).map((k) => (
        <label key={k}>
          {k === "lat" ? "Latitude" : "Longitude"}
          <input
            type="number"
            min={k === "lat" ? -90 : -180}
            max={k === "lat" ? 90 : 180}
            step="any"
            required
            value={Number.isNaN(point[k]) ? "" : point[k]}
            onChange={(e) => set({ ...point, [k]: e.target.valueAsNumber })}
          />
        </label>
      ))}
    </div>
  );
}
export function Address({ point }: { point: Point }) {
  return (
    <span className="inline-flex items-center gap-1">
      <MapPin size={15} />
      {coords(point)}
    </span>
  );
}
export function useAction(session?: Session) {
  const lock = useRef(false);
  const [pending, busy] = useState(false),
    [error, report] = useState<unknown>();
  const cache = useQueryClient();
  async function run(task: () => Promise<unknown>) {
    if (lock.current) return;
    lock.current = true;
    busy(true);
    report(undefined);
    try {
      await task();
      if (session)
        await cache.invalidateQueries({ queryKey: [session.user.id] });
    } catch (e) {
      report(e);
    } finally {
      lock.current = false;
      busy(false);
    }
  }
  return { run, pending, error };
}
export class Boundary extends Component<{ children: ReactNode }> {
  state = { broken: false };
  static getDerivedStateFromError() {
    return { broken: true };
  }
  render() {
    return this.state.broken ? (
      <div className="panel">
        <p>This view could not load.</p>
        <button onClick={() => location.reload()}>Reload page</button>
      </div>
    ) : (
      this.props.children
    );
  }
}
