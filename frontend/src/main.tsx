import { createRoot } from "react-dom/client";
import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";
import {
  BrowserRouter,
  Route,
  Routes,
  Link,
  NavLink,
  Navigate,
  useLocation,
  useNavigate,
} from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig, motion } from "motion/react";
import {
  Store,
  Bike,
  Search,
  MapPin,
  ShoppingBag,
  Home,
  Compass,
  Route as RouteIcon,
  LayoutDashboard,
  Menu,
  Moon,
  Sun,
  UserRound,
  ArrowRight,
  LogOut,
  LockKeyhole,
} from "lucide-react";
import "@fontsource-variable/inter";
import "./style.css";
import "./market.css";
import "@fontsource-variable/plus-jakarta-sans";
import "./premium.css";
import { areas } from "./FoodMenu";
import { useApi } from "./api";
import { forgetAttempt } from "./checkout";
import Landing from "./Landing";
import {
  request,
  kitchen,
  title,
  type User,
  type Session,
  type Role,
} from "./api";
import {
  Boundary,
  Skeleton,
  MapView,
  Fields,
  ErrorNote,
  Spin,
  useAction,
} from "./ui";

const MenuPage = lazy(() => import("./MenuPage")),
  Demo = lazy(() => import("./Demo")),
  Customer = lazy(() => import("./Customer")),
  Restaurant = lazy(() => import("./Restaurant")),
  Rider = lazy(() => import("./Rider")),
  Admin = lazy(() => import("./Admin"));
const client = new QueryClient({
  defaultOptions: {
    queries: { retry: false, staleTime: 3000, refetchOnWindowFocus: false },
  },
});
const pages = {
  customer: Customer,
  restaurant: Restaurant,
  rider: Rider,
  admin: Admin,
};
function Form({
  signup,
  login,
}: {
  signup: boolean;
  login: (s: Session) => void;
}) {
  const selection = useLocation().search;
  const partner = new URLSearchParams(selection).get("role");
  const [role, setRole] = useState(
      partner === "restaurant" || partner === "rider" ? partner : "customer",
    ),
    [pickup, set] = useState(kitchen);
  const action = useAction();
  return (
    <div className="auth panel stack">
      <img width="42" src="/tomato.svg" alt="" />
      <h1>{signup ? "Create your account" : "Welcome back"}</h1>
      <p>
        {signup
          ? "Order food, run a kitchen or deliver with us."
          : "Log in to Tomato Live."}
      </p>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault();
          const data = new FormData(e.currentTarget);
          const credentials = {
            email: data.get("email"),
            password: data.get("password"),
          };
          action.run(async () => {
            if (signup)
              await request("/auth/register", undefined, {
                ...credentials,
                role,
                ...(role === "restaurant" ? { pickup } : {}),
              });
            login(await request("/auth/login", undefined, credentials));
          });
        }}
      >
        {signup && (
          <>
            <label>
              Role
              <select value={role} onChange={(e) => setRole(e.target.value)}>
                {["customer", "restaurant", "rider"].map((r) => (
                  <option key={r} value={r}>
                    {title(r)}
                  </option>
                ))}
              </select>
            </label>
            {role === "restaurant" && (
              <>
                <small>
                  Pin your restaurant entrance for riders. This location will be
                  public when you open for orders.
                </small>
                <MapView
                  pickup={
                    Number.isFinite(pickup.lat) && Number.isFinite(pickup.lng)
                      ? pickup
                      : undefined
                  }
                  onPick={set}
                />
                <Fields point={pickup} set={set} />
              </>
            )}
          </>
        )}
        <label>
          Email address
          <input
            type="email"
            name="email"
            autoComplete="email"
            placeholder="you@example.com"
            required
          />
        </label>
        <label>
          Password
          <input
            type="password"
            name="password"
            required
            minLength={8}
            maxLength={72}
            autoComplete={signup ? "new-password" : "current-password"}
            placeholder="At least 8 characters"
          />
        </label>
        <ErrorNote error={action.error} />
        <button className="btn primary" disabled={action.pending}>
          {action.pending ? <Spin /> : signup ? "Create account" : "Log in"}
          <ArrowRight />
        </button>
      </form>
      <p className="text-center">
        {signup ? "Already registered?" : "New here?"}{" "}
        <Link
          className="accent"
          to={(signup ? "/login" : "/register") + selection}
        >
          {signup ? "Log in" : "Create account"}
        </Link>
      </p>
    </div>
  );
}

