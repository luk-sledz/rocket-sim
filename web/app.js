import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";


const liveBar = document.getElementById("live-bar");
const statusEl = document.getElementById("status");

// ---------- scena, kamera, renderer ----------
const scene = new THREE.Scene();
scene.background = new THREE.Color(0x87a8d0);

const camera = new THREE.PerspectiveCamera(
  50, window.innerWidth / window.innerHeight, 1, 5000
);
camera.position.set(0, 100, 400);

const renderer = new THREE.WebGLRenderer({ antialias: true });
renderer.setSize(window.innerWidth, window.innerHeight);
// WebGL canvas na całe okno — musi być POD panelem (Firefox bywa czuły na kolejność warstw).
renderer.domElement.style.position = "fixed";
renderer.domElement.style.inset = "0";
renderer.domElement.style.zIndex = "0";
document.body.appendChild(renderer.domElement);

// Obracanie/zoom myszką wokół punktu, na który patrzy kamera (target).
const controls = new OrbitControls(camera, renderer.domElement);
// needsRender: rysujemy scenę tylko, gdy coś się zmieniło (nowy stan, kamera,
// ruch ramion, płomień). Dzięki temu w pauzie GPU nie renderuje niepotrzebnie klatek.
let needsRender = true;
controls.addEventListener("change", () => { needsRender = true; });
controls.target.set(0, 100, 0);
controls.minDistance = 50;
controls.maxDistance = 2000;
controls.update();

// ---------- światła (materiały Standard bez światła byłyby czarne) ----------
scene.add(new THREE.AmbientLight(0xffffff, 0.6));
const sun = new THREE.DirectionalLight(0xffffff, 1.0);
sun.position.set(200, 500, 300);
scene.add(sun);

// ---------- ziemia i wieża ----------
const ground = new THREE.Mesh(
  new THREE.BoxGeometry(10000, 2, 10000),
  new THREE.MeshStandardMaterial({ color: 0x3a6b35 })
);
ground.position.y = -1; // górna ściana dokładnie na Y = 0
scene.add(ground);

// ---------- Mechazilla: wieża kratownicowa + ruchome ramiona ----------
// Rakieta celuje w X = 0 (control.LateralDesiredVx), środek masy na ARM_Y.
const TOWER_HEIGHT = 140; // m, całkowita wysokość wieży
const ARM_Y = 125;        // = rocket.TowerHeight w Go (wysokość chwytu)
const TOWER_W = 15;       // m, podstawa 15 × 15
const TOWER_X = 25.5;     // środek wieży; ściana od strony rakiety na X = 18
const FACE_X = TOWER_X - TOWER_W / 2;
const CAR_FRONT = FACE_X - 3.3; // przednia ściana wózka (przed słupami wieży)
const PIVOT_X = CAR_FRONT - 0.7; // oś zawiasu ramienia (słupek przylega do wózka)
const ARM_LEN = 24;       // od zawiasu (X = 14) do 10 m za osią rakiety
const ARM_Z = 6.5;        // zamknięte: odbojnik ~4.8 m od osi, promień kadłuba 4.6
const ARM_OPEN = THREE.MathUtils.degToRad(70);
// Czas zamykania ramion steruje serwer (rocket.ArmCloseTime → catchProgress).

const towerMat = new THREE.MeshStandardMaterial({ color: 0x4a5a63, metalness: 0.4, roughness: 0.6 });
const armMat = new THREE.MeshStandardMaterial({ color: 0x2b3135, metalness: 0.6, roughness: 0.45 });
const padMat = new THREE.MeshStandardMaterial({ color: 0xb8bcbf, metalness: 0.3, roughness: 0.5 });

// Belka między punktami a i b: jeden wspólny sześcian 1×1×1, rozciągnięty i obrócony.
const unitBox = new THREE.BoxGeometry(1, 1, 1);
const UP = new THREE.Vector3(0, 1, 0);
function addBeam(parent, a, b, t, mat) {
  const d = new THREE.Vector3().subVectors(b, a);
  const m = new THREE.Mesh(unitBox, mat);
  m.scale.set(t, d.length(), t);
  m.position.addVectors(a, b).multiplyScalar(0.5);
  m.quaternion.setFromUnitVectors(UP, d.normalize());
  parent.add(m);
}
const v = (x, y, z) => new THREE.Vector3(x, y, z);

const tower = new THREE.Group();
tower.position.set(TOWER_X, 0, 0);
{
  const h = TOWER_W / 2;
  const corners = [v(-h, 0, -h), v(h, 0, -h), v(h, 0, h), v(-h, 0, h)];
  for (const c of corners) addBeam(tower, c, v(c.x, TOWER_HEIGHT, c.z), 1.6, towerMat);

  const SEG = 10; // m, wysokość jednego segmentu kratownicy
  for (let y0 = 0; y0 < TOWER_HEIGHT; y0 += SEG) {
    const y1 = y0 + SEG;
    for (let i = 0; i < 4; i++) {
      const a = corners[i], b = corners[(i + 1) % 4];
      addBeam(tower, v(a.x, y1, a.z), v(b.x, y1, b.z), 0.8, towerMat); // poziom
      addBeam(tower, v(a.x, y0, a.z), v(b.x, y1, b.z), 0.5, towerMat); // krzyż X
      addBeam(tower, v(b.x, y0, b.z), v(a.x, y1, a.z), 0.5, towerMat);
    }
  }
}
scene.add(tower);

// ---------- plac, fundament wieży, podest startowy ----------
// Ziemia ma górę na Y = 0, więc plac wystaje 0.4 m (bez migotania z ziemią).
const concreteMat = new THREE.MeshStandardMaterial({ color: 0x9c9a94, roughness: 0.95 });
const mountMat = new THREE.MeshStandardMaterial({ color: 0x7d8e98, metalness: 0.3, roughness: 0.6 });

const PAD_H = 0.4;
const pad = new THREE.Mesh(new THREE.BoxGeometry(64, PAD_H, 56), concreteMat);
pad.position.set(11, PAD_H / 2, 0); // X: od −21 do 43; Z: ±28
scene.add(pad);

// Fundament wieży: betonowy blok szerszy o 2.5 m z każdej strony; słupy wchodzą w niego.
const FOUND_H = 3;
const found = new THREE.Mesh(
  new THREE.BoxGeometry(TOWER_W + 5, FOUND_H, TOWER_W + 5), concreteMat
);
found.position.set(TOWER_X, FOUND_H / 2, 0);
scene.add(found);

// Podest startowy (jak orbital launch mount): pierścień z otworem na silniki,
// na 6 pochylonych nogach. Środek na osi rakiety X = 0.
const MOUNT_Y = 18;      // m, spód pierścienia
const MOUNT_R = 8.5;     // m, promień zewnętrzny (kadłub 4.6 m)
const MOUNT_HOLE = 3.5;  // m, promień otworu
{
  // Pierścień = obrót przekroju (r, y) wokół osi Y.
  const profile = [
    new THREE.Vector2(MOUNT_HOLE, 0), new THREE.Vector2(MOUNT_R, 0),
    new THREE.Vector2(MOUNT_R, 2.5), new THREE.Vector2(MOUNT_HOLE, 2.5),
    new THREE.Vector2(MOUNT_HOLE, 0),
  ];
  const ring = new THREE.Mesh(
    new THREE.LatheGeometry(profile, 48),
    new THREE.MeshStandardMaterial({ color: 0x7d8e98, metalness: 0.3, roughness: 0.6, side: THREE.DoubleSide })
  );
  ring.position.set(0, MOUNT_Y, 0);
  scene.add(ring);

  // Nogi: górą przy pierścieniu (r = 7), dołem szerzej (r = 9.5), stoją na placu.
  for (let i = 0; i < 6; i++) {
    const a = (i / 6) * Math.PI * 2 + Math.PI / 6;
    const c = Math.cos(a), s = Math.sin(a);
    addBeam(
      scene,
      v(c * 9.5, PAD_H, s * 9.5),
      v(c * 7, MOUNT_Y + 0.5, s * 7),
      1.8, mountMat
    );
  }
  // Betonowe stopki pod nogami.
  for (let i = 0; i < 6; i++) {
    const a = (i / 6) * Math.PI * 2 + Math.PI / 6;
    const foot = new THREE.Mesh(new THREE.BoxGeometry(3.4, 0.9, 3.4), concreteMat);
    foot.position.set(Math.cos(a) * 9.5, PAD_H + 0.2, Math.sin(a) * 9.5);
    scene.add(foot);
  }
}

// Wózek: pierścień obejmujący wieżę na wysokości ramion (przód + boki + tył).
const CAR_H = 12, CAR_Y = ARM_Y - 2;
{
  const outer = TOWER_W / 2 + 1.3; // poza słupami narożnymi (pół grubości 0.8)
  const front = new THREE.Mesh(new THREE.BoxGeometry(2.5, CAR_H, 2 * outer + 1), armMat);
  front.position.set(CAR_FRONT + 1.25, CAR_Y, 0);
  const back = front.clone();
  back.position.x = TOWER_X + outer + 0.5;
  const sideLen = back.position.x - front.position.x;
  const sideA = new THREE.Mesh(new THREE.BoxGeometry(sideLen, CAR_H, 1), armMat);
  sideA.position.set((front.position.x + back.position.x) / 2, CAR_Y, outer);
  const sideB = sideA.clone();
  sideB.position.z = -outer;
  scene.add(front, back, sideA, sideB);
}

// Ramię wzdłuż −X od osi zawiasu (x = 0). Każdy element dotyka innego:
// słupek zawiasu przy wózku → podpora skośna → kratownica (2 płaszczyzny) → odbojnik.
// inner = −1 lub +1: strona Z zwrócona do rakiety.
function makeArm(inner) {
  const g = new THREE.Group();
  const top = 2, bot = -2, w = 1, step = 3;

  // Słupek zawiasu: od dołu do góry wózka, przylega do jego przedniej ściany.
  addBeam(g, v(0, CAR_Y - ARM_Y - CAR_H / 2, 0), v(0, CAR_Y - ARM_Y + CAR_H / 2, 0), 1.4, armMat);

  for (const z of [-w, w]) {
    addBeam(g, v(0, top, z), v(-ARM_LEN, top, z), 0.7, armMat);
    addBeam(g, v(0, bot, z), v(-ARM_LEN, bot, z), 0.7, armMat);
    let up = true;
    for (let x = 0; x > -ARM_LEN + 0.01; x -= step) {
      const x2 = Math.max(x - step, -ARM_LEN);
      addBeam(g, v(x, bot, z), v(x, top, z), 0.4, armMat);
      addBeam(g, v(x, up ? bot : top, z), v(x2, up ? top : bot, z), 0.35, armMat);
      up = !up;
    }
    addBeam(g, v(-ARM_LEN, bot, z), v(-ARM_LEN, top, z), 0.4, armMat);
    // Podpora od dołu słupka zawiasu do dolnego pasa.
    addBeam(g, v(0, CAR_Y - ARM_Y - CAR_H / 2 + 0.5, z * 0.7), v(-ARM_LEN * 0.4, bot, z), 0.6, armMat);
  }
  // Poprzeczki łączące obie płaszczyzny kratownicy.
  for (let x = 0; x > -ARM_LEN - 0.01; x -= step) {
    addBeam(g, v(x, top, -w), v(x, top, w), 0.3, armMat);
    addBeam(g, v(x, bot, -w), v(x, bot, w), 0.3, armMat);
  }
  // Pokład na górze ramienia.
  const deck = new THREE.Mesh(new THREE.BoxGeometry(ARM_LEN, 0.3, 2 * w + 0.7), padMat);
  deck.position.set(-ARM_LEN / 2, top + 0.5, 0);
  g.add(deck);
  // Odbojnik po stronie rakiety (na odcinku, który obejmuje kadłub).
  const padLen = ARM_LEN * 0.6;
  const pad = new THREE.Mesh(new THREE.BoxGeometry(padLen, 2.6, 0.6), padMat);
  pad.position.set(-ARM_LEN + padLen / 2, 0, inner * (w + 0.6));
  g.add(pad);
  return g;
}

