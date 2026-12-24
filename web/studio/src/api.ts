/**
 * Thin TroubaCore REST client. Same-origin in prod, proxied in dev (/api →
 * :8080), so the HttpOnly `trouba_session` cookie rides along automatically —
 * every request uses credentials:'include'. No business logic here (the server
 * owns all policy, I6); this just decodes JSON and surfaces {error} as ApiError.
 */

export type AvatarKind = "man" | "woman" | "neutral" | "";

export type User = {
  id: string;
  username: string;
  displayName: string;
  email?: string;
  avatarKind?: AvatarKind;
  createdAt: string;
  /** The caller's own account only: is this address confirmed? Absent when the server does not offer email login
   *  (T213), and then nothing about it is shown. */
  emailVerified?: boolean;
  /** Likewise: false for an account made by email (T215), which logs in with its address only. */
  hasPassword?: boolean;
};

/** The ways of logging in this server takes. `password: false` is a server without passwords (T216). */
export type AuthMethods = { password: boolean; email: boolean };

/** An emailed code waiting to be typed. */
export type EmailRequest = { requestId: string; expiresInSeconds: number };

/** One logged-in session of the caller (T214). `device` is empty, and `lastSeenAt` absent, on a session opened before
 *  T214 and not used since. */
export type Device = { id: string; device: string; createdAt: string; lastSeenAt?: string; current: boolean };

type SelfBody = { user: User; emailVerified?: boolean; hasPassword?: boolean };
const self = (r: SelfBody): User => ({ ...r.user, emailVerified: r.emailVerified, hasPassword: r.hasPassword });

export type InviteLink = {
  id: string;
  bandId: string;
  token: string;
  url: string;
  role: "member" | "conductor";
  expiresAt?: string;
  maxUses: number;
  uses: number;
  createdAt: string;
  revoked: boolean;
  valid: boolean;
  reason?: string;
};

export type InviteLinkPreview = {
  band: { id: string; name: string };
  role: "member" | "conductor";
  valid: boolean;
  reason?: string;
};

export type Role = "admin" | "conductor" | "member";

export type Band = {
  id: string;
  name: string;
  ownerId: string;
  createdAt: string;
  hidePdfMark?: boolean; // T205: when true, omit the "Made with TroubaStack" mark on exported PDFs
};

export type MemberView = {
  user: User;
  role: Role;
};

/** Result of importing a .tband archive (T62): the new band plus a member reconciliation
 * report. `matched` accounts already existed and were attached; `created` accounts were
 * minted with no password (the people need a reset link to sign in); `invited`/`skipped`
 * are the T63 dispositions, and the dropped-* counts are personal content dropped because
 * its owner was invited/skipped. */
export type ImportReport = {
  band: Band;
  matched: string[];
  created: string[];
  invited: string[];
  skipped: string[];
  songs: number;
  files: number;
  setlists: number;
  droppedLayers?: number;
  droppedObjects?: number;
  droppedCues?: number;
  droppedSelections?: number;
};

/** T63 disposition for a member missing on the target server. */
export type ImportDisposition = "create" | "invite" | "skip";

/** A manifest member classified against the target server (T63). An `existing` account
 * (other than the importer) is consent-required — it can only be invited or skipped, never
 * created. `isCaller` is the importer themselves (always the band admin, no choice). */
export type PreviewMember = {
  username: string;
  displayName: string;
  role: Role;
  existing: boolean;
  isCaller: boolean;
};

/** Preview of a .tband before import (T63): the classified members, plus counts. */
export type ImportPreview = {
  bandName: string;
  members: PreviewMember[];
  songs: number;
  files: number;
  setlists: number;
};

export type Invite = {
  id: string;
  bandId: string;
  identifier: string;
  kind: "username" | "email" | "uuid";
  status: "pending" | "accepted" | "declined";
  createdAt: string;
};

/** A personal cue on a song (T50): a stable icon id + an optional "#rrggbb" tint.
 *  An unknown icon id renders as the `note` fallback (see cue-glyphs.tsx).
 *  GENERATED from proto/troubastack/v1/bundle.proto `SongCue` (T09) — imported from
 *  api.gen.ts (every field optional: a mirror types PARSED JSON) and re-exported so
 *  the rest of the studio keeps importing it from "../api". */
import type { SongCue } from "./api.gen";
export type { SongCue };
// The wire object-type set, GENERATED from proto and re-exported by ink (T09).
import type { ObjectType } from "@troubastack/ink";

export type Song = {
  id: string;
  bandId: string;
  title: string;
  artist?: string;
  key?: string;
  tempo?: number;
  meter?: string; // T86: canonical "N/D" ("" = unset = 4/4)
  tags?: string[];
  notes?: string;
  createdAt: string;
  /** The CALLER's own personal cues for this song (T50), as served on listSongs
   *  rows. Absent/[] = none. Per-member — never another member's. */
  myCues?: SongCue[];
  // T203: who plays/sings what in this song (by musician id + part ids), and the sound-engineer note.
  lineup?: LineupEntry[];
  soundNote?: string;
};

// T203 line-up vocabulary (mirrors the Go app types).
// T210: `hidden` hides this musician band-wide — the Line-ups grid, the by-part view and every concert's
// sound sheet/CSV/PDF/Auto-number drop them, "as if they don't exist". Nothing is deleted; clearing it restores
// everything. Absent/false ⇒ shown. Admin-only to change.
export type Musician = { id: string; userId?: string; name?: string; order?: number; instruments?: string[]; hidden?: boolean };
export type MusicianView = Musician & { displayName: string; isMember: boolean; former?: boolean };
export type PartKind = "voice" | "instrument" | "other";
export type Part = { id: string; name: string; kind: PartKind; short?: string; input?: string; shared?: boolean; order?: number; channelId?: string };
// T204: a custom console-track group. Parts reference it by channelId; a part with no channelId is on its own track.
export type Channel = { id: string; name: string; order?: number };
// A merge note: assigning/deleting a channel made two patched channels in a concert share one console input; the
// lower input was kept. Surfaced to the user so a silent patch change never happens.
export type MergeNote = { setlistId: string; setlistName: string; channel: string; keptInput: number; droppedInput: number };
export type LineupEntry = { musicianId: string; partIds: string[]; optional?: boolean; note?: string };

// T203 stage 4 — the sound sheet model (Go-authoritative; Studio renders it).
export type SheetOrder = "stage" | "patch";
export type ChannelPatch = { channel: string; input?: number; name?: string };
export type SheetSubcol = {
  key: string;
  kind: "channel" | "shared"; // T204: a personal channel column, or a shared part's column
  channelKey?: string; // voice | p:<partId> | g:<channelId> (for a channel subcol)
  ownerId: string;
  ownerName: string;
  channel: string;
  input: string;
  amplified: boolean;
  patchInput?: number;
  patchStrip?: string;
};
export type SheetOwnerSpan = { ownerName: string; span: number };
export type SheetCell = { text: string; optional?: boolean };
export type SheetRow = {
  kind: "song" | "intermission";
  section: "main" | "oncall";
  number?: number; // 1-based running number; absent/0 = none (on-call / intermission)
  songId?: string;
  title?: string;
  label?: string; // an intermission's words
  cells?: Record<string, SheetCell>;
  changes?: string[];
  soundNote?: string;
};
export type SheetPatchLine = { input: number; strip: string; who: string; part: string; mic: string; key: string };
export type SheetModel = {
  setlistId: string;
  setlistName: string;
  order: SheetOrder;
  subcols: SheetSubcol[];
  ownerSpans: SheetOwnerSpan[];
  rows: SheetRow[];
  inputList: SheetPatchLine[];
  notPatched?: string[];
};