function clearSession() {
  sessionStorage.removeItem("token");
  sessionStorage.removeItem("tomato.cart");
  forgetAttempt();
  client.clear();
}
function idClass(path: string) {
  return /^\/(track|customer\/orders)\//.test(path)
    ? "tracking-page"
    : path === "/"
      ? "homepage"
      : "";
}
function App() {
  const [dark, theme] = useState(() => localStorage.theme === "dark");
  const [session, setSession] = useState<Session | undefined>();
  const [loading, load] = useState(!!sessionStorage.token);
  const [notice, notify] = useState(""),
    [open, toggle] = useState(false);
  const location = useLocation(),
    go = useNavigate();
  const current = session?.user;
  const [area, updateArea] = useState(sessionStorage.area || areas[0].name);
  const [count, badge] = useState(0);
  const demo = useApi<{ demo: boolean }>("/features").data?.demo;
  useEffect(() => {
    const read = () => {
      try {
        const d = JSON.parse(sessionStorage.getItem("tomato.cart") || "null");
        badge(
          d && d.customer === current?.id
            ? Object.values<number>(d.qty).reduce((a, b) => a + b, 0)
            : 0,
        );
      } catch {
        badge(0);
      }
    };
    const areaChanged = () => updateArea(sessionStorage.area);
    read();
    window.addEventListener("cart", read);
    window.addEventListener("area", areaChanged);
    return () => {
      window.removeEventListener("cart", read);
      window.removeEventListener("area", areaChanged);
    };
  }, [location.pathname, current]);
  const returning = new URLSearchParams(location.search);
  const next = returning.get("next") || "";
  const target =
    next === "menu" && /^[a-f0-9-]{36}$/.test(returning.get("shop") || "")
      ? "/restaurant/" + returning.get("shop")
      : ["orders", "cart", "checkout"].includes(next)
        ? "/" + next
        : "";
  const visitor = !current || current.role === "customer";
  const discover =
    location.pathname === "/" || location.pathname === "/restaurants";
  const track = current ? "/orders" : "/login?next=orders";
  const cart = current ? "/cart" : "/login?next=cart";

  const dash = current ? "/" + current.role : "/";
  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    localStorage.theme = dark ? "dark" : "light";
  }, [dark]);
  useEffect(() => {
    const token = sessionStorage.token;
    const ctl = new AbortController();
    if (token)
      request<User>("/auth/me", token, undefined, ctl.signal)
        .then((user) => setSession({ token, user }))
        .catch(() => {
          if (!ctl.signal.aborted) {
            clearSession();
            notify("Please sign in again.");
          }
        })
        .finally(() => load(false));
    return () => ctl.abort();
  }, []);
  useEffect(() => {
    if (!session) return;
    function expire(e?: Event) {
      if (e && session?.token !== (e as CustomEvent).detail) return;
      clearSession();
      setSession(undefined);
      notify("Session expired. Sign in to continue.");
      go("/login", { replace: true });
    }
    const expires = JSON.parse(
      atob(
        session.token.split(".")[1].replaceAll("-", "+").replaceAll("_", "/"),
      ),
    ).exp;
    const id = setTimeout(expire, Math.max(0, expires * 1000 - Date.now()));
    window.addEventListener("expired", expire);
    return () => {
      clearTimeout(id);
      window.removeEventListener("expired", expire);
    };
  }, [session, go]);
  useEffect(() => {
    toggle(false);
    window.scrollTo(0, 0);
  }, [location.pathname, location.search]);
  function login(s: Session) {
    sessionStorage.token = s.token;
    notify("");
    setSession(s);
  }
  function protect(role: Role, children: ReactNode) {
    if (!current)
      return (
        <Navigate to={"/login?next=" + location.pathname.slice(1)} replace />
      );
    if (current.role !== role)
      return (
        <section className="panel auth stack">
          <LockKeyhole />
          <h2>Access restricted</h2>
          <p>This view requires a {role} account.</p>
          <Link to={dash} className="btn">
            Back to dashboard
          </Link>
        </section>
      );
    return children;
  }
  const nav = (
    <>
      {discover && (
        <label className="spot">
          <MapPin size={16} />
          <select
            aria-label="Neighbourhood"
            value={area}
            onChange={(e) => {
              sessionStorage.area = e.target.value;
              window.dispatchEvent(new Event("area"));
            }}
          >
            {areas.map((a) => (
              <option key={a.name}>{a.name}</option>
            ))}
          </select>
        </label>
      )}
      <NavLink to="/restaurants">Explore food</NavLink>
      {visitor && <Link to={track}>Track order</Link>}
      {demo && (
        <NavLink className="demo-nav" to="/demo">
          Try Live Demo
        </NavLink>
      )}
      {current && (
        <NavLink to={dash}>
          <LayoutDashboard size={16} />
          Dashboard
        </NavLink>
      )}
      {!current && (
        <div className="mobile partner-nav">
          <Link to="/register?role=restaurant">
            <Store size={16} />
            Add restaurant
          </Link>
          <Link to="/register?role=rider">
            <Bike size={16} />
            Deliver with us
          </Link>
        </div>
      )}
    </>
  );
  const access = current ? (
    <Link to="/profile" className="btn compact">
      <UserRound />
      {title(current.role)}
    </Link>
  ) : (
    <>
      <Link to={"/login" + location.search}>Log in</Link>
      <Link to={"/register" + location.search} className="btn primary compact">
        Sign up
      </Link>
    </>
  );
  return (
    <div
      className={
        "wrap " + (discover ? "storefront " : "") + idClass(location.pathname)
      }
    >
      <nav className="nav">
        <Link to="/" aria-label="Tomato Live home" className="brand">
          <img src="/tomato.svg" alt="" />
          <span>tomato</span> <b>Live</b>
        </Link>
        <div className="desktop links">{nav}</div>
        <div className="tools">
          <Link
            to="/restaurants?search"
            className="icon nav-search"
            aria-label="Search restaurants"
          >
            <Search />
          </Link>
          {visitor && (
            <Link className="icon cart-nav" to={cart} aria-label="Shopping bag">
              <ShoppingBag />
              {count > 0 && <b>{count}</b>}
            </Link>
          )}
          <Link
            className="mobile quick-access"
            to={current ? "/profile" : "/login" + location.search}
          >
            {current ? "Account" : "Log in"}
          </Link>
          <button
            className="icon"
            aria-label={dark ? "Light mode" : "Dark mode"}
            onClick={() => theme(!dark)}
          >
            {dark ? <Sun /> : <Moon />}
          </button>
          <div className="desktop links">{access}</div>
          <button
            className="mobile icon"
            aria-label="Menu"
            aria-expanded={open}
            onClick={() => toggle(!open)}
          >
            <Menu />
          </button>
        </div>
        {open && (
          <div className="panel mobile-menu">
            {nav}
            {access}
          </div>
        )}
      </nav>
      {visitor && (
        <div className="bottom-nav">
          <NavLink to="/">
            <Home />
            Home
          </NavLink>
          <NavLink to="/restaurants">
            <Compass />
            Explore
          </NavLink>
          <Link to={track}>
            <RouteIcon />
            Orders
          </Link>
          <Link to={cart}>
            <ShoppingBag />
            Bag {count || ""}
          </Link>
        </div>
      )}
      {notice && <div className="error">{notice}</div>}
      <Boundary>
        <Suspense fallback={<Skeleton />}>
          {loading ? (
            <Skeleton />
          ) : (
            <motion.main
              key={location.pathname}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.23 }}
            >
              <Routes>
                <Route
                  path="/restaurants"
                  element={
                    <Landing browse href={current ? dash : "/register"} />
                  }
                />
                <Route
                  path="/restaurant/:id"
                  element={<MenuPage session={session} />}
                />
                <Route path="/demo" element={<Demo />} />
                <Route
                  path="/restaurant-dashboard"
                  element={protect(
                    "restaurant",
                    session && <Restaurant session={session} />,
                  )}
                />
                {["/orders", "/cart", "/checkout", "/track/:id"].map((path) => (
                  <Route
                    key={path}
                    path={path}
                    element={protect(
                      "customer",
                      session && <Customer session={session} />,
                    )}
                  />
                ))}
                <Route
                  path="/"
                  element={<Landing href={current ? dash : "/register"} />}
                />

                {["login", "register"].map((p) => (
                  <Route
                    key={p}
                    path={"/" + p}
                    element={
                      current ? (
                        <Navigate
                          replace
                          to={
                            current.role === "customer"
                              ? target || dash + location.search
                              : dash
                          }
                        />
                      ) : (
                        <Form
                          key={p + location.search}
                          signup={p === "register"}
                          login={login}
                        />
                      )
                    }
                  />
                ))}
                {Object.entries(pages).map(([role, Page]) => (
                  <Route
                    key={role}
                    path={"/" + role}
                    element={protect(
                      role as Role,
                      session && <Page session={session} />,
                    )}
                  />
                ))}
                <Route
                  path="/customer/orders/:id"
                  element={protect(
                    "customer",
                    session && <Customer session={session} />,
                  )}
                />
                <Route
                  path="/profile"
                  element={
                    !current ? (
                      <Navigate to="/login" />
                    ) : (
                      <div className="panel auth stack">
                        <UserRound />
                        <h1>My profile</h1>
                        <strong>{current.email}</strong>
                        <p>
                          {title(current.role)} · {current.id}
                        </p>

                        <Link className="btn primary" to={dash}>
                          Dashboard
                        </Link>
                        <button
                          className="btn"
                          onClick={() => {
                            clearSession();
                            setSession(undefined);
                            go("/");
                          }}
                        >
                          <LogOut />
                          Log out
                        </button>
                      </div>
                    )
                  }
                />
                <Route path="*" element={<Navigate to="/" />} />
              </Routes>
            </motion.main>
          )}
        </Suspense>
      </Boundary>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(
  <MotionConfig reducedMotion="user">
    <QueryClientProvider client={client}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </MotionConfig>,
);
