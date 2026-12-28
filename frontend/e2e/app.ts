import { test as base, expect, type Page } from "@playwright/test";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "../..");
const bin = (name: string) => path.join(root, "bin", "e2e", name + (process.platform === "win32" ? ".exe" : ""));

function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const s = createServer();
    s.once("error", reject);
    s.listen(0, "127.0.0.1", () => {
      const { port } = s.address() as { port: number };
      s.close(() => resolve(port));
    });
  });
}

/** Starts the app on a fresh data folder; the returned function ends it. */
export async function startApp(args: string[], tries = 3): Promise<{ url: string; data: string; stop: () => Promise<void> }> {
  const home = mkdtempSync(path.join(tmpdir(), "vardiya-e2e-"));
  // A dead proxy keeps the tests off the network, whatever the app wants to fetch.
  const dead = "http://127.0.0.1:9";
  const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, "config"), AppData: path.join(home, "config"), HTTPS_PROXY: dead, HTTP_PROXY: dead, https_proxy: dead, http_proxy: dead };
  const config = process.platform === "darwin" ? path.join(home, "Library", "Application Support") : path.join(home, "config");
  const data = path.join(config, "Vardiya");
  if (args[0] !== "empty") execFileSync(bin("demodata"), ["-dir", data, ...args], { cwd: root, env });
  const port = await freePort();
  const app = spawn(bin("vardiya"), { cwd: home, env: { ...env, WAILS_SERVER_HOST: "127.0.0.1", WAILS_SERVER_PORT: String(port) }, stdio: ["ignore", "pipe", "pipe"] });
  let log = "";
  app.stdout.on("data", (b) => (log += b));
  app.stderr.on("data", (b) => (log += b));
  const exited = new Promise<void>((r) => app.once("exit", () => r()));
  const stop = async () => {
    app.kill();
    await exited;
    rmSync(home, { recursive: true, force: true });
  };
  const url = `http://127.0.0.1:${port}/`;
  for (let i = 0; i < 100; i++) {
    if (app.exitCode !== null) break;
    if (await fetch(url).then((r) => r.ok, () => false)) return { url, data, stop };
    await new Promise((r) => setTimeout(r, 100));
  }
  await stop();
  // Another program took the free port before the app could.
  if (tries > 1 && log.includes("address already in use")) return startApp(args, tries - 1);
  throw new Error("the app did not start:\n" + log);
}

/** Opens a screen from the navigation rail. */
export async function open(page: Page, screen: string) {
  await page.getByRole("complementary").first().getByRole("button", { name: new RegExp("^" + screen) }).click();
  await expect(page.getByRole("heading", { level: 1, name: screen }).or(page.getByRole("listbox"))).toBeVisible();
}

/** `page` shows the app with the demo data; page errors fail the test. */
export const test = base.extend<{ seed: string[] }, { apps: Map<string, { url: string; stop: () => Promise<void> }> }>({
  seed: [["-lang", "tr"], { option: true }],
  apps: [
    async ({}, use) => {
      const apps = new Map<string, { url: string; stop: () => Promise<void> }>();
      await use(apps);
      for (const a of apps.values()) await a.stop();
    },
    { scope: "worker" },
  ],
  page: async ({ page, seed, apps }, use, info) => {
    const key = info.file + "|" + seed.join(" ");
    let app = apps.get(key);
    if (!app) apps.set(key, (app = await startApp(seed)));
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.goto(app.url);
    await use(page);
    expect(errors, "uncaught errors in the page").toEqual([]);
  },
});
export { expect };