export type SongFile = {
  id: string;
  songId?: string;
  bandId?: string;
  filename: string;
  contentType: string;
  size: number;
  displayOrder: number;
  createdAt: string;
  // Generated text charts (T19): the server renders these from an editable source.
  generated?: boolean;
  revision?: number;
  // Per-page bake crop (T198) — the non-destructive bake area for an uploaded PDF. Absent = whole-page bake.
  crop?: Crop;
};

// Crop (T198) is the per-page bake area. lockAR is policy A (always true today: a crop is a pure zoom, so a
// rect is a SQUARE in page-fraction space). pages maps a stringified 0-based page index to its rect.
// angle (T199) is the per-page deskew in degrees (+ = counter-clockwise correction); absent/0 ⇒ no rotation.
export type CropRect = { x: number; y: number; w: number; h: number; angle?: number; source: string };
export type Crop = { lockAR: boolean; auto?: boolean; pages?: Record<string, CropRect> };

// HiddenMark (T198) names one live mark a crop would push off the tablet — the crop-save dry run returns
// these so Studio can warn before committing.
export type HiddenMark = { uuid: string; layerId: string; page: number };

/**
 * A rehearsal note (T170 / A70 Part B): a bitmap the musician drew on Stage over one page,
 * sent here to be LOOKED AT while they recopy it into real annotations. It is not an object,
 * not a layer, and nothing in the editor may make it selectable, movable or bakeable.
 *
 * `pageChanged` is deliberately three-valued: `null` means nobody could check (no bake on the
 * server for that concert), and it must never be shown as "unchanged".
 */
export type RehearsalNote = {
  id: string;
  bandId: string;
  songId: string;
  pageInSong: number;
  rasterHash: string;
  concertId: string;
  concertRev: number;
  takenAs: string;
  blobHash: string;
  width: number;
  height: number;
  /** When it was drawn. Absent/zero when the tablet had no wall clock to send (§2.1). */
  capturedAt?: string;
  uploadedAt: string;
  pageChanged: boolean | null;
  /** T185 ⟨D2⟩ — the file and 0-based page the note's raster was drawn on, resolved from the bake by hash.
   * Both absent when unresolvable; Studio then keeps the single-file rule (pageInSong on the open file).
   * fileId present is the signal that filePage is meaningful (page 0 is valid). */
  fileId?: string;
  filePage?: number;
};

export type SongPatch = {
  title?: string;
  artist?: string;
  key?: string;
  tempo?: number;
  meter?: string;
  tags?: string[];
  notes?: string;
  lineup?: LineupEntry[]; // T203
  soundNote?: string;
};

export type Setlist = {
  id: string;
  bandId: string;
  name: string;
  eventDate?: string;
  venue?: string;
  notes?: string;
  createdAt: string;
  // P201 rehearsal live mode: when set and in the future, edits to this setlist's
  // songs auto-bake. Self-expiring (server-side window). Absent/zero = off. Prefer the
  // server-computed `live` boolean from setSetlistLive over re-deriving from this.
  liveUntil?: string;
  // T200: archived moves a past concert into Studio's "Archives" section and off the tablets.
  // archivedAt is a server audit stamp. Both absent/false ⇒ not archived.
  archived?: boolean;
  archivedAt?: string;
  // T131 list-only metadata (the /setlists list, not the detail): the song count so the row can
  // reproduce the empty-setlist bake guard, and — only when a SHARED bake exists — when it was last
  // baked (unix seconds) + the .tstage download URL. lastBakedAt/downloadUrl absent ⇒ never baked, so
  // the row offers no PDF/bundle link (never a 404).
  songCount?: number;
  lastBakedAt?: number;
  downloadUrl?: string;
  // T210: musicians "not at this concert" — dropped from this concert's sound sheet/CSV/PDF/Auto-number only.
  // An id that's no longer a musician is ignored and dropped on the next write. Admin-only to change. A
  // duplicated concert does NOT copy these (a new date is a new attendance).
  absentMusicians?: string[];
};

export type SetlistPatch = {
  name?: string;
  eventDate?: string;
  venue?: string;
  notes?: string;
  archived?: boolean; // T200: admin-only; archiving also turns live mode off (server-side)
  absentMusicians?: string[]; // T210: admin-only; the concert-scope "not at this concert" set
};

export type SetlistItem = {
  id: string;
  setlistId?: string;
  songId: string;
  position: number;
  keyOverride?: string;
  tempoOverride?: number;
  notes?: string;
  // T23: a bench/on-call item — baked + jumpable on Stage, outside the running order.
  onCall?: boolean;
  // T153: what this entry IS. Absent ⇒ a song — every item written before T153 has no kind,
  // and that default is what keeps the field additive. Read it through isIntermission().
  kind?: string;
  // T153: an intermission's own words, shown in the running order and on its baked page.
  // Empty is allowed; the presenter supplies the default rather than the editor inventing one.
  label?: string;
  songTitle?: string;
  songArtist?: string;
  // T60: burn the chart transposed to keyOverride at bake. songKey/hasChart are view
  // hints for the checkbox greying (the client parses the live-edited keyOverride).
  transposeChords?: boolean;
  songKey?: string;
  hasChart?: boolean;
};

export type SetlistItemPatch = {
  keyOverride?: string;
  tempoOverride?: number;
  notes?: string;
  onCall?: boolean;
  transposeChords?: boolean;
  label?: string; // T153: rename an intermission (meaningless on a song)
};

/** A baked concert (the proto AvailableConcert shape, B03) — 64-bit ints arrive as
 *  JSON strings (canonical). `downloadUrl`/`bakedBy` are server extras. */
export type Concert = {
  concertId: string;
  name: string;
  currentRev: string; // uint64 as string
  updatedAt: string; // int64 epoch seconds as string
  finalLocked?: boolean;
  songs: { songId: string; rev: string }[];
  bakedBy?: string;
  downloadUrl: string;
  // T60: per-song bake warnings (e.g. a transposed item that wasn't eligible at bake).
  // Present only on the bake POST response.
  warnings?: string[];
  // T201: the "edited since last bake" signal, present for ADMINS only. true ⇒ a re-bake would change the
  // bundle's inputs; false ⇒ up to date; absent ⇒ unknown (a pre-T201 bake) or a non-admin caller. `changes`
  // names what differs (songs by their `what`, and whether the setlist structure changed).
  editedSinceBake?: boolean;
  changes?: ConcertChanges;
};

export type ConcertChanges = {
  songs: { songId: string; title: string; what: "added" | "removed" | "moved" | "content" }[];
  setlist: boolean;
};

/** T202 — an async concert-PDF job's progress. done/total count composed sheets. */
export type PdfJobProgress = {
  state: "queued" | "running" | "done" | "failed";
  done: number;
  total: number;
  error?: string;
};

/** T96/T99 — a bake's live progress. `done` advances 1..total; `song` names the song
 *  being baked (empty during the finishing tail); `error` names the failing song. */
export type BakeProgress = {
  state: "running" | "succeeded" | "failed";
  done: number;
  total: number;
  song?: string;
  error?: string;
  warnings?: string[]; // T103: T60 transpose warnings ride the terminal `succeeded` record now
};

