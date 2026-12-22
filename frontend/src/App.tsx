import React, { useEffect, useMemo, useState } from "react";
import { GetBootstrap, onStateUpdate, onTimerTick } from "./bridge";
import { I18nProvider, resolveLocale, translate } from "./i18n";
import { BreakGuidePage } from "./pages/BreakGuidePage";
import { NoteFlyoutPage } from "./pages/NoteFlyoutPage";
import { PetPage } from "./pages/PetPage";
import { SettingsPage } from "./pages/SettingsPage";
import { TaskFlyoutPage } from "./pages/TaskFlyoutPage";
import type { AppStatePayload } from "./types";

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

  useEffect(() => {
    const isTransparentRoute =
      route === "pet" || route === "note" || route === "tasks" || route === "break-guide";
    document.documentElement.classList.toggle("route-pet", isTransparentRoute);
    document.body.classList.toggle("route-pet", isTransparentRoute);
    document.documentElement.lang = locale;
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
  }, [route, locale]);

  useEffect(() => {
    let active = true;

    const unsubscribe = onStateUpdate((payload) => {
      if (!active || !payload) return;
      setState(payload);
    });

    const unsubscribeTick = onTimerTick((snapshot) => {
      if (!active || !snapshot) return;
      setState((prev) => (prev ? { ...prev, timer: snapshot } : prev));
    });

    void GetBootstrap()
      .then((initial) => {
        if (active && initial) {
          setState(initial);
        }
      })
      .catch((err) => {
        console.error("[Maidoro] GetBootstrap failed:", err);
      });

    return () => {
      active = false;
      unsubscribe();
      unsubscribeTick();
    };
  }, []);

  if (!state) {
    return null;
  }

  return (
    <I18nProvider locale={locale}>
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
    </I18nProvider>
  );
};