// Dwa ramiona po obu stronach rakiety (±Z). Obrót wokół Y: + odchyla ramię +Z na zewnątrz.
const armA = makeArm(-1);
armA.position.set(PIVOT_X, ARM_Y, ARM_Z);
const armB = makeArm(+1);
armB.position.set(PIVOT_X, ARM_Y, -ARM_Z);
scene.add(armA, armB);

// armK: 0 = otwarte, 1 = zamknięte. Cel z telemetrii catchProgress (serwer).
let armK = 0;
function updateArms(dt, target) {
  const prevK = armK;
  const goal = THREE.MathUtils.clamp(target, 0, 1);
  // Domknięcie dogania serwer; otwarcie (abort) łagodnie ~1.5 s.
  if (goal >= armK) armK = goal;
  else armK = Math.max(goal, armK - dt / 1.5);
  if (armK !== prevK) needsRender = true;
  const e = armK * armK * (3 - 2 * armK); // smoothstep: łagodny start i stop
  const a = ARM_OPEN * (1 - e);
  armA.rotation.y = a;
  armB.rotation.y = -a;
}
updateArms(0, 0);

// ---------- rakieta: kadłub, dziób, płomień ----------
const rocket = new THREE.Group();

const body = new THREE.Mesh(
  new THREE.CylinderGeometry(4.5, 4.5, 50, 24),
  new THREE.MeshStandardMaterial({ color: 0xcccccc })
);
rocket.add(body);

const nose = new THREE.Mesh(
  new THREE.ConeGeometry(4.5, 10, 24),
  new THREE.MeshStandardMaterial({ color: 0xdd3333 })
);
nose.position.y = 30;
rocket.add(nose);

// flameGroup: przy dyszy, obrót = gimbal.
// Wygląd: krótki jasny rdzeń + pióropusz z miękkich sprite'ów (biało-różowa mgła).
const FLAME_MAX = 90; // m, długość pióropusza przy throttle = 1
const flameGroup = new THREE.Group();
flameGroup.position.y = -25; // po loadzie .glb: dół modelu
flameGroup.visible = false;
rocket.add(flameGroup);

// Miękka okrągła plamka (gradient) jako tekstura cząstki — bez plików graficznych.
function makeSoftTexture() {
  const c = document.createElement("canvas");
  c.width = c.height = 64;
  const g = c.getContext("2d");
  const grad = g.createRadialGradient(32, 32, 0, 32, 32, 32);
  grad.addColorStop(0, "rgba(255,255,255,1)");
  grad.addColorStop(0.4, "rgba(255,255,255,0.5)");
  grad.addColorStop(1, "rgba(255,255,255,0)");
  g.fillStyle = grad;
  g.fillRect(0, 0, 64, 64);
  return new THREE.CanvasTexture(c);
}
const softTex = makeSoftTexture();

// Rdzeń: krótki, bardzo jasny tuż przy dyszy.
const flameCore = new THREE.Mesh(
  new THREE.ConeGeometry(1.2, 1, 20, 1, true),
  new THREE.MeshBasicMaterial({
    color: 0xffffff, transparent: true, opacity: 0.9,
    depthWrite: false, blending: THREE.AdditiveBlending,
  })
);
flameCore.rotation.z = Math.PI; // czubek w dół
flameGroup.add(flameCore);

// Pióropusz: każda cząstka to Sprite (zawsze zwrócony do kamery).
// Rodzi się przy dyszy, leci w dół, rośnie, falują na boki i gaśnie.
const PLUME_N = 160;
const plume = [];
for (let i = 0; i < PLUME_N; i++) {
  const s = new THREE.Sprite(new THREE.SpriteMaterial({
    map: softTex, transparent: true, depthWrite: false,
    blending: THREE.AdditiveBlending, opacity: 0,
  }));
  s.visible = false;
  flameGroup.add(s);
  plume.push({ s, age: 0, life: 0, vy: 0, vx: 0, vz: 0, seed: Math.random() * 100 });
}

const colHot = new THREE.Color(0xffffff);  // przy dyszy
const colCool = new THREE.Color(0xd9b8d6); // dalej: różowo-szara mgła

function spawn(p, th) {
  p.age = 0;
  p.life = 0.5 + Math.random() * 0.4;           // s
  p.vy = -(FLAME_MAX / p.life) * (0.8 + 0.4 * Math.random()) * th;
  p.vx = (Math.random() - 0.5) * 1.5;
  p.vz = (Math.random() - 0.5) * 1.5;
  p.s.position.set((Math.random() - 0.5) * 1, -Math.random() * 2, (Math.random() - 0.5) * 1);
  p.s.visible = true;
}

function killPlume() {
  for (const p of plume) {
    p.age = p.life;
    p.s.visible = false;
    p.s.material.opacity = 0;
  }
}

function updatePlume(dt, th) {
  if (th <= 0.02) {
    killPlume();
    return;
  }
  const t = performance.now() / 1000;
  for (const p of plume) {
    if (p.age >= p.life) {
      if (Math.random() < 0.5) spawn(p, th);
      else { p.s.visible = false; continue; }
    }
    p.age += dt;
    const k = Math.min(p.age / p.life, 1); // 0 = dysza, 1 = koniec
    // Turbulencja: boczne falowanie rośnie z odległością od dyszy.
    const wobble = Math.sin(t * 7 + p.seed) * 3 * k;
    p.s.position.x += (p.vx + wobble) * dt;
    p.s.position.z += p.vz * dt;
    p.s.position.y += p.vy * dt;
    const size = 1.5 + 4.5 * k;             // m: wąsko przy dyszy, szerzej dalej
    p.s.scale.set(size, size, 1);
    p.s.material.color.copy(colHot).lerp(colCool, k);
    p.s.material.opacity = (1 - k) * 0.55 * th;
  }
}

// ---------- Wybuch przy crashed (trigger z telemetrii serwera) ----------
const EXPLOSION_N = 96;
const DEBRIS_N = 28;
const explosionGroup = new THREE.Group();
explosionGroup.visible = false;
scene.add(explosionGroup);
const boomFlash = new THREE.Mesh(
  new THREE.SphereGeometry(1, 16, 12),
  new THREE.MeshBasicMaterial({
    color: 0xffaa44, transparent: true, opacity: 0,
    depthWrite: false, blending: THREE.AdditiveBlending,
  })
);
explosionGroup.add(boomFlash);
const boomCore = new THREE.Mesh(
  new THREE.SphereGeometry(1, 12, 10),
  new THREE.MeshBasicMaterial({
    color: 0xfff0c0, transparent: true, opacity: 0,
    depthWrite: false, blending: THREE.AdditiveBlending,
  })
);
explosionGroup.add(boomCore);
const boom = [];
for (let i = 0; i < EXPLOSION_N; i++) {
  const s = new THREE.Sprite(new THREE.SpriteMaterial({
    map: softTex, transparent: true, depthWrite: false,
    blending: THREE.AdditiveBlending, opacity: 0,
  }));
  s.visible = false;
  explosionGroup.add(s);
  boom.push({ s, age: 0, life: 0, vx: 0, vy: 0, vz: 0, kind: "fire" });
}
const debrisGeo = new THREE.BoxGeometry(1, 1, 1);
const debris = [];
for (let i = 0; i < DEBRIS_N; i++) {
  const mat = new THREE.MeshBasicMaterial({
    color: 0x1a1a1a, transparent: true, opacity: 0, depthWrite: false,
  });
  const m = new THREE.Mesh(debrisGeo, mat);
  m.visible = false;
  explosionGroup.add(m);
  debris.push({
    m, age: 0, life: 0, vx: 0, vy: 0, vz: 0,
    rx: 0, ry: 0, rz: 0, sx: 1, sy: 1, sz: 1,
  });
}
const boomHot = new THREE.Color(0xfff2aa);
const boomMid = new THREE.Color(0xff6622);
const boomCool = new THREE.Color(0x331100);
const debrisDark = new THREE.Color(0x111111);
const debrisAsh = new THREE.Color(0x3a2a22);
let boomActive = false;
let wasCrashed = false;

// clearExplosion chowa VFX i przywraca widoczność rakiety.
function clearExplosion() {
  boomActive = false;
  explosionGroup.visible = false;
  boomFlash.material.opacity = 0;
  boomFlash.scale.set(1, 1, 1);
  boomCore.material.opacity = 0;
  boomCore.scale.set(1, 1, 1);
  for (const p of boom) {
    p.age = p.life;
    p.s.visible = false;
    p.s.material.opacity = 0;
  }
  for (const d of debris) {
    d.age = d.life;
    d.m.visible = false;
    d.m.material.opacity = 0;
  }
  rocket.visible = true;
}

// startExplosion uruchamia efekt ognia i odłamków w miejscu rozbicia (współrzędne świata).
function startExplosion(x, y) {
  clearExplosion();
  boomActive = true;
  rocket.visible = false;
  killPlume();
  explosionGroup.position.set(x, y, 0);
  explosionGroup.visible = true;
  boomFlash.material.opacity = 1;
  boomFlash.scale.set(8, 8, 8);
  boomCore.material.opacity = 1;
  boomCore.scale.set(3, 3, 3);
  for (const p of boom) {
    const speed = 35 + Math.random() * 90;
    const theta = Math.random() * Math.PI * 2;
    const phi = (Math.random() - 0.35) * Math.PI;
    p.life = 0.7 + Math.random() * 0.9;
    p.age = 0;
    p.vx = Math.cos(theta) * Math.cos(phi) * speed;
    p.vy = Math.sin(phi) * speed + 20 + Math.random() * 25;
    p.vz = Math.sin(theta) * Math.cos(phi) * speed;
    p.s.position.set(
      (Math.random() - 0.5) * 8,
      (Math.random() - 0.5) * 8,
      (Math.random() - 0.5) * 8
    );
    p.s.visible = true;
    const s0 = 8 + Math.random() * 10;
    p.s.scale.set(s0, s0, 1);
    p.s.material.color.copy(boomHot);
    p.s.material.opacity = 0.95;
  }
  for (const d of debris) {
    const speed = 20 + Math.random() * 70;
    const theta = Math.random() * Math.PI * 2;
    const phi = (Math.random() - 0.2) * Math.PI;
    d.life = 1.4 + Math.random() * 1.6;
    d.age = 0;
    d.vx = Math.cos(theta) * Math.cos(phi) * speed;
    d.vy = Math.sin(phi) * speed + 15 + Math.random() * 35;
    d.vz = Math.sin(theta) * Math.cos(phi) * speed;
    d.rx = (Math.random() - 0.5) * 14;
    d.ry = (Math.random() - 0.5) * 14;
    d.rz = (Math.random() - 0.5) * 14;
    d.sx = 1.2 + Math.random() * 4.5;
    d.sy = 0.6 + Math.random() * 3.5;
    d.sz = 0.6 + Math.random() * 3.5;
    d.m.scale.set(d.sx, d.sy, d.sz);
    d.m.position.set(
      (Math.random() - 0.5) * 6,
      (Math.random() - 0.5) * 10,
      (Math.random() - 0.5) * 6
    );
    d.m.rotation.set(Math.random() * 6, Math.random() * 6, Math.random() * 6);
    d.m.material.color.copy(Math.random() < 0.7 ? debrisDark : debrisAsh);
    d.m.material.opacity = 0.95;
    d.m.visible = true;
  }
}

