import { useEffect, useRef } from "react";
import { Events } from "@wailsio/runtime";
import { playAutoStartDing } from "@/lib/notification-sounds";

/**
 * Plays the cabin chime when the ACARS starts a flight on its own. It belongs
 * in the app shell: the chime is for a pilot who is looking at something else,
 * and in the ACARS tab it was only heard with that tab open.
 */
export function useAutoStartChime(volume: number) {
  // A ref, so dragging the volume slider does not re-subscribe to the event.
  const volumeRef = useRef(volume);
  useEffect(() => {
    volumeRef.current = volume;
  }, [volume]);

  useEffect(() => Events.On("auto-flight-start", () => playAutoStartDing(volumeRef.current)), []);
}
