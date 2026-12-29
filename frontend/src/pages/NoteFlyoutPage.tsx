import React, { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { CloseNoteFlyout, UpdateSettings, isMyGoRuntime } from "../bridge";
import { useI18n } from "../i18n";
import type { AppStatePayload, AppearanceMode } from "../types";
import { resolveThemeColors } from "../utils/theme";
import "../styles/pet.css";

interface NoteFlyoutPageProps {
  state: AppStatePayload;
}

export const NoteFlyoutPage: React.FC<NoteFlyoutPageProps> = ({ state }) => {
  const { t } = useI18n();
  const noteInputId = useId();
  const noteHintId = `${noteInputId}-hint`;
  const { settings, activeTheme } = state;
  const [draft, setDraft] = useState(settings.activeNote ?? "");
  const [systemDark, setSystemDark] = useState<boolean>(
    () => window.matchMedia("(prefers-color-scheme: dark)").matches,
  );
  const inputRef = useRef<HTMLInputElement | null>(null);
  const debounceRef = useRef<number | null>(null);

  useEffect(() => {
    const mql = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mql.matches);
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, []);

  useEffect(() => {
    setDraft(settings.activeNote ?? "");
  }, [settings.activeNote]);

  const focusInput = useCallback(() => {
    window.requestAnimationFrame(() => {
      const el = inputRef.current;
      if (el) {
        el.focus();
        const len = el.value.length;
        el.setSelectionRange(len, len);
      }
    });
  }, []);

  useEffect(() => {
    focusInput();
    window.addEventListener("focus", focusInput);
    return () => {
      window.removeEventListener("focus", focusInput);
      if (debounceRef.current !== null) {
        window.clearTimeout(debounceRef.current);
      }
    };
  }, [focusInput]);

  const commit = useCallback(
    (raw?: string) => {
      if (debounceRef.current !== null) {
        window.clearTimeout(debounceRef.current);
        debounceRef.current = null;
      }
      const cleaned = (raw ?? draft).trim().slice(0, 120);
      if (cleaned !== (settings.activeNote ?? "")) {
        void UpdateSettings({ activeNote: cleaned }).catch(() => {});
      }
    },
    [draft, settings.activeNote],
  );

  const handleChange = useCallback(
    (nextVal: string) => {
      setDraft(nextVal);
      if (debounceRef.current !== null) {
        window.clearTimeout(debounceRef.current);
      }
      debounceRef.current = window.setTimeout(() => {
        debounceRef.current = null;
        const cleaned = nextVal.trim().slice(0, 120);
        if (cleaned !== (settings.activeNote ?? "")) {
          void UpdateSettings({ activeNote: cleaned }).catch(() => {});
        }
      }, 350);
    },
    [settings.activeNote],
  );

  const handleSubmit = useCallback(
    (e: React.FormEvent) => {
      e.preventDefault();
      commit();
      void CloseNoteFlyout().catch(() => {});
    },
    [commit],
  );

  const appearance: AppearanceMode = settings.appearance ?? "system";
  const effectiveDark =
    appearance === "dark"
      ? true
      : appearance === "light"
        ? false
        : isMyGoRuntime() && typeof state.effectiveDark === "boolean"
          ? state.effectiveDark
          : systemDark;

  const colors = useMemo(() => resolveThemeColors(activeTheme), [activeTheme]);

  return (
    <div
      className="note-flyout-shell"
      data-appearance={effectiveDark ? "dark" : "light"}
      style={
        {
          "--pet-primary": colors.primary,
          "--pet-bubble-border": colors.bubbleBorder,
        } as React.CSSProperties
      }
    >
      <form className="note-flyout-card" onSubmit={handleSubmit}>
        <div className="note-flyout-head">
          <label htmlFor={noteInputId} className="note-flyout-title">
            {t("note.title")}
          </label>
          <span className="note-flyout-count tabular-nums">{draft.length}/120</span>
        </div>
        <div className="note-flyout-row">
          <div className="note-flyout-input-wrap">
            <input
              id={noteInputId}
              ref={inputRef}
              type="text"
              className={`note-flyout-input${draft.trim() ? " has-clear" : ""}`}
              maxLength={120}
              aria-describedby={noteHintId}
              placeholder={t("note.placeholder")}
              value={draft}
              onChange={(e) => handleChange(e.target.value)}
              onBlur={() => commit()}
              onKeyDown={(e) => {
                if (e.key === "Escape") {
                  e.preventDefault();
                  commit();
                  void CloseNoteFlyout().catch(() => {});
                }
              }}
            />
            {draft.trim() && (
              <button
                type="button"
                className="note-flyout-clear-btn"
                title={t("note.clearTitle")}
                aria-label={t("common.clear")}
                onClick={() => {
                  if (debounceRef.current !== null) {
                    window.clearTimeout(debounceRef.current);
                    debounceRef.current = null;
                  }
                  setDraft("");
                  void UpdateSettings({ activeNote: "" }).catch(() => {});
                  focusInput();
                }}
              >
                <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true">
                  <path d="M3 3l6 6M9 3L3 9" />
                </svg>
              </button>
            )}
          </div>
          <button type="submit" className="note-flyout-btn is-primary">
            {t("common.done")}
          </button>
        </div>
        <div id={noteHintId} className="note-flyout-hint">
          {t("note.hint")}
        </div>
      </form>
    </div>
  );
};
