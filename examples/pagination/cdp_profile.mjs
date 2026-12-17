// Sampled CPU profile of the renderer page over the Chrome DevTools Protocol.
// Usage: node cdp_profile.mjs PORT OUT.cpuprofile STOPFILE INTERVAL_US
// Waits for the viewer page target, starts the V8 sampling profiler, and stops
// when STOPFILE appears or the target goes away. Research use only.
import { existsSync, writeFileSync } from "node:fs";

const [port, out, stopFile, interval] = process.argv.slice(2);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const deadline = Date.now() + 120_000;

async function target() {
  while (Date.now() < deadline) {
    try {
      const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
      const page = list.find((t) => t.type === "page" && t.url.includes("vivliostyle"));
      if (page) return page;
    } catch {
      // The browser is not listening yet.
    }
    await sleep(100);
  }
  throw new Error("no renderer page target");
}

const page = await target();
const ws = new WebSocket(page.webSocketDebuggerUrl);
const pending = new Map();
let next = 0;
let closed = false;
ws.addEventListener("message", (event) => {
  const message = JSON.parse(event.data);
  const handler = pending.get(message.id);
  if (handler) {
    pending.delete(message.id);
    message.error ? handler.reject(new Error(message.error.message)) : handler.resolve(message.result);
  }
});
ws.addEventListener("close", () => { closed = true; });
await new Promise((resolve, reject) => {
  ws.addEventListener("open", resolve, { once: true });
  ws.addEventListener("error", reject, { once: true });
});
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++next;
  pending.set(id, { resolve, reject });
  ws.send(JSON.stringify({ id, method, params }));
});

await send("Profiler.enable");
await send("Profiler.setSamplingInterval", { interval: Number(interval) });
await send("Profiler.start");
const started = Date.now();
writeFileSync(`${out}.started`, `${page.url}\n`);
while (!closed && !existsSync(stopFile)) await sleep(200);
if (closed) throw new Error("renderer page closed before the profile was collected");
const { profile } = await send("Profiler.stop");
writeFileSync(out, JSON.stringify(profile));
console.log(`profiled ${((Date.now() - started) / 1000).toFixed(1)} s, ${profile.samples.length} samples`);
ws.close();
