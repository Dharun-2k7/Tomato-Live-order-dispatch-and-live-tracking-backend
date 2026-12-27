import * as T from "three";
import { RoundedBoxGeometry } from "three/examples/jsm/geometries/RoundedBoxGeometry.js";
import {
  circle,
  group,
  material,
  mesh,
  oval,
  PI,
  cos,
  sin,
  sequence,
  surface,
  texture,
} from "./surfaces";

function box(
  parent: T.Object3D,
  mat: T.Material,
  x: number,
  y: number,
  z: number,
  w: number,
  h: number,
  d: number,
  r = 0.04,
) {
  return mesh(parent, new RoundedBoxGeometry(w, h, d, 2, r), mat, x, y, z);
}
function logo() {
  const c = document.createElement("canvas");
  c.width = 384;
  c.height = 160;
  const ctx = c.getContext("2d")!;

  ctx.fillStyle = "white";
  ctx.font = "italic 900 88px Arial";
  ctx.textAlign = "center";
  ctx.fillText("tomato", 192, 97);
  ctx.font = "bold 28px Arial";
  ctx.fillText("L I V E", 192, 138);
  const map = new T.CanvasTexture(c);
  map.colorSpace = T.SRGBColorSpace;
  return new T.MeshBasicMaterial({ map, transparent: true });
}
export function sides() {
  const model = new T.Group(),
    red = material("#ef3022"),
    gold = texture("#ffb722", 0.6, 62, 1),
    white = material("#fffaf1");
  const fries = group(model, -1.39, -0.47, -0.68),
    random = sequence(36);
  const cup = group(model, 1.35, -0.75, -0.76);
  mesh(fries, new T.CylinderGeometry(0.332, 0.246, 0.55, 6), red).scale.z = 0.7;
  for (let i = 0; i < 17; i++) {
    const x = ((i % 6) - 2.5) * 0.081,
      z = Math.floor(i / 6) * 0.081 - 0.08;
    box(
      fries,
      gold,
      x,
      0.364 + random() * 0.12,
      z,
      0.074,
      0.63 + random() * 0.23,
      0.075,
      0.015,
    ).rotation.z = -x * 1.2 + 0.09 * random();
  }
  mesh(
    fries,
    new T.PlaneGeometry(0.32, 0.139),
    logo(),
    0,
    0.018,
    0.183,
  ).rotation.x = 0.1;
  mesh(cup, new T.CylinderGeometry(0.328, 0.245, 1, 48), red, 0, 0.5);
  for (const [y, r] of [
    [1, 0.353],
    [1.055, 0.321],
  ])
    mesh(cup, new T.CylinderGeometry(r, r, 0.065, 48), white, 0, y);
  mesh(
    cup,
    new T.CylinderGeometry(0.024, 0.024, 0.64, 12),
    red,
    0.09,
    1.33,
  ).rotation.z = -0.24;
  mesh(
    cup,
    new T.PlaneGeometry(0.36, 0.15),
    logo(),
    0,
    0.52,
    0.297,
  ).rotation.x = -0.08;
  fries.rotation.z = 0.17;
  cup.rotation.z = -0.11;
  return model;
}

