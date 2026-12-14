import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { createInstance } from "i18next";
import { I18nextProvider } from "react-i18next";
import { AuthProvider } from "@/context/auth-context";
import { ThemeProvider } from "@/context/theme-context";
import en from "@/locales/en.json";
import App from "./App";

const i18n = createInstance();
await i18n.init({ lng: "en", resources: { en: { translation: en } }, keySeparator: false, interpolation: { escapeValue: false } });

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

// WebView2 holds back every sound of a minimised window that has not played
// one yet, without an error, until the window is restored. A pilot who starts
// the ACARS and goes to the simulator would hear nothing all flight, so the
// page plays something inaudible while it is still on screen.
it("plays a muted clip at launch so the first sound can come while minimised", () => {
  // jsdom has neither.
  URL.createObjectURL = () => "blob:clip";
  URL.revokeObjectURL = () => {};
  const played: { muted: boolean }[] = [];
  vi.spyOn(HTMLMediaElement.prototype, "play").mockImplementation(function (this: HTMLMediaElement) {
    played.push({ muted: this.muted });
    return Promise.resolve();
  });

  render(
    <I18nextProvider i18n={i18n}>
      <ThemeProvider><AuthProvider><App /></AuthProvider></ThemeProvider>
    </I18nextProvider>
  );

  expect(played, "nothing was played at launch; sounds stay blocked while minimised").toHaveLength(1);
  expect(played[0].muted, "the pilot hears a blip at every launch").toBe(true);
});
