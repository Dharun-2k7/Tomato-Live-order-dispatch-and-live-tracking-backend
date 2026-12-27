import {
  ApiError,
  request,
  type Order,
  type Point,
  type Row,
  type Session,
} from "./api";

export type CartDraft = {
  notes?: Record<string, string>;
  instructions?: string;
  customer: string;
  shopId: string;
  qty: Record<string, number>;
  location: Point;
  destination: string;
};

export type OrderRequest = {
  delivery_address: string;
  restaurant_id: string;
  delivery_location: Point;
  total: number;
  items: Row["items"];
};

export type Attempt = {
  customer: string;
  name: string;
  key: string;
  body: OrderRequest;
};

function restore<T extends { customer: string }>(
  key: string,
  customer: string,
): T | undefined {
  try {
    const saved = JSON.parse(sessionStorage.getItem(key) || "null");
    return saved?.customer === customer ? saved : undefined;
  } catch {
    return undefined;
  }
}

export function restoreCart(customer: string) {
  return restore<CartDraft>("tomato.cart", customer);
}

export function pendingCheckout(customer: string) {
  return restore<Attempt>("tomato.pending", customer);
}

export function newAttempt(
  customer: string,
  name: string,
  body: OrderRequest,
): Attempt {
  // Returning to edit the bag must preserve the key for an unchanged order.
  const oldKey =
    sessionStorage.getItem("tomato.request") === JSON.stringify(body)
      ? sessionStorage.getItem("tomato.key")
      : null;
  return { customer, name, body, key: oldKey || crypto.randomUUID() };
}

export function forgetAttempt() {
  sessionStorage.removeItem("tomato.pending");
  sessionStorage.removeItem("tomato.request");
  sessionStorage.removeItem("tomato.key");
}

export function resumeEditing(attempt: Attempt) {
  sessionStorage.setItem("tomato.request", JSON.stringify(attempt.body));
  sessionStorage.setItem("tomato.key", attempt.key);
  sessionStorage.removeItem("tomato.pending");
}

export async function placeOrder(session: Session, attempt: Attempt) {
  // A lost response can mean PostgreSQL already committed. Keep the exact
  // request and key together, even if the menu changes before a retry.
  const retry = pendingCheckout(session.user.id);
  sessionStorage.setItem("tomato.pending", JSON.stringify(attempt));
  let order: Order;
  try {
    order = await request<Order>(
      "/orders",
      session.token,
      attempt.body,
      undefined,
      attempt.key,
    );
  } catch (error) {
    if (
      error instanceof ApiError &&
      error.status < 500 &&
      error.status !== 408 &&
      !(retry && error.status === 429)
    ) {
      forgetAttempt();
    }
    throw error;
  }
  forgetAttempt();
  sessionStorage.removeItem("tomato.cart");
  window.dispatchEvent(new Event("cart"));
  return order;
}
