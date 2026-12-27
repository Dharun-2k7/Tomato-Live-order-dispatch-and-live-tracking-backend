import { AnimatePresence, motion } from "motion/react";
import { useQueryClient } from "@tanstack/react-query";
import { useState, useRef, useEffect } from "react";
import { MessageCircleMore, Minus, X, Send, RotateCcw } from "lucide-react";
import { request, type Session, type Row } from "./api";
import { Spin, ErrorNote } from "./ui";
type Message = { text: string; source?: string };
export default function Support({
  session,
  rows,
  id,
}: {
  session: Session;
  rows: Row[];
  id?: string;
}) {
  const [open, show] = useState(false),
    [selected, select] = useState(""),
    [question, write] = useState("");
  const cache = useQueryClient();
  const userID = session.user.id;
  const [history, save] = useState<Record<string, Message[]>>(
    () => cache.getQueryData(["chat", userID]) || {},
  );
  useEffect(() => {
    cache.setQueryData(["chat", userID], history);
  }, [cache, userID, history]);
  const [error, fail] = useState<unknown>(),
    [busy, wait] = useState(false);
  const log = useRef<HTMLDivElement>(null),
    ctrl = useRef<AbortController | null>(null);
  const order = id || selected || rows[0]?.id;
  useEffect(() => () => ctrl.current?.abort(), []);
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [history, open, busy, order]);
  async function ask(q: string, retry = false) {
    if (!q.trim() || !order || busy) return;
    const controller = new AbortController();
    ctrl.current = controller;
    const add = (m: Message) =>
      save((h) => ({ ...h, [order]: [...(h[order] || []), m].slice(-60) }));
    wait(true);
    fail(undefined);
    write("");
    if (!retry) add({ text: q });
    try {
      const reply = await request<{ answer: string; source: string }>(
        "/support/ask",
        session.token,
        { order_id: order, question: q },
        controller.signal,
      );
      add({ text: reply.answer, source: reply.source });
    } catch (e) {
      if (!controller.signal.aborted) fail(e);
    } finally {
      wait(false);
    }
  }
  return (
    <AnimatePresence mode="wait">
      {!open ? (
        <button
          aria-label="Support"
          className="support-fab btn ink"
          onClick={() => show(true)}
        >
          <MessageCircleMore />
          <span>Support</span>
        </button>
      ) : (
        <motion.aside
          key="chat"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: 8 }}
          transition={{ duration: 0.14 }}
          className="chat panel stack"
          aria-label="Order support"
        >
          <div className="row">
            <h2>Order support</h2>
            <div className="flex">
              <button
                aria-label="Minimize"
                className="icon"
                onClick={() => show(false)}
              >
                <Minus />
              </button>
              <button
                aria-label="Close conversation"
                className="icon"
                onClick={() => {
                  ctrl.current?.abort();
                  show(false);
                  save({});
                  fail(null);
                  write("");
                }}
              >
                <X />
              </button>
            </div>
          </div>
          {!id && (
            <select
              aria-label="Support order"
              disabled={busy}
              value={order || ""}
              onChange={(e) => {
                select(e.target.value);
                fail(null);
              }}
            >
              {rows.map((o) => (
                <option value={o.id} key={o.id}>
                  #{o.id.slice(0, 8)} · {o.status}
                </option>
              ))}
            </select>
          )}
          {order ? (
            <>
              <div ref={log} className="log" aria-live="polite">
                {!history[order]?.length && (
                  <p>
                    What would you like to know about order #{order.slice(0, 8)}
                    ?
                  </p>
                )}
                {history[order]?.map((m, i) => (
                  <div key={i} className={m.source ? "reply" : "question"}>
                    {m.text}
                    {m.source && (
                      <small>
                        {m.source === "gemini"
                          ? "Gemini tool selection"
                          : "Order data · fallback"}
                      </small>
                    )}
                  </div>
                ))}
                {busy && <Spin />}
                <ErrorNote error={error} />
                {!!error && (
                  <button
                    className="btn"
                    onClick={() => ask(history[order].at(-1)!.text, true)}
                  >
                    <RotateCcw />
                    Retry
                  </button>
                )}
              </div>
              <div className="flex flex-wrap gap-1">
                {[
                  "Where is my order?",
                  "Why is my order late?",
                  "Has the rider picked up my order?",
                  "How long will delivery take?",
                ].map((q) => (
                  <button
                    key={q}
                    disabled={busy}
                    className="chip"
                    onClick={() => ask(q)}
                  >
                    {q}
                  </button>
                ))}
              </div>
              <form
                className="flex gap-1"
                onSubmit={(e) => {
                  e.preventDefault();
                  ask(question);
                }}
              >
                <input
                  aria-label="Message"
                  value={question}
                  onChange={(e) => write(e.target.value)}
                  maxLength={500}
                  placeholder="Ask about this order"
                />
                <button
                  className="btn primary"
                  disabled={busy || !question.trim()}
                  aria-label="Send"
                >
                  <Send />
                </button>
              </form>
            </>
          ) : (
            <p>Place your first order to chat about delivery.</p>
          )}
        </motion.aside>
      )}
    </AnimatePresence>
  );
}
