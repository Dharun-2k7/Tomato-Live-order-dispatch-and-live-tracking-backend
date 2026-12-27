import {
  Component,
  lazy,
  Suspense,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Link } from "react-router-dom";
import {
  ArrowDown,
  ArrowUpRight,
  MapPin,
  Play,
  Route,
  Navigation2,
  ChevronDown,
} from "lucide-react";
import { motion } from "motion/react";
import { areas, FoodSearch } from "./FoodMenu";
const Studio = lazy(() => import("./studio/Studio"));
class Guard extends Component<
  { children: ReactNode; fail: () => void },
  { broken: boolean }
> {
  state = { broken: false };
  static getDerivedStateFromError() {
    return { broken: true };
  }
  componentDidCatch() {
    this.props.fail();
  }
  render() {
    return this.state.broken ? null : this.props.children;
  }
}
export function Finder({
  query,
  search,
  area,
  setArea,
  hints,
}: {
  query: string;
  search: (q: string) => void;
  area: string;
  setArea: (a: string) => void;
  hints: string[];
}) {
  const [typing, focus] = useState(false);
  const results =
    query.trim() && typing
      ? hints
          .filter(
            (s) => s.toLowerCase().includes(query.toLowerCase()) && s !== query,
          )
          .slice(0, 5)
      : [];
  return (
    <div
      className="finder"
      onFocus={() => focus(true)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) focus(false);
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" || e.key === "Enter") focus(false);
      }}
    >
      <label className="area-picker">
        <MapPin fill="currentColor" />
        <select
          aria-label="Delivery area"
          value={area}
          onChange={(e) => setArea(e.target.value)}
        >
          {areas.map((a) => (
            <option key={a.name}>{a.name}</option>
          ))}
        </select>
        <ChevronDown />
      </label>
      <FoodSearch query={query} search={search} />
      {results.length > 0 && (
        <div className="search-results panel">
          {results.map((h) => (
            <button
              key={h}
              onClick={() => {
                search(h);
                focus(false);
                document.getElementById("dishes")?.scrollIntoView();
              }}
            >
              {h}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
const scenes = ["The classic", "Layers", "Fresh from the oven", "Delivery"];
export default function Story({
  children,
  area,
  watch,
  choose,
  query,
}: {
  children: ReactNode;
  area: string;
  query: string;
  watch: string;
  choose: (s: string) => void;
}) {
  const host = useRef<HTMLElement>(null);
  const [enabled, enable] = useState(false),
    [scene, phase] = useState(0);
  useEffect(() => {
    const mq = matchMedia(
      "(min-width: 850px) and (min-height: 600px) and (prefers-reduced-motion: no-preference)",
    );
    function setup() {
      const canvas = document.createElement("canvas");
      const gl = mq.matches && canvas.getContext("webgl2");
      enable(!!gl);
      if (gl) gl.getExtension("WEBGL_lose_context")?.loseContext();
      else {
        phase(0);
        host.current?.classList.remove("rendered");
      }
    }
    setup();
    mq.addEventListener("change", setup);
    return () => mq.removeEventListener("change", setup);
  }, []);
  return (
    <section
      ref={host}
      className={"story " + (enabled ? "cinema" : "still")}
      aria-label="Tomato Live food story"
    >
      <div className="story-window">
        <div
          className="stage"
          role="img"
          aria-label={
            [
              "Sesame burger with lettuce, cheddar and tomato",
              "Separated burger ingredients",
              "Hand-tossed pizza with basil",
              "Tomato Live scooter",
            ][scene]
          }
        >
          <img className="still-food" src="/food/burger-still.webp" alt="" />
          {enabled && (
            <Guard
              fail={() => {
                enable(false);
                phase(0);
              }}
            >
              <Suspense fallback={null}>
                <Studio
                  host={host}
                  phase={phase}
                  fail={() => {
                    enable(false);
                    phase(0);
                  }}
                />
              </Suspense>
            </Guard>
          )}
          {scene === 1 && (
            <div className="notes">
              <span>Sesame brioche</span>
              <span>Fresh tomato</span>
              <span>Grilled patty</span>
            </div>
          )}
          {scene === 3 && (
            <div className="route-sketch">
              <svg viewBox="0 0 500 210" aria-hidden="true">
                <path
                  stroke="currentColor"
                  opacity=".13"
                  fill="none"
                  strokeWidth="12"
                  d="M0 145L500 5M0 205L500 65M0 265L500 125M30 0L120 210M190 0L250 210M305 0L385 210M420 0L500 210"
                />
                <path
                  d="M25 137L198 90Q214 86 220 106L225 119Q229 137 242 133L442 80"
                  stroke="#e93636"
                  strokeWidth="5"
                  fill="none"
                  strokeLinecap="round"
                />
                <circle cx="25" cy="137" r="10" fill="#e93636" />
                <circle cx="442" cy="80" r="10" fill="#238B57" />
              </svg>
            </div>
          )}
        </div>
        <motion.div
          className="narration"
          key={scene}
          initial={{ opacity: 0.2, y: 13 }}
          animate={{ opacity: 1, y: 0 }}
        >
          {scene === 0 ? (
            <>
              <div className="eyebrow">
                <Navigation2 size={16} fill="currentColor" /> {area}, Bengaluru
              </div>
              <h1>
                Good food.
                <br />
                <em>Right on time.</em>
              </h1>
              <p>
                Discover your favourites and follow every delivery, from kitchen
                to doorstep.
              </p>
              {children}
            </>
          ) : scene === 1 ? (
            <>
              <small>02 / Ingredients</small>
              <h2>
                Fresh ingredients.
                <br />
                <em>Every single time.</em>
              </h2>
            </>
          ) : scene === 2 ? (
            <>
              <small>03 / The menu</small>
              <h2>
                Whatever
                <br />
                you're <em>craving.</em>
              </h2>
              <div className="flavours">
                {[
                  "Pizza",
                  "Burgers",
                  "Biryani",
                  "South Indian",
                  "Desserts",
                  "Beverages",
                ].map((c) => (
                  <button className="btn" key={c} onClick={() => choose(c)}>
                    {c}
                  </button>
                ))}
              </div>
            </>
          ) : (
            <>
              <small>04 / Live tracking</small>
              <h2>
                From their kitchen
                <br />
                <em>to your doorstep.</em>
              </h2>
              <Link className="ride panel" to={watch}>
                <Route />
                <span>
                  <strong>
                    {watch === "/demo"
                      ? "Simulated delivery"
                      : "Track your order"}
                  </strong>
                  <br />
                  <small>
                    {watch === "/demo"
                      ? "Follow a sample order from pickup to delivery"
                      : watch === "/orders"
                        ? "Choose an active order for delivery updates"
                        : "Sign in to see your delivery updates"}
                  </small>
                </span>
                <ArrowUpRight />
              </Link>
            </>
          )}
          <div className="story-actions">
            <Link
              className="btn primary"
              to={
                query
                  ? "/restaurants?q=" + encodeURIComponent(query)
                  : "/restaurants"
              }
            >
              Explore restaurants <ArrowUpRight />
            </Link>
            <Link className="watch" to={watch}>
              <span>
                <Play size={15} fill="currentColor" />
              </span>
              Watch live delivery
            </Link>
          </div>
        </motion.div>
        <div className="story-foot">
          <a href="#browse" className="info">
            <ArrowDown /> Skip to ordering
          </a>
          {enabled && (
            <div className="scene-progress">
              <b>0{scene + 1}</b>
              <i />
              04 <span>{scenes[scene]}</span>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