// updateExplosion animuje flash, ogień i odłamki; po wygaszeniu chowa grupę.
function updateExplosion(dt) {
  if (!boomActive) return;
  let alive = false;
  boomFlash.material.opacity = Math.max(0, boomFlash.material.opacity - dt * 1.1);
  const fs = boomFlash.scale.x + dt * 55;
  boomFlash.scale.set(fs, fs, fs);
  boomCore.material.opacity = Math.max(0, boomCore.material.opacity - dt * 2.2);
  const cs = boomCore.scale.x + dt * 28;
  boomCore.scale.set(cs, cs, cs);
  if (boomFlash.material.opacity > 0.02 || boomCore.material.opacity > 0.02) alive = true;
  for (const p of boom) {
    if (p.age >= p.life) {
      p.s.visible = false;
      p.s.material.opacity = 0;
      continue;
    }
    alive = true;
    p.age += dt;
    const k = Math.min(p.age / p.life, 1);
    p.s.position.x += p.vx * dt;
    p.s.position.y += p.vy * dt;
    p.s.position.z += p.vz * dt;
    p.vy -= 12 * dt;
    p.vx *= 1 - 0.35 * dt;
    p.vz *= 1 - 0.35 * dt;
    const size = (8 + 28 * k) * (1 - 0.25 * k);
    p.s.scale.set(size, size, 1);
    if (k < 0.35) p.s.material.color.copy(boomHot).lerp(boomMid, k / 0.35);
    else p.s.material.color.copy(boomMid).lerp(boomCool, (k - 0.35) / 0.65);
    p.s.material.opacity = (1 - k) * (1 - k) * 0.95;
  }
  for (const d of debris) {
    if (d.age >= d.life) {
      d.m.visible = false;
      d.m.material.opacity = 0;
      continue;
    }
    alive = true;
    d.age += dt;
    const k = Math.min(d.age / d.life, 1);
    d.m.position.x += d.vx * dt;
    d.m.position.y += d.vy * dt;
    d.m.position.z += d.vz * dt;
    d.vy -= 55 * dt;
    d.vx *= 1 - 0.2 * dt;
    d.vz *= 1 - 0.2 * dt;
    d.m.rotation.x += d.rx * dt;
    d.m.rotation.y += d.ry * dt;
    d.m.rotation.z += d.rz * dt;
    d.m.material.opacity = (1 - k) * 0.95;
  }
  if (!alive) {
    boomActive = false;
    explosionGroup.visible = false;
  }
}

scene.add(rocket);

// modelOffset: korekty skali/orientacji modelu NIE mieszają się z
// rocket.rotation.z = -angle sterowanym z serwera.
// MODEL_Y_OFFSET: przesunięcie modelu wzdłuż osi rakiety [m]; + = wyżej.
// Tylko wizualne — fizyka (środek masy na 125 m przy chwycie) się nie zmienia.
const MODEL_Y_OFFSET = -32;
const modelOffset = new THREE.Group();
modelOffset.position.y = MODEL_Y_OFFSET;
rocket.add(modelOffset);

// Ładowanie .glb jest asynchroniczne: do czasu sukcesu widać body/nose.
new GLTFLoader().load(
  "/models/starship.glb",
  (gltf) => {
    // Box3 liczy w układzie świata — dlatego mierzymy PRZED dodaniem do rakiety,
    // wtedy wynik jest w metrach względem środka modelu.
    const box = new THREE.Box3().setFromObject(gltf.scene);
    flameGroup.position.y = box.min.y + MODEL_Y_OFFSET;
    modelOffset.add(gltf.scene);
    rocket.remove(body, nose);
    body.geometry.dispose();
    nose.geometry.dispose();
    needsRender = true;
  },
  undefined,
  (err) => console.error("starship.glb:", err)
);

// ---------- panel UI: stan widoczności i dane z serwera ----------
// fmtNum formatuje liczbę ze znakiem i stałą szerokością (spacje z lewej).
// width = łączna liczba znaków wraz ze znakiem i częścią ułamkową.
function fmtNum(v, decimals, width) {
  const body = Math.abs(v).toFixed(decimals);
  const signed = (v < 0 ? "-" : " ") + body;
  return signed.padStart(width, " ");
}

// PHASE_LABELS: nazwy faz z server.Phase (freefall | flip | catch).
const PHASE_LABELS = { freefall: "spadek", flip: "flip", catch: "chwyt" };

// RAD2DEG: serwer liczy w radianach, UI pokazuje stopnie.
const RAD2DEG = 180 / Math.PI;
// DEG_KEYS: sygnały w radianach, które na wykresach przeliczamy na stopnie.
const DEG_KEYS = new Set(["angle", "angularVel", "gimbal"]);

// LIVE_FIELDS: label = lista checkboxów; fmt = krótki symbol na pasku (stała szerokość).
const LIVE_FIELDS = [
  { key: "t", label: "Czas (t)", width: 12, fmt: (s) => `t =${fmtNum(s.t, 1, 6)} s` },
  { key: "phase", label: "Faza lotu", width: 14, fmt: (s) => `faza: ${(PHASE_LABELS[s.phase] ?? s.phase ?? "-").padEnd(6)}` },
  { key: "x", label: "Pozycja X", width: 14, fmt: (s) => `X =${fmtNum(s.x, 1, 8)} m` },
  { key: "y", label: "Wysokość Y", width: 14, fmt: (s) => `Y =${fmtNum(s.y, 1, 8)} m` },
  { key: "vx", label: "Prędkość Vx", width: 17, fmt: (s) => `Vx =${fmtNum(s.vx, 1, 7)} m/s` },
  { key: "vy", label: "Prędkość Vy", width: 17, fmt: (s) => `Vy =${fmtNum(s.vy, 1, 7)} m/s` },
  { key: "speed", label: "Prędkość |V|", width: 18, fmt: (s) => `|V| =${fmtNum(s.speed, 1, 7)} m/s` },
  { key: "angle", label: "Pochylenie θ", width: 12, fmt: (s) => `θ =${fmtNum(s.angle * RAD2DEG, 1, 6)} °` },
  { key: "angularVel", label: "Prędkość kątowa ω", width: 17, fmt: (s) => `ω =${fmtNum(s.angularVel * RAD2DEG, 1, 6)} °/s` },
  { key: "gimbal", label: "Gimbal δg", width: 12, fmt: (s) => `δg =${fmtNum(s.gimbal * RAD2DEG, 1, 5)} °` },
  { key: "throttle", label: "Przepustnica", width: 14, fmt: (s) => `thr =${fmtNum(s.throttle * 100, 0, 4)} %` },
  { key: "fuel", label: "Paliwo", width: 22, fmt: (s) => `Masa paliwa =${fmtNum(s.fuel, 0, 6)} kg` },
  { key: "fd", label: "Opór Fd", width: 14, fmt: (s) => `Fd =${fmtNum(s.fd, 0, 7)} N` },
  { key: "fl", label: "Nośna Fl", width: 14, fmt: (s) => `Fl =${fmtNum(s.fl, 0, 7)} N` },
  { key: "cd", label: "Wsp. oporu Cd", width: 11, fmt: (s) => `Cd =${fmtNum(s.cd, 2, 6)}` },
  { key: "cl", label: "Wsp. nośnej Cl", width: 11, fmt: (s) => `Cl =${fmtNum(s.cl, 2, 6)}` },
  { key: "windX", label: "Wiatr Wx", width: 16, fmt: (s) => `Wx =${fmtNum(s.windX, 1, 6)} m/s` },
];

// Domyślnie włączone: kinematyka + sterowanie + paliwo (bez Cd/Cl/Fd/Fl).
const DEFAULT_LIVE = new Set([
  "t", "phase", "x", "y", "vx", "vy", "angle", "gimbal", "fuel",
]);

// uiState trzyma wybory użytkownika w panelach: kanały telemetrii, wykresy i parametry.
const uiState = {
  live: Object.fromEntries(LIVE_FIELDS.map((f) => [f.key, DEFAULT_LIVE.has(f.key)])),
  // Flagi widoczności presetów wykresów.
  charts: {
    vertical: true,
    throttle: true,
    lateral: false,
    attitude: true,
    aero: false,
    traj: true,
    // views[id]: zablokowane okno po zoomie/panoramie; brak = auto
    views: {},
    // customs: lista własnych wykresów { id, x, y, view? }
    customs: [],
  },
  params: null, // wypełniane poniżej (DEFAULT_PARAMS)
};

const liveFieldsEl = document.getElementById("live-fields");
for (const f of LIVE_FIELDS) {
  const lab = document.createElement("label");
  const cb = document.createElement("input");
  cb.type = "checkbox";
  cb.checked = uiState.live[f.key];
  cb.dataset.key = f.key;
  cb.addEventListener("change", () => {
    uiState.live[f.key] = cb.checked;
    if (latest) updateHud(latest);
  });
  lab.append(cb, document.createTextNode(f.label));
  liveFieldsEl.appendChild(lab);
}

let latest = null;

// updateHud rysuje zaznaczone kanały w #live-bar jako komórki stałej szerokości.
function updateHud(s) {
  liveBar.replaceChildren();
  let first = true;
  for (const f of LIVE_FIELDS) {
    if (!uiState.live[f.key]) continue;
    if (!first) {
      const sep = document.createElement("span");
      sep.className = "live-sep";
      sep.textContent = "·";
      liveBar.appendChild(sep);
    }
    first = false;
    const cell = document.createElement("span");
    cell.className = "live-ch";
    cell.style.setProperty("--w", `${f.width}ch`);
    cell.textContent = f.fmt(s);
    liveBar.appendChild(cell);
  }
  if (first) {
    const empty = document.createElement("span");
    empty.className = "live-empty";
    empty.textContent = "Brak wybranych kanałów telemetrii";
    liveBar.appendChild(empty);
  }

  // Napis tylko po rozstrzygnięciu lotu: chwyt albo rozbicie.
  if (s.caught) {
    statusEl.textContent = "Chwyt udany";
  } else if (s.crashed) {
    statusEl.textContent = "Chwyt nieudany";
  } else {
    statusEl.textContent = "";
  }
}

// ---------- wykresy: ring buffer + canvas (bez bibliotek) ----------
const CHART_WINDOW = 90; // s — ile historii trzymamy
const CHART_KEYS = [
  "t", "x", "y", "vx", "vy", "speed",
  "angle", "angularVel", "gimbal", "throttle",
  "fd", "fl", "cd", "cl", "windX",
];

// chartStore: ring buffer z telemetrii WS (live) albo pełne nagranie z run_batch.
// Przy spadku t (Reset / Start po końcu lotu) czyścimy historię.
// fullFlight: nie ucinamy CHART_WINDOW — wykresy pokazują cały policzony przebieg.
const chartStore = {
  samples: [],
  lastT: null,
  fullFlight: false,
  // rowFromState mapuje StateMsg → wiersz wykresu (kąty w stopniach).
  rowFromState(s) {
    const row = {};
    for (const k of CHART_KEYS) {
      const v = s[k];
      row[k] = typeof v === "number" && Number.isFinite(v) ? (DEG_KEYS.has(k) ? v * RAD2DEG : v) : 0;
    }
    return row;
  },
  push(s) {
    if (this.fullFlight) return; // batch: buforem steruje replaceAll, nie live push
    if (this.lastT !== null && s.t + 1e-6 < this.lastT) this.clear();
    if (this.lastT !== null && Math.abs(s.t - this.lastT) < 1e-9) return;
    this.lastT = s.t;
    this.samples.push(this.rowFromState(s));
    const tMin = s.t - CHART_WINDOW;
    while (this.samples.length && this.samples[0].t < tMin) this.samples.shift();
  },
  // replaceAll ładuje całe nagranie batch; wykresy rysujemy raz, playhead ich nie miesza.
  replaceAll(states) {
    this.fullFlight = true;
    this.samples = states.map((s) => this.rowFromState(s));
    this.lastT = this.samples.length ? this.samples[this.samples.length - 1].t : null;
  },
  clear() {
    this.samples = [];
    this.lastT = null;
    this.fullFlight = false;
  },
};

