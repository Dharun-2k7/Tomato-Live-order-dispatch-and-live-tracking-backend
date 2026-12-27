import * as T from "three";
import {
  abs,
  circle,
  cos,
  group,
  material,
  mesh,
  oval,
  PI,
  pow,
  sequence,
  sin,
  surface,
  texture,
} from "./surfaces";

function bread(target: T.Group, top: boolean) {
  const random = sequence(top ? 55 : 36);
  const mat = texture("#ffffff", 0.86, 75, 6, 0.38);
  mat.vertexColors = true;
  const profile = new T.CatmullRomCurve3(
    (top
      ? [
          [0, 0],
          [0.85, 0],
          [0.975, 0.037],
          [1, 0.13],
          [0.964, 0.26],
          [0.855, 0.39],
          [0.69, 0.49],
          [0.45, 0.555],
          [0.21, 0.58],
          [0, 0.588],
        ]
      : [
          [0, 0],
          [0.77, 0],
          [0.916, 0.04],
          [0.965, 0.15],
          [0.974, 0.25],
          [0.92, 0.293],
          [0.6, 0.3],
          [0, 0.3],
        ]
    ).map(([x, y]) => new T.Vector3(x, y, 0)),
  );
  function point(a: number, v: number) {
    const { x, y } = profile.getPoint(v);
    const r =
      x *
      (1 +
        0.009 * cos(a * 3) +
        0.007 * sin(7 * a + 3 * v) +
        0.004 * sin(19 * a + 13 * v));
    const h =
      y +
      x *
        (0.009 * sin(5 * a) +
          0.004 * cos(a * 19 + v * 8) +
          0.003 * sin(44 * a + v * 19));
    return new T.Vector3(r * cos(a), h, r * sin(a));
  }
  const crust = surface(144, 48, (u, v) => {
    const a = circle * u,
      p = point(a, v);
    const tone = top ? p.y : 0.32 - p.y;
    const tint = new T.Color("#ffe0a1")
      .lerp(
        new T.Color("#dc690f"),
        T.MathUtils.smoothstep(tone + 0.028 * sin(11 * a) * p.x, 0.028, 0.19),
      )
      .lerp(
        new T.Color("#99300d"),
        T.MathUtils.smoothstep(tone, 0.16, 0.56) * 0.41,
      );
    return [p.x, p.y, p.z, tint.multiplyScalar(0.86 + random() * 0.19)];
  });
  mesh(target, crust, mat);
  if (!top) return;
  const seeds = new T.InstancedMesh(
    new T.SphereGeometry(1, 9, 7),
    material("#ffdf9e"),
    230,
  );
  const seed = new T.Object3D();
  for (let i = 0; i < seeds.count; i++) {
    const a = circle * random(),
      v = 0.4 + 0.55 * random() ** 1.55;
    const pos = point(a, v);
    const normal = point(a, v + 0.001)
      .sub(pos)
      .cross(point(a + 0.001, v).sub(pos))
      .normalize();
    seed.position.copy(pos).addScaledVector(normal, 0.005);
    seed.quaternion.setFromUnitVectors(new T.Vector3(0, 1, 0), normal);
    seed.rotateY(circle * random());
    seed.scale.set(0.023 + random() * 0.016, 0.008, 0.011 + random() * 0.005);
    seed.updateMatrix();
    seeds.setMatrixAt(i, seed.matrix);
  }
  seeds.castShadow = true;
  target.add(seeds);
}
function patty(root: T.Group) {
  const random = sequence(991),
    meat = texture("#ffffff", 3.6, 185, 6, 0.38);
  meat.vertexColors = true;
  mesh(
    root,
    surface(200, 54, (u, v) => {
      const a = circle * u,
        t = PI * (v - 0.5);
      const char = random();
      const r =
        (0.975 +
          0.016 * sin(a * 7) +
          0.018 * sin(a * 14 + v * 4) +
          0.011 * sin(a * 42 - v * 12) +
          0.044 * (random() - 0.5)) *
        pow(Math.max(0, cos(t)), 0.24);
      const y =
        0.16 * Math.sign(t) * pow(abs(sin(t)), 0.42) +
        0.014 * sin(a * 10) +
        0.035 * (random() - 0.5);
      const color = new T.Color("#40180d").lerp(
        new T.Color("#ac5629"),
        char * char,
      );
      return [
        r * cos(a),
        y,
        r * sin(a),
        color.multiplyScalar(sin(a * 33 + v * 4) > 0.76 ? 0.45 : 1),
      ];
    }),
    meat,
  );
}
function cheddar(root: T.Group) {
  const mat = texture("#ff9c0a", 0.14, 33, 3, 0.28);
  mat.side = T.DoubleSide;
  const geo = surface(75, 75, (u, v) => {
    const x = (u - 0.5) * 1.846,
      z = (v - 0.5) * 1.846;
    const r = Math.hypot(x, z),
      drip = Math.max(0, r - 0.975);
    const s = (r - 0.49 * drip) / r;
    return [
      x * s,
      0.026 +
        0.008 * sin(x * 6 + z * 7) -
        pow(drip, 1.35) * (1.1 + 0.29 * cos(x * 7)),
      z * s,
    ];
  });
  mesh(root, geo, mat);
  // A thin rolled edge makes the corners visible from below.
  for (let i = 0; i < 4; i++) {
    const line = Array.from({ length: 76 }, (_, k) =>
      new T.Vector3().fromBufferAttribute(
        geo.attributes.position,
        [k, 75 * 76 + k, k * 76, k * 76 + 75][i],
      ),
    );
    mesh(
      root,
      new T.TubeGeometry(new T.CatmullRomCurve3(line), 75, 0.013, 5, false),
      mat,
    );
  }
}
function lettuce(root: T.Group, seed: number) {
  const mat = texture("#d9ec8b", 0.81, 100, 5, 0.55);
  mat.side = T.DoubleSide;
  mat.vertexColors = true;
  for (let layer = 0; layer < 2; layer++) {
    const sheet = surface(380, 32, (u, v) => {
      const a = u * circle + (layer + seed) * 0.62;
      const r =
        v *
        (1.091 + 0.06 * sin(7 * a) + 0.034 * cos(a * 17) + 0.018 * sin(41 * a));
      const y =
        pow(v, 3) *
        (0.082 * sin(9 * a + layer) +
          0.062 * cos(23 * a + v * 7) +
          0.017 * cos(a * 67 + v * 9));
      const c = new T.Color("#c5e445").lerp(
        new T.Color("#225803"),
        0.5 + 0.22 * sin(15 * a) + 0.23 * cos(v * 7 + 29 * a),
      );
      return [r * cos(a), y, r * sin(a), c];
    });
    mesh(root, sheet, mat, 0, layer * 0.035, 0).rotation.y = layer * 2;
  }
}
function tomatoes(root: T.Group) {
  const skin = texture("#df1c0a", 0.45, 82, 3, 0.24),
    pulp = texture("#fa4d28", 0.45, 89, 2, 0.26),
    pips = material("#ffce69");
  const slices = [];
  for (let i = 0; i < 3; i++) {
    const a = PI / 2 + (i * circle) / 3,
      slice = group(root);
    mesh(slice, new T.CylinderGeometry(0.475, 0.478, 0.124, 64), skin);
    mesh(slice, new T.CylinderGeometry(0.435, 0.435, 0.135, 48), pulp);
    for (let j = 0; j < 5; j++) {
      const b = (circle * j) / 5;
      oval(
        slice,
        skin,
        0.27 * cos(b),
        0.067,
        0.27 * sin(b),
        0.109,
        0.004,
        0.069,
      ).rotation.y = -b;
      oval(
        slice,
        pips,
        0.264 * cos(b),
        0.071,
        0.264 * sin(b),
        0.029,
        0.004,
        0.014,
      ).rotation.y = -b;
    }
    slices.push({ slice, a });
  }
  return slices;
}
function onions(root: T.Group) {
  const layers = [
    material("#8f1557", 0.35),
    material("#fff0ed", 0.35),
    material("#be5997", 0.35),
  ];
  return Array.from({ length: 4 }, () => {
    const ring = group(root);
    for (let j = 0; j < 3; j++) {
      const rad = 0.394 - j * 0.035;
      mesh(
        ring,
        new T.TorusGeometry(rad, 0.024, 10, 56),
        layers[j],
      ).rotation.x = PI / 2;
    }
    return ring;
  });
}