export function pizza() {
  const model = new T.Group(),
    random = sequence(821);
  const dough = texture("#e69246", 1.55, 122, 2),
    sauce = texture("#e43610", 0.55, 100, 2),
    cheese = texture("#ffd478", 0.77, 113, 2, 0.35);
  const pepper = texture("#c02b12", 0.65, 129, 2, 0.28),
    basil = texture("#408b17", 0.4, 92, 1);
  basil.side = T.DoubleSide;
  const burn = new T.Color("#843109"),
    mozzarella = new T.Color("#fff0c1");
  const fleck = new T.SphereGeometry(1, 10, 6),
    toasted = material("#ffffff", 0.48);
  const disc = new T.CylinderGeometry(0.152, 0.151, 0.023, 26);
  const wedges: T.Group[] = [],
    toppings: T.Group[] = [];
  const span = PI / 4;
  const crumb = texture("#f7c680", 0.8, 61, 2);
  crumb.side = T.DoubleSide;
  const cut = new T.PlaneGeometry(1, 1);
  const cap = new T.CircleGeometry(0.13, 22);
  for (let i = 0; i < 8; i++) {
    const slice = group(model);
    slice.rotation.y = i * span - 0.42;
    wedges.push(slice);
    const top = group(slice);
    toppings.push(top);
    for (const [r, h, y, mat] of [
      [1.28, 0.135, 0, dough],
      [1.2, 0.035, 0.067, sauce],
      [1.16, 0.039, 0.09, cheese],
    ] as const) {
      mesh(
        slice,
        new T.CylinderGeometry(r, r, h, 32, 1, false, 0.004, span - 0.008),
        mat,
        0,
        y,
      );
      // Cylinder sectors only include the curved wall. Seal the two radial cuts.
      for (const a of [0.004, span - 0.004]) {
        const side = mesh(
          slice,
          cut,
          mat === dough ? crumb : mat,
          r * 0.5 * sin(a),
          y,
          r * 0.5 * cos(a),
        );
        side.scale.set(r, h, 1);
        side.rotation.y = a - PI / 2;
        if (mat !== dough) mat.side = T.DoubleSide;
      }
    }
    for (const a of [0, span]) {
      mesh(
        slice,
        cap,
        crumb,
        1.209 * sin(a),
        0.055,
        1.209 * cos(a),
      ).rotation.y = a + PI / 2;
    }
    const rim = surface(45, 18, (u, v) => {
      const angle = u * span,
        h = v * circle,
        rad = 0.127 + 0.015 * sin(19 * angle + i) + random() * 0.017,
        r = 1.209 + rad * cos(h);
      return [r * sin(angle), 0.055 + rad * sin(h), r * cos(angle)];
    });
    dough.side = T.DoubleSide;
    mesh(slice, rim, dough);
    // One instance buffer per wedge lets the charred patches travel with the slice.
    const spots = new T.InstancedMesh(fleck, toasted, 42);
    const dot = new T.Object3D();
    for (let k = 0; k < spots.count; k++) {
      const a = span * random(),
        r = k < 10 ? 1.21 : random() * 0.94 + 0.18;
      dot.position.set(r * sin(a), k < 10 ? 0.178 : 0.107, r * cos(a));
      dot.scale.set(0.016 + random() * 0.042, 0.006, 0.011 + random() * 0.015);
      dot.rotation.y = a * 5;
      dot.updateMatrix();
      spots.setMatrixAt(k, dot.matrix);
      spots.setColorAt(k, k < 10 || k % 3 === 0 ? burn : mozzarella);
    }
    spots.receiveShadow = true;
    slice.add(spots);
    for (const [angle, r] of [
      [0.34, 0.46],
      [0.2, 0.915],
      [0.58, 0.886],
    ]) {
      mesh(top, disc, pepper, r * sin(angle), 0.129, r * cos(angle));
    }
    const leaf = mesh(
      top,
      surface(10, 20, (u, v) => {
        const x = (u - 0.5) * 0.21 * sin(v * PI);
        return [
          x,
          0.03 * cos(v * PI) + 0.042 * Math.abs(x * 10),
          v * 0.41 - 0.2,
        ];
      }),
      basil,
      0.32,
      0.18,
      0.6,
    );
    leaf.rotation.y = i * 3.6;
  }
  // The ends of each stretch stay attached to the cut and the moving wedge.
  const pulled = wedges[3],
    up = new T.Vector3(0, 1, 0),
    delta = new T.Vector3();
  const strands = [0.12, 0.28, 0.71, 0.79, 0.94].map((r, i) => {
    const a = i % 2 ? span : 0;
    const point = new T.Vector3(r * sin(a), 0.09, r * cos(a));
    const start = point.clone().applyQuaternion(pulled.quaternion);
    const thread = mesh(
      model,
      new T.CylinderGeometry(0.009, 0.013, 1, 7),
      cheese,
    );
    return { start, point, thread };
  });
  return {
    model,
    pose: (enter: number, lift: number, time: number) => {
      wedges[3].position.set(0.17 * lift, lift * 0.58, -0.12 * lift);
      wedges[3].rotation.x = -0.15 * lift;
      wedges[3].rotation.z = -0.08 * lift;
      for (const { start, point, thread } of strands) {
        thread.visible = lift > 0.015;
        if (!thread.visible) continue;
        delta
          .copy(point)
          .applyQuaternion(pulled.quaternion)
          .add(pulled.position)
          .sub(start);
        thread.position.copy(start).addScaledVector(delta, 0.5);
        thread.scale.set(1 - lift * 0.47, delta.length(), 1 - lift * 0.47);
        thread.quaternion.setFromUnitVectors(up, delta.normalize());
      }
      toppings.forEach((top, i) => {
        top.position.y = (1 - enter) ** 2 * (0.45 + i * 0.07);
        top.children.at(-1)!.rotation.y = i * 3.6 + 0.13 * sin(time + i);
      });
    },
  };
}

