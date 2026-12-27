import { useQuery } from "@tanstack/react-query";
import { useState, useEffect } from "react";

export type Role = "customer" | "restaurant" | "rider" | "admin";
export type User = { role: Role; id: string; email?: string };
export type Session = { token: string; user: User };
export type Point = { lat: number; lng: number };
export const kitchen = { lat: 12.9784, lng: 77.6364 };
export const home = { lat: 12.9698, lng: 77.6462 };
export type Dish = {
  name: string;
  price: number;
  category: string;
  cuisine: string;
  img: string;
  description?: string;
  veg?: boolean;
};
export type Shop = Point & {
  id: string;
  name: string;
  address: string;
  accepting: boolean;
  menu: Dish[];
  popular?: Record<string, number>;
};
export const stages = ["PLACED", "ACCEPTED", "READY", "PICKED_UP", "DELIVERED"];
export function terminal(status: string) {
  return status === "DELIVERED" || status === "CANCELLED";
}
export function title(status: string) {
  return status
    .replaceAll("_", " ")
    .toLowerCase()
    .replace(/^./, (c) => c.toUpperCase());
}
export function money(total: number) {
  return new Intl.NumberFormat("en-IN", {
    style: "currency",
    currency: "INR",
    minimumFractionDigits: 0,
  }).format(total / 100);
}
export function eta(value: number | null | undefined) {
  return value == null
    ? "Pending"
    : value === 0
      ? "Arrived"
      : Math.ceil(value / 60) + " min";
}
export function coords(p: Point) {
  return p.lat.toFixed(4) + ", " + p.lng.toFixed(4);
}
export type Order = {
  id: string;
  total: number;
  status: string;
  payment_status: string;
  rider_id: string | null;
};
export type Row = Order & {
  items: { name: string; quantity: number; note?: string }[];
  source: string;
  restaurant_id: string;
  restaurant_name: string | null;
  delivery_address: string | null;
  pickup_address: string | null;
  created_at: string;
  pickup: Point;
  destination: Point;
};
export type Snapshot = {
  order_id: string;
  location: Point | null;
  status: string;
  rider_id: string | null;
  eta_seconds: number | null;
  location_stale: boolean;
  location_updated_at: string | null;
};
export type Offer = { order_id: string; offer_id: string };
export type Activity = {
  capacity: number;
  reserved: number;
  active: number;
  online: boolean;
  seen: string | null;
  position: Point | null;
  now: string;
  offers: (Offer & {
    restaurant_name?: string;
    pickup_address?: string;
    expires_at: string;
    pickup: Point;
  })[];
};
export type Route = {
  version: number;
  detour_seconds: number;
  stops: { order_id: string; kind: string }[];
};
export const base = import.meta.env.VITE_API_BASE || "/api";
export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public code?: string,
  ) {
    super(message);
  }
}
export async function check(res: Response, token?: string) {
  if (res.ok) return;
  if (res.status === 401 && token)
    window.dispatchEvent(new CustomEvent("expired", { detail: token }));
  const body = await res.json().catch(() => null);
  throw new ApiError(
    body?.error?.message || "Request failed (" + res.status + ")",
    res.status,
    body?.error?.code,
  );
}
export async function request<T>(
  path: string,
  token?: string,
  body?: unknown,
  signal?: AbortSignal,
  key?: string,
): Promise<T> {
  const timeout = AbortSignal.timeout(20000);
  const res = await fetch(base + path, {
    signal: signal ? AbortSignal.any([timeout, signal]) : timeout,
    method: body === undefined ? "GET" : "POST",
    headers: {
      ...(token ? { Authorization: "Bearer " + token } : {}),
      ...(key ? { "Idempotency-Key": key } : {}),
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
    },
    body: JSON.stringify(body),
  });
  await check(res, token);
  return res.json();
}
export function useApi<T>(
  path: string,
  session?: Session,
  interval = false as number | false,
  enabled = true,
) {
  return useQuery({
    queryKey: [session?.user.id, path],
    enabled,
    refetchInterval: interval,
    queryFn: ({ signal }) =>
      request<T>(path, session?.token, undefined, signal),
  });
}
export function change(
  s: Session,
  id: string,
  status: string,
  signal?: AbortSignal,
) {
  return request<Order>(
    "/orders/" + id + "/status",
    s.token,
    { status },
    signal,
  );
}
export function pay(s: Session, id: string, signal?: AbortSignal) {
  return request<Order>("/orders/" + id + "/checkout", s.token, {}, signal);
}

// Each event contains a full snapshot. A new connection always starts with one.
export function useStream(token: string, id?: string) {
  const [snapshot, set] = useState<Snapshot>();
  const [connection, state] = useState("Connecting");
  useEffect(() => {
    if (!id) return;
    const stop = new AbortController();
    let timer: number,
      delay = 1000;
    async function connect() {
      const controller = new AbortController();
      let idle: number;
      function watch() {
        clearTimeout(idle);
        idle = window.setTimeout(() => controller.abort(), 35000);
      }
      watch();
      try {
        const res = await fetch(base + "/orders/" + id + "/track", {
          headers: { Authorization: "Bearer " + token },
          signal: AbortSignal.any([stop.signal, controller.signal]),
        });
        await check(res, token);
        const reader = res
          .body!.pipeThrough(new TextDecoderStream())
          .getReader();
        let buffer = "";
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          watch();
          buffer += value;
          const frames = buffer.split(/\r?\n\r?\n/);
          buffer = frames.pop()!;
          for (const frame of frames) {
            const data = frame.split("\n").find((l) => l.startsWith("data:"));
            if (!data) continue;
            const next: Snapshot = JSON.parse(data.slice(5));
            if (next.order_id !== id || stop.signal.aborted) return;
            delay = 1000;
            set(next);
            if (terminal(next.status)) {
              state("Closed");
              return;
            }
            state("Live");
          }
        }
      } catch (e) {
        if (stop.signal.aborted) return;
        if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
          state("Unavailable");
          return;
        }
      } finally {
        clearTimeout(idle!);
        controller.abort();
      }
      if (!stop.signal.aborted) {
        state("Reconnecting");
        timer = window.setTimeout(connect, delay);
        delay = Math.min(12000, delay * 2);
      }
    }
    state("Connecting");
    connect();
    return () => {
      stop.abort();
      clearTimeout(timer);
    };
  }, [token, id]);
  return { live: snapshot?.order_id === id ? snapshot : undefined, connection };
}