// replay: stan trybu natychmiastowego. Nagranie z serwera; Start/scrubber
// ustawiają latest (scena + HUD). Wykresy zostają z fullFlight.
const replay = {
  mode: "live", // "live" | "batch"
  samples: [],
  t: 0,
  tEnd: 0,
  playing: false,
  speed: 1,
  pending: false,
  scrubbing: false,
};

const CHART_COLORS = ["#5b9fd4", "#e0a35b", "#7dcd7a", "#d67b9a"];

// Presety: serie vs czas albo trajektoria X–Y.
const CHART_PRESETS = [
  {
    id: "vertical",
    title: "Pionowy",
    series: [
      { key: "y", label: "Wysokość Y [m]" },
      { key: "vy", label: "Prędkość Vy [m/s]" },
    ],
  },
  {
    id: "throttle",
    title: "Przepustnica",
    series: [
      { key: "throttle", label: "Przepustnica [-]" },
    ],
  },
  {
    id: "lateral",
    title: "Boczny",
    series: [
      { key: "x", label: "Pozycja X [m]" },
      { key: "vx", label: "Prędkość Vx [m/s]" },
    ],
  },
  {
    id: "attitude",
    title: "Pochylenie / TVC",
    // Prędkość kątowa ω jest dostępna w telemetrii i we własnych wykresach Y(X).
    series: [
      { key: "angle", label: "Pochylenie θ [°]" },
      { key: "gimbal", label: "Gimbal δg [°]" },
    ],
  },
  {
    id: "aero",
    title: "Aerodynamika",
    series: [
      { key: "fd", label: "Opór Fd [N]" },
      { key: "fl", label: "Nośna Fl [N]" },
    ],
  },
  {
    id: "traj",
    title: "Trajektoria X–Y",
    xy: {
      x: "x",
      y: "y",
      xlabel: "Pozycja X [m]",
      ylabel: "Wysokość Y [m]",
      equalAspect: true,
    },
  },
];

// Sygnały dostępne w kreatorze własnego wykresu Y(X).
const SIGNAL_OPTIONS = [
  { key: "t", label: "Czas t [s]" },
  { key: "x", label: "Pozycja X [m]" },
  { key: "y", label: "Wysokość Y [m]" },
  { key: "vx", label: "Prędkość Vx [m/s]" },
  { key: "vy", label: "Prędkość Vy [m/s]" },
  { key: "speed", label: "Prędkość |V| [m/s]" },
  { key: "angle", label: "Pochylenie θ [°]" },
  { key: "angularVel", label: "Prędkość kątowa ω [°/s]" },
  { key: "gimbal", label: "Gimbal δg [°]" },
  { key: "throttle", label: "Przepustnica [-]" },
  { key: "fd", label: "Opór Fd [N]" },
  { key: "fl", label: "Nośna Fl [N]" },
  { key: "cd", label: "Wsp. oporu Cd [-]" },
  { key: "cl", label: "Wsp. nośnej Cl [-]" },
  { key: "windX", label: "Wiatr Wx [m/s]" },
];

function signalLabel(key) {
  return SIGNAL_OPTIONS.find((o) => o.key === key)?.label ?? key;
}

// zoomRange przybliża/oddalą [min,max] wokół pivot (factor>1 = przybliżenie).
function zoomRange(min, max, pivot, factor) {
  let a = pivot - (pivot - min) / factor;
  let b = pivot + (max - pivot) / factor;
  if (!(b > a)) return [min, max];
  const minSpan = Math.max(1e-9, 1e-6 * (Math.abs(pivot) + 1));
  if (b - a < minSpan) {
    const c = (a + b) / 2;
    a = c - minSpan / 2;
    b = c + minSpan / 2;
  }
  return [a, b];
}

function getPresetView(id) {
  return uiState.charts.views[id] || null;
}

function setPresetView(id, view) {
  if (!view) delete uiState.charts.views[id];
  else uiState.charts.views[id] = view;
  drawCharts();
}

// bindChartNav: scroll nad wykresem = zoom w kursor; LPM + przeciągnięcie = pan;
// podwójne kliknięcie = powrót do auto. Wymaga canvas._nav z ostatniego rysowania.
function bindChartNav(canvas, getView, setView) {
  canvas.title = "Scroll: zoom · przeciągnij LPM: przesuwanie · podwójne kliknięcie: auto";

  function canvasPos(e) {
    const rect = canvas.getBoundingClientRect();
    return {
      x: (e.clientX - rect.left) * (canvas.width / Math.max(rect.width, 1)),
      y: (e.clientY - rect.top) * (canvas.height / Math.max(rect.height, 1)),
    };
  }

  function inPlot(nav, x, y) {
    return x >= nav.plotL && x <= nav.plotR && y >= nav.plotTop && y <= nav.plotBot;
  }

  function snapshotView(nav) {
    if (nav.kind === "time") {
      return {
        xMin: nav.t0,
        xMax: nav.t1,
        seriesY: nav.ranges.map(([lo, hi]) => ({ min: lo, max: hi })),
      };
    }
    return { xMin: nav.xMin, xMax: nav.xMax, yMin: nav.yMin, yMax: nav.yMax };
  }

  function ensureView(nav) {
    return getView() || snapshotView(nav);
  }

  canvas.addEventListener("wheel", (e) => {
    const nav = canvas._nav;
    if (!nav?.ready) return;
    const { x, y } = canvasPos(e);
    if (!inPlot(nav, x, y)) return;
    e.preventDefault();
    const factor = Math.min(2.5, Math.max(0.4, Math.exp(-e.deltaY * 0.0018)));
    const view = ensureView(nav);
    const pivotX = mapRange(x, nav.plotL, nav.plotR, view.xMin, view.xMax);
    const [xMin, xMax] = zoomRange(view.xMin, view.xMax, pivotX, factor);
    if (nav.kind === "time") {
      const bases = view.seriesY || nav.ranges.map(([lo, hi]) => ({ min: lo, max: hi }));
      const seriesY = bases.map((base) => {
        const pivotY = mapRange(y, nav.plotBot, nav.plotTop, base.min, base.max);
        const [nlo, nhi] = zoomRange(base.min, base.max, pivotY, factor);
        return { min: nlo, max: nhi };
      });
      setView({ xMin, xMax, seriesY });
    } else {
      const pivotY = mapRange(y, nav.plotBot, nav.plotTop, view.yMin, view.yMax);
      const [yMin, yMax] = zoomRange(view.yMin, view.yMax, pivotY, factor);
      setView({ xMin, xMax, yMin, yMax });
    }
  }, { passive: false });

  let pan = null;
  canvas.addEventListener("mousedown", (e) => {
    if (e.button !== 0) return;
    const nav = canvas._nav;
    if (!nav?.ready) return;
    const { x, y } = canvasPos(e);
    if (!inPlot(nav, x, y)) return;
    e.preventDefault();
    const view = ensureView(nav);
    if (!getView()) setView(view);
    pan = { x, y, view: getView() || view };
    canvas.classList.add("is-panning");
  });
  window.addEventListener("mousemove", (e) => {
    if (!pan) return;
    const nav = canvas._nav;
    if (!nav?.ready) return;
    const { x, y } = canvasPos(e);
    const dx = x - pan.x;
    const dy = y - pan.y;
    pan.x = x;
    pan.y = y;
    const v = pan.view;
    const xSpan = v.xMax - v.xMin;
    const plotW = nav.plotR - nav.plotL;
    const plotH = nav.plotBot - nav.plotTop;
    if (!(plotW > 0) || !(plotH > 0)) return;
    const xMin = v.xMin - (dx / plotW) * xSpan;
    const xMax = v.xMax - (dx / plotW) * xSpan;
    if (nav.kind === "time") {
      const seriesY = (v.seriesY || []).map((r) => {
        const span = r.max - r.min;
        const shift = (dy / plotH) * span;
        return { min: r.min + shift, max: r.max + shift };
      });
      const next = { xMin, xMax, seriesY };
      pan.view = next;
      setView(next);
    } else {
      const ySpan = v.yMax - v.yMin;
      const next = {
        xMin,
        xMax,
        yMin: v.yMin + (dy / plotH) * ySpan,
        yMax: v.yMax + (dy / plotH) * ySpan,
      };
      pan.view = next;
      setView(next);
    }
  });
  window.addEventListener("mouseup", () => {
    if (!pan) return;
    pan = null;
    canvas.classList.remove("is-panning");
  });
  canvas.addEventListener("dblclick", (e) => {
    e.preventDefault();
    setView(null);
  });
}

const chartsRoot = document.getElementById("charts-root");
const chartBlocks = {};
const customBlocks = new Map(); // id → { block, canvas, legend, selX, selY, warn }
const MAX_CUSTOM_CHARTS = 6;
let customIdSeq = 1;

const customListEl = document.createElement("div");
customListEl.id = "custom-charts-list";

{
  const toggles = document.createElement("div");
  toggles.className = "chart-toggles";
  for (const p of CHART_PRESETS) {
    const lab = document.createElement("label");
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = !!uiState.charts[p.id];
    cb.addEventListener("change", () => {
      uiState.charts[p.id] = cb.checked;
      syncChartVisibility();
      drawCharts();
    });
    lab.append(cb, document.createTextNode(p.title));
    toggles.appendChild(lab);
  }
  chartsRoot.appendChild(toggles);

  for (const p of CHART_PRESETS) {
    const block = document.createElement("div");
    block.className = "chart-block";
    block.dataset.id = p.id;

    const head = document.createElement("div");
    head.className = "chart-head";
    const h = document.createElement("h4");
    h.textContent = p.title;
    head.append(h);

    const canvas = document.createElement("canvas");
    canvas.width = 360;
    canvas.height = 180;
    bindChartNav(
      canvas,
      () => getPresetView(p.id),
      (view) => setPresetView(p.id, view),
    );
    const legend = document.createElement("div");
    legend.className = "chart-legend";
    if (p.series) {
      p.series.forEach((ser, i) => {
        const span = document.createElement("span");
        span.style.setProperty("--swatch", CHART_COLORS[i % CHART_COLORS.length]);
        span.textContent = ser.label;
        legend.appendChild(span);
      });
    } else {
      const span = document.createElement("span");
      span.style.setProperty("--swatch", CHART_COLORS[0]);
      span.textContent = `${p.xy.xlabel} → ${p.xy.ylabel}`;
      legend.appendChild(span);
    }
    block.append(head, canvas, legend);
    chartsRoot.appendChild(block);
    chartBlocks[p.id] = { block, canvas, preset: p, legend };
  }

  chartsRoot.appendChild(customListEl);

  const addBtn = document.createElement("button");
  addBtn.id = "btn-add-custom";
  addBtn.type = "button";
  addBtn.textContent = "Dodaj wykres Y(X)";
  addBtn.onclick = () => addCustomChart();
  chartsRoot.appendChild(addBtn);
}

// fillSignalSelect wypełnia <select> listą SIGNAL_OPTIONS.
function fillSignalSelect(sel, value) {
  sel.innerHTML = "";
  for (const opt of SIGNAL_OPTIONS) {
    const o = document.createElement("option");
    o.value = opt.key;
    o.textContent = opt.label;
    sel.appendChild(o);
  }
  sel.value = value;
}

