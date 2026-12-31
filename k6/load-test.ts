import { check } from "k6";
import http from "k6/http";
import { Counter, Rate, Trend } from "k6/metrics";
import type { Options } from "k6/options";
import { setTimeout } from "k6/timers";
import { WebSocket } from "k6/websockets";

const BASE_URL = __ENV.BASE_URL ?? "http://localhost:3000";
const SYNC_URL = `${BASE_URL}/api/sync/stream`;
const LIVE_URL = `${BASE_URL.replace(/^http/, "ws")}/api/live/?EIO=4&transport=websocket`;
const SYNC_TIMETABLES = __ENV.SYNC_TIMETABLES !== "false";

// Peak app opens (GET / on the auth container) in any 10 minute window, from its nginx logs for 16-19 Oct 2026.
const SESSION_BUCKET = "10m";
const SESSION_BUCKET_SECONDS = 10 * 60;
const PEAK_SESSIONS = 390;
const LOAD_MULTIPLIER = Number(__ENV.LOAD_MULTIPLIER ?? 2);
const HOLD_DURATION = "10m";

const FULL_SYNC_SHARE = 0.1;
const SESSION_MIN_SECONDS = 120;
const SESSION_MAX_SECONDS = 240;
const SYNC_HEADROOM_SECONDS = 30;
const INITIAL_DATA_BUDGET_MS = 2000;

// A rider looks at one route for a while, backs out, then opens another.
const ROUTE_HOP_MIN_MS = 60_000;
const ROUTE_HOP_MAX_MS = 120_000;
const ROUTE_HOP_PAUSE_MS = 5_000;

// Each time falls between two of the production database's change batches, so each returns a different partial sync.
// They go stale as the requester writes more, and the gateway resets any older than 30 days.
const PARTIAL_SYNC_CHECKPOINTS = [
  { label: "pre-timetable", syncedAt: "2026-10-01T01:30:00Z", weight: 0.2 },
  { label: "post-timetable", syncedAt: "2026-10-01T01:50:00Z", weight: 0.5 },
  { label: "current", syncedAt: "2026-10-01T02:00:00Z", weight: 0.3 },
];

const ACKED_ENTITY_TYPES = [
  "RouteV1",
  "RouteDeleteV1",
  "DirectionV1",
  "DirectionDeleteV1",
  "StopV1",
  "StopDeleteV1",
  "AlertV1",
  "AlertDeleteV1",
  "AlertDirectionV1",
  "AlertDirectionDeleteV1",
  ...(SYNC_TIMETABLES ? ["TimetableV1", "TimetableDeleteV1"] : []),
  "SyncCompleteV1",
];

const SYNC_PROTOCOL_VERSION = 1;

const TARGET_RATE = PEAK_SESSIONS * LOAD_MULTIPLIER;
const CONCURRENT_SESSIONS_AT_PEAK = Math.ceil(
  (TARGET_RATE / SESSION_BUCKET_SECONDS) *
    (SESSION_MAX_SECONDS + SYNC_HEADROOM_SECONDS),
);

const SYNC_TYPES = [
  "RoutesV1",
  "DirectionsV1",
  "StopsV1",
  "AlertsV1",
  "AlertDirectionsV1",
  ...(SYNC_TIMETABLES ? ["TimetablesV1"] : []),
];

const SYNC_LINE_TYPES = {
  ROUTE: "RouteV1",
  SYNC_COMPLETE: "SyncCompleteV1",
} as const;

const LIVE_EVENTS = {
  SELECT_ROUTE: "selectRoute",
  VEHICLES: "RouteVehiclesV1",
  DEPARTURES: "RouteDeparturesV1",
} as const;

// k6 cannot run socket.io-client, so these are the packets it sends and reads over a websocket:
// https://socket.io/docs/v4/engine-io-protocol/ and https://socket.io/docs/v4/socket-io-protocol/
const PACKETS = {
  OPEN: "0",
  PING: "2",
  PONG: "3",
  CONNECT: "40",
  DISCONNECT: "41",
  EVENT: "42",
  ACK: "43",
  CONNECT_ERROR: "44",
} as const;

const SYNC_KINDS = {
  SETUP: "setup",
  FULL: "full",
  PARTIAL: "partial",
} as const;

type SyncKind = (typeof SYNC_KINDS)[keyof typeof SYNC_KINDS];

const SUBSCRIBE_KINDS = {
  FIRST: "first",
  HOP: "hop",
} as const;

type SubscribeKind = (typeof SUBSCRIBE_KINDS)[keyof typeof SUBSCRIBE_KINDS];

// The gateway encodes `type` first, so a prefix match finds route lines without parsing the whole stream.
const ROUTE_LINE_PREFIX = `{"type":"${SYNC_LINE_TYPES.ROUTE}"`;
// The type, the ack id if there is one, then the JSON.
const PACKET_PATTERN = /^(4\d|\d)\d*(.*)$/s;
// The gateway only repeats this id in its answer.
const ACK_ID = 0;
const WS_READY_STATE_OPEN = 1;

