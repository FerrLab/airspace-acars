import { useTranslation } from "react-i18next";
import { Activity, Fuel } from "lucide-react";
import { cn } from "@/lib/utils";
import type { FlightData } from "@/hooks/use-flight-data";
import { clockTime } from "@/lib/attendant";
import { statusEventText, statusPhaseKey, type FlightStatus } from "@/lib/flight-status";

interface Props {
  connected: boolean;
  finishing: boolean;
  status: FlightStatus;
  flightData: FlightData | null;
}

/** What the aircraft is doing now and what has just changed, while a flight is tracked. */
export function FlightStatusPanel({ connected, finishing, status, flightData }: Props) {
  const { t, i18n } = useTranslation();
  const live = connected && !finishing;
  const title = finishing ? "acars.finishing" : connected ? statusPhaseKey(status.phase) : "acars.dashboard.connectionLost";
  const hint = finishing ? "acars.dashboard.finishHint" : connected ? null : "acars.dashboard.reconnectHint";
  const fuel = flightData?.weight?.fuelWeight;
  const lights = flightData?.lights;
  const events = status.events ?? [];

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <div
          className={cn(
            "inline-flex shrink-0 rounded-xl p-2.5 border",
            connected ? "bg-emerald-500/10 text-emerald-500 border-emerald-500/20" : "bg-amber-500/10 text-amber-500 border-amber-500/20"
          )}
        >
          <Activity className="h-5 w-5" aria-hidden="true" />
        </div>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-foreground">{t(title)}</p>
          {live && fuel ? (
            <p className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
              <Fuel className="h-3 w-3 shrink-0" aria-hidden="true" />
              {t("acars.status.fuel", { value: Math.round(fuel).toLocaleString(i18n.language) })}
            </p>
          ) : null}
        </div>
      </div>
      {hint && <p className="text-xs leading-relaxed text-muted-foreground">{t(hint)}</p>}

      {live && lights && (
        <ul className="flex flex-wrap gap-1.5" aria-label={t("acars.status.lights")}>
          {(["beacon", "strobe", "landing"] as const).map((light) => (
            <li
              key={light}
              className={cn(
                "flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-[11px] font-medium transition-colors",
                lights[light] ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-500" : "border-border/60 text-muted-foreground"
              )}
            >
              <span className={cn("h-1.5 w-1.5 rounded-full", lights[light] ? "bg-emerald-500" : "bg-muted-foreground/40")} aria-hidden="true" />
              {t(`acars.status.light.${light}`)}
              <span className="sr-only">{t(lights[light] ? "acars.status.on" : "acars.status.off")}</span>
            </li>
          ))}
        </ul>
      )}

      {events.length > 0 && (
        <ol
          className="max-h-40 space-y-1.5 overflow-y-auto border-t border-border/70 pt-3"
          aria-label={t("acars.status.events")}
          tabIndex={0}
        >
          {events.map((event, i) => {
            const [key, values] = statusEventText(event, i18n.language);
            return (
              <li key={event.id} className={cn("flex gap-2 text-xs", i === 0 ? "font-medium text-foreground" : "text-muted-foreground")}>
                <time className="shrink-0 font-mono tabular-nums" dateTime={event.at}>{clockTime(event.at)}</time>
                <span>{t(key, values)}</span>
              </li>
            );
          })}
        </ol>
      )}
    </div>
  );
}
