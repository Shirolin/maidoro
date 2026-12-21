import React, { useEffect, useState } from "react";
import { GetBootstrap, onStateUpdate } from "./bridge";
import { NoteFlyoutPage } from "./pages/NoteFlyoutPage";
import { PetPage } from "./pages/PetPage";
import { SettingsPage } from "./pages/SettingsPage";
import type { AppStatePayload } from "./types";

type RouteKind = "pet" | "settings" | "note";

function parseHashRoute(): RouteKind {
  const hash = window.location.hash || "#/pet";
  if (hash.startsWith("#/settings")) return "settings";
  if (hash.startsWith("#/note")) return "note";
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

  useEffect(() => {
    const isTransparentRoute = route === "pet" || route === "note";
    document.documentElement.classList.toggle("route-pet", isTransparentRoute);
    document.body.classList.toggle("route-pet", isTransparentRoute);
    document.title =
      route === "settings" ? "Maidoro 设置与统计" : route === "note" ? "Maidoro 专注小记" : "Maidoro";
  }, [route]);

  useEffect(() => {
    let active = true;

    const unsubscribe = onStateUpdate((payload) => {
      if (!active || !payload) return;
      setState(payload);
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
    };
  }, []);

  if (!state) {
    return null;
  }

  if (route === "settings") return <SettingsPage state={state} />;
  if (route === "note") return <NoteFlyoutPage state={state} />;
  return <PetPage state={state} />;
};
