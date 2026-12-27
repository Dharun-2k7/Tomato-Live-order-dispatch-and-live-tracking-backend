import { useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { Canvas, useFrame, useThree } from "@react-three/fiber";
import { Shadow } from "@react-three/drei";
import { RoomEnvironment } from "three/examples/jsm/environments/RoomEnvironment.js";
import * as T from "three";
import { gsap } from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import { burger } from "./burger";
import { pizza, scooter, sides } from "./sides";
import { dispose, sin } from "./surfaces";

gsap.registerPlugin(ScrollTrigger);
type Playhead = { p: number; x: number; y: number; ready: () => void };
const ramp = T.MathUtils.smoothstep;

function World({ state }: { state: Playhead }) {
  const { scene, gl, viewport, camera, setDpr } = useThree();
  const food = useMemo(burger, []);
  const [second, show] = useState(false);
  const extra = useMemo(
    () => (second ? { pie: pizza(), bike: scooter(), snack: sides() } : null),
    [second],
  );
  const clock = useRef({ time: 0, frames: 0, slow: 0, rx: 0, ry: 0 });
  useEffect(() => {
    const generator = new T.PMREMGenerator(gl),
      room = new RoomEnvironment();
    const light = generator.fromScene(room, 0.04);
    scene.environment = light.texture;
    scene.environmentIntensity = 0.36;
    room.dispose();
    generator.dispose();
    return () => {
      scene.environment = null;
      light.dispose();
      dispose(food.model);
    };
  }, [food, gl, scene]);
  useEffect(
    () => () => {
      if (extra) {
        dispose(extra.pie.model);
        dispose(extra.bike.model);
        dispose(extra.snack);
      }
    },
    [extra],
  );
  useFrame((_, dt) => {
    const c = clock.current;
    c.time += Math.min(dt, 0.05);
    c.frames++;
    if (c.frames === 2) state.ready();
    if (c.frames > 12 && c.frames <= 72 && dt > 0.036) c.slow++;
    if (c.frames === 73 && c.slow > 20) setDpr(0.85);
    const { p, x, y } = state;
    c.rx = T.MathUtils.damp(c.rx, y, 5, dt);
    c.ry = T.MathUtils.damp(c.ry, x, 5, dt);
    if (!second && p > 0.25) show(true);
    const open = ramp(p, 0.025, 0.225) * (1 - ramp(p, 0.295, 0.409));
    const turn = ramp(p, 0.385, 0.535),
      depart = ramp(p, 0.68, 0.853),
      drive = ramp(p, 0.685, 0.87);
    const intro = ramp(c.time, 0, 1.12);
    const size = Math.min(viewport.width / 3.25, viewport.height / 2.98);
    camera.position.set(
      -0.26 * drive,
      0.28 + 0.1 * open,
      6.2 + 0.48 * (1 - intro) - 0.27 * open,
    );
    camera.lookAt(0, 0, 0);
    const b = food.model;
    b.visible = turn < 1;
    if (b.visible) {
      food.pose(open, c.time);
      b.position.set(
        -turn * size * 3.4,
        size * (0.028 * sin(c.time * 1.47) - 0.61 * open + 0.15 * (1 - intro)),
        0,
      );
      b.rotation.set(
        0.115 - c.rx * 0.115 + 0.025 * sin(c.time),
        0.4 * intro + c.ry * 0.36 + p * 4.2,
        -0.114 + 0.055 * open - 0.25 * turn,
      );
      b.scale.setScalar(size * (1.045 - 0.45 * open));
    }
    if (!extra) return;
    const { pie, bike, snack } = extra;
    const pieVisible = turn > 0 && depart < 1;
    pie.model.visible = pieVisible;
    bike.model.visible = drive > 0;
    snack.visible = p > 0.31 && p < 0.48;
    if (snack.visible) {
      const s = ramp(p, 0.31, 0.377) * (1 - ramp(p, 0.398, 0.48));
      snack.scale.setScalar(size * s * 0.86);
      snack.position.set(-turn * size * 3.4, 0.04, 0);
    }
    if (pieVisible) {
      pie.model.position.set((1 - turn + depart) * size * 3.45, 0.09 * size, 0);
      pie.model.rotation.set(
        0.92 - 0.23 * turn + 0.04 * sin(c.time),
        -1.8 + turn * 1.77 + depart * 1.23,
        -0.13,
      );
      pie.model.scale.setScalar(size * 0.966);
      pie.pose(ramp(p, 0.46, 0.6), ramp(p, 0.56, 0.68), c.time);
    }
    if (bike.model.visible) {
      bike.model.position.set((drive - 1) * 3.61 * size, -0.081 * size, 0);
      bike.model.scale.setScalar(size * 0.91);
      bike.model.rotation.y = -0.46 + 0.18 * drive + 0.04 * sin(c.time);
      bike.pose(drive * 3.96);
    }
  });
  return (
    <>
      <hemisphereLight args={["#fff8ed", "#f2c1a4", 0.81]} />
      <directionalLight
        color="#fff3df"
        position={[-3, 5, 4]}
        intensity={2.18}
        castShadow
        shadow-mapSize={[1024, 1024]}
        shadow-bias={-0.00025}
        shadow-normalBias={0.009}
        shadow-camera-left={-2.6}
        shadow-camera-right={2.6}
        shadow-camera-top={2.6}
        shadow-camera-bottom={-2.6}
      />
      <directionalLight color="#ffe1be" position={[2, 3, -4]} intensity={3.4} />
      <directionalLight color="#f4faff" position={[4, 1, 2]} intensity={0.68} />
      <Shadow
        position={[0, -Math.min(viewport.height, viewport.width) * 0.429, 0]}
        rotation={[-Math.PI / 2.5, 0, 0]}
        scale={[3, 0.56, 1]}
        color="#56260d"
        opacity={0.42}
      />
      <primitive object={food.model} />
      {extra && (
        <>
          <primitive object={extra.pie.model} />
          <primitive object={extra.snack} />
          <primitive object={extra.bike.model} />
        </>
      )}
    </>
  );
}
export default function Studio({
  host,
  phase,
  fail,
}: {
  fail: () => void;
  host: RefObject<HTMLElement | null>;
  phase: (index: number) => void;
}) {
  const [active, play] = useState(true);
  const [state] = useState<Playhead>(() => ({
    p: 0,
    x: 0,
    y: 0,
    ready: () => host.current?.classList.add("rendered"),
  }));
  useEffect(() => {
    const el = host.current!;
    const trigger = ScrollTrigger.create({
      trigger: el,
      start: "top top",
      end: "bottom bottom",
      onUpdate: ({ progress: p }) => {
        state.p = p;
        el.style.setProperty("--read", String(p));
        phase(p < 0.125 ? 0 : p < 0.425 ? 1 : p < 0.767 ? 2 : 3);
      },
    });
    const pointer = (e: PointerEvent) => {
      state.x = (e.clientX / innerWidth) * 2 - 1;
      state.y = (e.clientY / innerHeight) * 2 - 1;
    };
    let visible = true;
    function sync() {
      play(visible && !document.hidden);
    }
    const observer = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting;
      sync();
    });
    observer.observe(el);
    window.addEventListener("pointermove", pointer);
    document.addEventListener("visibilitychange", sync);
    ScrollTrigger.refresh();
    return () => {
      trigger.kill();
      observer.disconnect();
      window.removeEventListener("pointermove", pointer);
      document.removeEventListener("visibilitychange", sync);
    };
  }, [state, host, phase]);
  return (
    <Canvas
      frameloop={active ? "always" : "never"}
      dpr={[1, 1.4]}
      shadows="soft"
      camera={{ position: [0, 0.28, 6.2], fov: 31 }}
      gl={{ antialias: true, alpha: true, powerPreference: "low-power" }}
      onCreated={({ gl }) => {
        gl.domElement.addEventListener("webglcontextlost", () => {
          host.current?.classList.remove("rendered");
          fail();
        });
      }}
    >
      <World state={state} />
    </Canvas>
  );
}