export function burger() {
  const model = new T.Group();
  const base = group(model),
    lower = group(model),
    grill = group(model),
    cheese = group(model),
    red = group(model),
    purple = group(model),
    leaf = group(model),
    bun = group(model);
  bread(base, false);
  bread(bun, true);
  patty(grill);
  cheddar(cheese);
  lettuce(lower, 7);
  lettuce(leaf, 1);
  const slices = tomatoes(red),
    rings = onions(purple);
  const random = sequence(524),
    crumb = material("#efad46");
  const crumbs = Array.from({ length: 18 }, () => ({
    m: oval(model, crumb, 0, 0, 0, 0.012, 0.023, 0.01),
    a: random() * circle,
    h: random() * 1.65 - 0.82,
  }));
  function pose(t: number, time: number) {
    base.position.y = -0.91;
    lower.position.y = -0.574 + 0.217 * t;
    grill.position.y = -0.36 + 0.478 * t;
    cheese.position.y = -0.19 + 0.87 * t;
    cheese.rotation.y = 0.59 + 0.34 * t;
    red.position.y = -0.052 + 1.16 * t;
    slices.forEach(({ slice, a }) => {
      const r = 0.56 + 0.18 * t;
      slice.position.set(cos(a) * r, 0, sin(a) * r);
      slice.rotation.x = 0.09 * t;
    });
    purple.position.y = 0.071 + 1.42 * t;
    rings.forEach((ring, i) => {
      const a = 0.7 + (i * PI) / 2,
        r = 0.58 + 0.32 * t;
      ring.position.set(cos(a) * r, 0.059 * (i % 2), sin(a) * r);
      ring.rotation.z = 0.19 * t * sin(3 * a);
    });
    leaf.position.y = 0.204 + 1.72 * t;
    leaf.rotation.y = t * 0.54;
    bun.position.y = 0.316 + 2 * t;
    bun.rotation.z = -0.07 * t;
    crumbs.forEach(({ m, a, h }) => {
      m.position.set(
        1.39 * cos(a),
        h + 0.08 * sin(time + a * 4),
        1.32 * sin(a),
      );
      m.rotation.z = a + time * 0.32;
    });
  }
  pose(0, 0);
  return { model, pose };
}