// ---- annotations (view-only) ----

export type AnnotationZone = "conductor" | "shared" | "personal";

export type AnnotationLayer = {
  id: string;
  fileId: string;
  name: string;
  ownerId: string;
  zone: AnnotationZone;
  order: number;
  access: "rw" | "ro";
  mandatory: boolean;
  roleTag: string;
};

export type AnnotationPoint = { x: number; y: number };

export type AnnotationStyle = {
  color: string;
  opacity: number;
  width: number;
  fontSize: number;
  // Unified shape model (rect/ellipse): paint interior / draw border / blend mode.
  // Absent flags mean "infer legacy default" in the renderer (back-compat).
  fill?: boolean;
  stroke?: boolean;
  blend?: "normal" | "multiply";
  // T177 line style. `dash` applies to a line and to a rect/ellipse BORDER; `ends`
  // decorates a straight line's extremities and is absent on everything else. Both
  // absent = exactly what was drawn before T177. The renderer's view of these lives in
  // ink (InkDash/InkEnds) — this is the wire's.
  dash?: "solid" | "dashed" | "dotted";
  // T179: one shape per end. "", "none" and any unknown name draw nothing.
  ends?: { start?: "none" | "arrow" | "circle" | "square"; end?: "none" | "arrow" | "circle" | "square" };
};

export type AnnotationObject = {
  uuid: string;
  layerId: string;
  // The wire object-type set, GENERATED from proto/troubastack/v1/object.proto (T09,
  // via ink's ObjectType). Includes "icon" (T51) — the old inline union had drifted.
  type: ObjectType;
  points: AnnotationPoint[];
  page: number;
  text: string;
  // Z-order WITHIN the object's layer (T27). Rendered ascending; ties break by
  // createdAt then uuid. Default 0. Changed via a `reorder` mutation.
  order: number;
  // Author-stamped creation time (unix ms); the z-order tiebreak after `order`.
  // Server-stamped on create; 0 for objects created before this field existed.
  createdAt: number;
  style: AnnotationStyle;
  // P206: on a jump-source icon, the destination icon's uuid (the matching glyph it
  // jumps to). Absent on an ordinary icon / any other type. A jump is a pair of placed
  // icons that look the same; this is the only thing that makes one the source.
  jumpTo?: string;
  // T195/T196: on a generated chart, the SERVER's link of this mark to one chart line. Studio reads only
  // `state`, and the serve-time `at` / `text` (where the linked text is on the current render, what the
  // line says) to draw the link. The other members ride along untouched, and the server ignores whatever
  // link a client sends back (P26). Absent on an uploaded file and on a mark placed before linking existed.
  link?: AnnotationLink;
};

/** T196: the served link (the subset Studio reads; the rest of the server's MarkLink passes through). */
export type AnnotationLink = {
  state: "linked" | "check" | "lost" | "fixed";
  line?: string;
  at?: { page: number; x: number; y: number; h: number };
  text?: string;
  [k: string]: unknown;
};

/** T196: the pre-bake list — the songs and generated files whose marks are Check or Lost. */
export type LinkCheck = {
  songs: { songId: string; title: string; files: { fileId: string; filename: string; check: number; lost: number }[] }[];
  check: number;
  lost: number;
};

export type AnnotationDoc = {
  layers: AnnotationLayer[];
  objects: AnnotationObject[];
};

/** ApiError carries the HTTP status and the server's {error} message. */
export class ApiError extends Error {
  status: number;
  body?: Record<string, unknown>; // the parsed error payload, e.g. { error, songs } on a 409
  constructor(status: number, message: string, body?: Record<string, unknown>) {
    super(message);
    this.status = status;
    this.body = body;
    this.name = "ApiError";
  }
}

/** The caller's personal ordered file view: `files` is MY selection (or, when
 *  unset, all pool files in displayOrder) and `customized` flags whether I've
 *  saved an explicit selection. */
export type MyFiles = {
  files: SongFile[];
  customized: boolean;
};

/** OPS02: one downloadable native app binary the server carries. */
export type AppBinary = {
  platform: string;
  version: string;
  size: number;
  path: string; // download URL path (e.g. /apps/troubastage.apk)
  filename: string; // versioned download filename
};

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

async function request<T>(method: Method, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: "include",
    headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  return decode<T>(res);
}

/** Multipart upload (FormData) — the browser sets the Content-Type boundary. */
async function upload<T>(path: string, form: FormData): Promise<T> {
  const res = await fetch(path, { method: "POST", credentials: "include", body: form });
  return decode<T>(res);
}

async function decode<T>(res: Response): Promise<T> {
  if (res.status === 204) {
    return undefined as T;
  }

  let payload: unknown = undefined;
  const text = await res.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = undefined;
    }
  }

  if (!res.ok) {
    const msg =
      payload && typeof payload === "object" && "error" in payload
        ? String((payload as { error: unknown }).error)
        : `Request failed (${res.status})`;
    throw new ApiError(res.status, msg, payload && typeof payload === "object" ? (payload as Record<string, unknown>) : undefined);
  }

  return payload as T;
}

/** A concert's printable-PDF URL, derived from its bundle download URL (…/bundle → …/pdf). Kept in ONE
 *  place so this URL-shape assumption can't drift between the detail page and the concert-row action
 *  (T131) — a break in one but not the other is exactly what a duplicated regex causes. */
export function pdfUrlFromBundle(downloadUrl: string): string {
  return downloadUrl.replace(/\/bundle$/, "/pdf");
}

/** The download name from a Content-Disposition header. The server (T162) sends both an exact UTF-8
 *  `filename*=UTF-8''…` and an ASCII `filename="…"` fallback; prefer the exact one so "Café" stays "Café". */
export function filenameFromDisposition(header: string | null, fallback: string): string {
  const disp = header ?? "";
  const ext = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(disp);
  if (ext) {
    try {
      const name = decodeURIComponent(ext[1].trim());
      if (name) return name;
    } catch {
      // malformed percent-encoding → fall through to the ASCII form
    }
  }
  const plain = /filename\s*=\s*"([^"]*)"/i.exec(disp) ?? /filename\s*=\s*([^;]+)/i.exec(disp);
  const name = plain?.[1].trim();
  return name ? name : fallback;
}

