# Tomato Live asset register

## Models and identity

| Asset | Author and origin | Terms and use |
|---|---|---|
| Tomato clock mark and wordmark | Original project SVG in `frontend/public/tomato.svg` and typography in `src/main.tsx` | Created for this project. No reference brand assets imported. |
| Burger | Original procedural geometry by Tomato Live with Codex assistance in `frontend/src/studio/burger.ts` | Independently movable ingredients, instanced sesame and crumbs. The mobile poster `burger-still.webp` is a transparent frame exported from this WebGL scene. |
| Surfaces and normals | Project code in `studio/surfaces.ts` | Deterministic tileable colour and tangent-space normal textures generated on device. |
| Pizza, basil, fries, drink, scooter, wheels, bag and wordmark texture | Project code in `studio/sides.ts` | No downloaded meshes, external environment images or GLB downloads. The studio uses the Three.js RoomEnvironment helper. |
| Route sketch | Original SVG in `Story.tsx` | Illustrative landing page artwork. The tracking app uses Leaflet separately. |
| Category artwork | Local WebP cutouts created with OpenAI image generation for Tomato Live | `frontend/public/food/icon-*.webp`. The nine new cutouts illustrate idli, parotta, noodles, paneer, shawarma, ice cream, juice, thali and fries. They also illustrate dishes when that template is used. Salad and sushi use circular crops of licensed photos. |
| Menu and kitchen identities | Fictional local records in `frontend/src/dishes.json` and `frontend/tests/catalog.mjs` | Local examples carry the Sample suffix. Photos illustrate dish types. |

The original artwork and model code are part of the project. No separate third-party 3D asset license applies. Candidates such as [plaggy's Sketchfab model](https://sketchfab.com/3d-models/cc0-hamburger-a6888a07938b4af4986cd05794961250) were researched but left out. Building the meshes directly gives control over individual layers and eliminates model downloads.

## Photographs

The following free Unsplash images are locally resized WebP menu photos. The [Unsplash License](https://unsplash.com/license) permits this use. Keep the source references when changing artwork. Names below are those recoverable from the source page or available credit metadata. For older CDN-only imports with an unconfirmed author, retain the image identifier instead of guessing.

| File | Credit and original |
|---|---|
| biryani.webp | [Raman · chicken biryani](https://unsplash.com/photos/white-ceramic-bowl-with-green-leaf-2hpTXgfy6pg) |
| dosa.webp | [Zoshua Colah · masala dosa](https://unsplash.com/photos/a-delicious-dosa-is-served-with-sides-3qHDm3IQCUs) |
| momos.webp | [Frederick Shaw · steamed dumplings](https://unsplash.com/photos/steamed-dumplings-served-with-dipping-sauce-on-a-plate-Nq1q7sQ_Bgk) |
| pizza.webp | [Unsplash · author unconfirmed · pizza](https://images.unsplash.com/photo-1574071318508-1cdbab80d002) |
| pasta.webp | [Unsplash · author unconfirmed · pasta](https://images.unsplash.com/photo-1473093295043-cdd812d0e601) |
| salad.webp | [Anna Pelzer · salad](https://images.unsplash.com/photo-1512621776951-a57141f2eefd) |
| burger.webp | [amirali mirhashemian · burger](https://images.unsplash.com/photo-1568901346375-23c9450c58cd) |
| bowl.webp | [Unsplash · author unconfirmed · bowl](https://images.unsplash.com/photo-1512058564366-18510be2db19) |
| sushi.webp | [Unsplash · author unconfirmed · sushi](https://images.unsplash.com/photo-1579871494447-9811cf80d66c) |
| dessert.webp | [Unsplash · author unconfirmed · dessert](https://images.unsplash.com/photo-1551024506-0bccd828d307) |
| coffee.webp | [Nathan Dumlao · coffee](https://images.unsplash.com/photo-1509042239860-f550ce710b93) |

## Typography, icons and maps

- The Inter Project Authors and the Plus Jakarta Sans Project Authors distribute [Inter](https://github.com/rsms/inter) and [Plus Jakarta Sans](https://github.com/tokotype/PlusJakartaSans) under the SIL Open Font License 1.1. Fontsource supplies local WOFF2 files. See the LICENSE files in both installed font packages.
- [Lucide](https://lucide.dev/license) uses ISC with Feather portions by Cole Bemis under MIT. [Three.js](https://github.com/mrdoob/three.js/blob/dev/LICENSE) uses MIT. GSAP and ScrollTrigger are from Webflow under the [GSAP standard license](https://gsap.com/community/standard-license/). Package versions are pinned by the npm lockfile.
- Maps attribute [OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Standard tiles are requested by the viewer on demand under the [OSM tile policy](https://operations.osmfoundation.org/policies/tiles/). No bulk downloads or offline tiles. Map requests reveal the viewed region to the tile server. Local markers remain visible if tiles fail.
