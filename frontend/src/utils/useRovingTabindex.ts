import { useCallback, useEffect, useRef, useState } from "react";
import type React from "react";

export type RovingOrientation = "horizontal" | "vertical" | "both";

export interface UseRovingTabindexOptions {
  /** Total number of items in the composite widget. */
  count: number;
  /** Currently selected/active item index (used as default tabbable item). */
  activeIndex: number;
  /** Arrow-key navigation axis. Defaults to "horizontal". */
  orientation?: RovingOrientation;
  /** Whether navigation wraps around at ends. Defaults to true. */
  loop?: boolean;
  /** Called when arrow/Home/End moves focus to a new index. */
  onNavigate?: (index: number) => void;
  /** Optional predicate to skip disabled or empty items. */
  isDisabled?: (index: number) => boolean;
}

export interface RovingItemProps<T extends HTMLElement = HTMLElement> {
  ref: (el: T | null) => void;
  tabIndex: 0 | -1;
  onKeyDown: (event: React.KeyboardEvent<T>) => void;
  onFocus: () => void;
}

export interface UseRovingTabindexResult<T extends HTMLElement = HTMLElement> {
  focusedIndex: number;
  setFocusedIndex: React.Dispatch<React.SetStateAction<number>>;
  focusItem: (index: number) => void;
  getItemProps: (index: number) => RovingItemProps<T>;
}

/**
 * Shared roving tabindex hook for composite ARIA widgets (tablist, radiogroup, listbox, toolbar).
 * Manages roving `tabIndex` (0 on the active/focused item, -1 on all others) and handles
 * ArrowLeft, ArrowRight, ArrowUp, ArrowDown, Home, and End keys (WCAG 2.2 SC 2.1.1).
 */
export function useRovingTabindex<T extends HTMLElement = HTMLElement>(
  options: UseRovingTabindexOptions,
): UseRovingTabindexResult<T> {
  const {
    count,
    activeIndex,
    orientation = "horizontal",
    loop = true,
    onNavigate,
    isDisabled,
  } = options;

  const itemRefs = useRef<Array<T | null>>([]);
  const [focusedIndex, setFocusedIndex] = useState<number>(() =>
    activeIndex >= 0 && activeIndex < count ? activeIndex : 0,
  );

  useEffect(() => {
    if (activeIndex >= 0 && activeIndex < count) {
      setFocusedIndex(activeIndex);
    } else if (count > 0 && focusedIndex >= count) {
      setFocusedIndex(0);
    }
  }, [activeIndex, count, focusedIndex]);

  const findNextEnabled = useCallback(
    (startIndex: number, step: 1 | -1): number => {
      if (count <= 0) return -1;
      for (let offset = 1; offset <= count; offset++) {
        let candidate = startIndex + step * offset;
        if (loop) {
          candidate = ((candidate % count) + count) % count;
        } else if (candidate < 0 || candidate >= count) {
          return -1;
        }
        if (!isDisabled?.(candidate)) {
          return candidate;
        }
      }
      return -1;
    },
    [count, loop, isDisabled],
  );

  const findEdgeEnabled = useCallback(
    (edge: "first" | "last"): number => {
      if (count <= 0) return -1;
      if (edge === "first") {
        for (let i = 0; i < count; i++) {
          if (!isDisabled?.(i)) return i;
        }
      } else {
        for (let i = count - 1; i >= 0; i--) {
          if (!isDisabled?.(i)) return i;
        }
      }
      return -1;
    },
    [count, isDisabled],
  );

  const focusItem = useCallback((index: number) => {
    if (index < 0 || index >= count) return;
    setFocusedIndex(index);
    const el = itemRefs.current[index];
    if (el) {
      el.focus();
    }
  }, [count]);

  const handleKeyDown = useCallback(
    (index: number, event: React.KeyboardEvent<T>) => {
      if (count <= 0) return;

      const allowHorizontal = orientation === "horizontal" || orientation === "both";
      const allowVertical = orientation === "vertical" || orientation === "both";

      let nextIndex = -1;
      switch (event.key) {
        case "ArrowRight":
          if (allowHorizontal) nextIndex = findNextEnabled(index, 1);
          break;
        case "ArrowLeft":
          if (allowHorizontal) nextIndex = findNextEnabled(index, -1);
          break;
        case "ArrowDown":
          if (allowVertical) nextIndex = findNextEnabled(index, 1);
          break;
        case "ArrowUp":
          if (allowVertical) nextIndex = findNextEnabled(index, -1);
          break;
        case "Home":
          nextIndex = findEdgeEnabled("first");
          break;
        case "End":
          nextIndex = findEdgeEnabled("last");
          break;
        default:
          return;
      }

      if (nextIndex !== -1) {
        event.preventDefault();
        focusItem(nextIndex);
        onNavigate?.(nextIndex);
      }
    },
    [count, orientation, findNextEnabled, findEdgeEnabled, focusItem, onNavigate],
  );

  const effectiveTabbable =
    focusedIndex >= 0 && focusedIndex < count && !isDisabled?.(focusedIndex)
      ? focusedIndex
      : findEdgeEnabled("first");

  const getItemProps = useCallback(
    (index: number): RovingItemProps<T> => ({
      ref: (el: T | null) => {
        itemRefs.current[index] = el;
      },
      tabIndex: index === effectiveTabbable ? 0 : -1,
      onKeyDown: (event: React.KeyboardEvent<T>) => handleKeyDown(index, event),
      onFocus: () => setFocusedIndex(index),
    }),
    [effectiveTabbable, handleKeyDown],
  );

  return {
    focusedIndex,
    setFocusedIndex,
    focusItem,
    getItemProps,
  };
}
