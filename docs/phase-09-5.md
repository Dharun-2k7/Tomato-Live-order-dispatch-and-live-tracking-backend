# Phase 9.5 · 3D storefront and live delivery

You need a local Docker engine with Linux containers. For development outside Docker, use Node 24 or another compatible Node release, npm, Go 1.27.4 and a modern browser. This phase builds on [tracking](phase-06.md), [support](phase-07.md), [the simulator](phase-08.md) and [dispatch policies](phase-09.md). The public site has not been deployed.

## Local setup

From a PowerShell terminal at the repository root, create a local .env with the key generation block in [Run on Windows](../README.md#run-on-windows). Stop before its Compose line if using the isolated ports here. Never paste real credentials into the UI source or documentation. The following shell creates a separate local service and database volume.

```powershell
$env:COMPOSE_PROJECT_NAME='tomato95'
$env:PORT='19085'
$env:LOCAL_DB_PORT='15435'
$env:DEMO_ENABLED='true'
$env:MOCK_CHECKOUT_ENABLED='true'
$env:AI_ENABLED='false'
$env:EVAL_ENABLED='false'
$env:TEST_DATABASE_URL='postgres://tomato:tomato_dev@127.0.0.1:15435/tomato?sslmode=disable'
docker compose up --build -d
$base='http://localhost:19085'
curl.exe --retry 30 --retry-all-errors --retry-delay 1 -fsS "$base/ready"
Invoke-RestMethod "$base/health"
docker compose exec -T db psql -U tomato -Atc 'SELECT count(*) FROM schema_migrations'
Start-Process "$base/"
```

Expect ready with database connected and PostGIS enabled, health ok and nine application migrations. A 503 can occur during initialization. Check docker compose logs api on a persistent failure. Run docker compose down when finished. The database volume survives. The server reads environment variables at startup.

[Explore restaurants](http://localhost:19085/restaurants) goes straight to ordering. If the app was already built and you only stopped Docker, run `docker compose -p tomato95 start`. Rebuild after changing source code. This guide uses 19085 to keep the project separate from the standard README ports. If you used the standard port 8080, change UI_URL to match.

### Optional sample restaurants

Use this on a disposable local database only. Run it after the empty-catalog regression if you intend to run both tests. The normal app never provisions these on startup.

```powershell
$env:UI_URL='http://localhost:19085'
node frontend/tests/catalog.mjs
$shops=Invoke-RestMethod "$env:UI_URL/api/catalog"
$shops | Select-Object name,id
Start-Process "$env:UI_URL/restaurants"
```

Twelve sample restaurants each publish eight dishes through registration, login and the restaurant menu API. Expect twelve names ending in **Sample** on an otherwise empty database. The command may wait for rate limits. Rerunning keeps the same account IDs. To close just these kitchens use `node frontend/tests/catalog.mjs --close`. The command stores a random password in ignored `reports/local-kitchens.key`. Keep it private and keep it with this local volume. For manual operation sign in as the kitchen email printed by the script using this local password. Never reuse that password elsewhere.

Sample kitchens need a restaurant operator and an eligible registered rider. They participate in the local registered workflow. The private demo below handles all three roles automatically in an isolated group. Evaluator riders belong to a separate group.

### Private live demo

Open [/demo](http://localhost:19085/demo), choose a dish and click **Try Live Demo**. This calls POST /api/demo/sessions and keeps three short-lived tokens in memory. Customer, Restaurant and Rider switch the detail panel while the order proceeds. Customer shows payment and status, Restaurant shows a ticket, and Rider shows the actual offer, location and capacity.

The browser sends one idempotent order request and submits a signed mock payment through the server. The kitchen accepts and marks ready. The browser waits for a real offer from the rider inbox before accepting. A short series of simulated coordinates goes through POST /api/riders/:id/location. The customer receives those coordinates over the authenticated stream. The map draws straight lines and interpolates only between actual messages. Expect twelve completed steps, a closed stream and an option to start another session. Keep the tab open. A timeout is reported if the queue does not issue an offer.

No admin token is created. Server limits include a 15-minute private identity lifetime, one order per session, IP and process limits and a lifetime ceiling of 500 private sessions per database. Closing the page aborts future calls. Committed data remains. Turn off DEMO_ENABLED and recreate the API to disable new sessions. MOCK_CHECKOUT_ENABLED controls registered menu checkout separately.

### Browse the storefront

Use three separate browser profiles or devices so the restaurant, rider and customer can stay signed in at the same time. Use regular accounts for the restaurant and rider. Customers who signed up in the older practice storefront can use the same email and password to order from public menus. The restaurant determines which riders can receive the order. A fresh catalog is empty until an owner opens a restaurant.

If you encountered **Restaurant not found** with an older login, refresh checkout after rebuilding the API and retry with the same cart. To run the regression test with the local database configuration above, use `go test -count=1 -v -run '^TestMarketCheckout$' ./internal/httpapi`. Expect both `standard_customer` and `legacy_customer` to pass. The test checks price validation, retries, payment, rider selection and delivery for each account type.

1. **Publish a menu.** Choose [Add restaurant](http://localhost:19085/register?role=restaurant). Place the pickup pin at the kitchen entrance and register. In **Manage menu**, enter the public restaurant name and pickup address. Add dishes individually or use **Use starter menu** and edit the dishes and prices. Check **Open for orders** and choose **Publish menu**. Refresh the home page to see the published dishes. To stop new orders, uncheck that box and choose **Save closed menu**. Current orders remain in the kitchen queue.
2. **Go online.** [Register as a rider](http://localhost:19085/register?role=rider) near the pickup pin. The default search radius is 5 km. Select **Share GPS** and allow browser location access. This needs localhost or HTTPS. Keep the tab active for five-second pings. A browser can throttle background tabs. After 60 seconds of silence the server excludes the rider from new offers.
3. **Order food.** [Open Tomato Live](http://localhost:19085/) as a customer. Choose a Bengaluru neighbourhood, search for a dish or restaurant and sign in or register. The chosen area and dish follow you through login. Add items from one restaurant, open **Cart**, enter the delivery address and check the map pin. The area provides a starting pin. Distances are straight lines and do not guarantee delivery coverage. Select **Place order**. The order starts in PLACED.
4. **Confirm payment.** Local Compose enables **Confirm payment** for the buyer's menu order. The server signs the stored amount and runs the payment webhook checks. No money changes hands. With MOCK_CHECKOUT_ENABLED=false a signed provider webhook is needed. The restaurant cannot accept an unpaid order.
5. **Prepare and deliver.** In the restaurant queue choose **Accept order**, then **Mark ready** when food is packed. River offers the order to a nearby eligible rider. Select **Accept offer** within 30 seconds. An expired offer cannot be claimed. Use **Mark picked up** at collection and mark delivered at the drop-off. The customer can see status and rider updates, check the ETA, ask support about this order and return to **My orders**. If no offer arrives, check rider freshness, distance and capacity.
6. **View operations.** Create a local admin with the commands below and sign in at /login. The password prompt is hidden. Public registration cannot create an admin. Opening /admin as a customer should deny access.

```powershell
$env:DATABASE_URL=$env:TEST_DATABASE_URL
go run ./cmd/admin ops@example.test
```

## Screen gallery

The screenshots show local test accounts and simulated locations. Live values and IDs change between runs. The WebGL scenes share one canvas. Smaller screens use the exported burger still and reach the menu without a pinned story.

| Scene | Desktop | Phone or fallback |
|---|---|---|
| Opening burger | [WebGL](screenshots/burger-desktop.jpg) | [390 px](screenshots/hero-390.jpg) |
| Exploded ingredients | [Layers](screenshots/ingredients-desktop.jpg) | [Reversed scroll](screenshots/reverse-desktop.jpg) |
| Burger reassembly | [Drink and fries](screenshots/combo-desktop.jpg) | [WebGL disabled](screenshots/no-webgl.jpg) |
| Pizza and toppings | [Lifted slice](screenshots/pizza-desktop.jpg) | [Reduced motion](screenshots/reduced.jpg) |
| Delivery | [Scooter](screenshots/delivery-desktop.jpg) | [Tablet](screenshots/hero-768.jpg) |

Other tested widths include [360](screenshots/hero-360.jpg), [1024](screenshots/hero-1024.jpg), [1366](screenshots/hero-1366.jpg) and [1920](screenshots/hero-1920.jpg) pixels.

| Page | Desktop | Phone |
|---|---|---|
| Category discovery | [Desktop](screenshots/discovery-desktop.jpg) | [Phone](screenshots/discovery-mobile.jpg) |
| Open kitchens and filters | [Desktop](screenshots/restaurants-desktop.jpg) | [Phone](screenshots/restaurants-mobile.jpg) |
| Restaurant menu | [Desktop](screenshots/menu-desktop.jpg) | [Phone](screenshots/menu-mobile.jpg) |
| Shopping bag | [Desktop](screenshots/bag-desktop.jpg) | [Phone](screenshots/bag-mobile.jpg) |
| Custom checkout | [Desktop](screenshots/checkout-desktop.jpg) | [Phone](screenshots/checkout-mobile.jpg) |
| Private demo | [Desktop](screenshots/demo-desktop.jpg) | [Phone](screenshots/demo-mobile.jpg) |
|Landing page|[Desktop](screenshots/landing-desktop.jpg)|[Phone](screenshots/landing-mobile.jpg)|
|Dark theme|[Desktop](screenshots/dark-desktop.jpg)|[Phone](screenshots/dark-mobile.jpg)|
|Registration|[Desktop](screenshots/register-desktop.jpg)|[Phone](screenshots/register-mobile.jpg)|
|Sign in|[Desktop](screenshots/login-desktop.jpg)|[Phone](screenshots/login-mobile.jpg)|
|Profile|[Desktop](screenshots/profile-desktop.jpg)|[Phone](screenshots/profile-mobile.jpg)|
|Menu editor|[Desktop](screenshots/menu-editor-desktop.jpg)|[Phone](screenshots/menu-editor-mobile.jpg)|
|Menu and cart controls|[Desktop](screenshots/customer-desktop.jpg)|[Phone](screenshots/customer-mobile.jpg)|
|Checkout|[Desktop](screenshots/cart-desktop.jpg)|[Phone](screenshots/cart-mobile.jpg)|
|Tracking|[Desktop](screenshots/tracking-desktop.jpg)|[Phone](screenshots/tracking-mobile.jpg)|
|Order history|[Desktop](screenshots/history-desktop.jpg)|[Phone](screenshots/history-mobile.jpg)|
|Support|[Desktop](screenshots/support-desktop.jpg)|[Phone](screenshots/support-mobile.jpg)|
|Kitchen board|[Desktop](screenshots/restaurant-desktop.jpg)|[Phone](screenshots/restaurant-mobile.jpg)|
|Rider offer|[Desktop](screenshots/offer-desktop.jpg)|[Phone](screenshots/offer-mobile.jpg)|
|Active delivery|[Desktop](screenshots/rider-desktop.jpg)|[Phone](screenshots/rider-mobile.jpg)|
|Operations|[Desktop](screenshots/admin-desktop.jpg)|[Phone](screenshots/admin-mobile.jpg)|

![Burger opening](screenshots/burger-desktop.jpg)

## The 3D story

Start with a mesh, a material, a light and a camera. A mesh combines triangles describing a shape with a material describing how that surface reflects light. Three.js sends the scene to WebGL. React Three Fiber mounts the canvas and coordinates the render loop with React component lifetimes. Drei supplies a soft ground shadow. All models originate in project code. The [asset register](../ASSETS.md) lists credits and sources.

| File under frontend/src | What to look for |
|---|---|
| Story.tsx | Checks viewport, reduced motion and WebGL 2 before importing the studio. The search bar, text, links and fallback image remain ordinary HTML. |
| studio/Studio.tsx | ScrollTrigger maps the sticky section's position to a number from zero to one. World uses that value in useFrame. It adjusts camera distance, model size, pointer damping and which objects render. |
| studio/surfaces.ts | surface builds a UV grid and computes normals. texture generates periodic colour and normal maps from seeded noise. dispose releases model buffers, materials and maps. |
| studio/burger.ts | bread samples curved profiles. One instanced mesh holds 230 sesame seeds. Separate groups move the buns, lettuce, tomatoes, patty, onion rings and cheese. The pose function controls layer spacing. |
| studio/sides.ts | Wedge groups carry crust, sauce, cheese, meat and basil. Instanced spots add toast marks. A drink, fries and a scooter use local materials. Wheel rotation follows distance divided by radius. |

The story spans 318 small viewport height units. The sticky viewport leaves about 2.18 screen heights of scroll. Native scrolling keeps keyboard, touch and browser navigation predictable. Lenis was unnecessary. ScrollTrigger owns story progress, Motion transitions the text and chat, and the WebGL loop owns mesh transforms.

1. The camera moves in over the first 1.12 seconds. From about 2.5% to 22.5% of scroll, the layers rise by different amounts. The bottom bun stays at its local base position. Between 29.5% and 41% the burger reassembles.
2. The pizza arrives as the burger leaves. Toppings settle, basil turns and one wedge lifts. The category buttons set a real search and move to matching kitchens.
3. The scooter enters along a red route as the pizza leaves. A schematic map sits behind the vehicle. For real delivery tracking the app opens the buyer's orders and uses Leaflet and SSE.
4. The sticky section ends. The order interface uses normal scrolling. Skip to ordering jumps directly to it.

A hemisphere light, warm key, cool fill, rim light, procedural room reflections and soft shadows give the models depth. Geometry is built once per mount. Secondary objects wait until the story advances. The initial pixel ratio is capped at 1.4 and drops to 0.85 after repeated slow frames. Offscreen and hidden tabs pause rendering. WebGL context loss leaves the static poster available. At widths below 850 px, heights below 600 px or with reduced motion, the studio is skipped entirely. No GLB or remote texture download is required. In the pizza scene, the wedge and its neighbouring cuts are capped. Thin cheese strands connect the fixed edges to the moving wedge.

## How the client works

- **src/Discovery.tsx** calculates distance, filters restaurants and sorts by price, distance or recent sales. A kitchen qualifies as pure vegetarian only if every dish is explicitly marked. Cards estimate 15 minutes of preparation plus four minutes per straight-line kilometre. This estimate is separate from the backend tracking ETA. No review ratings or discounts are available.
- **src/MenuPage.tsx** loads a kitchen by ID from the same catalog, displays collapsible categories and opens a preparation request dialog. It shares the cart shape with Customer.tsx. Switching restaurants requires a choice if the bag contains food. Recent and favourite kitchens are stored in the browser profile.
- **src/dishes.json** contains editable menu templates. **src/premium.css** handles the glass navigation, responsive story, menus, dialogs, mobile controls and tracking overlays. **src/Demo.tsx** waits for the business operations described above. The role controls change the visible details only.
- **src/Landing.tsx, FoodMenu.tsx and market.css** display the catalog, area picker, search, category rail, sorting, saved dishes and cart controls. The public menu comes from /api/catalog. The kitchen editor offers editable dish templates. Saved dishes use local storage shared by the browser profile.
- **src/KitchenMenu.tsx** loads the owner's menu and saves the whole form in one request. Prices in rupees become integer paise. **src/Restaurant.tsx** groups orders by status and enables acceptance only after payment.
- **src/Customer.tsx** keeps one restaurant per cart. The tab stores the customer's draft, address and pin in sessionStorage. Reload restores them. Delivery instructions share the private address field. The combined text has a 240-byte limit. A kitchen note uses the item note field and is limited to 120 bytes. The checkout uses the same idempotency key when retrying the same payload. It clears the draft after a successful order. Check **My orders** if a connection drops while placing an order.
- **frontend/index.html, package.json, package-lock.json, tsconfig.json, eslint.config.js and vite.config.ts** define the entry, dependencies, repeatable installs, strict TypeScript checks, hook linting, Tailwind and development proxy. The production API base defaults to /api. VITE_API_BASE can override it at build time for a trusted deployment. A Vite variable is public. Never put tokens or secret keys there.
- **src/main.tsx** mounts BrowserRouter, the TanStack Query client and Motion's reduced-motion configuration. Static navigation stays visible while heavier pages load. Protected pages check the role. Registration follows the server's password validation and supplies pickup coordinates only for restaurants. Login saves the access token in sessionStorage for this tab. Refresh calls /api/auth/me. Expiration and authenticated 401s clear the session and query cache. Logout removes local access. A copied token remains valid until expiry. Session storage is readable by same-origin JavaScript, so avoiding injection is important.
- **src/api.ts** describes the wire objects with TypeScript types. An Order is the competition response, a Row adds list details, and a Snapshot is a point-in-time SSE observation. TypeScript finds incompatible property use at build time. Backend validation still handles untrusted requests. request centralizes JSON, authorization, timeout, cancellation, errors and Idempotency-Key. useApi passes TanStack's AbortSignal to fetch. Query keys include the actor ID and URL. A role change should never display another user's cached order list.
- **src/ui.tsx, style.css, Landing.tsx and public/tomato.svg** provide reusable controls, native dialogs, skeletons, error handling, theme variables, responsive layouts and the original logo. useState holds presentation state. useRef preserves a synchronous mutation lock across renders so two quick clicks cannot both submit. useEffect owns timers and connection cleanup.
- **src/Tracking.tsx and Map.tsx** keep map rendering independent of the stream. useStream calls fetch with the bearer header, decodes partial UTF-8 chunks, buffers incomplete frames and ignores heartbeat comments. The first frame and reconnects are full snapshots. An idle timeout aborts stalled reads. Retries back off up to 12 seconds. A terminal frame closes tracking. Cleanup aborts the connection and clears the retry timer. ETA and location freshness come from the backend. The marker interpolates for 850 ms between received points only. Leaflet uses a fit control, marker labels, resize handling and direct lines. If tiles fail, markers remain on a coordinate grid. It does not calculate roads or issue directions.
- **src/Rider.tsx** combines the original offers, accept, location, route and order status APIs. The supplemental activity response contains the server clock and offer deadline. The countdown subtracts elapsed local time since that response from the server-reported interval. Network transit and timer scheduling can affect the displayed second. PostgreSQL checks expiry once the necessary locks are held. Pings stop at unmount.
- **src/Admin.tsx** lazy-loads Recharts and reads real fleet capacity, assignment and delivery statistics, route counts, a 12-hour order chart, live rider sample, delay classifications, surge, recent events and the paged order ledger. Average dispatch is READY to first offer. Average delivery is creation to delivery. Utilization is reserved plus active slots divided by online capacity. Counts include synthetic records. The ledger labels each source. The surge query samples the standard dispatch pool at the selected location. It can differ from the all-source totals. No benchmark results feed this page.
- **src/Support.tsx** sends questions with the selected order ID, shows pending and retry states, and labels the server's response source. Recent messages are held per user and order in memory, with a 60-message window per order. Minimize keeps history and close clears it. No Gemini key is required.

## Backend and deployment boundaries

See [architecture](../ARCHITECTURE.md) and [OpenAPI](http://localhost:19085/docs). The server is authoritative even if a browser request is modified.

| Module | Responsibility |
|---|---|
| migrations/008_frontend.sql | Order items, listing indexes and compatibility with older isolated accounts |
| migrations/009_storefront.sql | Menu JSONB, publication flag, order address snapshots and dispatch pool derived from account identity |
| internal/httpapi/catalog.go | mountCatalog registers public menu discovery, restaurant-owned menu reads and writes, and optional signed checkout |
| internal/orders/menu.go and create.go | Menu.Valid checks dish names, price bounds and permitted local images. checkMenu verifies the open menu, address, dishes and total while creating the order |
| internal/httpapi/workspace.go | Role-specific order lists, rider activity and admin metrics. Only the buyer and active assigned rider see delivery instructions in the list |
| internal/httpapi/demo.go | providerRequest constructs the signed mock event from stored order data. DEMO_ENABLED gates isolated sessions |
| internal/locations/nearest.sql and internal/dispatch | Filter by dispatch pool before ranking riders. Evaluation riders cannot take registered users' jobs |
| internal/httpapi/frontend.go and cmd/api/main.go | Serve the static app on explicit paths and preserve JSON API errors |
| internal/httpapi/catalog_test.go and workspace_test.go | Test ownership, price integrity, idempotency, payment, role boundaries, routing and delivery |
| frontend/tests/browser.mjs | Exercise independent accounts, reloads, changing GPS coordinates, reconnection and responsive layouts |
| frontend/src/checkout.ts | `restoreCart` reads this customer's bag. `placeOrder` saves the request before sending it. `pendingCheckout` recovers an interrupted attempt. `resumeEditing` preserves the same key if the customer leaves the order unchanged. |
| frontend/tests/checkout.mjs | Operate a local test kitchen and rider through the API while a customer uses the mobile browser. Interrupt checkout before and after the server commits. |

A fresh order holds a shared PostgreSQL row lock on the menu until the order commits. Other customers can check out concurrently, while a price edit waits. Idempotency lookup happens first so a completed order can be replayed after the menu closes. Names and addresses captured on the order survive later edits. The competition API still accepts the original evaluator payload.

Docker builds Vite in Node and the API in Go, then copies both outputs into one scratch image. Gin, River and the SSE gateway run in one process. CI builds the client before Go and Compose checks. Public hosting, free quotas, remote streaming and remote CI still need verification. Free hosting can interrupt live connections and background work and cannot guarantee availability through January 31, 2027.

## Local verification

Use the same shell as Local setup. The registered workflow test requires a disposable database with no open restaurants or active riders. If you already created the optional sample catalog, use a separate Compose project and different ports or close those sample menus first. Leave at least 60 seconds between rider runs. The Go integration tests need TEST_DATABASE_URL.

```powershell
go vet ./...
go build ./...
go test -count=1 ./...
go test -count=1 -v ./internal/httpapi -run 'TestMarketCheckout|TestCompetitionContract|TestSPA|TestPrivateTours'
npx.cmd --yes @redocly/cli@2 lint internal/httpapi/openapi.yaml --extends=minimal
$env:UI_URL="http://localhost:$env:PORT"
$env:DEMO_ENABLED='false'
docker compose up -d api
curl.exe --retry 30 --retry-all-errors --retry-delay 1 -fsS "$env:UI_URL/ready"
Push-Location frontend
npm.cmd ci
npm.cmd run check
npm.cmd run lint
npm.cmd run build
npm.cmd run test:browser
Pop-Location

$env:DEMO_ENABLED='true'
docker compose up -d api
curl.exe --retry 30 --retry-all-errors --retry-delay 1 -fsS "$env:UI_URL/ready"
Push-Location frontend
npm.cmd run catalog
npm.cmd run test:premium
Pop-Location
```

The two browser scripts run on localhost using installed Edge. Set BROWSER_CHANNEL=chrome for installed Chrome. To include the admin sign-in in test:browser, provision a temporary admin on that local database and set UI_ADMIN_EMAIL and UI_ADMIN_PASSWORD privately in the shell. The test skips privileged login otherwise. No credentials go into Vite. The premium suite requires WebGL 2 for the film test. Individual runs use `node tests/premium.mjs film`, `shop` or `demo` from frontend. Standalone Vite development uses the API on port 8080 and `npm.cmd run dev`.

### Checkout recovery

See the mobile screens for a [closed kitchen](screenshots/checkout-closed.png), [price change](screenshots/checkout-price.png), [removed dish](screenshots/checkout-unavailable.png) and [interrupted order](screenshots/checkout-retry.png).

If a restaurant closes while you are checking out, select **Check again** after it reopens. The bag and address stay in this tab. Review the new total when a price changes. If a dish disappears, remove it explicitly or choose a replacement from the menu.

If the confirmation is interrupted, select **Retry same order**. This can place the original order if it never reached Go. If the order already exists, the server returns it. **View my orders** lets you check history without sending another order. Closing the tab or signing out clears local recovery data. Check history before starting over on another device.

To test this path, open a separate PowerShell window in the repository root with Docker Desktop, Edge and frontend dependencies installed. Use a disposable Compose project with no open kitchens or active riders. Allow 60 seconds between runs for the previous rider to go offline.

```powershell
$env:COMPOSE_PROJECT_NAME='tomato95recovery'
$env:LOCAL_DB_PORT='15437'
$env:PORT='19087'
$env:UI_URL='http://localhost:19087'
$env:AI_ENABLED='false'
$env:DEMO_ENABLED='true'
$env:MOCK_CHECKOUT_ENABLED='true'
$env:EVAL_ENABLED='false'
docker compose up -d --build
curl.exe --retry 30 --retry-all-errors --retry-delay 1 -fsS "$env:UI_URL/ready"
Push-Location frontend
npm.cmd run test:checkout
Pop-Location
docker compose stop
```

Expect an older customer login to retain two items through closure and reopening. The original ₹170 total becomes ₹190 after a price edit, then ₹140 after removing coffee. The test checks for one restaurant order across retries and follows it through signed mock payment, dispatch, rider location, tracking and delivery. Screenshots are saved under `reports/checkout-*.png`.

### Storefront redesign checks

Verified locally on December 26–27, 2026 with Docker Compose on port 19085, PostGIS on 15435, AI disabled, checkout and evaluator hooks enabled, and private tours enabled for the premium suite. The original registered workflow ran separately with tours disabled on 19086.

| Check | Observed result |
|---|---|
| Build and readiness | TypeScript, ESLint, Vite, Docker build, Go vet, uncached Go tests and Redocly minimal lint passed. The rebuilt API reported ready and PostGIS enabled with nine migrations. All 17 SPA routes, 32 local WebP files, health and Swagger returned 200. An unknown API path returned a JSON 404. The private tour endpoint returned 404 with its switch disabled. |
| Order integrity | A customer editing a menu received 403. An invalid price returned 422. A changed total, unknown dish and new order at a closed restaurant returned 409. Reusing the original key returned the same 201 response after closure. |
| Interrupted checkout | Edge at 390 × 844 preserved both items and the address across closure and reopening. The customer reviewed ₹170 changing to ₹190 and removed the unavailable coffee. The final ₹140 submission, two simulated interruptions and a retry after closure produced one order ID. The restaurant accepted it after mock payment. The customer received the rider's new coordinates and saw Delivered in history. |
| Payment and dispatch | Unpaid acceptance and duplicate checkout returned 409. Checkout by a different buyer returned 403. A closer evaluation rider was excluded. The assigned rider saw the address during delivery and lost access after delivery. |
| Discovery and cart | A published kitchen appeared in search. Mobile filters returned two Italian dishes and one under ₹300. Saved items survived refresh. Registration preserved the area and dish. Quantities changed the total from ₹349 to ₹698 and back. Address and total survived a cart reload. |
| Delivery | Independent customer, restaurant and rider accounts completed signed mock checkout, kitchen acceptance, readiness, dispatch, offer acceptance, pickup and delivery. The buyer saw a second GPS location. Order history, cancellation and fallback support were checked. |
| Access and recovery | A customer could not access the admin page. A temporary administrator could. Closing the first stream triggered reconnection. Unavailable map tiles triggered the grid fallback. |
| Layout | Playwright captured 15 screen pairs at 1440 × 920 and 360 × 800 and tested recovery at 820 × 1024. The original 56 images and four checkout recovery images bring the total to 60. The recovery test intentionally generated failed requests and checked for page errors and horizontal overflow. |

Earlier runs caught a text selector mismatch, a duplicate login redirect and OpenAPI method ordering. The latest revision also needed a JSX fragment fix and a YAML indentation correction. Reruns passed. The browser supplied GPS coordinates. Physical GPS, live Gemini, real payments, refunds and remote deployment were outside this test. The Linux race detector and 300-order load run were not repeated for this revision.

The local setup command was run twice for 12 kitchens and the restaurant IDs remained stable. The premium browser suite exercised diet, cuisine, time and price filters, favourites, recently viewed restaurants, a cross-kitchen warning, a preparation note, delivery instructions, checkout, payment and cancellation. The private session reached all twelve steps using a signed payment, a real offer and seven simulated location writes. A temporary administrator signed in on the isolated regression database and was removed after the run.

### Visual refinement and performance

The first pass corrected a cheese edge intersecting the patty, tightened the burger framing, softened leaf edges and removed a visible background from the scooter logo. The next pass moved the menu grid above campaign banners, shortened the search placeholder at laptop widths, repositioned the phone support control, adjusted the map bounds and replaced the mobile poster with a frame from the actual model. The pizza now shares geometry and batches toast marks per slice. Closing the exposed cut faces and attaching cheese strands made the lifting wedge easier to see. The browser exercised forward and reversed scroll, a forced WebGL failure and reduced motion.

Vite reports 466 kB for the entry JavaScript and about 1,014 kB for the separately loaded studio. Its gzip estimates are 150 and 291 kB. These estimates do not imply server-side compression. The build warns about the studio chunk exceeding 500 kB. The browser checks that small screens skip this import. Local Edge on Intel graphics recorded first contentful paint between 432 and 548 ms in four runs. The final run recorded 508 ms and 60 animation callbacks per second over two seconds after warmup. These figures are local observations of callback cadence. They do not measure GPU frame presentation, remote cold starts or worst-case scroll performance.

The first build used an unavailable font stylesheet path. The package entry fixed it. A browser test exposed a lost searchbox role, so suggestions now use separate controls. The private tour test initially used the wrong button casing. A new Go test assumed JSON whitespace. It now decodes fields and checks the values. The focused and full suites passed on rerun.

## Artwork and map policy

See [ASSETS.md](../ASSETS.md) for models, food photographs, category cutouts, typefaces, rights, map attribution and limitations. Food photographs and category illustrations represent dish types. The restaurant supplies its own name, dishes and prices.

## Interview practice

1. **Why React components?** Each role has its own workflow and can share the same map and order controls.
2. **Why TypeScript?** It catches differences such as a nullable ETA before runtime.
3. **Why useRef for checkout?** A ref locks immediately even before React renders a disabled button.
4. **Why also send an idempotency key?** A server commit can succeed when its HTTP response is lost.
5. **What belongs in TanStack Query?** Server reads, cache lifetimes and refreshes. Form fields and quantities remain local.
6. **Who authorizes a rider?** Gin verifies JWT role and subject. The service also verifies the actual offer owner.
7. **Why use fetch for SSE?** It allows an Authorization header and controlled aborts.
8. **Can a frame cross two reads?** Yes. The decoder preserves split characters and the parser buffers unfinished frames.
9. **How does recovery work?** Open a new authorized stream and consume its fresh PostgreSQL snapshot.
10. **Why interpolate markers?** It smooths confirmed changes without guessing a future position.
11. **How does the timer resist refresh?** Each response uses the same stored expiry and fresh server time.
12. **Why does the server verify the total?** A caller can edit a price in a request. The menu determines how many paise the order costs.
13. **Why isolate dispatch in SQL?** Filtering before the nearest-rider limit prevents evaluation riders from displacing registered riders.
14. **Can checkout prove a bank transfer?** No. The optional mock handler signs a stored amount for its owner and exercises the same verifier. A financial integration needs a real provider.
15. **What if the restaurant closes during checkout?** A shared row lock orders the operations. A new checkout after closure fails. A retry of a committed order returns its original result.
16. **Why not serve index.html for all paths?** API clients need accurate status codes and JSON failures.
17. **How does the app fit a single deployment?** Build-time Node produces static assets served by the Go process.
18. **Why can two operations panels disagree?** Surge covers a selected zone and workspace. Fleet totals cover every source.
19. **Why only one redirect after login?** Two navigation calls can compete. The second one can inadvertently discard a dish or area carried in the first URL.
20. **When can a rider see the delivery address?** The order list grants access only while that rider is assigned to the active delivery.
21. **What makes the burger genuinely three-dimensional?** It has depth-tested meshes, surface normals, lights and a perspective camera. Every ingredient can move independently.
22. **Why use instancing?** Many seeds can share one geometry and material while each instance has its own position, angle and scale.
23. **Why is the animation reversible?** Scroll position determines the target transforms directly. Scrolling back reconstructs the previous pose.
24. **Why skip WebGL on phones?** A static poster saves GPU work and avoids a large download on a small screen.
25. **Where does the demo rider come from?** The server creates a new private actor. The ordinary queue still selects the eligible rider and enforces capacity and expiry.
26. **Why keep the exact request after a timeout?** The server may have committed before the connection failed. Retrying the saved body and key recovers that order even if menu prices have changed.
