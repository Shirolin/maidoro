import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  AddTask,
  ClearCompletedTasks,
  CloseTaskFlyout,
  DeleteTask,
  ReorderTasks,
  SelectActiveTask,
  ToggleTaskDone,
  isMyGoRuntime,
} from "../bridge";
import { AccessibleField } from "../components/AccessibleField";
import { useI18n } from "../i18n";
import type { AppearanceMode, AppStatePayload, TaskItem } from "../types";
import { resolveThemeColors } from "../utils/theme";
import "../styles/pet.css";

interface TaskFlyoutPageProps {
  state: AppStatePayload;
}

function clampEst(n: number): number {
  return Math.min(20, Math.max(1, Math.round(n) || 1));
}

function TomatoIcon() {
  return (
    <svg className="task-flyout-pomo-icon" width="11" height="11" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M8 4.4c-3.1 0-5.4 2-5.4 4.9 0 2.7 2.2 4.5 5.4 4.5s5.4-1.8 5.4-4.5c0-2.9-2.3-4.9-5.4-4.9Z" fill="currentColor" fillOpacity="0.18" />
      <path d="M8 4.4V2.4M6.1 3.3c.7.4 1.3.7 1.9 1.1.6-.4 1.2-.7 1.9-1.1" />
    </svg>
  );
}

function CloseIcon() {
  return (
    <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.65" strokeLinecap="round" aria-hidden="true">
      <path d="M3 3l6 6M9 3L3 9" />
    </svg>
  );
}

function ArrowUpIcon() {
  return (
    <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M6 9.2V2.8M3.3 5.3L6 2.6l2.7 2.7" />
    </svg>
  );
}

function ArrowDownIcon() {
  return (
    <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M6 2.8v6.4M3.3 6.7L6 9.4l2.7-2.7" />
    </svg>
  );
}