// addCustomChart dodaje nowy blok Y(X); max MAX_CUSTOM_CHARTS.
function addCustomChart(xKey = "t", yKey = "cl") {
  if (uiState.charts.customs.length >= MAX_CUSTOM_CHARTS) return;

  const id = "c" + customIdSeq++;
  const entry = { id, x: xKey, y: yKey, view: null };
  uiState.charts.customs.push(entry);

  const block = document.createElement("div");
  block.className = "chart-block";
  block.dataset.id = id;

  const head = document.createElement("div");
  head.className = "chart-head";
  const h = document.createElement("h4");
  h.textContent = "Wykres własny Y(X)";
  head.append(h);

  const builder = document.createElement("div");
  builder.className = "chart-custom-builder";
  const selX = document.createElement("select");
  const selY = document.createElement("select");
  fillSignalSelect(selX, xKey);
  fillSignalSelect(selY, yKey);

  const warn = document.createElement("p");
  warn.className = "warn";
  warn.hidden = xKey !== yKey;
  warn.textContent = "Osie X i Y muszą wskazywać różne sygnały.";

  const removeBtn = document.createElement("button");
  removeBtn.type = "button";
  removeBtn.className = "btn-remove";
  removeBtn.textContent = "Usuń";
  removeBtn.onclick = () => removeCustomChart(id);

  function onChange() {
    entry.x = selX.value;
    entry.y = selY.value;
    entry.view = null;
    warn.hidden = entry.x !== entry.y;
    drawCharts();
  }
  selX.addEventListener("change", onChange);
  selY.addEventListener("change", onChange);

  builder.append(
    document.createTextNode("X:"),
    selX,
    document.createTextNode("Y:"),
    selY,
    removeBtn,
    warn,
  );

  const canvas = document.createElement("canvas");
  canvas.width = 360;
  canvas.height = 180;
  bindChartNav(
    canvas,
    () => entry.view || null,
    (view) => {
      entry.view = view;
      drawCharts();
    },
  );
  const legend = document.createElement("div");
  legend.className = "chart-legend";
  const span = document.createElement("span");
  span.style.setProperty("--swatch", CHART_COLORS[0]);
  span.textContent = `${signalLabel(xKey)} → ${signalLabel(yKey)}`;
  legend.appendChild(span);

  block.append(head, builder, canvas, legend);
  customListEl.appendChild(block);
  customBlocks.set(id, { block, canvas, legend, selX, selY, warn });
  syncAddButton();
  drawCharts();
}

// removeCustomChart usuwa własny wykres po id.
function removeCustomChart(id) {
  uiState.charts.customs = uiState.charts.customs.filter((c) => c.id !== id);
  const ui = customBlocks.get(id);
  if (ui) {
    ui.block.remove();
    customBlocks.delete(id);
  }
  syncAddButton();
  drawCharts();
}

function syncAddButton() {
  const btn = document.getElementById("btn-add-custom");
  if (!btn) return;
  const full = uiState.charts.customs.length >= MAX_CUSTOM_CHARTS;
  btn.disabled = full;
  btn.textContent = full
    ? `Limit wykresów własnych (${MAX_CUSTOM_CHARTS})`
    : "Dodaj wykres Y(X)";
}

function syncChartVisibility() {
  for (const p of CHART_PRESETS) {
    chartBlocks[p.id].block.style.display = uiState.charts[p.id] ? "" : "none";
  }
}
syncChartVisibility();
syncAddButton();

// mapRange liniowo mapuje v z [a0,a1] na [b0,b1].
function mapRange(v, a0, a1, b0, b1) {
  if (a1 === a0) return (b0 + b1) / 2;
  return b0 + ((v - a0) / (a1 - a0)) * (b1 - b0);
}

// niceTicks dobiera „okrągłe” wartości podziałki między lo a hi.
function niceTicks(lo, hi, n = 4) {
  if (!Number.isFinite(lo) || !Number.isFinite(hi) || hi === lo) {
    return [lo, hi];
  }
  const span = hi - lo;
  const step0 = span / Math.max(n, 1);
  const pow = Math.pow(10, Math.floor(Math.log10(Math.abs(step0))));
  const err = step0 / pow;
  let step;
  if (err <= 1.5) step = 1 * pow;
  else if (err <= 3) step = 2 * pow;
  else if (err <= 7) step = 5 * pow;
  else step = 10 * pow;

  const start = Math.ceil(lo / step) * step;
  const ticks = [];
  for (let v = start; v <= hi + step * 0.5; v += step) {
    ticks.push(v);
    if (ticks.length > 12) break;
  }
  return ticks.length ? ticks : [lo, hi];
}

// formatTick skraca etykiety osi (np. 1250 → 1.3k, 0.123 → 0.12).
function formatTick(v) {
  const a = Math.abs(v);
  if (a >= 1e6) return (v / 1e6).toFixed(1) + "M";
  if (a >= 1000) return (v / 1000).toFixed(1) + "k";
  if (a >= 10) return v.toFixed(0);
  if (a >= 1) return v.toFixed(1);
  if (a >= 0.01) return v.toFixed(2);
  return v.toFixed(3);
}

// fitCanvas ustawia bufor canvas pod CSS i DPR (ostre linie w Firefox/HiDPI).
function fitCanvas(canvas) {
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const cssW = Math.max(1, Math.floor(canvas.clientWidth || 360));
  const cssH = Math.max(1, Math.floor(canvas.clientHeight || 180));
  const w = Math.floor(cssW * dpr);
  const h = Math.floor(cssH * dpr);
  if (canvas.width !== w || canvas.height !== h) {
    canvas.width = w;
    canvas.height = h;
  }
  return { ctx: canvas.getContext("2d"), w, h, dpr };
}

// seriesRange zwraca [min,max] jednej serii (z małym marginesem).
function seriesRange(samples, key) {
  let lo = Infinity;
  let hi = -Infinity;
  for (const s of samples) {
    const v = s[key];
    if (v < lo) lo = v;
    if (v > hi) hi = v;
  }
  if (!Number.isFinite(lo) || !Number.isFinite(hi)) return [-1, 1];
  if (hi === lo) {
    lo -= 1;
    hi += 1;
  }
  const pad = (hi - lo) * 0.08;
  return [lo - pad, hi + pad];
}

// drawTimeSeries: osie z podziałką; każda seria ma własną skalę Y.
// Lewa oś = 1. seria, prawa = 2. (jeśli jest); dalsze tylko w legendzie.
// view: zablokowane okno {xMin,xMax,seriesY[]} albo null = auto.
function drawTimeSeries(canvas, samples, series, view = null) {
  const { ctx, w, h, dpr } = fitCanvas(canvas);
  const pad = { l: 48 * dpr, r: series.length > 1 ? 48 * dpr : 12 * dpr, t: 12 * dpr, b: 28 * dpr };
  const fs = Math.max(10, 11 * dpr);
  ctx.clearRect(0, 0, w, h);
  ctx.fillStyle = "rgba(0,0,0,0.35)";
  ctx.fillRect(0, 0, w, h);
  canvas._nav = { ready: false };
  if (samples.length < 2) {
    ctx.fillStyle = "rgba(255,255,255,0.45)";
    ctx.font = `${fs}px sans-serif`;
    ctx.fillText("Brak danych — uruchom symulację", pad.l, h / 2);
    return;
  }

  let t0 = samples[0].t;
  let t1 = samples[samples.length - 1].t;
  if (view && Number.isFinite(view.xMin) && Number.isFinite(view.xMax) && view.xMax > view.xMin) {
    t0 = view.xMin;
    t1 = view.xMax;
  }
  const ranges = series.map((ser, i) => {
    if (view?.seriesY?.[i] && view.seriesY[i].max > view.seriesY[i].min) {
      return [view.seriesY[i].min, view.seriesY[i].max];
    }
    return seriesRange(samples, ser.key);
  });

  const plotL = pad.l;
  const plotR = w - pad.r;
  const plotTop = pad.t;
  const plotBot = h - pad.b;

  // Ramka obszaru wykresu
  ctx.strokeStyle = "rgba(255,255,255,0.25)";
  ctx.lineWidth = Math.max(1, dpr);
  ctx.strokeRect(plotL, plotTop, plotR - plotL, plotBot - plotTop);

  // Podziałka czasu (oś X)
  const tTicks = niceTicks(t0, t1, 4);
  ctx.font = `${fs}px sans-serif`;
  ctx.textAlign = "center";
  ctx.textBaseline = "top";
  for (const tv of tTicks) {
    const x = mapRange(tv, t0, t1, plotL, plotR);
    if (x < plotL - 0.5 || x > plotR + 0.5) continue;
    ctx.strokeStyle = "rgba(255,255,255,0.12)";
    ctx.beginPath();
    ctx.moveTo(x, plotTop);
    ctx.lineTo(x, plotBot);
    ctx.stroke();
    ctx.strokeStyle = "rgba(255,255,255,0.45)";
    ctx.beginPath();
    ctx.moveTo(x, plotBot);
    ctx.lineTo(x, plotBot + 4 * dpr);
    ctx.stroke();
    ctx.fillStyle = "rgba(255,255,255,0.65)";
    ctx.fillText(formatTick(tv) + "s", x, plotBot + 6 * dpr);
  }

  // Podziałka Y: lewa (seria 0) i opcjonalnie prawa (seria 1)
  const axisSpecs = [
    { idx: 0, side: "left" },
    ...(series.length > 1 ? [{ idx: 1, side: "right" }] : []),
  ];
  for (const ax of axisSpecs) {
    const [yMin, yMax] = ranges[ax.idx];
    const ticks = niceTicks(yMin, yMax, 4);
    const color = CHART_COLORS[ax.idx % CHART_COLORS.length];
    ctx.fillStyle = color;
    ctx.strokeStyle = color;
    ctx.textBaseline = "middle";
    ctx.textAlign = ax.side === "left" ? "right" : "left";
    for (const yv of ticks) {
      const y = mapRange(yv, yMin, yMax, plotBot, plotTop);
      if (y < plotTop - 0.5 || y > plotBot + 0.5) continue;
      ctx.globalAlpha = 0.15;
      ctx.beginPath();
      ctx.moveTo(plotL, y);
      ctx.lineTo(plotR, y);
      ctx.stroke();
      ctx.globalAlpha = 1;
      ctx.beginPath();
      if (ax.side === "left") {
        ctx.moveTo(plotL - 4 * dpr, y);
        ctx.lineTo(plotL, y);
        ctx.fillText(formatTick(yv), plotL - 6 * dpr, y);
      } else {
        ctx.moveTo(plotR, y);
        ctx.lineTo(plotR + 4 * dpr, y);
        ctx.fillText(formatTick(yv), plotR + 6 * dpr, y);
      }
      ctx.stroke();
    }
  }

  // Serie przycięte do ramki — przy zoomie nie wychodzą na etykiety osi.
  ctx.save();
  ctx.beginPath();
  ctx.rect(plotL, plotTop, plotR - plotL, plotBot - plotTop);
  ctx.clip();
  series.forEach((ser, i) => {
    const [yMin, yMax] = ranges[i];
    ctx.strokeStyle = CHART_COLORS[i % CHART_COLORS.length];
    ctx.lineWidth = Math.max(2, 2.2 * dpr);
    ctx.lineJoin = "round";
    ctx.lineCap = "round";
    ctx.beginPath();
    let started = false;
    for (const s of samples) {
      const x = mapRange(s.t, t0, t1, plotL, plotR);
      const y = mapRange(s[ser.key], yMin, yMax, plotBot, plotTop);
      if (!started) {
        ctx.moveTo(x, y);
        started = true;
      } else ctx.lineTo(x, y);
    }
    ctx.stroke();
  });
  ctx.restore();

  canvas._nav = {
    ready: true,
    kind: "time",
    plotL, plotR, plotTop, plotBot,
    t0, t1,
    ranges,
  };
}