interface SyncStreamLine {
  type: string;
  ack: string;
  data: unknown;
}

interface SyncRouteV1 {
  id: string;
  active: boolean;
}

interface SetupData {
  routeIds: string[];
}

type LiveEvent = [name: string, data: { routeId: string }];
type LiveAnswer = [problem: object | null];

interface Subscription {
  routeId: string;
  kind: SubscribeKind;
  subscribedAt: number;
  awaiting: Set<string>;
}

const initialData = new Trend("ws_initial_data", true);
const initialDataOnTime = new Rate("ws_initial_data_on_time");
const wsErrors = new Counter("ws_errors");
const droppedSessions = new Counter("ws_dropped_sessions");

export const options: Options = {
  scenarios: {
    sessions: {
      executor: "ramping-arrival-rate",
      timeUnit: SESSION_BUCKET,
      startRate: 0,
      preAllocatedVUs: CONCURRENT_SESSIONS_AT_PEAK,
      maxVUs: CONCURRENT_SESSIONS_AT_PEAK * 2,
      stages: [
        { target: TARGET_RATE, duration: "10s" },
        { target: TARGET_RATE, duration: HOLD_DURATION },
        { target: 0, duration: "10s" },
      ],
      gracefulStop: `${SESSION_MAX_SECONDS + SYNC_HEADROOM_SECONDS}s`,
    },
  },
  thresholds: {
    ws_initial_data: [`p(95)<${INITIAL_DATA_BUDGET_MS}`],
    ws_initial_data_on_time: ["rate>0.99"],
    http_req_failed: ["rate<0.01"],
    checks: ["rate>0.99"],
    // Empty thresholds make k6 report these sub-metrics in the summary.
    [`http_req_duration{sync:${SYNC_KINDS.FULL}}`]: [],
    [`http_req_duration{sync:${SYNC_KINDS.PARTIAL}}`]: [],
    ...Object.fromEntries(
      PARTIAL_SYNC_CHECKPOINTS.map((checkpoint) => [
        `http_req_duration{checkpoint:${checkpoint.label}}`,
        [],
      ]),
    ),
    [`ws_initial_data{subscribe:${SUBSCRIBE_KINDS.FIRST}}`]: [],
    [`ws_initial_data{subscribe:${SUBSCRIBE_KINDS.HOP}}`]: [],
  },
};

export function setup(): SetupData {
  const routeIds = routeIdsIn(sync([], SYNC_KINDS.SETUP));
  if (routeIds.length === 0) {
    throw new Error(
      "setup sync returned no active routes; is the requester running?",
    );
  }
  return { routeIds };
}

export default function (data: SetupData) {
  const routeIds =
    Math.random() < FULL_SYNC_SHARE
      ? routeIdsIn(sync([], SYNC_KINDS.FULL))
      : partialSync(data);
  holdLiveSession(routeIds.length > 0 ? routeIds : data.routeIds);
}

// A returning client already holds its routes, so a partial sync only has to return what changed.
function partialSync(data: SetupData): string[] {
  const checkpoint = pickWeighted(PARTIAL_SYNC_CHECKPOINTS);
  const ackID = uuidv7At(Date.parse(checkpoint.syncedAt));
  sync(
    ACKED_ENTITY_TYPES.map((type) => `${type}|${ackID}`),
    SYNC_KINDS.PARTIAL,
    { checkpoint: checkpoint.label },
  );
  return data.routeIds;
}

function routeIdsIn(body: string): string[] {
  const routes = body
    .split("\n")
    .filter((line) => line.startsWith(ROUTE_LINE_PREFIX))
    .map((line) => (JSON.parse(line) as SyncStreamLine).data as SyncRouteV1);
  return activeRouteIds(routes);
}

function sync(
  acks: string[],
  kind: SyncKind,
  tags: Record<string, string> = {},
): string {
  const res = http.post(
    SYNC_URL,
    JSON.stringify({
      protocol: SYNC_PROTOCOL_VERSION,
      types: SYNC_TYPES,
      acks,
    }),
    {
      // The app's HTTP stack asks for gzip, which shrinks a full sync about 8x.
      headers: { "Content-Type": "application/json", "Accept-Encoding": "gzip" },
      tags: { sync: kind, ...tags },
    },
  );
  const body = typeof res.body === "string" ? res.body : "";

  check(res, {
    "sync status is 200": (r) => r.status === 200,
    "sync stream completes": () =>
      body.includes(`"type":"${SYNC_LINE_TYPES.SYNC_COMPLETE}"`),
  });
  return body;
}

