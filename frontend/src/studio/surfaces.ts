import * as T from "three";

export const { sin, cos, PI, pow, abs } = Math;
export const circle = 2 * PI;
export function sequence(seed: number) {
  return () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return seed / 4294967296;
  };
}
export function group(parent: T.Object3D, x = 0, y = 0, z = 0) {
  const g = new T.Group();
  g.position.set(x, y, z);
  parent.add(g);
  return g;
}
export function material(color: string, roughness = 0.52, metalness = 0) {
  return new T.MeshStandardMaterial({ color, roughness, metalness });
}
export function mesh(
  parent: T.Object3D,
  geo: T.BufferGeometry,
  mat: T.Material,
  x = 0,
  y = 0,
  z = 0,
) {
  const m = new T.Mesh(geo, mat);
  m.position.set(x, y, z);
  m.castShadow = m.receiveShadow = true;
  parent.add(m);
  return m;
}
export function oval(
  parent: T.Object3D,
  mat: T.Material,
  x: number,
  y: number,
  z: number,
  w: number,
  h: number,
  d: number,
) {
  const m = mesh(parent, new T.SphereGeometry(1, 24, 16), mat, x, y, z);
  m.scale.set(w, h, d);
  return m;
}
// Periodic value noise gives the crust a colour map and its matching tangent-space normals.
export function texture(
  base: string,
  depth: number,
  grain: number,
  repeat: number,
  rough = 0.51,
) {
  const size = 256,
    random = sequence(73);
  const height = new Float32Array(size * size);
  for (let cells = 8; cells <= size; cells *= 2) {
    const grid = Float32Array.from(
      { length: cells * cells },
      () => random() - 0.5,
    );
    const at = (x: number, y: number) =>
      grid[(x % cells) + cells * (y % cells)];
    for (let y = 0; y < size; y++)
      for (let x = 0; x < size; x++) {
        const u = (x * cells) / size,
          v = (y * cells) / size,
          i = Math.floor(u),
          j = Math.floor(v);
        const a = T.MathUtils.lerp(at(i, j), at(i + 1, j), u - i);
        const b = T.MathUtils.lerp(at(i, j + 1), at(i + 1, j + 1), u - i);
        height[x + y * size] +=
          T.MathUtils.lerp(a, b, v - j) * pow(8 / cells, 0.3);
      }
  }
  const color = new Uint8ClampedArray(size * size * 4),
    normal = new Uint8ClampedArray(size * size * 4);
  const sample = (x: number, y: number) =>
    height[((x + size) % size) + size * ((y + size) % size)];
  for (let y = 0; y < size; y++)
    for (let x = 0; x < size; x++) {
      const offset = 4 * (x + size * y),
        shade = sample(x, y) * grain;
      color.set(
        [232 + shade, 222 + shade * 1.25, 210 + shade * 1.55, 255],
        offset,
      );
      const n = new T.Vector3(
        depth * (sample(x - 1, y) - sample(x + 1, y)),
        depth * (sample(x, y - 1) - sample(x, y + 1)),
        1,
      ).normalize();
      normal.set(
        [128 + 127 * n.x, 128 + 127 * n.y, 128 + 127 * n.z, 255],
        offset,
      );
    }
  function map(data: Uint8ClampedArray) {
    const tex = new T.DataTexture(new Uint8Array(data.buffer), size, size);
    tex.wrapS = tex.wrapT = T.RepeatWrapping;
    tex.repeat.set(repeat, Math.max(1, repeat * 0.35));
    tex.generateMipmaps = true;
    tex.magFilter = T.LinearFilter;
    tex.minFilter = T.LinearMipmapLinearFilter;
    tex.needsUpdate = true;
    return tex;
  }
  const mat = material(base, rough);
  mat.map = map(color);
  mat.normalMap = map(normal);
  return mat;
}

// Model irregular surfaces as rows of vertices with their own UV coordinates.
export function surface(
  cols: number,
  rows: number,
  point: (u: number, v: number) => [number, number, number, T.Color?],
) {
  const geo = new T.PlaneGeometry(1, 1, cols, rows),
    p = geo.attributes.position,
    colors = [];
  for (let y = 0; y <= rows; y++)
    for (let x = 0; x <= cols; x++) {
      const [a, b, c, tint] = point(x / cols, y / rows);
      p.setXYZ(x + y * (cols + 1), a, b, c);
      if (tint) colors.push(tint.r, tint.g, tint.b);
    }
  if (colors.length)
    geo.setAttribute("color", new T.Float32BufferAttribute(colors, 3));
  geo.computeVertexNormals();
  return geo;
}
export function dispose(root: T.Object3D) {
  const resources = new Set<T.BufferGeometry | T.Material | T.Texture>();
  root.traverse((o) => {
    if (o instanceof T.Mesh) {
      resources.add(o.geometry);
      for (const m of [o.material].flat()) {
        resources.add(m);
        if (m.map) resources.add(m.map);
        if (m.normalMap) resources.add(m.normalMap);
      }
      if (o instanceof T.InstancedMesh) o.dispose();
    }
  });
  resources.forEach((r) => r.dispose());
}