// drawXY rysuje przebieg Y(X) z podziałką.
// equalAspect=true (trajektoria): wspólna skala metrów; false: osobne skale osi.
// view: zablokowane okno {xMin,xMax,yMin,yMax} albo null = auto.
function drawXY(canvas, samples, xy, opts = {}) {
  const equalAspect = !!opts.equalAspect;
  const view = opts.view || null;
  const { ctx, w, h, dpr } = fitCanvas(canvas);
  const pad = { l: 48 * dpr, r: 12 * dpr, t: 12 * dpr, b: 28 * dpr };
  const fs = Math.max(10, 11 * dpr);
  ctx.clearRect(0, 0, w, h);
  ctx.fillStyle = "rgba(0,0,0,0.35)";
  ctx.fillRect(0, 0, w, h);
  canvas._nav = { ready: false };
  if (samples.length < 2) {
    ctx.fillStyle = "rgba(255,255,255,0.45)";
    ctx.font = `${fs}px sans-serif`;
    ctx.fillText("Brak danych — uruchom symulację", pad.l, h / 2);
    return;
  }

  let xMin = Infinity, xMax = -Infinity, yMin = Infinity, yMax = -Infinity;
  for (const s of samples) {
    const xv = s[xy.x], yv = s[xy.y];
    if (xv < xMin) xMin = xv;
    if (xv > xMax) xMax = xv;
    if (yv < yMin) yMin = yv;
    if (yv > yMax) yMax = yv;
  }
  if (xMax === xMin) { xMin -= 1; xMax += 1; }
  if (yMax === yMin) { yMin -= 1; yMax += 1; }

  if (view
    && Number.isFinite(view.xMin) && Number.isFinite(view.xMax) && view.xMax > view.xMin
    && Number.isFinite(view.yMin) && Number.isFinite(view.yMax) && view.yMax > view.yMin) {
    xMin = view.xMin; xMax = view.xMax;
    yMin = view.yMin; yMax = view.yMax;
  } else if (equalAspect) {
    // Trajektoria w metrach: kwadratowa skala (bez zniekształcenia toru).
    const cx = (xMin + xMax) / 2;
    const cy = (yMin + yMax) / 2;
    let span = Math.max(xMax - xMin, yMax - yMin) * 0.55;
    if (span < 1) span = 1;
    xMin = cx - span; xMax = cx + span;
    yMin = cy - span; yMax = cy + span;
  } else {
    // Własny Y(X): niezależne skale + margines (jak serie czasowe).
    const xPad = (xMax - xMin) * 0.08;
    const yPad = (yMax - yMin) * 0.08;
    xMin -= xPad; xMax += xPad;
    yMin -= yPad; yMax += yPad;
  }

  ctx.strokeStyle = "rgba(255,255,255,0.25)";
  ctx.lineWidth = Math.max(1, dpr);
  ctx.strokeRect(pad.l, pad.t, w - pad.l - pad.r, h - pad.t - pad.b);

  const plotL = pad.l;
  const plotR = w - pad.r;
  const plotTop = pad.t;
  const plotBot = h - pad.b;

  ctx.font = `${fs}px sans-serif`;
  // oś X
  ctx.textAlign = "center";
  ctx.textBaseline = "top";
  for (const xv of niceTicks(xMin, xMax, 4)) {
    const x = mapRange(xv, xMin, xMax, plotL, plotR);
    if (x < plotL - 0.5 || x > plotR + 0.5) continue;
    ctx.strokeStyle = "rgba(255,255,255,0.1)";
    ctx.beginPath();
    ctx.moveTo(x, plotTop);
    ctx.lineTo(x, plotBot);
    ctx.stroke();
    ctx.fillStyle = "rgba(255,255,255,0.65)";
    ctx.fillText(formatTick(xv), x, plotBot + 6 * dpr);
  }
  // oś Y
  ctx.textAlign = "right";
  ctx.textBaseline = "middle";
  for (const yv of niceTicks(yMin, yMax, 4)) {
    const y = mapRange(yv, yMin, yMax, plotBot, plotTop);
    if (y < plotTop - 0.5 || y > plotBot + 0.5) continue;
    ctx.strokeStyle = "rgba(255,255,255,0.1)";
    ctx.beginPath();
    ctx.moveTo(plotL, y);
    ctx.lineTo(plotR, y);
    ctx.stroke();
    ctx.fillStyle = "rgba(255,255,255,0.65)";
    ctx.fillText(formatTick(yv), plotL - 6 * dpr, y);
  }

  if (xMin < 0 && xMax > 0) {
    const zx = mapRange(0, xMin, xMax, plotL, plotR);
    if (zx >= plotL && zx <= plotR) {
      ctx.strokeStyle = "rgba(255,255,255,0.4)";
      ctx.setLineDash([4 * dpr, 4 * dpr]);
      ctx.beginPath();
      ctx.moveTo(zx, plotTop);
      ctx.lineTo(zx, plotBot);
      ctx.stroke();
      ctx.setLineDash([]);
    }
  }

  // Przebieg + znacznik przycięte do ramki (zoom nie wychodzi poza obszar).
  ctx.save();
  ctx.beginPath();
  ctx.rect(plotL, plotTop, plotR - plotL, plotBot - plotTop);
  ctx.clip();
  ctx.strokeStyle = CHART_COLORS[0];
  ctx.lineWidth = Math.max(2, 2.2 * dpr);
  ctx.lineJoin = "round";
  ctx.beginPath();
  let started = false;
  for (const s of samples) {
    const x = mapRange(s[xy.x], xMin, xMax, plotL, plotR);
    const y = mapRange(s[xy.y], yMin, yMax, plotBot, plotTop);
    if (!started) { ctx.moveTo(x, y); started = true; }
    else ctx.lineTo(x, y);
  }
  ctx.stroke();

  const last = samples[samples.length - 1];
  const lx = mapRange(last[xy.x], xMin, xMax, plotL, plotR);
  const ly = mapRange(last[xy.y], yMin, yMax, plotBot, plotTop);
  ctx.fillStyle = "#fff";
  ctx.beginPath();
  ctx.arc(lx, ly, Math.max(3, 3.5 * dpr), 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();

  canvas._nav = {
    ready: true,
    kind: "xy",
    plotL, plotR, plotTop, plotBot,
    xMin, xMax, yMin, yMax,
  };
}

// drawCharts odświeża włączone wykresy w prawym panelu (presety + custom).
function drawCharts() {
  const samples = chartStore.samples;
  for (const p of CHART_PRESETS) {
    if (!uiState.charts[p.id]) continue;
    const block = chartBlocks[p.id];
    const { canvas, legend } = block;
    const view = getPresetView(p.id);
    if (p.xy) {
      drawXY(canvas, samples, p.xy, {
        equalAspect: p.xy.equalAspect !== false,
        view,
      });
    } else {
      drawTimeSeries(canvas, samples, p.series, view);
    }
    // Legenda: aktualny zakres skali przy każdej serii (po narysowaniu / z view).
    if (p.series && samples.length >= 2) {
      const ranges = canvas._nav?.ranges;
      [...legend.querySelectorAll("span")].forEach((span, i) => {
        const ser = p.series[i];
        if (!ser) return;
        const [lo, hi] = ranges?.[i] || seriesRange(samples, ser.key);
        span.style.setProperty("--swatch", CHART_COLORS[i % CHART_COLORS.length]);
        span.textContent = `${ser.label}: ${formatTick(lo)}…${formatTick(hi)}`;
      });
    }
  }

  // Własne Y(X): każdy wpis z uiState.charts.customs.
  for (const entry of uiState.charts.customs) {
    const ui = customBlocks.get(entry.id);
    if (!ui) continue;
    const { canvas, legend } = ui;
    const span = legend.querySelector("span");
    if (span) {
      span.style.setProperty("--swatch", CHART_COLORS[0]);
      span.textContent = `${signalLabel(entry.x)} → ${signalLabel(entry.y)}`;
    }
    if (entry.x === entry.y) {
      const { ctx, w, h, dpr } = fitCanvas(canvas);
      ctx.clearRect(0, 0, w, h);
      ctx.fillStyle = "rgba(0,0,0,0.35)";
      ctx.fillRect(0, 0, w, h);
      ctx.fillStyle = "rgba(224,163,91,0.9)";
      ctx.font = `${Math.max(10, 11 * dpr)}px sans-serif`;
      ctx.fillText("Osie X i Y muszą być różne", 12 * dpr, h / 2);
      canvas._nav = { ready: false };
      continue;
    }
    drawXY(canvas, samples, {
      x: entry.x,
      y: entry.y,
      xlabel: signalLabel(entry.x),
      ylabel: signalLabel(entry.y),
    }, {
      equalAspect: false,
      view: entry.view || null,
    });
  }
}

window.addEventListener("resize", () => drawCharts());

// Kamera podąża za rakietą: przesuwamy target i kamerę o tę samą różnicę,
// więc OrbitControls zachowuje kąt i odległość ustawione przez użytkownika.
function follow(pos) {
  const d = pos.clone().sub(controls.target);
  camera.position.add(d);
  controls.target.copy(pos);
}

// Wykresy (canvas 2D, pełne przerysowanie) odświeżamy najwyżej co CHART_INTERVAL_MS,
// a nie przy każdej wiadomości WS (60 Hz).
const CHART_INTERVAL_MS = 100;
let chartsDirty = true;
let lastChartDraw = 0;

let lastT = performance.now();
function animate() {
  requestAnimationFrame(animate);
  const now = performance.now();
  const dt = Math.min((now - lastT) / 1000, 0.05);
  lastT = now;

  // Batch: playhead tylko do sceny/HUD — wykresy już mają pełne nagranie.
  if (replay.mode === "batch" && replay.playing && replay.samples.length) {
    replay.t = Math.min(replay.t + dt * replay.speed, replay.tEnd);
    applyReplayFrame(replay.t, true);
    if (replay.t >= replay.tEnd - 1e-9) {
      replay.playing = false;
      syncReplayUi();
    }
  }

  if (latest) {
    // Rising edge crashed → VFX; spadek / reset → sprzątanie.
    if (latest.crashed && !wasCrashed) {
      startExplosion(latest.x, latest.y);
    } else if (!latest.crashed && wasCrashed) {
      clearExplosion();
    }
    wasCrashed = !!latest.crashed;

    if (rocket.visible) {
      rocket.position.set(latest.x, latest.y, 0);
      rocket.rotation.z = -latest.angle;
    }

    // Gasimy po caught/crashed albo bez paliwa (serwer też zeruje Throttle w Step).
    const th = (latest.caught || latest.crashed || latest.fuel <= 0) ? 0 : latest.throttle;
    const len = Math.max(th * FLAME_MAX, 0.001);
    const on = th > 0.02 && rocket.visible;
    flameGroup.visible = on;
    // Rdzeń: ~15% długości pióropusza, podstawa przy dyszy.
    const coreLen = Math.max(len * 0.15, 0.001);
    flameCore.scale.y = coreLen;
    flameCore.position.y = -0.5 * coreLen;
    flameGroup.rotation.z = -latest.gimbal;
    updatePlume(dt, th);
    if (on) needsRender = true; // płomień animuje się sam (cząstki)

    follow(rocket.visible ? rocket.position : explosionGroup.position);
  }
  updateExplosion(dt);
  if (boomActive) needsRender = true;
  {
    const armTarget = latest?.caught ? 1 : (Number(latest?.catchProgress) || 0);
    if (replay.mode === "batch") {
      // Scrub/Start: ramiona z próbki od razu (bez łagodnego otwierania ~1.5 s).
      armK = THREE.MathUtils.clamp(armTarget, 0, 1);
      updateArms(0, armK);
    } else {
      updateArms(dt, armTarget);
    }
  }

  controls.update();
  if (chartsDirty && now - lastChartDraw >= CHART_INTERVAL_MS) {
    drawCharts();
    chartsDirty = false;
    lastChartDraw = now;
  }
  if (needsRender) {
    renderer.render(scene, camera);
    needsRender = false;
  }
}
animate();

window.addEventListener("resize", () => {
  camera.aspect = window.innerWidth / window.innerHeight;
  camera.updateProjectionMatrix();
  renderer.setSize(window.innerWidth, window.innerHeight);
  needsRender = true;
});

// ---------- Konfiguracja: nastawy regulatorów i warunki początkowe (wysyłane przez WS) ----------
// DEFAULT_PARAMS musi być zgodne z server.DefaultSessionConfig() w Go.
const DEFAULT_PARAMS = {
  altitude: { brakeAccel: 4.8, tau: 0.92, velKp: 5.19 },
  lateral: {
    posKp: 0.3,
    maxLateralSpeed: 99,
    brakeAccel: 4.98,
    velKp: 0.0358,
    velKi: 0.0022,
    integZone: 3.62,
    maxTilt: 0.8,
  },
  attitude: { kp: 3.28, kd: 2.96, maxGimbalAngle: 0.4 },
  ic: { x: 100, y: 1000, vx: 0, vy: -100, angle: -1.5708, fuel: 15000 }, // = server.defaultInit* (start pod belly flop)
  wind: { type: "constant", speed: 0, gustPeriod: 10 }, // = wind.DefaultConfig
  flip: { ignitionAltitude: 600, duration: 1.5, throttle: 0.45, maxGimbal: 0.58, handoffAngle: 0.07 }, // = control.DefaultFlipConfig
};


// PARAM_SECTIONS: dwie zwijane sekcje — Regulatory i Warunki początkowe.
// Zakresy suwaków jak sanitizeSessionConfig w Go.
const PARAM_SECTIONS = [
  {
    title: "Regulatory",
    groups: [
      {
        // AltitudeThrottle → przepustnica (nie siła ciągu w N).
        group: "Wysokość (landing burn)",
        fields: [
          { path: ["altitude", "brakeAccel"], label: "Hamowanie Y a [m/s²]", min: 1, max: 12, step: 0.1 },
          { path: ["altitude", "tau"], label: "Stała dojścia τ [s]", min: 0.3, max: 3, step: 0.01 },
          { path: ["altitude", "velKp"], label: "Kp prędkości Vy [1/s]", min: 0.5, max: 10, step: 0.01 },
        ],
      },
      {
        // Kaskada boczna: X → Vx_des → θ_cmd.
        group: "Pozycja boczna",
        fields: [
          { path: ["lateral", "posKp"], label: "Kp pozycji X", min: 0, max: 0.5, step: 0.01 },
          { path: ["lateral", "maxLateralSpeed"], label: "Max |Vx| [m/s]", min: 10, max: 150, step: 1 },
          { path: ["lateral", "brakeAccel"], label: "Hamowanie X [m/s²]", min: 0, max: 10, step: 0.01 },
          { path: ["lateral", "velKp"], label: "Kp prędkości Vx", min: 0, max: 0.08, step: 0.0001 },
          { path: ["lateral", "velKi"], label: "Ki prędkości Vx", min: 0, max: 0.008, step: 0.0001 },
          { path: ["lateral", "integZone"], label: "Strefa całki |e_Vx| [m/s]", min: 0.1, max: 6, step: 0.01 },
          { path: ["lateral", "maxTilt"], label: "Max θ_cmd [rad]", min: 0.1, max: 1.2, step: 0.01 },
        ],
      },
      {
        // Attitude: błąd θ → żądane ε → δg = asin(ε·I/(T·L)).
        group: "Regulator pochylenia",
        fields: [
          { path: ["attitude", "kp"], label: "Kp pochylenia θ [1/s²]", min: 0, max: 7, step: 0.01 },
          { path: ["attitude", "kd"], label: "Kd pochylenia θ [1/s]", min: 0, max: 6, step: 0.01 },
          { path: ["attitude", "maxGimbalAngle"], label: "Max gimbal δg [rad]", min: 0.1, max: 0.4, step: 0.01 },
        ],
      },
      {
        // Flip: działa tylko przy |θ₀| > 0.6 rad (start w fazie swobodnego spadku).
        group: "Belly flop (flip)",
        fields: [
          { path: ["flip", "ignitionAltitude"], label: "Wysokość zapłonu [m]", min: 300, max: 1000, step: 1 },
          { path: ["flip", "duration"], label: "Czas flipu [s]", min: 1.5, max: 5, step: 0.01 },
          { path: ["flip", "throttle"], label: "Przepustnica flipu", min: 0.4, max: 0.8, step: 0.01 },
          { path: ["flip", "maxGimbal"], label: "Max gimbal flipu [rad]", min: 0.4, max: 0.6, step: 0.01 },
          { path: ["flip", "handoffAngle"], label: "Kąt przekazania |θ| [rad]", min: 0.05, max: 0.5, step: 0.01 },
        ],
      },
    ],
  },
  {
    title: "Warunki początkowe",
    groups: [
      {
        group: "Warunki początkowe",
        fields: [
          { path: ["ic", "x"], label: "Pozycja X₀ [m]", min: -200, max: 200, step: 1 },
          { path: ["ic", "y"], label: "Wysokość Y₀ [m]", min: 200, max: 2000, step: 10 },
          { path: ["ic", "vx"], label: "Prędkość Vx₀ [m/s]", min: -50, max: 50, step: 1 },
          { path: ["ic", "vy"], label: "Prędkość Vy₀ [m/s]", min: -200, max: 0, step: 1 },
          { path: ["ic", "angle"], label: "Pochylenie θ₀ [rad]", min: -1.5708, max: 1.5708, step: 0.01 },
          { path: ["ic", "fuel"], label: "Paliwo [kg]", min: 5000, max: 40000, step: 100 },
        ],
      },
    ],
  },
];

function cloneParams(src) {
  return JSON.parse(JSON.stringify(src));
}

function getPath(obj, path) {
  return path.reduce((o, k) => o[k], obj);
}

function setPath(obj, path, value) {
  let cur = obj;
  for (let i = 0; i < path.length - 1; i++) cur = cur[path[i]];
  cur[path[path.length - 1]] = value;
}

uiState.params = cloneParams(DEFAULT_PARAMS);

const paramsRoot = document.getElementById("params-root");
const paramInputs = []; // { path, range, number }

// addParamRow buduje jeden wiersz suwak+number i rejestruje go w paramInputs.
function addParamRow(parent, f) {
  const row = document.createElement("div");
  row.className = "param-row";
  const lab = document.createElement("label");
  lab.textContent = f.label;

  const range = document.createElement("input");
  range.type = "range";
  range.min = f.min;
  range.max = f.max;
  range.step = f.step;
  range.value = getPath(uiState.params, f.path);

  const num = document.createElement("input");
  num.type = "number";
  num.min = f.min;
  num.max = f.max;
  num.step = f.step;
  num.value = getPath(uiState.params, f.path);

  // applyVal ogranicza wartość do [min,max] i synchronizuje suwak z inputem.
  function applyVal(raw) {
    let v = Number(raw);
    if (!Number.isFinite(v)) v = getPath(DEFAULT_PARAMS, f.path);
    v = Math.min(f.max, Math.max(f.min, v));
    setPath(uiState.params, f.path, v);
    range.value = v;
    num.value = v;
  }
  range.addEventListener("input", () => applyVal(range.value));
  num.addEventListener("change", () => applyVal(num.value));

  row.append(lab, range, num);
  parent.appendChild(row);
  paramInputs.push({ path: f.path, range, number: num, field: f });
}

// Foldy zamknięte domyślnie — suwaki widać dopiero po rozwinięciu.
for (const section of PARAM_SECTIONS) {
  const fold = document.createElement("details");
  fold.className = "param-fold";
  const sum = document.createElement("summary");
  sum.textContent = section.title;
  fold.appendChild(sum);

  const body = document.createElement("div");
  body.className = "param-fold-body";

  for (const group of section.groups) {
    // Przy wielu grupach każda jest osobnym, zwiniętym panelem (drugi poziom).
    if (section.groups.length > 1) {
      const sub = document.createElement("details");
      sub.className = "param-fold param-subfold";
      const subSum = document.createElement("summary");
      subSum.textContent = group.group;
      sub.appendChild(subSum);
      const box = document.createElement("div");
      box.className = "param-fold-body";
      for (const f of group.fields) addParamRow(box, f);
      sub.appendChild(box);
      body.appendChild(sub);
    } else {
      const box = document.createElement("div");
      box.className = "param-group";
      for (const f of group.fields) addParamRow(box, f);
      body.appendChild(box);
    }
  }

  fold.appendChild(body);
  paramsRoot.appendChild(fold);
}

const actions = document.createElement("div");
actions.className = "param-actions";
const btnApply = document.createElement("button");
btnApply.type = "button";
btnApply.textContent = "Zastosuj";
const btnDefaults = document.createElement("button");
btnDefaults.type = "button";
btnDefaults.textContent = "Przywróć domyślne";
actions.append(btnApply, btnDefaults);
paramsRoot.appendChild(actions);

// syncParamInputs ustawia suwaki/inputy z uiState.params.
function syncParamInputs() {
  for (const p of paramInputs) {
    const v = getPath(uiState.params, p.path);
    p.range.value = v;
    p.number.value = v;
  }
  syncWindUi();
}

// ---------- Wiatr: osobna sekcja w lewym panelu ----------
// Typy zgodne z wind.Type* w Go; hint opisuje wybrany model.
const WIND_TYPES = [
  { value: "constant", label: "Stały", hint: "Wiatr wieje równo przez cały lot." },
  { value: "gust", label: "Porywy", hint: "Wiatr cyklicznie narasta do zadanej siły i cichnie." },
  { value: "shear", label: "Wzrost z wysokością", hint: "Im wyżej, tym silniejszy wiatr; przy ziemi jest słabszy." },
];

const windRoot = document.getElementById("wind-root");

// Wiersz: lista typów + podpowiedź pod spodem.
const windTypeRow = document.createElement("div");
windTypeRow.className = "param-row";
const windTypeLabel = document.createElement("label");
windTypeLabel.textContent = "Typ wiatru";
const windSelect = document.createElement("select");
for (const t of WIND_TYPES) {
  const o = document.createElement("option");
  o.value = t.value;
  o.textContent = t.label;
  windSelect.appendChild(o);
}
const windHint = document.createElement("div");
windHint.className = "param-hint";
windTypeRow.append(windTypeLabel, windSelect, windHint);
windRoot.appendChild(windTypeRow);

// Pola liczbowe używają tego samego addParamRow co Konfiguracja.
const windBox = document.createElement("div");
windBox.className = "param-group";
addParamRow(windBox, { path: ["wind", "speed"], label: "Prędkość wiatru S [m/s]", min: -15, max: 15, step: 0.5 });
addParamRow(windBox, { path: ["wind", "gustPeriod"], label: "Okres porywu T [s]", min: 2, max: 60, step: 1 });
windRoot.appendChild(windBox);

// syncWindUi: select + hint z uiState, a T wyszarzone gdy typ ≠ porywy.
function syncWindUi() {
  const type = uiState.params.wind.type;
  windSelect.value = type;
  windHint.textContent = WIND_TYPES.find((t) => t.value === type)?.hint ?? "";
  const gustRow = paramInputs.find((p) => p.path[1] === "gustPeriod");
  const isGust = type === "gust";
  gustRow.range.disabled = !isGust;
  gustRow.number.disabled = !isGust;
  gustRow.range.closest(".param-row").classList.toggle("disabled", !isGust);
}

windSelect.addEventListener("change", () => {
  uiState.params.wind.type = windSelect.value;
  syncWindUi();
});

const windActions = document.createElement("div");
windActions.className = "param-actions";
const btnWindApply = document.createElement("button");
btnWindApply.type = "button";
btnWindApply.textContent = "Zastosuj";
const btnWindDefaults = document.createElement("button");
btnWindDefaults.type = "button";
btnWindDefaults.textContent = "Przywróć domyślne";
windActions.append(btnWindApply, btnWindDefaults);
windRoot.appendChild(windActions);

syncWindUi();

// ---------- Odtwarzanie: live vs batch (scrubber / Start) ----------
// Live: telemetria 60 Hz jak wcześniej. Batch: run_batch → nagranie;
// scrubber i Start tylko przesuwają playhead (scena + HUD), bez przebudowy wykresów.
const replayControls = document.getElementById("replay-controls");
const btnReplayPlay = document.getElementById("btn-replay-play");
const replaySpeedEl = document.getElementById("replay-speed");
const replaySpeedNum = document.getElementById("replay-speed-num");
const replayScrubber = document.getElementById("replay-scrubber");
const replayTimeLabel = document.getElementById("replay-time-label");
const replayStatusLabel = document.getElementById("replay-status-label");
const replayScaleEl = document.getElementById("replay-scale");
const btnStart = document.getElementById("btn-start");
const btnPause = document.getElementById("btn-pause");
const btnReset = document.getElementById("btn-reset");

// sampleAtTime zwraca najbliższą próbkę o czasie ≤ t (nagranie rosnące po t).
function sampleAtTime(samples, t) {
  if (!samples.length) return null;
  let lo = 0;
  let hi = samples.length - 1;
  if (t <= samples[0].t) return samples[0];
  if (t >= samples[hi].t) return samples[hi];
  while (lo < hi - 1) {
    const mid = (lo + hi) >> 1;
    if (samples[mid].t <= t) lo = mid;
    else hi = mid;
  }
  return samples[lo];
}

function formatReplayTime(t) {
  if (!Number.isFinite(t)) return "—";
  return t < 10 ? t.toFixed(2) : t.toFixed(1);
}

// updateReplayScale: podziałka pod scrubberem z niceTicks + koniec lotu.
function updateReplayScale(tEnd) {
  replayScaleEl.textContent = "";
  if (!(tEnd > 0)) return;
  const ticks = niceTicks(0, tEnd, 4).filter((tv) => tv >= -1e-9 && tv <= tEnd + 1e-6);
  const seen = new Set();
  for (const tv of [0, ...ticks, tEnd]) {
    const key = formatReplayTime(tv);
    if (seen.has(key)) continue;
    seen.add(key);
    const span = document.createElement("span");
    span.textContent = `${key}s`;
    replayScaleEl.appendChild(span);
  }
}

// syncReplayUi przełącza widoczność kontrolek batch i etykiety t / wynik lotu.
function syncReplayUi() {
  const batch = replay.mode === "batch";
  replayControls.hidden = !batch;
  btnStart.disabled = batch;
  btnPause.disabled = batch;
  btnStart.title = batch ? "W trybie natychmiastowym użyj Start powyżej" : "";
  btnPause.title = batch ? "W trybie natychmiastowym użyj Start / Pauza powyżej" : "";

  const has = replay.samples.length > 0;
  const busy = replay.pending;
  btnReplayPlay.disabled = !has || busy;
  replaySpeedEl.disabled = busy;
  replaySpeedNum.disabled = busy;
  replayScrubber.disabled = !has || busy;
  btnReplayPlay.textContent = replay.playing ? "Pauza" : "Start";

  replayScrubber.min = "0";
  replayScrubber.max = String(replay.tEnd || 0);
  replayScrubber.step = "0.01";
  if (!replay.scrubbing) {
    replayScrubber.value = String(replay.t);
  }

  if (replay.pending) {
    replayTimeLabel.textContent = "t = …";
    replayStatusLabel.textContent = "liczenie…";
  } else if (!has) {
    replayTimeLabel.textContent = "t = —";
    replayStatusLabel.textContent = "brak nagrania";
    updateReplayScale(0);
  } else {
    replayTimeLabel.textContent = `t = ${formatReplayTime(replay.t)} / ${formatReplayTime(replay.tEnd)} s`;
    const last = replay.samples[replay.samples.length - 1];
    replayStatusLabel.textContent = last.caught ? "chwyt" : (last.crashed ? "crash" : "");
    updateReplayScale(replay.tEnd);
  }
}

// applyReplayFrame ustawia latest ze próbki w czasie t (scena + HUD).
function applyReplayFrame(t, updateScrub) {
  const s = sampleAtTime(replay.samples, t);
  if (!s) return;
  replay.t = Math.max(0, Math.min(t, replay.tEnd));
  latest = s;
  updateHud(s);
  needsRender = true;
  if (updateScrub) {
    replayScrubber.value = String(replay.t);
    replayTimeLabel.textContent = `t = ${formatReplayTime(replay.t)} / ${formatReplayTime(replay.tEnd)} s`;
  }
}

function clearRecording() {
  replay.samples = [];
  replay.t = 0;
  replay.tEnd = 0;
  replay.playing = false;
  replay.pending = false;
  replay.scrubbing = false;
}

// applyRecording ładuje odpowiedź run_batch: wykresy pełne, playhead na t = 0.
function applyRecording(samples) {
  const list = Array.isArray(samples) ? samples : [];
  replay.samples = list;
  replay.tEnd = list.length ? Number(list[list.length - 1].t) || 0 : 0;
  replay.t = 0;
  replay.playing = false;
  replay.pending = false;
  replay.scrubbing = false;
  clearExplosion();
  wasCrashed = false;
  chartStore.replaceAll(list);
  chartsDirty = true;
  drawCharts();
  applyReplayFrame(0, true);
  syncReplayUi();
}

// requestBatch: pauza live + run_batch; nagranie wraca osobną wiadomością WS.
function requestBatch() {
  if (replay.mode !== "batch") return;
  replay.playing = false;
  replay.pending = true;
  syncReplayUi();
  send("pause");
  sendMsg({ type: "run_batch" });
}

// setSimMode przełącza live ↔ batch; wejście w batch od razu liczy nagranie.
function setSimMode(mode) {
  if (mode !== "live" && mode !== "batch") return;
  if (replay.mode === mode) return;
  replay.mode = mode;
  replay.playing = false;
  clearExplosion();
  wasCrashed = false;
  if (mode === "live") {
    clearRecording();
    chartStore.clear();
    drawCharts();
    send("pause");
    send("reset");
    replayStatusLabel.textContent = "";
  } else {
    clearRecording();
    chartStore.clear();
    drawCharts();
    send("pause");
    latest = null;
    syncReplayUi();
    requestBatch();
    return;
  }
  syncReplayUi();
}

for (const el of document.querySelectorAll('input[name="sim-mode"]')) {
  el.addEventListener("change", () => {
    if (el.checked) setSimMode(el.value);
  });
}

btnReplayPlay.onclick = () => {
  if (!replay.samples.length) return;
  if (replay.playing) {
    replay.playing = false;
  } else {
    if (replay.t >= replay.tEnd - 1e-9) applyReplayFrame(0, true);
    replay.playing = true;
  }
  syncReplayUi();
};

// applyReplaySpeed jak suwaki regulatorów: clamp + sync range/number.
function applyReplaySpeed(raw) {
  let v = Number(raw);
  if (!Number.isFinite(v)) v = 1;
  v = Math.min(4, Math.max(0.5, v));
  v = Math.round(v * 10) / 10; // krok 0.1 — spójność suwaka i pola liczbowego
  replay.speed = v;
  replaySpeedEl.value = String(v);
  replaySpeedNum.value = String(v);
}
replaySpeedEl.addEventListener("input", () => applyReplaySpeed(replaySpeedEl.value));
replaySpeedNum.addEventListener("change", () => applyReplaySpeed(replaySpeedNum.value));

replayScrubber.addEventListener("pointerdown", () => {
  replay.scrubbing = true;
  replay.playing = false;
  syncReplayUi();
});
replayScrubber.addEventListener("input", () => {
  const t = Number(replayScrubber.value);
  applyReplayFrame(Number.isFinite(t) ? t : 0, false);
  replayTimeLabel.textContent = `t = ${formatReplayTime(replay.t)} / ${formatReplayTime(replay.tEnd)} s`;
});
replayScrubber.addEventListener("pointerup", () => {
  replay.scrubbing = false;
  syncReplayUi();
});
replayScrubber.addEventListener("change", () => {
  replay.scrubbing = false;
  syncReplayUi();
});

syncReplayUi();

// ---------- WebSocket ----------
// ws:// lub wss:// zależnie od tego, czy strona jest po http czy https
const proto = location.protocol === "https:" ? "wss" : "ws";
const ws = new WebSocket(`${proto}://${location.host}/ws`);

ws.onopen = () => {
  liveBar.textContent = "Połączono z serwerem";
};

// Serwer wysyła stan 60×/s także w pauzie; identyczny JSON pomijamy (bez zbędnego redraw).
// Batch: live State ignorujemy — playhead bierze próbki z nagrania.
// Spóźnione recording po powrocie do live też odrzucamy (wyścig przy szybkiej zmianie trybu).
let lastRaw = "";
ws.onmessage = (e) => {
  if (e.data === lastRaw) return;
  lastRaw = e.data;
  const msg = JSON.parse(e.data);
  if (msg && msg.type === "recording") {
    if (replay.mode !== "batch") return;
    applyRecording(msg.samples || []);
    return;
  }
  if (replay.mode === "batch") return;
  latest = msg;
  updateHud(latest);
  chartStore.push(latest);
  chartsDirty = true;
  needsRender = true;
};

ws.onclose = () => {
  liveBar.textContent = "Utracono połączenie z serwerem";
};

// sendMsg wysyła dowolny obiekt JSON na WebSocket.
function sendMsg(obj) {
  if (ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(obj));
  }
}

