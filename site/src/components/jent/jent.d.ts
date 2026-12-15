export type Point = { x: number; y: number };
export type Theme = "paper" | "dark";
export type Mood = "worried" | "surprised" | "curious" | "focused" | "idle" | "blink" | "squint" | "waveform" | "waterfall" | "amber_alert" | "happy";
export type Mouth = "closed" | "wide" | "teeth" | "auto" | "neutral" | "grin" | "gasp" | "smirk" | "talk" | "o" | "pout";
export type Hand = "paw" | "grip" | "open" | "point";
export type Target = Point & { hand?: "left" | "right"; grip?: Hand };
export type Context = CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D;
export interface Pose {
  cx?: number; cy?: number; size?: number; theme?: Theme; tint?: string;
  visible?: boolean; alpha?: number; autoIdle?: boolean; seed?: number; shadow?: boolean;
  pose?: "stand" | "wave" | "cheer" | "surf" | "shield";
  mood?: Mood; mouth?: Mouth; mouthOpen?: number;
  lookX?: number; lookY?: number; yaw?: number; pitch?: number;
  hop?: number; tilt?: number; squash?: number; smear?: number; smearAngle?: number;
  bodyMix?: number; badgeMix?: number; pulseProgress?: number;
  earLag?: number; leftEarLift?: number; rightEarLift?: number;
  leftAngle?: number; leftReach?: number; rightAngle?: number; rightReach?: number;
  leftTargetX?: number; leftTargetY?: number; rightTargetX?: number; rightTargetY?: number;
  leftTargetMix?: number; rightTargetMix?: number; leftHand?: Hand; rightHand?: Hand;
  leftElbow?: number; rightElbow?: number;
  stride?: number; stepHeight?: number; weightShift?: number; travelX?: number;
  waveAngle?: number; waveLift?: number; walkPhase?: number;
  leftFootX?: number; leftFootY?: number; rightFootX?: number; rightFootY?: number;
}
export interface Artwork {
  drawLens?(ctx: Context, lens: { side: "left" | "right"; width: number; height: number; color: string; t: number }): void;
  drawMouth?(ctx: Context, mouth: { open: number; color: string; t: number }): void;
}
export type Frame = Pose & Artwork & { t?: number };
export type Gesture = (seconds: number, timing?: { at?: number }) => Pose | null;
export type Clip = Gesture & { readonly duration: number };
export interface Blend { weight?: number; fadeIn?: number; fadeOut?: number }
export type Layer = Blend & { clip: Clip; at?: number };
export function defineGesture(keys: ReadonlyArray<readonly [number, Pose]>): Clip;
export function reachFor(target: Target): Pose;
export function blendPose(base: Pose & Artwork, patch: Pose & Artwork, weight?: number): Pose & Artwork;
export function composeGestures(...layers: (Clip | Layer)[]): Clip;
export function lipSync(cues: ReadonlyArray<readonly [number, string]>, duration: number): Clip;
export const gestures: {
  wave(): Clip; think(): Clip; celebrate(): Clip; peek(): Clip; confused(): Clip;
  approve(): Clip; reject(): Clip; turn(): Clip;
  logo(options?: { reverse?: boolean; duration?: number }): Clip;
  glance(x: number, y?: number): Clip;
  pointAt(target: Point & { hand?: "left" | "right" }): Clip;
  walk(options?: { duration?: number; cycles?: number; stride?: number; stepHeight?: number; travel?: boolean }): Clip;
};
export function drawJent(ctx: Context, options?: Frame): void;
export function drawJentVector(ctx: Context, options?: Frame): void;
export function getJentAnchors(options?: Frame): {
  crown: Point; leftPaw: Point | null; rightPaw: Point | null;
  leftElbow: Point | null; rightElbow: Point | null;
  leftFoot: Point | null; rightFoot: Point | null;
} | null;
export function resolveRig(options?: Frame): {
  matrix: [number, number, number, number, number, number];
  scale: number; heading: number; badgeMix: number; limbAlpha: number; hopPx: number; travelPx: number;
  joints: { start: [number, number]; elbow: [number, number]; tip: [number, number];
    hand: Hand; articulated: boolean }[];
  arms: [number, number, number, number, number][]; feet: [number, number][];
};
export function evalToss(t: number, toss: { from: Point; to: Point; at: number; duration: number; height: number }): Point;
export function springStep(seconds: number, frequency?: number, damping?: number): number;
export function renderLogoSvg(size?: number): string;
export function drawMark(ctx: Context, cx: number, cy: number, size: number, alpha?: number): void;
export function drawUiCursor(ctx: Context, x: number, y: number, color?: string, label?: string, clickPress?: number): void;
export const JENT_PALETTES: Record<Theme, Record<string, string>>;
export const ink: string, fur: string, teal: string, glint: string, teeth: string;
export function clamp(value: number, min: number, max: number): number;
export function lerp(a: number, b: number, t: number): number;
export function smoothstep(a: number, b: number, x: number): number;
export interface JentController {
  lookAt(x: number, y: number): void;
  setPose(patch: Pose & Artwork): void;
  reachFor(target: Target): void;
  play(sample: (seconds: number) => (Pose & Artwork) | null, options?: Blend & { layer?: string }): void;
  stop(layer?: string): void;
  reset(): void;
  pause(): void;
  resume(): void;
  destroy(): void;
}
export function createJent(canvas: HTMLCanvasElement, options?: {
  pointerTarget?: Element | Document | Window | null;
  pose?: Pose & Artwork;
  onDraw?(ctx: CanvasRenderingContext2D, frame: Frame & { t: number }): void;
}): JentController;
export function mountJent(button: HTMLButtonElement): () => void;