export const TaskFlyoutPage: React.FC<TaskFlyoutPageProps> = ({ state }) => {
  const { t } = useI18n();
  const { settings, activeTheme } = state;
  const queue = state.tasks ?? { tasks: [] };
  const tasks = queue.tasks ?? [];
  const activeTaskId = queue.activeTaskId ?? "";

  const [title, setTitle] = useState("");
  const [est, setEst] = useState(1);
  const [tag, setTag] = useState("");
  const [systemDark, setSystemDark] = useState<boolean>(
    () => window.matchMedia("(prefers-color-scheme: dark)").matches,
  );
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    const mql = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mql.matches);
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, []);

  const focusInput = useCallback(() => {
    window.requestAnimationFrame(() => {
      const el = inputRef.current;
      if (el) {
        el.focus();
      }
    });
  }, []);

  useEffect(() => {
    focusInput();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        void CloseTaskFlyout().catch(() => {});
      }
    };
    window.addEventListener("focus", focusInput);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("focus", focusInput);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [focusInput]);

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
  const doneCount = tasks.filter((task) => task.done).length;

  const handleAdd = useCallback(
    (e: React.FormEvent) => {
      e.preventDefault();
      const cleaned = title.replace(/\s+/g, " ").trim();
      if (!cleaned) {
        focusInput();
        return;
      }
      void AddTask({
        title: cleaned,
        estimatedPomodoros: clampEst(est),
        tag: tag || undefined,
      })
        .then(() => {
          setTitle("");
          focusInput();
        })
        .catch(() => {});
    },
    [title, est, tag, focusInput],
  );

  const handleSelect = useCallback(
    (task: TaskItem) => {
      if (task.done) return;
      const nextId = task.id === activeTaskId ? "" : task.id;
      void SelectActiveTask(nextId).catch(() => {});
    },
    [activeTaskId],
  );

  const handleMove = useCallback(
    (index: number, dir: -1 | 1) => {
      const next = index + dir;
      if (next < 0 || next >= tasks.length) return;
      const ids = tasks.map((task) => task.id);
      const tmp = ids[index];
      ids[index] = ids[next];
      ids[next] = tmp;
      void ReorderTasks(ids).catch(() => {});
    },
    [tasks],
  );

  return (
    <div
      className="task-flyout-shell"
      data-appearance={effectiveDark ? "dark" : "light"}
      style={
        {
          "--pet-primary": colors.primary,
          "--pet-bubble-border": colors.bubbleBorder,
        } as React.CSSProperties
      }
    >
      <div className="task-flyout-card">
        <div className="task-flyout-head">
          <div className="task-flyout-head-main">
            <span className="task-flyout-title">{t("tasks.title")}</span>
            <span className="task-flyout-count tabular-nums">
              {t("tasks.progress", { done: doneCount, total: tasks.length })}
            </span>
          </div>
          <div className="task-flyout-head-actions">
            {doneCount > 0 && (
              <button
                type="button"
                className="task-flyout-text-btn"
                title={t("tasks.clearCompletedTitle")}
                onClick={() => void ClearCompletedTasks().catch(() => {})}
              >
                {t("tasks.clearCompleted")}
              </button>
            )}
            <button
              type="button"
              className="task-flyout-icon-btn"
              title={t("tasks.closeAria")}
              aria-label={t("tasks.closeAria")}
              onClick={() => void CloseTaskFlyout().catch(() => {})}
            >
              <CloseIcon />
            </button>
          </div>
        </div>

        <form className="task-flyout-add" onSubmit={handleAdd}>
          <AccessibleField label={t("tasks.addInputAria")} hideLabel>
            {({ id }) => (
              <input
                id={id}
                ref={inputRef}
                type="text"
                className="task-flyout-input"
                maxLength={80}
                placeholder={t("tasks.addPlaceholder")}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
            )}
          </AccessibleField>
          <div className="task-flyout-add-row">
            <div className="task-flyout-stepper" role="group" aria-label={t("tasks.estGroupAria")}>
              <button
                type="button"
                className="task-flyout-stepper-btn"
                title={t("tasks.estDec")}
                aria-label={t("tasks.estDec")}
                onClick={() => setEst((n) => clampEst(n - 1))}
              >
                −
              </button>
              <span className="task-flyout-stepper-val tabular-nums">
                <span>{est}</span>
                <TomatoIcon />
              </span>
              <button
                type="button"
                className="task-flyout-stepper-btn"
                title={t("tasks.estInc")}
                aria-label={t("tasks.estInc")}
                onClick={() => setEst((n) => clampEst(n + 1))}
              >
                +
              </button>
            </div>
            <select
              className="task-flyout-tag"
              value={tag}
              onChange={(e) => setTag(e.target.value)}
              aria-label={t("tasks.tagNone")}
            >
              <option value="">{t("tasks.tagNone")}</option>
              {(settings.tags ?? []).map((item) => (
                <option key={item} value={item}>
                  #{item}
                </option>
              ))}
            </select>
            <button type="submit" className="task-flyout-btn is-primary">
              {t("tasks.addBtn")}
            </button>
          </div>
        </form>

        <div className="task-flyout-list">
          {tasks.length === 0 ? (
            <div className="task-flyout-empty">{t("tasks.empty")}</div>
          ) : (
            tasks.map((task, index) => {
              const isActive = !task.done && task.id === activeTaskId;
              return (
                <div
                  key={task.id}
                  className={`task-flyout-row${task.done ? " is-done" : ""}${isActive ? " is-active" : ""}`}
                >
                  <button
                    type="button"
                    className={`task-flyout-check${task.done ? " is-checked" : ""}`}
                    aria-pressed={task.done}
                    aria-label={t("tasks.toggleDoneAria", { title: task.title })}
                    onClick={() => void ToggleTaskDone(task.id).catch(() => {})}
                  >
                    {task.done ? "✓" : ""}
                  </button>
                  <button
                    type="button"
                    className="task-flyout-body"
                    aria-pressed={isActive}
                    disabled={task.done}
                    title={isActive ? t("tasks.deselectTitle") : t("tasks.selectTitle")}
                    onClick={() => handleSelect(task)}
                  >
                    <span className="task-flyout-row-title">{task.title}</span>
                    <span className="task-flyout-row-meta">
                      {isActive && <span className="task-flyout-badge">{t("tasks.activeBadge")}</span>}
                      {task.tag && <span className="task-flyout-chip">#{task.tag}</span>}
                      <span className="task-flyout-pomo tabular-nums">
                        <span>
                          {t("tasks.pomoProgress", {
                            done: task.completedPomodoros,
                            est: task.estimatedPomodoros,
                          })}
                        </span>
                        <TomatoIcon />
                      </span>
                    </span>
                  </button>
                  <div className="task-flyout-row-actions">
                    <button
                      type="button"
                      className="task-flyout-mini-btn"
                      title={t("tasks.moveUp")}
                      aria-label={t("tasks.moveUp")}
                      disabled={index === 0}
                      onClick={() => handleMove(index, -1)}
                    >
                      <ArrowUpIcon />
                    </button>
                    <button
                      type="button"
                      className="task-flyout-mini-btn"
                      title={t("tasks.moveDown")}
                      aria-label={t("tasks.moveDown")}
                      disabled={index === tasks.length - 1}
                      onClick={() => handleMove(index, 1)}
                    >
                      <ArrowDownIcon />
                    </button>
                    <button
                      type="button"
                      className="task-flyout-mini-btn is-danger"
                      title={t("tasks.deleteAria", { title: task.title })}
                      aria-label={t("tasks.deleteAria", { title: task.title })}
                      onClick={() => void DeleteTask(task.id).catch(() => {})}
                    >
                      <CloseIcon />
                    </button>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
};
