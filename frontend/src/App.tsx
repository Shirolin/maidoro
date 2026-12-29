import React, { Suspense, lazy, useEffect, useMemo, useState } from "react";
import { GetBootstrap, onStateUpdate, onTimerTick } from "./bridge";
import {
  I18nProvider,
  isLocaleLoaded,
  loadLocale,
  matchBrowserLocale,
  resolveLocale,
  translate,
} from "./i18n";
import type { AppStatePayload } from "./types";
import { setTimerSnapshot } from "./stores/timerStore";
import { configureMediaRuntime } from "./utils/theme";

const BreakGuidePage = lazy(() =>
  import("./pages/BreakGuidePage").then((m) => ({ default: m.BreakGuidePage })),
);
const NoteFlyoutPage = lazy(() =>
  import("./pages/NoteFlyoutPage").then((m) => ({ default: m.NoteFlyoutPage })),
);
const PetPage = lazy(() => import("./pages/PetPage").then((m) => ({ default: m.PetPage })));
const SettingsPage = lazy(() =>
  import("./pages/SettingsPage").then((m) => ({ default: m.SettingsPage })),
);
const TaskFlyoutPage = lazy(() =>
  import("./pages/TaskFlyoutPage").then((m) => ({ default: m.TaskFlyoutPage })),
);

// Kick off the browser's likely locale chunk in parallel with GetBootstrap.
void loadLocale(matchBrowserLocale());

type RouteKind = "pet" | "settings" | "note" | "tasks" | "break-guide";

function parseHashRoute(): RouteKind {
  const hash = window.location.hash || "#/pet";
  if (hash.startsWith("#/settings")) return "settings";
  if (hash.startsWith("#/note")) return "note";
  if (hash.startsWith("#/tasks")) return "tasks";
  if (hash.startsWith("#/break-guide")) return "break-guide";
  return "pet";
}

export const App: React.FC = () => {
  const [route, setRoute] = useState<RouteKind>(() => parseHashRoute());
  const [state, setState] = useState<AppStatePayload | null>(null);

  useEffect(() => {
    const onHashChange = () => setRoute(parseHashRoute());
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, []);

  const locale = useMemo(
    () => resolveLocale(state?.settings?.language, state?.effectiveLanguage),
    [state?.settings?.language, state?.effectiveLanguage],
  );
  const [localeReady, setLocaleReady] = useState(() => isLocaleLoaded(locale));

  useEffect(() => {
    if (isLocaleLoaded(locale)) {
      setLocaleReady(true);
      return;
    }
    let active = true;
    void loadLocale(locale).then(() => {
      if (active) setLocaleReady(true);
    });
    return () => {
      active = false;
    };
  }, [locale]);

  useEffect(() => {
    const isTransparentRoute =
      route === "pet" || route === "note" || route === "tasks" || route === "break-guide";
    document.documentElement.classList.toggle("route-pet", isTransparentRoute);
    document.body.classList.toggle("route-pet", isTransparentRoute);
    document.documentElement.lang = locale;
    if (!localeReady) return;
    document.title =
      route === "settings"
        ? translate(locale, "app.title.settings")
        : route === "note"
          ? translate(locale, "app.title.note")
          : route === "tasks"
            ? translate(locale, "app.title.tasks")
            : route === "break-guide"
              ? translate(locale, "app.title.breakGuide")
              : translate(locale, "app.title.pet");
  }, [route, locale, localeReady]);

  useEffect(() => {
    let active = true;

    const unsubscribe = onStateUpdate((payload) => {
      if (!active || !payload) return;
      configureMediaRuntime(payload.platform, payload.mediaBaseUrl);
      setTimerSnapshot(payload.timer);
      setState(payload);
    });

    void GetBootstrap()
      .then((initial) => {
        if (active && initial) {
          configureMediaRuntime(initial.platform, initial.mediaBaseUrl);
          setTimerSnapshot(initial.timer);
          setState(initial);
        }
      })
      .catch((err) => {
        console.error("[Maidoro] GetBootstrap failed:", err);
      });

    return () => {
      active = false;
      unsubscribe();
    };
  }, []);

  useEffect(() => {
    if (route !== "pet" && route !== "break-guide") {
      return;
    }
    return onTimerTick((snapshot) => {
      if (!snapshot) return;
      setTimerSnapshot(snapshot);
    });
  }, [route]);

  if (!state || !localeReady) {
    return null;
  }

  return (
    <I18nProvider locale={locale}>
      <Suspense fallback={null}>
        {route === "settings" ? (
          <SettingsPage state={state} />
        ) : route === "note" ? (
          <NoteFlyoutPage state={state} />
        ) : route === "tasks" ? (
          <TaskFlyoutPage state={state} />
        ) : route === "break-guide" ? (
          <BreakGuidePage state={state} />
        ) : (
          <PetPage state={state} />
        )}
      </Suspense>
    </I18nProvider>
  );
};
