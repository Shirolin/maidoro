import React, { useEffect, useState } from "react";
import { GetBootstrap, onStateUpdate } from "./bridge";
import { PetPage } from "./pages/PetPage";
import { SettingsPage } from "./pages/SettingsPage";
import type { AppStatePayload } from "./types";

type RouteKind = "pet" | "settings";

function parseHashRoute(): RouteKind {
  const hash = window.location.hash || "#/pet";
  if (hash.startsWith("#/settings")) return "settings";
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
    const isPet = route === "pet";
    document.documentElement.classList.toggle("route-pet", isPet);
    document.body.classList.toggle("route-pet", isPet);
    document.title = isPet ? "Maidoro" : "Maidoro 设置与统计";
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

  return route === "settings" ? <SettingsPage state={state} /> : <PetPage state={state} />;
};
