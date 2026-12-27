import { useState } from "react";
import { Plus, Store, Trash2 } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import {
  coords,
  request,
  useApi,
  type Shop,
  type Dish,
  type Session,
} from "./api";
import { ErrorNote, Skeleton, Status, useAction } from "./ui";
import { menu as templates, photo } from "./FoodMenu";

export default function KitchenMenu({ session }: { session: Session }) {
  const q = useApi<Shop | null>("/restaurant/menu", session);
  const [editing, edit] = useState(false);
  if (q.error) return <ErrorNote error={q.error} />;
  if (q.isLoading) return <Skeleton />;
  if (!q.data)
    return (
      <p>Sign in with a registered restaurant account to publish a menu.</p>
    );
  const shop = q.data;
  return (
    <div className="panel pad stack">
      <div className="row wrap-row">
        <div>
          <h2 className="info">
            <Store />
            {shop.name || "Set up your restaurant"}
          </h2>
          <p>
            {shop.name
              ? shop.address
              : "Add your address and dishes to start taking orders."}
          </p>
        </div>
        <div className="row">
          <Status good={shop.accepting}>
            {shop.accepting ? "Open for orders" : "Closed"}
          </Status>
          <button className="btn compact" onClick={() => edit(!editing)}>
            {editing ? "Close editor" : "Manage menu"}
          </button>
        </div>
      </div>
      {editing && (
        <Editor shop={shop} session={session} done={() => edit(false)} />
      )}
    </div>
  );
}

function Editor({
  shop,
  session,
  done,
}: {
  shop: Shop;
  session: Session;
  done: () => void;
}) {
  const [name, rename] = useState(shop.name || "");
  const [address, move] = useState(shop.address || "");
  const [items, setItems] = useState<Dish[]>(shop.menu || []);
  const [accepting, toggle] = useState(shop.accepting);
  const [template, choose] = useState(0);
  const action = useAction(session);
  const cache = useQueryClient();
  function change(index: number, field: Partial<Dish>) {
    setItems(items.map((d, i) => (i === index ? { ...d, ...field } : d)));
  }
  const names = items.map((m) => m.name.trim().toLowerCase());
  const duplicate = new Set(names).size !== items.length;
  return (
    <form
      className="stack menu-editor"
      onSubmit={(e) => {
        e.preventDefault();
        action.run(async () => {
          await request("/restaurant/menu", session.token, {
            name,
            address,
            accepting,
            menu: items,
          });
          await Promise.all([
            cache.invalidateQueries({ queryKey: [undefined, "/catalog"] }),
            cache.invalidateQueries({
              queryKey: [session.user.id, "/restaurant/menu"],
            }),
          ]);
          done();
        });
      }}
    >
      <div className="duo">
        <label>
          Restaurant name
          <input
            value={name}
            onChange={(e) => rename(e.target.value)}
            maxLength={80}
            required
          />
        </label>
        <label>
          Pickup address
          <input
            value={address}
            onChange={(e) => move(e.target.value)}
            maxLength={240}
            required
          />
        </label>
      </div>
      <p>
        Public pickup pin · {coords(shop)}. Confirm your prices and availability
        before opening.
      </p>
      <div className="row wrap-row">
        <h3>Menu · {items.length}/20</h3>
        {items.length === 0 && (
          <button
            type="button"
            className="btn compact"
            onClick={() => setItems(templates.slice(0, 11))}
          >
            Use starter menu
          </button>
        )}
      </div>
      {items.map((dish, i) => (
        <div key={i} className="editing">
          <div className="menu-edit-row">
            <img src={photo(dish.img)} alt="" />
            <label>
              Dish name
              <input
                required
                maxLength={80}
                value={dish.name}
                onChange={(e) => change(i, { name: e.target.value })}
              />
            </label>
            <label>
              Price (₹)
              <input
                required
                type="number"
                min="0.01"
                max="100000"
                step="0.01"
                value={dish.price ? dish.price / 100 : ""}
                onChange={(e) =>
                  change(i, { price: Math.round(Number(e.target.value) * 100) })
                }
              />
            </label>
            <label>
              Cuisine
              <input
                required
                maxLength={40}
                value={dish.cuisine}
                onChange={(e) => change(i, { cuisine: e.target.value })}
              />
            </label>
            <label>
              Category
              <input
                required
                maxLength={40}
                value={dish.category}
                onChange={(e) => change(i, { category: e.target.value })}
              />
            </label>
            <button
              type="button"
              className="icon"
              aria-label={"Remove " + dish.name}
              onClick={() => setItems(items.filter((_, j) => i !== j))}
            >
              <Trash2 />
            </button>
          </div>
          <div className="duo">
            <label>
              Dish description
              <input
                maxLength={200}
                value={dish.description || ""}
                onChange={(e) => change(i, { description: e.target.value })}
              />
            </label>
            <label>
              Diet
              <select
                value={dish.veg === undefined ? "" : String(dish.veg)}
                onChange={(e) =>
                  change(i, {
                    veg:
                      e.target.value === ""
                        ? undefined
                        : e.target.value === "true",
                  })
                }
              >
                <option value="">Unspecified</option>
                <option value="true">Vegetarian</option>
                <option value="false">Non-vegetarian</option>
              </select>
            </label>
          </div>
        </div>
      ))}
      {duplicate && <p role="alert">Use a different name for each dish.</p>}
      <div className="row wrap-row">
        <select
          className="short"
          aria-label="Dish photo and template"
          value={template}
          onChange={(e) => choose(+e.target.value)}
        >
          {templates.map((d, i) => (
            <option key={d.img} value={i}>
              {d.category}
            </option>
          ))}
        </select>
        <button
          type="button"
          className="btn compact"
          disabled={items.length >= 20}
          onClick={() => setItems([...items, templates[template]])}
        >
          <Plus />
          Add dish
        </button>
      </div>
      <label className="check">
        <input
          type="checkbox"
          checked={accepting}
          onChange={(e) => toggle(e.target.checked)}
        />
        Open for orders and publish my menu and pickup location
      </label>
      <ErrorNote error={action.error} />
      <button
        className="btn primary"
        disabled={action.pending || !items.length || duplicate}
      >
        {accepting ? "Publish menu" : "Save closed menu"}
      </button>
    </form>
  );
}