export const api = {
  // ---- auth ----
  register: (input: { username: string; displayName: string; password: string; email?: string }) =>
    request<{ user: User }>("POST", "/api/auth/register", input).then((r) => r.user),

  login: (input: { username: string; password: string }) =>
    request<SelfBody>("POST", "/api/auth/login", input).then(self),

  // Email login (T213). A server from before it has no such route: password only.
  authMethods: (): Promise<AuthMethods> =>
    request<Partial<AuthMethods>>("GET", "/api/auth/methods").then(
      (r) => ({ password: r.password !== false, email: r.email === true }),
      () => ({ password: true, email: false }),
    ),

  requestEmailLogin: (email: string, next: string) =>
    request<EmailRequest>("POST", "/api/auth/email/request", { email, next }),

  /** T215: the account is created by verifyEmailLogin, once the code is typed. */
  registerByEmail: (input: { username: string; displayName: string; email: string; next: string }) =>
    request<EmailRequest>("POST", "/api/auth/email/register", input),

  verifyEmailLogin: (requestId: string, code: string) =>
    request<SelfBody & { next: string }>("POST", "/api/auth/email/verify", { requestId, code }),

  previewEmailLink: (token: string) =>
    request<{ username: string; displayName: string }>("GET", `/api/auth/email/link/${encodeURIComponent(token)}`),

  // The body is empty but must be there: the server only takes JSON here.
  useEmailLink: (token: string) =>
    request<SelfBody & { next: string }>("POST", `/api/auth/email/link/${encodeURIComponent(token)}`, {}),

  /** With `email`: a new address, which replaces the present one only once its code is typed (T215). */
  requestEmailConfirm: (email?: string) =>
    request<EmailRequest>("POST", "/api/me/email/confirm-request", email ? { email } : undefined),

  confirmEmail: (requestId: string, code: string) =>
    request<SelfBody>("POST", "/api/me/email/confirm", { requestId, code }).then(self),

  logout: () => request<void>("POST", "/api/auth/logout"),

  me: () => request<SelfBody>("GET", "/api/me").then(self),

  listDevices: () => request<{ devices: Device[] }>("GET", "/api/me/devices").then((r) => r.devices),

  disconnectDevice: (id: string) => request<void>("DELETE", `/api/me/devices/${encodeURIComponent(id)}`),

  disconnectOtherDevices: () => request<void>("DELETE", "/api/me/devices"),

  updateProfile: (patch: { displayName?: string; email?: string; avatarKind?: AvatarKind }) =>
    request<SelfBody>("PATCH", "/api/me", patch).then(self),

  changePassword: (currentPassword: string, newPassword: string) =>
    request<void>("POST", "/api/me/password", { currentPassword, newPassword }),

  // ---- bands ----
  listBands: () => request<{ bands: Band[] }>("GET", "/api/bands").then((r) => r.bands),

  createBand: (name: string) =>
    request<{ band: Band }>("POST", "/api/bands", { name }).then((r) => r.band),

  getBand: (bandId: string) =>
    request<{ band: Band; myRole: Role }>("GET", `/api/bands/${bandId}`),

  members: (bandId: string) =>
    request<{ members: MemberView[] }>("GET", `/api/bands/${bandId}/members`).then((r) => r.members),

  invite: (bandId: string, identifier: string, kind: Invite["kind"]) =>
    request<{ invite: Invite }>("POST", `/api/bands/${bandId}/invites`, { identifier, kind }).then(
      (r) => r.invite,
    ),

  // ---- whole-band export/import (T62) ----
  // Export the band as a portable .tband archive (admin-only, gated server-side). Returns
  // the zip Blob plus the server-suggested filename (from Content-Disposition).
  exportBand: async (bandId: string): Promise<{ blob: Blob; filename: string }> => {
    const res = await fetch(`/api/bands/${bandId}/export`, { credentials: "include" });
    if (!res.ok) {
      await decode<void>(res); // throws ApiError with the server message
    }
    const disp = res.headers.get("Content-Disposition") ?? "";
    const match = /filename="?([^"]+)"?/.exec(disp);
    return { blob: await res.blob(), filename: match?.[1] ?? `band-${bandId}.tband.zip` };
  },

  // T158 — download a setlist's running order as a printable A4 PDF (a document, not a bundle). Same
  // shape as exportBand: fetch with the session cookie, read the server's filename from Content-Disposition.
  exportSetlist: async (bandId: string, setlistId: string): Promise<{ blob: Blob; filename: string }> => {
    const res = await fetch(`/api/bands/${bandId}/setlists/${setlistId}/export`, { credentials: "include" });
    if (!res.ok) {
      await decode<void>(res); // throws ApiError with the server message
    }
    const disp = res.headers.get("Content-Disposition") ?? "";
    const match = /filename="?([^"]+)"?/.exec(disp);
    return { blob: await res.blob(), filename: match?.[1] ?? `setlist-${setlistId}.pdf` };
  },

  // Preview a .tband before importing (T63): classify members (matched vs missing) and
  // report counts, without writing anything.
  previewImport: (file: File) => {
    const form = new FormData();
    form.append("file", file);
    return upload<ImportPreview>("/api/bands/import:preview", form);
  },

  // Import a .tband archive → a NEW band owned by the caller. `dispositions` (T63) maps a
  // missing member's username to create|invite|skip; omitted members default to create.
  // Returns the reconciliation report.
  importBand: (file: File, dispositions?: Record<string, ImportDisposition>) => {
    const form = new FormData();
    form.append("file", file);
    if (dispositions && Object.keys(dispositions).length > 0) {
      form.append("dispositions", JSON.stringify(dispositions));
    }
    return upload<ImportReport>("/api/bands/import", form);
  },

  // ---- songs ----
  listSongs: (bandId: string) =>
    request<{ songs: Song[] }>("GET", `/api/bands/${bandId}/songs`).then((r) => r.songs),

  // T180 ⟨D4⟩ — the band's tag vocabulary with usage counts, most-used first. One call per editor.
  bandTags: (bandId: string) =>
    request<{ tags: { tag: string; count: number }[] }>("GET", `/api/bands/${bandId}/tags`).then(
      (r) => r.tags ?? [],
    ),

  // T182 ⟨D3⟩/⟨D4⟩ — band-wide tag edits, each applied to every carrying song in one server write. Both
  // return the number of songs ACTUALLY changed, which the panel reports (it may differ from the dialog's
  // preview if another member edited tags in between).
  renameTag: (bandId: string, from: string, to: string) =>
    request<{ changed: number }>("POST", `/api/bands/${bandId}/tags/rename`, { from, to }).then(
      (r) => r.changed,
    ),
  deleteTag: (bandId: string, tag: string) =>
    request<{ changed: number }>("POST", `/api/bands/${bandId}/tags/delete`, { tag }).then(
      (r) => r.changed,
    ),

  createSong: (bandId: string, title: string, artist?: string) =>
    request<{ song: Song }>("POST", `/api/bands/${bandId}/songs`, { title, artist }).then(
      (r) => r.song,
    ),

  getSong: (bandId: string, songId: string) =>
    request<{ songs: Song[] }>("GET", `/api/bands/${bandId}/songs`).then(
      (r) => r.songs.find((s) => s.id === songId) ?? null,
    ),

  // --- T203 line-up vocabulary ---
  listMusicians: (bandId: string) =>
    request<{ musicians: MusicianView[] }>("GET", `/api/bands/${bandId}/musicians`).then((r) => r.musicians ?? []),
  addMusician: (bandId: string, name: string) =>
    request<{ musician: Musician }>("POST", `/api/bands/${bandId}/musicians`, { name }).then((r) => r.musician),
  updateMusician: (bandId: string, id: string, patch: { name?: string; order?: number; hidden?: boolean }) =>
    request<{ musician: Musician }>("PATCH", `/api/bands/${bandId}/musicians/${id}`, patch).then((r) => r.musician),
  linkMusician: (bandId: string, id: string, userId: string) =>
    request<{ musician: Musician }>("POST", `/api/bands/${bandId}/musicians/${id}/link`, { userId }).then((r) => r.musician),
  deleteMusician: (bandId: string, id: string, force = false) =>
    request<void>("DELETE", `/api/bands/${bandId}/musicians/${id}${force ? "?force=1" : ""}`),
  addMusicianInstrument: (bandId: string, musicianId: string, partId: string) =>
    request<{ musician: Musician }>("POST", `/api/bands/${bandId}/musicians/${musicianId}/instruments`, { partId }).then((r) => r.musician),
  removeMusicianInstrument: (bandId: string, musicianId: string, partId: string, force = false) =>
    request<void>("DELETE", `/api/bands/${bandId}/musicians/${musicianId}/instruments/${partId}${force ? "?force=1" : ""}`),
  listParts: (bandId: string) =>
    request<{ parts: Part[] }>("GET", `/api/bands/${bandId}/parts`).then((r) => r.parts ?? []),
  createPart: (bandId: string, name: string, spec: { kind?: PartKind; short?: string; input?: string; shared?: boolean } = {}) =>
    request<{ part: Part }>("POST", `/api/bands/${bandId}/parts`, { name, ...spec }).then((r) => r.part),
  updatePart: (bandId: string, id: string, patch: Partial<Pick<Part, "name" | "kind" | "short" | "input" | "shared" | "order">>) =>
    request<{ part: Part }>("PATCH", `/api/bands/${bandId}/parts/${id}`, patch).then((r) => r.part),
  mergeParts: (bandId: string, from: string, to: string) =>
    request<void>("POST", `/api/bands/${bandId}/parts/merge`, { from, to }),

  // ---- channels / tracks (T204 slice 2; create/rename/delete are admin) ----
  listChannels: (bandId: string) =>
    request<{ channels: Channel[] }>("GET", `/api/bands/${bandId}/channels`).then((r) => r.channels ?? []),
  createChannel: (bandId: string, name: string) =>
    request<{ channel: Channel }>("POST", `/api/bands/${bandId}/channels`, { name }).then((r) => r.channel),
  renameChannel: (bandId: string, id: string, name: string) =>
    request<{ channel: Channel }>("PATCH", `/api/bands/${bandId}/channels/${id}`, { name }).then((r) => r.channel),
  // Without force a 409 (ApiError.body.parts = how many parts would revert); with force it reverts them and
  // returns any merge notes.
  deleteChannel: (bandId: string, id: string, force = false) =>
    request<{ merged: MergeNote[] }>("DELETE", `/api/bands/${bandId}/channels/${id}${force ? "?force=1" : ""}`).then((r) => r.merged ?? []),
  // Assign a part to a channel ("" clears it back to its own track); returns any merge notes.
  setPartChannel: (bandId: string, partId: string, channelId: string) =>
    request<{ merged: MergeNote[] }>("PATCH", `/api/bands/${bandId}/parts/${partId}/channel`, { channelId }).then((r) => r.merged ?? []),

  // --- T203 stage 4: the sound sheet + the per-concert console patch ---
  getSheet: (bandId: string, setlistId: string, order: SheetOrder) =>
    // The server emits [] (not null) for subcols/ownerSpans/rows/inputList (T203-FIX), so no client normalization.
    request<SheetModel>("GET", `/api/bands/${bandId}/setlists/${setlistId}/sheet?order=${order}`),
  setPatch: (bandId: string, setlistId: string, patch: ChannelPatch[]) =>
    request<{ patch: ChannelPatch[] }>("PUT", `/api/bands/${bandId}/setlists/${setlistId}/patch`, { patch }).then((r) => r.patch),
  copyPatch: (bandId: string, setlistId: string, from: string) =>
    request<{ patch: ChannelPatch[] }>("POST", `/api/bands/${bandId}/setlists/${setlistId}/patch/copy`, { from }).then((r) => r.patch),
  autoNumberPatch: (bandId: string, setlistId: string, order: SheetOrder) =>
    request<{ patch: ChannelPatch[] }>("POST", `/api/bands/${bandId}/setlists/${setlistId}/patch/autonumber?order=${order}`).then((r) => r.patch),
  sheetPdfUrl: (bandId: string, setlistId: string, order: SheetOrder) =>
    `/api/bands/${bandId}/setlists/${setlistId}/sheet.pdf?order=${order}`,
  sheetCsvUrl: (bandId: string, setlistId: string, order: SheetOrder) =>
    `/api/bands/${bandId}/setlists/${setlistId}/sheet.csv?order=${order}`,
  deletePart: (bandId: string, id: string, force = false) =>
    request<void>("DELETE", `/api/bands/${bandId}/parts/${id}${force ? "?force=1" : ""}`),

  updateSong: (bandId: string, songId: string, patch: SongPatch) =>
    request<{ song: Song }>("PATCH", `/api/bands/${bandId}/songs/${songId}`, patch).then(
      (r) => r.song,
    ),

  deleteSong: (bandId: string, songId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/songs/${songId}`),

  // ---- song files ----
  listFiles: (bandId: string, songId: string) =>
    request<{ files: SongFile[] }>("GET", `/api/bands/${bandId}/songs/${songId}/files`).then(
      (r) => r.files,
    ),

  // ---- text charts (T19): write a chart in the tiny dialect; the server renders
  // it to a PDF in the pool. Edit re-renders in place (same file id, revision++);
  // saveChartSource sends the base revision for LWW conflict detection (409).
  createTextChart: (bandId: string, songId: string, source: string) =>
    request<{ file: SongFile }>("POST", `/api/bands/${bandId}/songs/${songId}/text-charts`, {
      source,
    }).then((r) => r.file),

  // T37: best-effort server-side lyrics fetch (azlyrics/any URL), SSRF-guarded. Returns
  // the normalized text on success; a "blocked"/"error" status is a NORMAL outcome (the
  // UI falls back to paste), never thrown — azlyrics is Cloudflare-gated and honest GETs
  // often bounce.
  lyricsImport: (bandId: string, url: string) =>
    request<{ status: "ok" | "blocked" | "error"; text?: string; reason?: string }>(
      "POST",
      `/api/bands/${bandId}/lyrics-import`,
      { url },
    ),

  // T71: the search sibling of lyricsImport — same endpoint, same return type, different intent.
  // Posts {artist,title} so the server queries lyrics.ovh instead of scraping a URL. A non-"ok"
  // status (no match / disabled / invalid) is a NORMAL outcome the UI degrades to paste for, never
  // thrown — kept as a separate call, not a boolean/union param on lyricsImport.
  lyricsSearch: (bandId: string, artist: string, title: string) =>
    request<{ status: "ok" | "blocked" | "error"; text?: string; reason?: string }>(
      "POST",
      `/api/bands/${bandId}/lyrics-import`,
      { artist, title },
    ),

  // Render a chart to PDF bytes WITHOUT persisting (T25 preview). Returns the PDF
  // Blob; throws ApiError with the server's message (e.g. bad chars) on failure.
  previewTextChart: async (bandId: string, songId: string, source: string): Promise<Blob> => {
    const res = await fetch(`/api/bands/${bandId}/songs/${songId}/text-charts:preview`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ source }),
    });
    if (!res.ok) {
      let msg = `Request failed (${res.status})`;
      try {
        const j = (await res.json()) as { error?: unknown };
        if (j && j.error != null) msg = String(j.error);
      } catch {
        // non-JSON error body — keep the generic message
      }
      throw new ApiError(res.status, msg);
    }
    return res.blob();
  },

  getChartSource: (bandId: string, songId: string, fileId: string) =>
    request<{ file: SongFile; source: string }>(
      "GET",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}/chart-source`,
    ),

  saveChartSource: (
    bandId: string,
    songId: string,
    fileId: string,
    baseRevision: number,
    source: string,
  ) =>
    request<{ file: SongFile }>(
      "PUT",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}/chart-source`,
      { source, baseRevision },
    ).then((r) => r.file),

  // transposeChartSource (T60 surface 1): transpose a generated chart's source by a
  // target key (or a raw semitone count when the song key isn't parseable). dryRun
  // returns the transposed source for preview without persisting; otherwise it saves
  // in place (LWW on baseRevision → 409) and, with updateSongKey, sets the song key.
  transposeChartSource: (
    bandId: string,
    songId: string,
    fileId: string,
    opts: {
      targetKey?: string;
      semitones?: number;
      updateSongKey?: boolean;
      baseRevision: number;
      dryRun: boolean;
    },
  ) =>
    request<{ file?: SongFile; source: string }>(
      "POST",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}/chart-source:transpose`,
      opts,
    ),

  uploadFile: (bandId: string, songId: string, file: File) => {
    const form = new FormData();
    form.append("file", file);
    return upload<{ file: SongFile }>(`/api/bands/${bandId}/songs/${songId}/files`, form).then(
      (r) => r.file,
    );
  },

  updateFile: (
    bandId: string,
    songId: string,
    fileId: string,
    patch: { filename?: string; displayOrder?: number },
  ) =>
    request<{ file: SongFile }>(
      "PATCH",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}`,
      patch,
    ).then((r) => r.file),

  // setCrop (T198) persists a per-page bake crop on an uploaded PDF and returns the updated file. The server
  // forces policy A (lockAR, auto off) and validates geometry; an empty crop (no pages) resets to whole-page.
  setCrop: (bandId: string, songId: string, fileId: string, crop: Crop) =>
    request<{ file: SongFile }>(
      "PUT",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}/crop`,
      { crop },
    ).then((r) => r.file),

  // cropDryRun (T198) validates a proposed crop WITHOUT persisting and returns the live marks it would push
  // off the tablet — the pre-save warning. It shares the save's validation, so a dry run that returns marks
  // is a crop the save will accept.
  cropDryRun: (bandId: string, songId: string, fileId: string, crop: Crop) =>
    request<{ hiddenMarks: HiddenMark[] }>(
      "PUT",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}/crop`,
      { crop, dryRun: true },
    ).then((r) => r.hiddenMarks),

  // cropPreview (T198 U1b) renders ONE page as it would bake under the given (draft) crop — the cropped
  // raster + the annotations composited — and returns the PNG as a Blob (for an <img> via a blob URL). The
  // server does the whole transform; there is no client-side copy of it. Read-only.
  cropPreview: async (
    bandId: string,
    songId: string,
    fileId: string,
    page: number,
    crop: Crop,
    layers?: string[],
  ): Promise<Blob> => {
    const res = await fetch(`/api/bands/${bandId}/songs/${songId}/files/${fileId}/crop-preview`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ page, crop, layers, explicit: layers != null }),
    });
    if (!res.ok) {
      await decode<void>(res); // throws ApiError with the server message
    }
    return res.blob();
  },

  // cropDetect (T198 4b) proposes autodetected crops for an uploaded PDF's pages, READ-ONLY (nothing is
  // saved). Pass {all:true} for every page, or {pages:[…]} for specific 0-based pages. Returns the proposed
  // rects (source "auto") and the marks they would hide. The caller merges the proposals into its draft
  // (never over a manual rect) and the user commits them through the normal crop save.
  cropDetect: (bandId: string, songId: string, fileId: string, sel: { pages?: number[]; all?: boolean }) =>
    request<{ pages: Record<string, CropRect>; hiddenMarks: HiddenMark[] }>(
      "POST",
      `/api/bands/${bandId}/songs/${songId}/files/${fileId}/crop-detect`,
      sel,
    ),

  deleteFile: (bandId: string, songId: string, fileId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/songs/${songId}/files/${fileId}`),

  // ---- rehearsal notes (T170) — a REFERENCE underlay, never an annotation ----
  // These are the signed-in user's own notes and nobody else's; the server keys every one of
  // these paths on the caller, so there is no band-wide list to filter client-side.
  listRehearsalNotes: (bandId: string, songId: string) =>
    request<{ notes: RehearsalNote[] }>(
      "GET",
      `/api/bands/${bandId}/songs/${songId}/rehearsal-notes`,
    ).then((r) => r.notes ?? []),

  // The URL is keyed by page, and the bytes behind it change when the note is re-sent — so it
  // carries the blob hash as a cache-buster the way fileUrl carries a revision. Callers pass
  // the hash from the listing; without it the browser can keep showing a removed note.
  rehearsalNoteUrl: (bandId: string, songId: string, page: number, blobHash?: string) =>
    `/api/bands/${bandId}/songs/${songId}/rehearsal-notes/${page}` +
    (blobHash ? `?v=${blobHash}` : ""),

  // T186 ⟨D1⟩ — the bake page the note was drawn over (by the note's rasterHash). 404 ⇒ no rev holds it, and
  // the viewer shows the strokes on plain paper. Cache-bust on the blob hash like the note image.
  rehearsalNoteBackgroundUrl: (bandId: string, songId: string, page: number, blobHash?: string) =>
    `/api/bands/${bandId}/songs/${songId}/rehearsal-notes/${page}/background` +
    (blobHash ? `?v=${blobHash}` : ""),

  // T173 ⟨D3⟩ — ONE call per band behind the song list's badge, never one per song. Songs with no
  // notes are omitted, so `counts[songId] ?? 0` is the only read a caller needs.
  //
  // ⟨D6⟩: this counts notes SITTING IN STUDIO. A note the tablet has not sent is invisible here, and
  // "Done, remove" clears the badge while the tablet still holds its copy — removal never travels back
  // (T170 §7). An empty result means "nothing waiting in Studio", never "nobody has notes".
  bandRehearsalNoteCounts: (bandId: string) =>
    request<{ counts: Record<string, number> }>("GET", `/api/bands/${bandId}/rehearsal-notes`).then(
      (r) => r.counts ?? {},
    ),

  deleteRehearsalNote: (bandId: string, songId: string, page: number) =>
    request<void>("DELETE", `/api/bands/${bandId}/songs/${songId}/rehearsal-notes/${page}`),

  // T67 — a re-rendered chart keeps the same file id but bumps `revision`. Pinning the
  // revision in the URL makes "new render = new URL", so the browser can't serve the stale
  // cached bytes and the viewer's fetch effect re-runs. Pass the SongFile's revision wherever
  // one is in hand; the bare form (no revision) is only for callers without a SongFile.
  fileUrl: (fileId: string, revision?: number) =>
    revision != null ? `/api/files/${fileId}?rev=${revision}` : `/api/files/${fileId}`,

  // FILEPDF — ONE song file as a printable A4 PDF with its annotations drawn on. `layerIds` is exactly the
  // set of layers to print (the ones shown on screen); the server always adds mandatory layers. An empty
  // list is sent as `layers=` (= no optional annotations), never omitted (omitted = the server's default
  // view). Same shape as exportSetlist: the Blob plus the server's filename.
  filePdf: async (
    bandId: string,
    songId: string,
    fileId: string,
    layerIds: string[],
  ): Promise<{ blob: Blob; filename: string }> => {
    const layers = encodeURIComponent(layerIds.join(","));
    const res = await fetch(`/api/bands/${bandId}/songs/${songId}/files/${fileId}/pdf?layers=${layers}`, {
      credentials: "include",
    });
    if (!res.ok) {
      await decode<void>(res); // throws ApiError with the server message
    }
    return { blob: await res.blob(), filename: filenameFromDisposition(res.headers.get("Content-Disposition"), "file.pdf") };
  },

  // T208 — the stored file's bytes for a REAL download (never a new tab): exactly what the file-name
  // link serves, for the current revision — an uploaded PDF untouched, no crop; an image as stored. Same
  // shape as filePdf: the Blob plus the server's filename (Content-Disposition — the stored name with its
  // extension, downloadFilename). `rev` pins the revision so a re-rendered chart can't serve stale bytes.
  fileDownload: async (fileId: string, revision?: number): Promise<{ blob: Blob; filename: string }> => {
    const url = revision != null ? `/api/files/${fileId}?rev=${revision}` : `/api/files/${fileId}`;
    const res = await fetch(url, { credentials: "include" });
    if (!res.ok) {
      await decode<void>(res); // throws ApiError with the server message
    }
    return { blob: await res.blob(), filename: filenameFromDisposition(res.headers.get("Content-Disposition"), "file") };
  },

  // ---- per-member file selection ("my files") ----
  // The pool stays shared (listFiles); these endpoints are the caller's own
  // ordered view over it. Default (unset) returns all pool files, customized=false.
  getMyFiles: (bandId: string, songId: string) =>
    request<MyFiles>("GET", `/api/bands/${bandId}/songs/${songId}/my-files`),

  setMyFiles: (bandId: string, songId: string, fileIds: string[]) =>
    request<MyFiles>("PUT", `/api/bands/${bandId}/songs/${songId}/my-files`, { fileIds }),

  clearMyFiles: (bandId: string, songId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/songs/${songId}/my-files`),

  // ---- per-member song cues ("my cues", T50) ----
  // Self-only by construction (keyed to the caller). GET returns [] when unset;
  // PUT replaces the list (an empty list clears it).
  getMyCues: (bandId: string, songId: string) =>
    request<{ cues: SongCue[] }>("GET", `/api/bands/${bandId}/songs/${songId}/my-cues`).then(
      (r) => r.cues,
    ),

  setMyCues: (bandId: string, songId: string, cues: SongCue[]) =>
    request<{ cues: SongCue[] }>("PUT", `/api/bands/${bandId}/songs/${songId}/my-cues`, {
      cues,
    }).then((r) => r.cues),

  // ---- annotations (view-only) ----
  getAnnotations: (bandId: string, songId: string) =>
    request<AnnotationDoc>("GET", `/api/bands/${bandId}/songs/${songId}/annotations`),

  importAnnotations: (bandId: string, songId: string, doc: AnnotationDoc) =>
    request<AnnotationDoc>(
      "POST",
      `/api/bands/${bandId}/songs/${songId}/annotations/import`,
      doc,
    ),

  // P201: the live-mode setlists (id + name) that contain this song right now — the
  // editor's LIVE-banner signal. Empty = not live.
  liveSetlistsForSong: (bandId: string, songId: string) =>
    request<{ setlists: { id: string; name: string }[] }>(
      "GET",
      `/api/bands/${bandId}/songs/${songId}/live-setlists`,
    ).then((r) => r.setlists),

  // ---- bands (admin) ----
  updateBand: (bandId: string, patch: { name?: string; hidePdfMark?: boolean }) =>
    request<{ band: Band }>("PATCH", `/api/bands/${bandId}`, patch).then((r) => r.band),

  deleteBand: (bandId: string) => request<void>("DELETE", `/api/bands/${bandId}`),

  updateMemberRole: (bandId: string, userId: string, role: Role) =>
    request<{ member: MemberView }>("PATCH", `/api/bands/${bandId}/members/${userId}`, {
      role,
    }).then((r) => r.member),

  removeMember: (bandId: string, userId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/members/${userId}`),

  // ---- password reset (T21) ----
  // Admin mints a one-time reset link for a member; the server returns a relative
  // path (it doesn't know its public origin) — the caller joins it with origin.
  issuePasswordReset: (bandId: string, userId: string) =>
    request<{ token: string; resetPath: string }>(
      "POST",
      `/api/bands/${bandId}/members/${userId}/password-reset`,
    ),

  // Public (the token IS the credential): who the reset is for, then set it.
  previewPasswordReset: (token: string) =>
    request<{ user: User }>("GET", `/api/password-reset/${token}`).then((r) => r.user),

  submitPasswordReset: (token: string, newPassword: string) =>
    request<void>("POST", `/api/password-reset/${token}`, { newPassword }),

  leaveBand: (bandId: string) => request<void>("POST", `/api/bands/${bandId}/leave`),

  listBandInvites: (bandId: string) =>
    request<{ invites: Invite[] }>("GET", `/api/bands/${bandId}/invites`).then((r) => r.invites),

  revokeInvite: (bandId: string, inviteId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/invites/${inviteId}`),

  // ---- band invite links (tokenized join links; admin) ----
  listInviteLinks: (bandId: string) =>
    request<{ links: InviteLink[] }>("GET", `/api/bands/${bandId}/invite-links`).then(
      (r) => r.links,
    ),

  createInviteLink: (
    bandId: string,
    input: { role?: "member" | "conductor"; expiresInHours?: number; maxUses?: number },
  ) => request<InviteLink>("POST", `/api/bands/${bandId}/invite-links`, input),

  revokeInviteLink: (bandId: string, id: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/invite-links/${id}`),

  // ---- join links (any authenticated user) ----
  previewInviteLink: (token: string) =>
    request<InviteLinkPreview>("GET", `/api/invite-links/${token}`),

  acceptInviteLink: (token: string) =>
    request<{ band: Band }>("POST", `/api/invite-links/${token}/accept`).then((r) => r.band),

  // ---- setlists ----
  listSetlists: (bandId: string) =>
    request<{ setlists: Setlist[] }>("GET", `/api/bands/${bandId}/setlists`).then(
      (r) => r.setlists,
    ),

  createSetlist: (bandId: string, input: { name: string } & SetlistPatch) =>
    request<{ setlist: Setlist }>("POST", `/api/bands/${bandId}/setlists`, input).then(
      (r) => r.setlist,
    ),

  getSetlist: (bandId: string, setlistId: string) =>
    request<{ setlist: Setlist; items: SetlistItem[] }>(
      "GET",
      `/api/bands/${bandId}/setlists/${setlistId}`,
    ),

  // Deep-copy a setlist (member-level); returns the new setlist (T20).
  duplicateSetlist: (bandId: string, setlistId: string) =>
    request<{ setlist: Setlist }>(
      "POST",
      `/api/bands/${bandId}/setlists/${setlistId}/duplicate`,
    ).then((r) => r.setlist),

  updateSetlist: (bandId: string, setlistId: string, patch: SetlistPatch) =>
    request<{ setlist: Setlist }>(
      "PATCH",
      `/api/bands/${bandId}/setlists/${setlistId}`,
      patch,
    ).then((r) => r.setlist),

  deleteSetlist: (bandId: string, setlistId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/setlists/${setlistId}`),

  // P201: toggle rehearsal live mode (admin-only). Returns the setlist + the
  // server-computed `live` boolean (as of the server clock).
  setSetlistLive: (bandId: string, setlistId: string, live: boolean) =>
    request<{ setlist: Setlist; live: boolean }>(
      "POST",
      `/api/bands/${bandId}/setlists/${setlistId}/live`,
      { live },
    ),

  // T200: archive / unarchive a setlist (admin-only; the server also turns live mode off on archive).
  setSetlistArchived: (bandId: string, setlistId: string, archived: boolean) =>
    request<{ setlist: Setlist }>(
      "PATCH",
      `/api/bands/${bandId}/setlists/${setlistId}`,
      { archived },
    ).then((r) => r.setlist),

  addSetlistItem: (bandId: string, setlistId: string, songId: string) =>
    request<{ item: SetlistItem }>(
      "POST",
      `/api/bands/${bandId}/setlists/${setlistId}/items`,
      { songId },
    ).then((r) => r.item),

  // T153: the SAME "add to the setlist" endpoint, discriminated by kind — a break has no song.
  // Kept as its own function so no caller has to remember the discriminator's spelling.
  addSetlistIntermission: (bandId: string, setlistId: string, label: string) =>
    request<{ item: SetlistItem }>(
      "POST",
      `/api/bands/${bandId}/setlists/${setlistId}/items`,
      { kind: "intermission", label },
    ).then((r) => r.item),

  updateSetlistItem: (
    bandId: string,
    setlistId: string,
    itemId: string,
    patch: SetlistItemPatch,
  ) =>
    request<{ item: SetlistItem }>(
      "PATCH",
      `/api/bands/${bandId}/setlists/${setlistId}/items/${itemId}`,
      patch,
    ).then((r) => r.item),

  removeSetlistItem: (bandId: string, setlistId: string, itemId: string) =>
    request<void>("DELETE", `/api/bands/${bandId}/setlists/${setlistId}/items/${itemId}`),

  reorderSetlist: (bandId: string, setlistId: string, orderedItemIds: string[]) =>
    request<{ items: SetlistItem[] }>(
      "POST",
      `/api/bands/${bandId}/setlists/${setlistId}/reorder`,
      { orderedItemIds },
    ).then((r) => r.items),

  // ---- bake / concerts (B02) ----
  // A setlist bakes to a "concert" (concertId === setlistId); each bake bumps
  // concertRev. The band-wide bake is admin-only and is THE bake (P205); the personal
  // "?scope=mine" variant (B07) was retired. Listing/download stay member-scoped to
  // the band (old `${setlistId}~${userId}` variant concerts remain viewable).
  // P205: the optional layerDefaults map (layer name → default-on) is the bake
  // dialog's explicit capture — the server stamps LayerImage.default_on from it
  // (absent ⇒ legacy compute).
  bakeSetlist: (bandId: string, setlistId: string, layerDefaults?: Record<string, boolean>) =>
    request<Concert>(
      "POST",
      `/api/bands/${bandId}/setlists/${setlistId}/bake`,
      layerDefaults ? { layerDefaults } : undefined,
    ),

  // T99/B: bake while polling progress. The caller supplies its OWN bake id (a request
  // header) so it can read GET …/progress from the instant this POST is fired — the id
  // in the RESPONSE header arrives too late, the bake being synchronous. A dedicated fetch
  // (not the shared `request()`, which discards headers): the POST body/response are
  // otherwise identical to bakeSetlist, and an old server that ignores the header simply
  // has no matching progress entry (the poll 404s → we degrade to today's "Baking…").
  // T103: KICK the bake. The POST returns 202 promptly (it no longer holds the socket for the whole
  // multi-minute bake — venue wifi killed that), so this resolves as soon as the bake is accepted; the
  // caller polls `bakeProgress` to the terminal state for the OUTCOME. A non-2xx (auth/validation)
  // still throws an ApiError so the dialog can surface it. The bake id is client-minted so polling can
  // start immediately.
  kickBake: (
    bandId: string,
    setlistId: string,
    bakeId: string,
    layerDefaults?: Record<string, boolean>,
  ): Promise<void> => {
    const headers: Record<string, string> = { "X-Trouba-Bake-Id": bakeId };
    if (layerDefaults) headers["Content-Type"] = "application/json";
    return fetch(`/api/bands/${bandId}/setlists/${setlistId}/bake`, {
      method: "POST",
      credentials: "include",
      headers,
      body: layerDefaults ? JSON.stringify({ layerDefaults }) : undefined,
    }).then(async (res) => {
      if (!res.ok) await decode<void>(res); // 202 ⇒ accepted; anything else throws with the server message
    });
  },

  // T99: read a running/finished bake's progress. Any failure (404 expired/unknown, 5xx,
  // network) resolves to null — a progress request must NEVER surface an error for a bake
  // that is otherwise fine; the caller stops polling and falls back to "Baking…".
  bakeProgress: (bandId: string, setlistId: string, bakeId: string): Promise<BakeProgress | null> =>
    request<BakeProgress>(
      "GET",
      `/api/bands/${bandId}/setlists/${setlistId}/bakes/${bakeId}/progress`,
    ).catch(() => null),
  // T196: before a bake, the setlist's Check / Lost marks per song and file (it informs; it never blocks
  // the bake). Any failure resolves to null — the dialog then simply shows no list.
  linkCheck: (bandId: string, setlistId: string): Promise<LinkCheck | null> =>
    request<LinkCheck>("GET", `/api/bands/${bandId}/setlists/${setlistId}/link-check`).catch(() => null),
  listConcerts: (bandId: string) =>
    request<{ concerts: Concert[] }>("GET", `/api/bands/${bandId}/concerts`).then(
      (r) => r.concerts,
    ),

  // OPS02: the native app binaries this server carries (empty when the image was
  // built without them / in dev). The band page shows a "Get the app" card from this.
  listApps: () => request<{ apps: AppBinary[] }>("GET", "/api/apps").then((r) => r.apps),

  // T57: the printable-PDF URL for a concert (paper fallback). Derived from the
  // concert's bundle downloadUrl (…/bundle → …/pdf) — same auth gating; the server
  // composites the caller's view (mandatory + untagged shared + the caller's own
  // personal layers) via the shared P205 view-resolution rule, so print == screen.
  concertPdfUrl: (c: Concert) => pdfUrlFromBundle(c.downloadUrl),

  // T202: the async, member-scoped concert PDF (kick → poll → download).
  kickPdfJob: (bandId: string, concertId: string, opts: { member?: string; role?: string }) =>
    request<{ jobId: string }>(
      "POST",
      `/api/bands/${bandId}/concerts/${concertId}/pdf-jobs`,
      opts,
    ).then((r) => r.jobId),

  // Poll a PDF job. Any failure (404 expired/unknown, 5xx, network) resolves to null — the dialog keeps its
  // last line and the caller decides (mirrors bakeProgress).
  pdfJobProgress: (bandId: string, concertId: string, jobId: string): Promise<PdfJobProgress | null> =>
    request<PdfJobProgress>(
      "GET",
      `/api/bands/${bandId}/concerts/${concertId}/pdf-jobs/${jobId}`,
    ).catch(() => null),

  pdfJobFileUrl: (bandId: string, concertId: string, jobId: string) =>
    `/api/bands/${bandId}/concerts/${concertId}/pdf-jobs/${jobId}/file`,

  // ---- invites ----
  listInvites: () => request<{ invites: Invite[] }>("GET", "/api/invites").then((r) => r.invites),

  acceptInvite: (inviteId: string) =>
    request<unknown>("POST", `/api/invites/${inviteId}/accept`),

  declineInvite: (inviteId: string) =>
    request<unknown>("POST", `/api/invites/${inviteId}/decline`),
};
