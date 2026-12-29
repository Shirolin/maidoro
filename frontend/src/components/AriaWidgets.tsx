import React from "react";

/**
 * Returns ARIA state props for toggle buttons (segmented controls, filter pills, on/off toggles).
 * WCAG 2.2 SC 4.1.2 (Name, Role, Value).
 */
export function toggleButtonAriaProps(pressed: boolean): { "aria-pressed": boolean } {
  return { "aria-pressed": pressed };
}

/**
 * Returns ARIA state props for navigation items indicating the active page/section.
 * WCAG 2.2 SC 4.1.2 (Name, Role, Value).
 */
export function navCurrentAriaProps(isCurrent: boolean): { "aria-current"?: "page" } {
  return isCurrent ? { "aria-current": "page" } : {};
}

/**
 * Returns ARIA state props for disclosure / popover trigger buttons.
 * WCAG 2.2 SC 4.1.2 (Name, Role, Value).
 */
export function popoverTriggerAriaProps(
  expanded: boolean,
  controlsId: string,
  hasPopup: "dialog" | "menu" | "listbox" | "true" = "dialog",
): {
  "aria-expanded": boolean;
  "aria-controls": string;
  "aria-haspopup": "dialog" | "menu" | "listbox" | "true";
} {
  return {
    "aria-expanded": expanded,
    "aria-controls": controlsId,
    "aria-haspopup": hasPopup,
  };
}

/**
 * Returns keyboard props for non-native `role="button"` elements so Enter and Space
 * trigger activation without page scroll.
 */
export function keyboardButtonProps(onActivate: () => void): {
  role: "button";
  tabIndex: 0;
  onKeyDown: (event: React.KeyboardEvent<HTMLElement>) => void;
} {
  return {
    role: "button",
    tabIndex: 0,
    onKeyDown: (event: React.KeyboardEvent<HTMLElement>) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        onActivate();
      }
    },
  };
}

export interface AriaToggleButtonProps
  extends Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, "type" | "aria-pressed"> {
  pressed: boolean;
}

export const AriaToggleButton = React.forwardRef<HTMLButtonElement, AriaToggleButtonProps>(
  function AriaToggleButton({ pressed, ...rest }, ref) {
    return <button ref={ref} type="button" aria-pressed={pressed} {...rest} />;
  },
);

export interface AriaNavButtonProps
  extends Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, "type" | "aria-current"> {
  current: boolean;
}

export const AriaNavButton = React.forwardRef<HTMLButtonElement, AriaNavButtonProps>(
  function AriaNavButton({ current, ...rest }, ref) {
    return (
      <button
        ref={ref}
        type="button"
        aria-current={current ? "page" : undefined}
        {...rest}
      />
    );
  },
);

export interface AriaPopoverTriggerProps
  extends Omit<
    React.ButtonHTMLAttributes<HTMLButtonElement>,
    "type" | "aria-expanded" | "aria-controls" | "aria-haspopup"
  > {
  expanded: boolean;
  controlsId: string;
  hasPopup?: "dialog" | "menu" | "listbox" | "true";
}

export const AriaPopoverTrigger = React.forwardRef<HTMLButtonElement, AriaPopoverTriggerProps>(
  function AriaPopoverTrigger({ expanded, controlsId, hasPopup = "dialog", ...rest }, ref) {
    return (
      <button
        ref={ref}
        type="button"
        {...popoverTriggerAriaProps(expanded, controlsId, hasPopup)}
        {...rest}
      />
    );
  },
);