function send(type) {
  sendMsg({ type });
}

// applyParams: set_params + resetSim (IC i wiatr wchodzą od razu).
// Wysyła cały uiState.params — Konfiguracja i Wiatr dzielą jeden stan sesji.
// W trybie batch po zapisie od razu przeliczamy nagranie.
function applyParams() {
  clearExplosion();
  wasCrashed = false;
  if (replay.mode === "live") {
    chartStore.clear();
    drawCharts();
  }
  sendMsg({
    type: "set_params",
    params: cloneParams(uiState.params),
    resetSim: true,
  });
  if (replay.mode === "batch") requestBatch();
}

btnApply.onclick = applyParams;
btnWindApply.onclick = applyParams;

// Przywróć domyślne wiatru: tylko params.wind wraca do DEFAULT_PARAMS, reszta bez zmian.
btnWindDefaults.onclick = () => {
  uiState.params.wind = cloneParams(DEFAULT_PARAMS.wind);
  syncParamInputs();
  applyParams();
};

// Przywróć domyślne: reset_params w Go + suwaki z DEFAULT_PARAMS (DefaultSessionConfig).
btnDefaults.onclick = () => {
  uiState.params = cloneParams(DEFAULT_PARAMS);
  syncParamInputs();
  clearExplosion();
  wasCrashed = false;
  if (replay.mode === "live") {
    chartStore.clear();
    drawCharts();
  }
  sendMsg({ type: "reset_params", resetSim: true });
  if (replay.mode === "batch") requestBatch();
};

btnStart.onclick = () => {
  if (replay.mode === "batch") return;
  send("start");
};
btnPause.onclick = () => {
  if (replay.mode === "batch") return;
  send("pause");
};
btnReset.onclick = () => {
  clearExplosion();
  wasCrashed = false;
  if (replay.mode === "batch") {
    replay.playing = false;
    if (replay.samples.length) applyReplayFrame(0, true);
    syncReplayUi();
    return;
  }
  chartStore.clear();
  drawCharts();
  send("reset");
};
