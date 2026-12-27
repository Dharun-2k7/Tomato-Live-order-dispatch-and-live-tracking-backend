import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { useEffect, useRef, useState } from "react";
import { Bike, House, Store, LocateFixed } from "lucide-react";
import { createRoot } from "react-dom/client";
import { kitchen, type Point } from "./api";

type Props = {
  pickup?: Point;
  destination?: Point;
  rider?: Point | null;
  points?: Point[];
  onPick?: (p: Point) => void;
};
const xy = (p: Point): L.LatLngTuple => [p.lat, p.lng];
function fit(m: L.Map, props: Props) {
  const all = [
    props.pickup,
    props.destination,
    props.rider,
    ...(props.points || []),
  ].filter((p): p is Point => !!p);
  if (!all.length) m.setView(xy(kitchen), 14);
  else
    m.fitBounds(L.latLngBounds(all.map(xy)), {
      paddingTopLeft: [
        m.getContainer().closest(".tracking-page") && innerWidth > 955
          ? 406
          : 60,
        92,
      ],
      paddingBottomRight: [56, 72],
      maxZoom: 16,
      animate: false,
    });
}
export default function Map({
  pickup,
  destination,
  rider,
  points,
  onPick,
}: Props) {
  const el = useRef<HTMLDivElement>(null),
    map = useRef<L.Map | null>(null);
  const previous = useRef<Point | null>(null);
  const [offline, set] = useState(false);
  const props = useRef<Props>({ pickup, destination, rider, points, onPick });
  props.current = { pickup, destination, rider, points, onPick };
  useEffect(() => {
    const m = L.map(el.current!, {
      scrollWheelZoom: false,
      attributionControl: false,
    });
    map.current = m;
    fit(m, props.current);
    L.control.attribution({ prefix: false }).addTo(m);
    const tiles = L.tileLayer(
      "https://tile.openstreetmap.org/{z}/{x}/{y}.png",
      {
        maxZoom: 19,
        attribution:
          '© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors',
      },
    );
    tiles
      .once("tileerror", () => {
        set(true);
        tiles.remove();
      })
      .addTo(m);
    m.on("click", (e) =>
      props.current.onPick?.({
        lat: Math.max(-90, Math.min(90, e.latlng.lat)),
        lng: e.latlng.wrap().lng,
      }),
    );
    const observer = new ResizeObserver(() => {
      if (el.current?.clientWidth) {
        m.invalidateSize({ pan: false });
        fit(m, props.current);
      }
    });
    observer.observe(el.current!);
    return () => {
      observer.disconnect();
      m.remove();
      map.current = null;
    };
  }, []);
  // Only refit when selecting different endpoints. Pings should not steal map gestures.
  const key = JSON.stringify([pickup, destination, !!rider, !!points?.length]);
  useEffect(() => {
    if (map.current) fit(map.current, props.current);
  }, [key]);
  const data = JSON.stringify({ pickup, destination, rider, points });
  useEffect(() => {
    const m = map.current!;
    const { pickup, destination, rider, points } = JSON.parse(data) as Props;
    const layer = L.layerGroup().addTo(m);
    const roots: ReturnType<typeof createRoot>[] = [];
    function marker(p: Point, label: string, kind: string) {
      const html = document.createElement("div");
      const root = createRoot(html);
      roots.push(root);
      root.render(
        kind === "rider" ? <Bike /> : kind === "shop" ? <Store /> : <House />,
      );
      return L.marker(xy(p), {
        title: label,
        alt: label,
        icon: L.divIcon({ className: "geo " + kind, html, iconSize: [38, 38] }),
      })
        .bindTooltip(label)
        .addTo(layer);
    }
    const path = [pickup, rider, destination].filter((p): p is Point => !!p);
    if (path.length > 1)
      L.polyline(path.map(xy), {
        color: "#fff",
        opacity: 0.88,
        weight: 8,
      }).addTo(layer);
    if (path.length > 1)
      L.polyline(path.map(xy), {
        color: "#ff4d3d",
        weight: 4,
        dashArray: "6 8",
      }).addTo(layer);
    points?.forEach((p) =>
      L.circleMarker(xy(p), {
        radius: 6,
        color: "#fff",
        fillColor: "#16845b",
        fillOpacity: 1,
        weight: 2,
      }).addTo(layer),
    );
    if (pickup) marker(pickup, "Pickup", "shop");
    if (destination) marker(destination, "Destination", "home");
    let frame = 0;
    if (rider) {
      const pin = marker(rider, "Rider", "rider");
      const from = previous.current;
      if (from && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
        const start = performance.now();
        const tick = (now: number) => {
          const t = Math.max(0, Math.min(1, (now - start) / 850));
          pin.setLatLng([
            from.lat + (rider.lat - from.lat) * t,
            from.lng + (rider.lng - from.lng) * t,
          ]);
          if (t < 1) frame = requestAnimationFrame(tick);
        };
        tick(start);
      }
    }
    previous.current = rider || null;
    return () => {
      cancelAnimationFrame(frame);
      layer.remove();
      queueMicrotask(() => roots.forEach((r) => r.unmount()));
    };
  }, [data]);
  return (
    <div className="map">
      <div ref={el} className="map-canvas" />
      <button
        type="button"
        className="icon recenter"
        aria-label="Fit markers"
        onClick={() => fit(map.current!, props.current)}
      >
        <LocateFixed />
      </button>
      {(offline || (pickup && destination)) && (
        <span className="map-note">
          {offline ? "Map tiles unavailable · " : ""}
          {pickup && destination
            ? "Direct lines · not navigation"
            : "Location plot"}
        </span>
      )}
    </div>
  );
}
