import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createInstance } from "i18next";
import { I18nextProvider } from "react-i18next";
import { Events } from "@wailsio/runtime";
import { ChatService, SettingsService } from "../../bindings/airspace-acars";
import * as sounds from "@/lib/notification-sounds";
import en from "@/locales/en.json";
import { AppShell } from "./app-shell";

// The shell renders only the open tab, so a sound owned by a tab goes silent
// as soon as the pilot looks at another one. These hold the alerts to playing
// whichever tab is open.

vi.mock("@/components/sidebar", () => ({
  Sidebar: ({ onTabChange }: { onTabChange: (tab: string) => void }) => (
    <>
      <button onClick={() => onTabChange("acars")}>open acars</button>
      <button onClick={() => onTabChange("attendant")}>open attendant</button>
      <button onClick={() => onTabChange("chat")}>open chat</button>
    </>
  ),
}));

const i18n = createInstance();
await i18n.init({ lng: "en", resources: { en: { translation: en } }, keySeparator: false, interpolation: { escapeValue: false } });

type Handler = (event: { data?: unknown }) => void;
let handlers: Record<string, Set<Handler>>;

const emit = (name: string, data: unknown) =>
  act(async () => { handlers[name]?.forEach((cb) => cb({ data })); });

const message = (id: number, senderId: number) => ({
  id, sender_id: senderId, sender_name: "Dispatch", sender_role: null,
  type: "chat", message: "Call me", read_at: null, created_at: "2026-12-13T12:00:00Z",
});
const inbox = (...data: ReturnType<typeof message>[]) =>
  ({ data, current_page: 1, last_page: 1 }) as unknown as Awaited<ReturnType<typeof ChatService.GetMessages>>;

// How often the shell asks for new messages.
const CHAT_POLL_MS = 5_000;
const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });

async function mountOn(tab: "acars" | "attendant" | "chat") {
  render(<I18nextProvider i18n={i18n}><AppShell /></I18nextProvider>);
  fireEvent.click(screen.getByText(`open ${tab}`));
  await advance(0);
}

beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  localStorage.setItem("acars_volume", "40");
  Element.prototype.scrollIntoView = () => {};
  globalThis.IntersectionObserver = class {
    observe() {}
    disconnect() {}
  } as unknown as typeof IntersectionObserver;
  handlers = {};
  vi.spyOn(Events, "On").mockImplementation(((name: string, cb: Handler) => {
    (handlers[name] ??= new Set()).add(cb);
    return () => { handlers[name].delete(cb); };
  }) as unknown as typeof Events.On);
  vi.spyOn(sounds, "playAutoStartDing").mockImplementation(() => {});
  vi.spyOn(sounds, "playNotificationSound").mockImplementation(() => {});
});
afterEach(() => { cleanup(); vi.useRealTimers(); vi.restoreAllMocks(); });

it.each(["acars", "attendant"] as const)("chimes once for an automatic start with the %s tab open", async (tab) => {
  await mountOn(tab);
  await emit("auto-flight-start", "AZU4512");

  expect(sounds.playAutoStartDing).toHaveBeenCalledTimes(1);
  expect(sounds.playAutoStartDing).toHaveBeenCalledWith(40);
});

it.each(["attendant", "chat"] as const)("pings once for a new message with the %s tab open", async (tab) => {
  const settings = await SettingsService.GetSettings();
  vi.spyOn(SettingsService, "GetSettings").mockResolvedValue({ ...settings, chatSound: "chime" });
  const get = vi.spyOn(ChatService, "GetMessages").mockResolvedValue(inbox(message(1, 9)));
  await mountOn(tab);
  expect(sounds.playNotificationSound, "messages from before the launch are not news").not.toHaveBeenCalled();

  get.mockResolvedValue(inbox(message(2, 9), message(1, 9)));
  await advance(3 * CHAT_POLL_MS);

  expect(sounds.playNotificationSound).toHaveBeenCalledTimes(1);
  expect(sounds.playNotificationSound).toHaveBeenCalledWith("chime");
});

it("pings for the first message of an inbox that was empty", async () => {
  const get = vi.spyOn(ChatService, "GetMessages").mockResolvedValue(inbox());
  await mountOn("attendant");

  get.mockResolvedValue(inbox(message(1, 9)));
  await advance(CHAT_POLL_MS);

  expect(sounds.playNotificationSound).toHaveBeenCalledTimes(1);
});

it("does not ping for the pilot's own message", async () => {
  localStorage.setItem("acars_chat_user_id", "7");
  const get = vi.spyOn(ChatService, "GetMessages").mockResolvedValue(inbox(message(1, 9)));
  await mountOn("attendant");

  get.mockResolvedValue(inbox(message(2, 7), message(1, 9)));
  await advance(2 * CHAT_POLL_MS);

  expect(sounds.playNotificationSound).not.toHaveBeenCalled();
});