export function scooter() {
  const model = new T.Group(),
    red = material("#e4271c", 0.23, 0.25),
    black = material("#222329"),
    steel = material("#a7abb4", 0.25, 0.65),
    cream = material("#ffefc8");
  const wheels = [-1, 0.95].map((x) => {
    const w = group(model, x, -0.57);
    mesh(w, new T.TorusGeometry(0.281, 0.096, 18, 48), black);
    mesh(w, new T.TorusGeometry(0.196, 0.027, 12, 40), steel);
    for (let i = 0; i < 4; i++)
      box(w, steel, 0, 0, 0, 0.033, 0.4, 0.087).rotation.z = (i * PI) / 4;
    oval(w, black, 0, 0, 0, 0.088, 0.088, 0.112);
    return w;
  });
  box(model, black, -0.16, -0.35, 0, 1.8, 0.14, 0.52);
  oval(model, red, -0.77, -0.15, 0, 0.709, 0.397, 0.412);
  box(model, black, -0.646, 0.236, 0, 1.18, 0.17, 0.62, 0.076);
  box(model, red, 0.6, 0.06, 0, 0.24, 1.19, 0.57, 0.116).rotation.z = 0.34;
  box(model, steel, 0.82, -0.28, 0, 0.117, 0.7, 0.18).rotation.z = 0.39;
  oval(model, red, 0.954, -0.286, 0, 0.407, 0.124, 0.255);
  oval(model, red, 0.466, 0.654, 0, 0.265, 0.17, 0.247);
  oval(model, cream, 0.669, 0.662, 0, 0.076, 0.126, 0.148);
  box(model, black, 0.4, 0.676, 0, 0.068, 0.068, 1.09);
  for (const side of [-1, 1]) {
    box(model, steel, 0.34, 0.83, 0.38 * side, 0.029, 0.386, 0.032).rotation.z =
      0.39;
    oval(model, black, 0.257, 1.005, 0.38 * side, 0.09, 0.069, 0.046);
    box(model, steel, -0.77, -0.153, 0.406 * side, 0.395, 0.046, 0.023);
  }
  box(model, red, -0.964, 0.756, 0, 0.931, 0.855, 0.785, 0.092);
  box(model, black, -0.964, 1.005, 0, 0.94, 0.047, 0.796);
  mesh(model, new T.PlaneGeometry(0.732, 0.31), logo(), -0.96, 0.688, 0.399);
  const path = new T.CatmullRomCurve3([
    new T.Vector3(-3, -0.967, -0.72),
    new T.Vector3(-1.43, -0.967, -0.46),
    new T.Vector3(-0.41, -0.967, 0.37),
    new T.Vector3(2.42, -0.967, 0.12),
  ]);
  const route = mesh(model, new T.TubeGeometry(path, 80, 0.023, 8, false), red);
  return {
    model,
    pose: (travel: number) => {
      wheels.forEach((w) => (w.rotation.z = -travel / 0.377));
      route.geometry.setDrawRange(
        0,
        Math.floor(Math.min(1, travel / 5) * 80) * 48,
      );
    },
  };
}