function holdLiveSession(routeIds: string[]) {
  const ws = new WebSocket(LIVE_URL);
  let current: Subscription | undefined;
  let opened = false;
  let sessionEnded = false;
  let nextHop: ReturnType<typeof setTimeout> | undefined;
  let sessionEnd: ReturnType<typeof setTimeout> | undefined;

  const send = (packet: string) => {
    if (ws.readyState === WS_READY_STATE_OPEN) {
      ws.send(packet);
    }
  };

  const selectRoute = (routeId: string | null) =>
    send(
      `${PACKETS.EVENT}${ACK_ID}${JSON.stringify([LIVE_EVENTS.SELECT_ROUTE, { routeId }])}`,
    );

  const stopTimers = () => {
    clearTimeout(nextHop);
    clearTimeout(sessionEnd);
  };

  const subscribe = (routeId: string, kind: SubscribeKind) => {
    const subscription: Subscription = {
      routeId,
      kind,
      subscribedAt: Date.now(),
      awaiting: new Set([
        LIVE_EVENTS.VEHICLES,
        LIVE_EVENTS.DEPARTURES,
      ]),
    };
    current = subscription;
    selectRoute(routeId);

    setTimeout(
      () =>
        initialDataOnTime.add(subscription.awaiting.size === 0, {
          subscribe: subscription.kind,
        }),
      INITIAL_DATA_BUDGET_MS,
    );
    nextHop = setTimeout(
      () => hop(routeId),
      randomBetween(ROUTE_HOP_MIN_MS, ROUTE_HOP_MAX_MS),
    );
  };

  const hop = (fromRouteId: string) => {
    selectRoute(null);
    current = undefined;
    nextHop = setTimeout(
      () => subscribe(pickOther(routeIds, fromRouteId), SUBSCRIBE_KINDS.HOP),
      ROUTE_HOP_PAUSE_MS,
    );
  };

  const startSession = () => {
    opened = true;
    subscribe(pick(routeIds), SUBSCRIBE_KINDS.FIRST);

    sessionEnd = setTimeout(() => {
      sessionEnded = true;
      stopTimers();
      ws.close();
    }, randomBetween(SESSION_MIN_SECONDS, SESSION_MAX_SECONDS) * 1000);
  };

  ws.onclose = () => {
    stopTimers();
    if (opened && !sessionEnded) {
      droppedSessions.add(1);
    }
  };

  ws.onmessage = (event: { data: string }) => {
    const [, packet, body] = PACKET_PATTERN.exec(event.data) ?? [];
    switch (packet) {
      case PACKETS.OPEN:
        return send(PACKETS.CONNECT);
      case PACKETS.CONNECT:
        return startSession();
      case PACKETS.PING:
        return send(PACKETS.PONG);
      case PACKETS.ACK:
        if ((JSON.parse(body) as LiveAnswer)[0] !== null) {
          wsErrors.add(1);
        }
        return;
      case PACKETS.CONNECT_ERROR:
      case PACKETS.DISCONNECT:
        wsErrors.add(1);
        return;
      case PACKETS.EVENT:
        return receive(JSON.parse(body) as LiveEvent);
    }
  };

  const receive = ([name, data]: LiveEvent) => {
    const subscription = current;
    if (subscription === undefined || subscription.awaiting.size === 0) {
      return;
    }

    // Updates for the route the rider just left can still be in flight.
    if (data.routeId !== subscription.routeId) {
      return;
    }
    if (
      subscription.awaiting.delete(name) &&
      subscription.awaiting.size === 0
    ) {
      initialData.add(Date.now() - subscription.subscribedAt, {
        subscribe: subscription.kind,
      });
    }
  };

  ws.onerror = () => {
    wsErrors.add(1);
    if (!opened) {
      initialDataOnTime.add(false, { subscribe: SUBSCRIBE_KINDS.FIRST });
    }
  };
}

function activeRouteIds(routes: SyncRouteV1[]): string[] {
  return routes.filter((route) => route.active).map((route) => route.id);
}

function pick<T>(items: T[]): T {
  return items[Math.floor(Math.random() * items.length)];
}

function pickOther<T>(items: T[], current: T): T {
  const others = items.filter((item) => item !== current);
  return others.length > 0 ? pick(others) : current;
}

function pickWeighted<T extends { weight: number }>(items: T[]): T {
  let remaining =
    Math.random() * items.reduce((total, item) => total + item.weight, 0);
  return (
    items.find((item) => (remaining -= item.weight) < 0) ??
    items[items.length - 1]
  );
}

function randomBetween(min: number, max: number): number {
  return min + Math.random() * (max - min);
}

// The gateway only compares ack ids byte by byte, so a client-made uuidv7 stands in for one the server sent at that time.
function uuidv7At(epochMs: number): string {
  const time = epochMs.toString(16).padStart(12, "0");
  const random = (digits: number) =>
    Array.from({ length: digits }, () =>
      Math.floor(Math.random() * 16).toString(16),
    ).join("");
  const variant = (8 + Math.floor(Math.random() * 4)).toString(16);
  return `${time.slice(0, 8)}-${time.slice(8)}-7${random(3)}-${variant}${random(3)}-${random(12)}`;
}
